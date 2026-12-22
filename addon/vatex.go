package eracun

import (
	"strconv"
	"strings"

	"github.com/invopop/gobl/addons/eu/en16931"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/cef"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/i18n"
	"github.com/invopop/gobl/tax"
)

// cisVATEXVersion is the last version of the CEF VATEX code list the Tax
// Administration takes when an eRačun is fiscalized. The codes of the type
// izuzecePdv of its schema (appendix 16 of Fiskalizacija eRačuna i
// eIzvještavanje v1.15) are those of the cef-vatex extension first listed in
// version 5 or earlier.
const cisVATEXVersion = 5

// VATEXCodes are the VAT exemption reason codes the Tax Administration takes,
// taken from the cef-vatex extension. Each stands for an article of the
// Croatian VAT Act: VATEX-EU-79-C, for one, for the amounts left out of the
// VAT base (Art. 33(3)). The schema takes them in upper or lower case.
var VATEXCodes = vatexCodes()

// vatexCodes provides the codes of the cef-vatex extension first listed in
// the VATEX code list version cisVATEXVersion or earlier.
func vatexCodes() []cbc.Code {
	var codes []cbc.Code
	for _, v := range tax.ExtensionForKey(cef.ExtKeyVATEX).Values {
		if n, err := strconv.Atoi(v.Meta["first-version"]); err == nil && n <= cisVATEXVersion {
			codes = append(codes, v.Code)
		}
	}
	return codes
}

// extensionsHaveListedVATEX checks that the VATEX code of a tax combo, if it
// has one, is one of VATEXCodes.
func extensionsHaveListedVATEX(val any) bool {
	ext, ok := tax.ExtensionsFromValue(val)
	if !ok {
		return true
	}
	code := ext.Get(cef.ExtKeyVATEX)
	return code == cbc.CodeEmpty || cbc.Code(strings.ToUpper(code.String())).In(VATEXCodes...)
}

// TaxLabelName provides the Croatian name of an HR tax category (HR-TB-2),
// such as "Porez na potrošnju" for PP, from the definition of the
// ExtKeyTaxCategory extension. It is empty for a code that is not one.
func TaxLabelName(label cbc.Code) string {
	for _, def := range extensions {
		if def.Key != ExtKeyTaxCategory {
			continue
		}
		for _, v := range def.Values {
			if v.Code == label {
				return v.Name[i18n.HR]
			}
		}
	}
	return ""
}

// upperVATEX writes the VATEX code of these extensions in upper case, as the
// code list does, so that a VAT note applies to the combos with its code.
func upperVATEX(ext tax.Extensions) tax.Extensions {
	if code := ext.Get(cef.ExtKeyVATEX); code != cbc.CodeEmpty {
		return ext.Set(cef.ExtKeyVATEX, cbc.Code(strings.ToUpper(code.String())))
	}
	return ext
}

// normalizeTaxNote writes the VATEX code of a tax note in upper case.
func normalizeTaxNote(n *tax.Note) {
	if n == nil {
		return
	}
	n.Ext = upperVATEX(n.Ext)
}

// ReasonRequiredCategories are the EN 16931 VAT categories whose lines,
// document level charges and VAT breakdown entries state an exemption reason,
// as a code or a text (HR-BR-13, HR-BR-36, BR-E-10, BR-O-10).
var ReasonRequiredCategories = []cbc.Code{en16931.TaxCategoryExempt, en16931.TaxCategoryOutsideScope}

// invoiceStatesExemptionReasons checks that each E or O VAT combo of a line or
// charge has a VATEX code or a VAT note that applies to it. So must that of a
// discount, which may be the only amount of its VAT breakdown entry.
func invoiceStatesExemptionReasons(val any) bool {
	inv, ok := val.(*bill.Invoice)
	return !ok || inv == nil || statesReasons(inv, ReasonRequiredCategories)
}

// BreakdownReasonCategories are the EN 16931 VAT categories other than E and
// O whose VAT breakdown entries state an exemption reason, as a code or a
// text (BR-AE-10, BR-IC-10, BR-G-10).
var BreakdownReasonCategories = []cbc.Code{en16931.TaxCategoryReverseCharge, en16931.TaxCategoryIntraCommunity, en16931.TaxCategoryExport}

// invoiceStatesBreakdownReasons checks that each AE, K or G VAT combo of a
// line, charge or discount has a VATEX code or a VAT note that applies to it,
// so that its VAT breakdown entry states a reason.
func invoiceStatesBreakdownReasons(val any) bool {
	inv, ok := val.(*bill.Invoice)
	return !ok || inv == nil || statesReasons(inv, BreakdownReasonCategories)
}

// statesReasons checks that each VAT combo in these categories of a line,
// charge or discount has a VATEX code or a VAT note that applies to it.
func statesReasons(inv *bill.Invoice, cats []cbc.Code) bool {
	sets := make([]tax.Set, 0, len(inv.Lines)+len(inv.Charges)+len(inv.Discounts))
	for _, l := range inv.Lines {
		if l != nil {
			sets = append(sets, l.Taxes)
		}
	}
	for _, c := range inv.Charges {
		if c != nil {
			sets = append(sets, c.Taxes)
		}
	}
	for _, d := range inv.Discounts {
		if d != nil {
			sets = append(sets, d.Taxes)
		}
	}
	for _, ts := range sets {
		tc := ts.Get(tax.CategoryVAT)
		if tc != nil && tc.Ext.Get(untdid.ExtKeyTaxCategory).In(cats...) && !tc.Ext.Has(cef.ExtKeyVATEX) && TaxNote(inv, tc.Ext) == nil {
			return false
		}
	}
	return true
}

// TaxNote provides the VAT note for a VAT combo with these extensions: one
// with its UNTDID tax category and either no VATEX code or the combo's. A note
// with the code wins over one without; other extensions don't count.
func TaxNote(inv *bill.Invoice, ext tax.Extensions) *tax.Note {
	cat, code := ext.Get(untdid.ExtKeyTaxCategory), ext.Get(cef.ExtKeyVATEX)
	if inv.Tax == nil || cat == cbc.CodeEmpty {
		return nil
	}
	var found *tax.Note
	for _, n := range inv.Tax.Notes {
		if n == nil || n.Category != tax.CategoryVAT || n.Ext.Get(untdid.ExtKeyTaxCategory) != cat {
			continue
		}
		nc := n.Ext.Get(cef.ExtKeyVATEX)
		if nc != cbc.CodeEmpty && nc == code {
			return n
		}
		if nc == cbc.CodeEmpty && found == nil {
			found = n
		}
	}
	return found
}
