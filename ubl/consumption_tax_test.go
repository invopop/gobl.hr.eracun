package ubl_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/invopop/gobl"
	eracun "github.com/invopop/gobl.hr.eracun/addon"
	hrubl "github.com/invopop/gobl.hr.eracun/ubl"
	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/currency"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/regimes/hr"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pp is the hr regime's consumption tax (porez na potrošnju) at a percent,
// such as "3%", as a tax combo, which the addon refuses.
func pp(percent string) *tax.Combo {
	p, err := num.PercentageFromString(percent)
	if err != nil {
		panic(err)
	}
	return &tax.Combo{Category: hr.TaxCategoryPP, Percent: &p}
}

// ppCharge is the consumption tax at a percent, such as "3%", of the drinks'
// amount in cents, as the document level charge the eRačun carries it in.
func ppCharge(percent string, baseCents int64) *bill.Charge {
	p, err := num.PercentageFromString(percent)
	if err != nil {
		panic(err)
	}
	return &bill.Charge{
		Reason:  "Porez na potrošnju",
		Base:    num.NewAmount(baseCents, 2),
		Percent: &p,
		Ext:     outsideVAT(eracun.TaxLabelPP),
	}
}

// exportInvoice calculates and exports the invoice, which must be valid.
func exportInvoice(t *testing.T, inv *bill.Invoice) (*bill.Invoice, *goblubl.Invoice) {
	t.Helper()
	env, err := gobl.Envelop(inv)
	require.NoError(t, err)
	require.NoError(t, env.Calculate())
	require.NoError(t, env.Validate())
	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	doc, ok := out.(*goblubl.Invoice)
	require.True(t, ok)
	return env.Extract().(*bill.Invoice), doc
}

// TestConsumptionTaxAsOfficialExample checks that the official example that
// carries the consumption tax, "eRacun-PDV-NEOP-PP-trosak" (CIUS 5.2),
// imports with PP as the charge an issuer gives, and exports as itself:
// issued and received invoices carry PP the same way.
func TestConsumptionTaxAsOfficialExample(t *testing.T) {
	const name = "eRacun-PDV-NEOP-PP-trosak"
	data, err := os.ReadFile(filepath.Join("testdata", "hr", name+".xml"))
	require.NoError(t, err)
	in, err := goblubl.Decode(data)
	require.NoError(t, err)
	env, err := goblubl.Import(in)
	require.NoError(t, err)
	require.NoError(t, env.Validate())

	inv := env.Extract().(*bill.Invoice)
	require.Len(t, inv.Charges, 1)
	c := inv.Charges[0]
	assert.Empty(t, c.Taxes)
	assert.Equal(t, eracun.TaxLabelPP, c.Ext.Get(eracun.ExtKeyTaxCategory))
	assert.Equal(t, "3%", c.Percent.String())
	for _, l := range inv.Lines {
		assert.Nil(t, l.Taxes.Get(hr.TaxCategoryPP), "no line has the PP tax")
	}

	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	got, err := goblubl.Encode(out)
	require.NoError(t, err)
	want, err := os.ReadFile(filepath.Join("testdata", "hr", "out", name+".xml"))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// catering is an invoice for a beer and a wine, with the consumption tax on
// each at its own rate, and a meal without it.
func catering() *bill.Invoice {
	inv := scenarioInvoice()
	inv.Lines = []*bill.Line{
		line("Pivo", 400, vat(tax.KeyStandard, tax.RateGeneral)),
		line("Vino", 1250, vat(tax.KeyStandard, tax.RateGeneral)),
		line("Jelo", 1800, vat(tax.KeyStandard, tax.RateReduced)),
	}
	inv.Lines[0].Quantity = num.MakeAmount(3, 0)
	inv.Charges = []*bill.Charge{ppCharge("3%", 1200), ppCharge("2%", 1250)}
	return inv
}

func TestConsumptionTaxRates(t *testing.T) {
	inv, doc := exportInvoice(t, catering())
	assert.Equal(t, "0.61", inv.Totals.Charge.String())
	assert.Nil(t, inv.Totals.Taxes.Category(hr.TaxCategoryPP))

	// One exempt charge per rate, as the issuer gave them.
	require.Len(t, doc.AllowanceCharge, 2)
	for i, want := range []struct{ rate, base, amount string }{
		{"3", "12.00", "0.36"},
		{"2", "12.50", "0.25"},
	} {
		ac := doc.AllowanceCharge[i]
		assert.True(t, ac.ChargeIndicator)
		assert.Equal(t, "Porez na potrošnju", *ac.AllowanceChargeReason)
		assert.Equal(t, want.rate, *ac.MultiplierFactorNumeric)
		assert.Equal(t, want.base, ac.BaseAmount.Value)
		assert.Equal(t, want.amount, ac.Amount.Value)
		require.Len(t, ac.TaxCategory, 1)
		tc := ac.TaxCategory[0]
		assert.Equal(t, "E", tc.ID.Value)
		assert.Equal(t, "HR:PP", *tc.Name)
		assert.Equal(t, "0", *tc.Percent)
		assert.Equal(t, "VATEX-EU-79-C", *tc.TaxExemptionReasonCode)
		assert.Equal(t, "Porez na potrošnju", *tc.TaxExemptionReason)
		assert.Equal(t, goblubl.TaxSchemeVAT, tc.TaxScheme.ID.Value)
	}

	// The VAT breakdown and total leave PP out, but for its exempt charges.
	tt := doc.TaxTotal[0]
	assert.Equal(t, "8.47", tt.TaxAmount.Value) // 6.13 + 2.34
	require.Len(t, tt.TaxSubtotal, 3)
	for _, st := range tt.TaxSubtotal {
		assert.Equal(t, goblubl.TaxSchemeVAT, st.TaxCategory.TaxScheme.ID.Value)
	}
	e := tt.TaxSubtotal[2]
	assert.Equal(t, "E", e.TaxCategory.ID.Value)
	assert.Equal(t, "0.61", e.TaxableAmount.Value)
	assert.Equal(t, "0.00", e.TaxAmount.Value)
	assert.Equal(t, "VATEX-EU-79-C", *e.TaxCategory.TaxExemptionReasonCode)

	m := doc.LegalMonetaryTotal
	assert.Equal(t, "42.50", m.LineExtensionAmount.Value)
	assert.Equal(t, "43.11", m.TaxExclusiveAmount.Value)
	assert.Equal(t, "0.61", m.ChargeTotalAmount.Value)
	assert.Equal(t, "51.58", m.TaxInclusiveAmount.Value)
	assert.Equal(t, "51.58", m.PayableAmount.Value)

	// The lines say nothing of PP: the HR CIUS has no element for it.
	for i := range doc.InvoiceLines {
		assert.Nil(t, doc.InvoiceLines[i].Item.AdditionalItemProperty, "line %d", i+1)
	}

	// The HR breakdown has PP out of the VAT scope (O), under the LOC scheme.
	hrd, err := hrubl.FindHRFISK20Data(doc)
	require.NoError(t, err)
	require.NotNil(t, hrd)
	require.NotNil(t, hrd.HRTaxTotal)
	assert.Equal(t, "8.47", hrd.HRTaxTotal.TaxAmount.Value)
	// One entry for PP, whatever its rates, like each other HR category.
	rows := hrd.HRTaxTotal.HRTaxSubtotals
	require.Len(t, rows, 3)
	assert.Equal(t, "HR:PDV25", rows[0].HRTaxCategory.Name)
	assert.Equal(t, "HR:PDV13", rows[1].HRTaxCategory.Name)
	assert.Equal(t, "0.61", rows[2].TaxableAmount.Value)
	assert.Equal(t, "0.00", rows[2].TaxAmount.Value)
	assert.Equal(t, hrubl.HRTaxCategory{ID: "O", Name: "HR:PP", Percent: "0", HRTaxScheme: hrubl.HRTaxScheme{ID: "LOC"}}, rows[2].HRTaxCategory)
	require.NotNil(t, hrd.HRLegalMonetaryTotal)
	assert.Equal(t, "42.50", hrd.HRLegalMonetaryTotal.TaxExclusiveAmount.Value)
	assert.Equal(t, "0.61", hrd.HRLegalMonetaryTotal.OutOfScopeOfVATAmount.Value)
}

// TestConsumptionTaxExemptLine checks that an exempt line keeps its own
// exemption reason beside a PP charge, and that the one exempt entry of the
// VAT breakdown states the line's ground.
func TestConsumptionTaxExemptLine(t *testing.T) {
	inv := scenarioInvoice()
	inv.Lines[0].Taxes = tax.Set{vat(tax.KeyExempt, "")}
	inv.Charges = []*bill.Charge{ppCharge("3%", 10000)}
	addNote(inv, tax.KeyExempt, "Oslobođeno PDV-a")
	_, doc := exportInvoice(t, inv)
	ctc := doc.InvoiceLines[0].Item.ClassifiedTaxCategory
	assert.Equal(t, "E", ctc.ID.Value)
	assert.Equal(t, "0", *ctc.Percent)
	assert.Equal(t, "Oslobođeno PDV-a", *ctc.TaxExemptionReason)
	// One exempt breakdown entry (BR-E-01), for the line and the charge.
	tt := doc.TaxTotal[0]
	require.Len(t, tt.TaxSubtotal, 1)
	assert.Equal(t, "103.00", tt.TaxSubtotal[0].TaxableAmount.Value)
	assert.Equal(t, "Oslobođeno PDV-a", *tt.TaxSubtotal[0].TaxCategory.TaxExemptionReason)
	assert.Nil(t, tt.TaxSubtotal[0].TaxCategory.TaxExemptionReasonCode,
		"the entry states the exempt line's ground, which has no code: not the consumption tax's code beside the line's text")
}

// TestConsumptionTaxInAnotherCurrency checks the VAT total in the regime's
// currency (BT-111) leaves PP out.
func TestConsumptionTaxInAnotherCurrency(t *testing.T) {
	inv := scenarioInvoice()
	inv.Currency = "USD"
	inv.ExchangeRates = []*currency.ExchangeRate{{From: "USD", To: "EUR", Amount: num.MakeAmount(9, 1)}}
	inv.Charges = []*bill.Charge{ppCharge("3%", 10000)}
	_, doc := exportInvoice(t, inv)
	require.Len(t, doc.TaxTotal, 2)
	assert.Equal(t, "25.00", doc.TaxTotal[0].TaxAmount.Value)
	assert.Equal(t, "USD", *doc.TaxTotal[0].TaxAmount.CurrencyID)
	assert.Equal(t, "22.50", doc.TaxTotal[1].TaxAmount.Value)
	assert.Equal(t, "EUR", *doc.TaxTotal[1].TaxAmount.CurrencyID)
}

// TestConsumptionTaxRoundTrip checks that an issued PP comes back from its
// eRačun as the charges it was given, and exports the same again.
func TestConsumptionTaxRoundTrip(t *testing.T) {
	_, doc := exportInvoice(t, catering())
	data, err := goblubl.Encode(doc)
	require.NoError(t, err)
	in, err := goblubl.Decode(data)
	require.NoError(t, err)
	env, err := goblubl.Import(in)
	require.NoError(t, err)
	require.NoError(t, env.Validate())
	inv := env.Extract().(*bill.Invoice)
	require.Len(t, inv.Charges, 2)
	for i, c := range inv.Charges {
		assert.Empty(t, c.Taxes)
		assert.Equal(t, eracun.TaxLabelPP, c.Ext.Get(eracun.ExtKeyTaxCategory))
		assert.Equal(t, "Porez na potrošnju", c.Reason, "charge %d", i+1)
	}
	assert.Equal(t, "51.58", inv.Totals.Payable.String())

	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	again, err := goblubl.Encode(out)
	require.NoError(t, err)
	assert.Equal(t, string(data), string(again))
}
