package ubl

import (
	"slices"

	"github.com/invopop/gobl"
	eracun "github.com/invopop/gobl.hr.eracun/addon"
	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/currency"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/regimes/hr"
	"github.com/invopop/gobl/tax"
)

// The consumption tax (PP) may be the hr regime's tax on the lines that
// carry it, beside their VAT. gobl.ubl writes it as a tax of its own, in the
// VAT breakdown and the VAT total, which EN 16931 doesn't allow. The HR CIUS
// carries PP as an amount left out of the VAT base instead (example 5.2), the
// way the addon takes a PP charge: here a document level charge per PP rate,
// exempt from VAT (E, HR:PP), with the PP amounts GOBL worked out at that
// rate, their base and the rate. The export of an invoice with PP on its
// lines is then the export of the same invoice with those charges, and
// importing it gives the charges back.
//
// The lines say nothing of PP: the HR CIUS has no element that ties a line
// to the charge.

// consumptionTaxRates provides the totals of the PP tax on the lines, one
// per rate, or nil when the lines have none.
func consumptionTaxRates(inv *bill.Invoice) []*tax.RateTotal {
	if inv.Totals == nil || inv.Totals.Taxes == nil {
		return nil
	}
	if ct := inv.Totals.Taxes.Category(hr.TaxCategoryPP); ct != nil {
		return ct.Rates
	}
	return nil
}

// consumptionTaxFromLines adds up the PP tax on the lines, at every rate.
func consumptionTaxFromLines(inv *bill.Invoice) num.Amount {
	sum := inv.Currency.Def().Zero()
	for _, r := range consumptionTaxRates(inv) {
		sum = sum.Add(r.Amount)
	}
	return sum
}

// prepareConsumptionTax takes the PP tax on the lines out of what gobl.ubl
// wrote: each line with PP gets its VAT category back, and the VAT breakdown
// and the VAT totals (BT-110, BT-111) leave PP out. A PP tax on a document
// level charge or discount has no lines to be charged on, so it is refused,
// as the addon's rules do, in case the invoice was not validated first.
func prepareConsumptionTax(inv *bill.Invoice, out *goblubl.Invoice) error {
	if consumptionTaxRates(inv) == nil {
		return nil
	}
	for _, c := range inv.Charges {
		if c != nil && c.Taxes.Get(hr.TaxCategoryPP) != nil {
			return gobl.ErrValidation.WithReason("PP on a document level charge can't be written in an eRačun: charge it on the lines")
		}
	}
	for _, d := range inv.Discounts {
		if d != nil && d.Taxes.Get(hr.TaxCategoryPP) != nil {
			return gobl.ErrValidation.WithReason("PP on a document level discount can't be written in an eRačun: discount the lines instead")
		}
	}
	if err := exportConsumptionTaxLines(inv, out); err != nil {
		return err
	}
	if len(out.TaxTotal) == 0 {
		return nil
	}
	tt := &out.TaxTotal[0]
	tt.TaxSubtotal = slices.DeleteFunc(tt.TaxSubtotal, func(st goblubl.TaxSubtotal) bool {
		return st.TaxCategory.TaxScheme != nil && st.TaxCategory.TaxScheme.ID.Value == hr.TaxCategoryPP.String()
	})
	vat := num.AmountZero
	if t := vatTotal(inv); t != nil {
		vat = t.Amount
	}
	tt.TaxAmount = goblubl.NewAmount(vat, inv.Currency.String())
	exportAccountingVATTotal(inv, out, vat)
	return nil
}

// exportConsumptionTaxLines gives each line with PP its VAT category, where
// gobl.ubl wrote PP for a line that lists it first.
func exportConsumptionTaxLines(inv *bill.Invoice, out *goblubl.Invoice) error {
	lines, err := pairedLines(inv, out)
	if err != nil {
		return err
	}
	for i, l := range inv.Lines {
		if !eracun.LineHasConsumptionTax(l) || lines[i].Item == nil {
			continue
		}
		vat := l.Taxes.Get(tax.CategoryVAT)
		if vat == nil {
			return gobl.ErrValidation.WithReason("line %d with PP requires a VAT combo", i+1)
		}
		ctc := lines[i].Item.ClassifiedTaxCategory
		if ctc == nil || (ctc.TaxScheme != nil && ctc.TaxScheme.ID.Value == goblubl.TaxSchemeVAT) {
			continue
		}
		ctc.TaxScheme = &goblubl.TaxScheme{ID: goblubl.IDType{Value: goblubl.TaxSchemeVAT}}
		ctc.ID = &goblubl.IDType{Value: vat.Ext.Get(untdid.ExtKeyTaxCategory).String()}
		ctc.Percent = ptr("0")
		if vat.Percent != nil {
			ctc.Percent = ptr(vat.Percent.StringWithoutSymbol())
		}
	}
	return nil
}

// exportAccountingVATTotal writes the VAT total in the regime's currency
// (BT-111) from the VAT alone, where gobl.ubl converts every tax, PP too.
func exportAccountingVATTotal(inv *bill.Invoice, out *goblubl.Invoice, vat num.Amount) {
	if len(out.TaxTotal) < 2 {
		return
	}
	acc := inv.RegimeDef().GetCurrency()
	if rate := currency.MatchExchangeRate(inv.ExchangeRates, inv.Currency, acc); rate != nil {
		out.TaxTotal[1].TaxAmount = goblubl.NewAmount(rate.Convert(vat), acc.String())
	}
}

// appendConsumptionTaxCharges writes a document level charge per rate of the
// PP tax on the lines, as the export writes a PP charge, after the other
// charges and before the allowances, where gobl.ubl would have written it.
// The charges total (BT-108) and the tax exclusive amount (BT-109) take PP
// in. The VAT breakdown's exempt entry and the HR breakdown's come from
// amountsOutsideVAT.
func appendConsumptionTaxCharges(inv *bill.Invoice, out *goblubl.Invoice) {
	rates := consumptionTaxRates(inv)
	if rates == nil {
		return
	}
	ccy := inv.Currency.String()
	reason := eracun.TaxLabelName(eracun.TaxLabelPP)
	charges := make([]goblubl.AllowanceCharge, 0, len(rates))
	for _, r := range rates {
		base := goblubl.NewAmount(r.Base, ccy)
		ac := goblubl.AllowanceCharge{
			ChargeIndicator:       true,
			AllowanceChargeReason: ptr(reason),
			Amount:                goblubl.NewAmount(r.Amount, ccy),
			BaseAmount:            &base,
			TaxCategory:           []*goblubl.TaxCategory{outsideVATTaxCategory(eracun.TaxLabelPP)},
		}
		if r.Percent != nil {
			ac.MultiplierFactorNumeric = ptr(r.Percent.StringWithoutSymbol())
		}
		ac.TaxCategory[0].TaxExemptionReason = ptr(reason)
		charges = append(charges, ac)
	}
	at := slices.IndexFunc(out.AllowanceCharge, func(ac goblubl.AllowanceCharge) bool { return !ac.ChargeIndicator })
	if at < 0 {
		at = len(out.AllowanceCharge)
	}
	out.AllowanceCharge = slices.Insert(out.AllowanceCharge, at, charges...)

	sum := consumptionTaxFromLines(inv)
	m := &out.LegalMonetaryTotal
	m.TaxExclusiveAmount = goblubl.NewAmount(inv.Totals.Total.Add(sum), ccy)
	total := sum
	if inv.Totals.Charge != nil {
		total = total.Add(*inv.Totals.Charge)
	}
	ct := goblubl.NewAmount(total, ccy)
	m.ChargeTotalAmount = &ct
}
