package eracun

import (
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/regimes/hr"
	"github.com/invopop/gobl/tax"
)

// The consumption tax (porez na potrošnju, PP) on drinks served in catering
// takes one of two forms. It is the hr regime's tax category PP on the lines
// that carry it, beside their VAT, the way a till charges it; or a document
// level charge without taxes, with the HR tax category PP in its extensions,
// the way the HR CIUS carries it (example 5.2). The UBL export writes both
// as that charge, and a received eRačun gives the charge: nothing in an
// eRačun ties PP to the lines it was charged on. An invoice states PP in one
// form only.

// maxConsumptionTaxPercent is the highest consumption tax rate a
// municipality or city may set (Local Taxes Act).
var maxConsumptionTaxPercent = num.MakePercentage(3, 2)

// chargeIsConsumptionTax says whether a document level charge is the
// consumption tax: one without taxes, with the HR tax category PP.
func chargeIsConsumptionTax(val any) bool {
	c, ok := val.(*bill.Charge)
	return ok && ChargeOutsideVAT(c) && c.Ext.Get(ExtKeyTaxCategory) == TaxLabelPP
}

func chargeIsConsumptionTaxWithPercent(val any) bool {
	c, ok := val.(*bill.Charge)
	return ok && chargeIsConsumptionTax(c) && c.Percent != nil
}

// consumptionTaxPercentValid checks a consumption tax percent is within the
// rates a municipality may set.
func consumptionTaxPercentValid(val any) bool {
	p, ok := val.(*num.Percentage)
	if !ok || p == nil {
		return true
	}
	return !p.IsNegative() && p.Compare(maxConsumptionTaxPercent) <= 0
}

// amountPositive checks an amount, such as a consumption tax base, is more
// than zero.
func amountPositive(val any) bool {
	a, ok := val.(*num.Amount)
	return ok && a != nil && a.IsPositive()
}

// invoiceIsNotCorrective says whether an invoice is of any type but
// corrective, the one whose amounts may all be negative.
func invoiceIsNotCorrective(val any) bool {
	inv, ok := val.(*bill.Invoice)
	return ok && inv != nil && inv.Type != bill.InvoiceTypeCorrective
}

func taxComboIsConsumptionTax(val any) bool {
	tc, ok := val.(*tax.Combo)
	return ok && tc != nil && tc.Category == hr.TaxCategoryPP
}

// LineHasConsumptionTax says whether a line has the PP tax beside its VAT.
func LineHasConsumptionTax(l *bill.Line) bool {
	return l != nil && l.Taxes.Get(hr.TaxCategoryPP) != nil
}

func lineHasConsumptionTax(val any) bool {
	l, ok := val.(*bill.Line)
	return ok && LineHasConsumptionTax(l)
}

func taxesHaveVAT(val any) bool {
	ts, _ := val.(tax.Set)
	return ts.Get(tax.CategoryVAT) != nil
}

func taxesHaveNoConsumptionTax(val any) bool {
	ts, _ := val.(tax.Set)
	return ts.Get(hr.TaxCategoryPP) == nil
}

// invoiceHasConsumptionTax says whether a line of the invoice has the PP tax.
func invoiceHasConsumptionTax(val any) bool {
	inv, ok := val.(*bill.Invoice)
	if !ok || inv == nil {
		return false
	}
	for _, l := range inv.Lines {
		if LineHasConsumptionTax(l) {
			return true
		}
	}
	return false
}

// invoiceHasNoPassThroughPP checks that no line or charge left out of the
// VAT base has the HR tax category PP, the charge form of PP.
func invoiceHasNoPassThroughPP(val any) bool {
	inv, ok := val.(*bill.Invoice)
	if !ok || inv == nil {
		return true
	}
	for _, l := range inv.Lines {
		if LineOutsideVAT(l) && l.Ext.Get(ExtKeyTaxCategory) == TaxLabelPP {
			return false
		}
	}
	for _, c := range inv.Charges {
		if ChargeOutsideVAT(c) && c.Ext.Get(ExtKeyTaxCategory) == TaxLabelPP {
			return false
		}
	}
	return true
}
