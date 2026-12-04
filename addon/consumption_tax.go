package eracun

import (
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/num"
)

// The consumption tax (porez na potrošnju, PP) on drinks served in catering
// is a document level charge without taxes, with the HR tax category PP in
// its extensions, the way the HR CIUS carries it (example 5.2) and a received
// eRačun has it. The hr regime has no PP tax category: nothing in an eRačun
// ties PP to the lines it was charged on.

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
