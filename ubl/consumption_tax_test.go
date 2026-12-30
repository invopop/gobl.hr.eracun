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
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/currency"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/regimes/hr"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	got, err := goblubl.Encode(out)
	require.NoError(t, err)
	want, err := os.ReadFile(filepath.Join("testdata", "hr", "out", name+".xml"))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(indentXML(t, got)))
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

// ppCombo is the consumption tax at a percent, such as "3%", as the hr
// regime's tax on a line.
func ppCombo(percent string) *tax.Combo {
	p, err := num.PercentageFromString(percent)
	if err != nil {
		panic(err)
	}
	return &tax.Combo{Category: hr.TaxCategoryPP, Percent: &p}
}

// barWithPPOnLines is a bar's invoice with PP as a tax on its lines: 10
// draught beers at 3.20 with VAT and 3% PP, and 4 pizzas at 8.00 with VAT
// alone.
func barWithPPOnLines() *bill.Invoice {
	inv := scenarioInvoice()
	beer := line("Točeno pivo 0,5 l", 320, vat(tax.KeyStandard, tax.RateGeneral))
	beer.Quantity = num.MakeAmount(10, 0)
	beer.Taxes = append(beer.Taxes, ppCombo("3%"))
	pizza := line("Pizza Margherita", 800, vat(tax.KeyStandard, tax.RateReduced))
	pizza.Quantity = num.MakeAmount(4, 0)
	inv.Lines = []*bill.Line{beer, pizza}
	return inv
}

// barWithPPCharge is the same invoice with PP as a charge on the beers'
// 32.00.
func barWithPPCharge() *bill.Invoice {
	inv := barWithPPOnLines()
	inv.Lines[0].Taxes = inv.Lines[0].Taxes[:1]
	inv.Charges = []*bill.Charge{ppCharge("3%", 3200)}
	return inv
}

// exportXML exports the invoice, which must be valid, as XML.
func exportXML(t *testing.T, inv *bill.Invoice) string {
	t.Helper()
	_, doc := exportInvoice(t, inv)
	data, err := goblubl.Encode(doc)
	require.NoError(t, err)
	return string(indentXML(t, data))
}

// TestConsumptionTaxFormsExportTheSame checks that PP as a tax on the lines
// and PP as a charge give the same eRačun.
func TestConsumptionTaxFormsExportTheSame(t *testing.T) {
	assert.Equal(t, exportXML(t, barWithPPCharge()), exportXML(t, barWithPPOnLines()))
}

func TestConsumptionTaxFromLinesTotals(t *testing.T) {
	inv, doc := exportInvoice(t, barWithPPOnLines())
	assert.Equal(t, "77.12", inv.Totals.Payable.String())

	require.Len(t, doc.AllowanceCharge, 1)
	ac := doc.AllowanceCharge[0]
	assert.True(t, ac.ChargeIndicator)
	assert.Equal(t, "Porez na potrošnju", *ac.AllowanceChargeReason)
	assert.Equal(t, "3", *ac.MultiplierFactorNumeric)
	assert.Equal(t, "32.00", ac.BaseAmount.Value)
	assert.Equal(t, "0.96", ac.Amount.Value)
	require.Len(t, ac.TaxCategory, 1)
	assert.Equal(t, "E", ac.TaxCategory[0].ID.Value)
	assert.Equal(t, "HR:PP", *ac.TaxCategory[0].Name)

	tt := doc.TaxTotal[0]
	assert.Equal(t, "12.16", tt.TaxAmount.Value)
	var exempt []goblubl.TaxSubtotal
	for _, st := range tt.TaxSubtotal {
		assert.Equal(t, goblubl.TaxSchemeVAT, st.TaxCategory.TaxScheme.ID.Value)
		if st.TaxCategory.ID.Value == "E" {
			exempt = append(exempt, st)
		}
	}
	require.Len(t, exempt, 1)
	assert.Equal(t, "0.96", exempt[0].TaxableAmount.Value)
	assert.Equal(t, "0.00", exempt[0].TaxAmount.Value)
	assert.Equal(t, "#HR:PP#Porez na potrošnju", *exempt[0].TaxCategory.TaxExemptionReason)

	m := doc.LegalMonetaryTotal
	assert.Equal(t, "64.00", m.LineExtensionAmount.Value)
	assert.Equal(t, "0.96", m.ChargeTotalAmount.Value)
	assert.Equal(t, "64.96", m.TaxExclusiveAmount.Value)
	assert.Equal(t, "77.12", m.TaxInclusiveAmount.Value)
	assert.Equal(t, "77.12", m.PayableAmount.Value)
}

// TestConsumptionTaxFromLinesPPFirst checks that a line that lists PP before
// its VAT still gets its VAT category: gobl.ubl writes a line's first tax.
func TestConsumptionTaxFromLinesPPFirst(t *testing.T) {
	inv := barWithPPOnLines()
	inv.Lines[0].Taxes = tax.Set{ppCombo("3%"), vat(tax.KeyStandard, tax.RateGeneral)}
	_, doc := exportInvoice(t, inv)
	ctc := doc.InvoiceLines[0].Item.ClassifiedTaxCategory
	assert.Equal(t, "S", ctc.ID.Value)
	assert.Equal(t, "25.0", *ctc.Percent)
	assert.Equal(t, goblubl.TaxSchemeVAT, ctc.TaxScheme.ID.Value)
	assert.Equal(t, exportXML(t, barWithPPOnLines()), exportXML(t, inv))
}

// TestConsumptionTaxFromLinesTwoRates checks one charge per PP rate, in the
// order the lines first have them.
func TestConsumptionTaxFromLinesTwoRates(t *testing.T) {
	inv := barWithPPOnLines()
	wine := line("Vino", 1250, vat(tax.KeyStandard, tax.RateGeneral))
	wine.Taxes = append(wine.Taxes, ppCombo("2%"))
	inv.Lines = append(inv.Lines, wine)
	_, doc := exportInvoice(t, inv)
	require.Len(t, doc.AllowanceCharge, 2)
	assert.Equal(t, "3", *doc.AllowanceCharge[0].MultiplierFactorNumeric)
	assert.Equal(t, "0.96", doc.AllowanceCharge[0].Amount.Value)
	assert.Equal(t, "2", *doc.AllowanceCharge[1].MultiplierFactorNumeric)
	assert.Equal(t, "12.50", doc.AllowanceCharge[1].BaseAmount.Value)
	assert.Equal(t, "0.25", doc.AllowanceCharge[1].Amount.Value)

	charges := barWithPPCharge()
	charges.Lines = append(charges.Lines, line("Vino", 1250, vat(tax.KeyStandard, tax.RateGeneral)))
	charges.Charges = append(charges.Charges, ppCharge("2%", 1250))
	assert.Equal(t, exportXML(t, charges), exportXML(t, inv))
}

// TestConsumptionTaxFromLinesInAnotherCurrency checks the VAT total in the
// regime's currency (BT-111) leaves PP out.
func TestConsumptionTaxFromLinesInAnotherCurrency(t *testing.T) {
	usd := func(inv *bill.Invoice) *bill.Invoice {
		inv.Currency = "USD"
		inv.ExchangeRates = []*currency.ExchangeRate{{From: "USD", To: "EUR", Amount: num.MakeAmount(9, 1)}}
		return inv
	}
	_, doc := exportInvoice(t, usd(barWithPPOnLines()))
	require.Len(t, doc.TaxTotal, 2)
	assert.Equal(t, "12.16", doc.TaxTotal[0].TaxAmount.Value)
	assert.Equal(t, "10.94", doc.TaxTotal[1].TaxAmount.Value)
	assert.Equal(t, "EUR", *doc.TaxTotal[1].TaxAmount.CurrencyID)
	assert.Equal(t, exportXML(t, usd(barWithPPCharge())), exportXML(t, usd(barWithPPOnLines())))
}

// TestConsumptionTaxFromLinesExemptLine checks that an exempt line beside PP
// on the lines gives the eRačun of the same invoice with a PP charge: one
// exempt entry, with the line's ground (BR-E-01).
func TestConsumptionTaxFromLinesExemptLine(t *testing.T) {
	exempt := func(inv *bill.Invoice) *bill.Invoice {
		inv.Lines = append(inv.Lines, line("Usluga", 10000, vat(tax.KeyExempt, "")))
		addNote(inv, tax.KeyExempt, "Oslobođeno PDV-a")
		return inv
	}
	assert.Equal(t, exportXML(t, exempt(barWithPPCharge())), exportXML(t, exempt(barWithPPOnLines())))
}

// TestConsumptionTaxFromLinesCreditNote checks a credit note with PP on its
// lines gives the credit note with a PP charge.
func TestConsumptionTaxFromLinesCreditNote(t *testing.T) {
	creditNote := func(inv *bill.Invoice) *bill.Invoice {
		inv.Type = bill.InvoiceTypeCreditNote
		inv.Tax.Ext = inv.Tax.Ext.Set(eracun.ExtKeyProcess, "P10")
		inv.Preceding = []*org.DocumentRef{{Code: "1-P1-1", IssueDate: cal.NewDate(2026, 2, 1)}}
		return inv
	}
	assert.Equal(t, exportXML(t, creditNote(barWithPPCharge())), exportXML(t, creditNote(barWithPPOnLines())))
}

// TestConsumptionTaxFromLinesPricesInclude checks a menu price that includes
// VAT and PP: GOBL takes both out of it, and the export charges PP on what
// is left.
func TestConsumptionTaxFromLinesPricesInclude(t *testing.T) {
	inv := scenarioInvoice()
	inv.Tax.PricesInclude = tax.CategoryCodes{tax.CategoryVAT, hr.TaxCategoryPP}
	l := line("Koktel", 3000, vat(tax.KeyStandard, tax.RateGeneral))
	l.Taxes = append(l.Taxes, ppCombo("3%"))
	inv.Lines = []*bill.Line{l}
	_, doc := exportInvoice(t, inv)
	assert.Equal(t, "23.44", doc.InvoiceLines[0].LineExtensionAmount.Value)
	require.Len(t, doc.AllowanceCharge, 1)
	assert.Equal(t, "23.44", doc.AllowanceCharge[0].BaseAmount.Value)
	assert.Equal(t, "0.70", doc.AllowanceCharge[0].Amount.Value)
	assert.Equal(t, "5.86", doc.TaxTotal[0].TaxAmount.Value)
	assert.Equal(t, "30.00", doc.LegalMonetaryTotal.PayableAmount.Value)
}

// TestConsumptionTaxFromLinesComesBackAsCharge checks that PP issued on the
// lines comes back from its eRačun as a charge, which exports the same.
func TestConsumptionTaxFromLinesComesBackAsCharge(t *testing.T) {
	_, doc := exportInvoice(t, barWithPPOnLines())
	data, err := goblubl.Encode(doc)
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
	assert.Equal(t, "32.00", c.Base.String())
	assert.Equal(t, "3%", c.Percent.String())
	assert.Equal(t, "0.96", c.Amount.String())
	assert.Equal(t, "Porez na potrošnju", c.Reason)
	for i, l := range inv.Lines {
		assert.Nil(t, l.Taxes.Get(hr.TaxCategoryPP), "line %d", i+1)
	}
	assert.Equal(t, "77.12", inv.Totals.Payable.String())

	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	again, err := goblubl.Encode(out)
	require.NoError(t, err)
	assert.Equal(t, string(data), string(again))
}
