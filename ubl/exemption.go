package ubl

import (
	"slices"
	"strings"

	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/addons/eu/en16931"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/cef"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/tax"
)

// exemptTaxCategories are the UNTDID tax categories that state an exemption
// reason; the others must not (BR-S-10, BR-Z-10).
var exemptTaxCategories = []cbc.Code{
	en16931.TaxCategoryExempt, en16931.TaxCategoryReverseCharge, en16931.TaxCategoryIntraCommunity,
	en16931.TaxCategoryExport, en16931.TaxCategoryOutsideScope,
}

// exportTaxSubtotalReasons gives each VAT breakdown entry the text of the
// VAT note for its category and exemption reason code, where gobl.ubl
// matches the category alone.
func exportTaxSubtotalReasons(inv *bill.Invoice, out *goblubl.Invoice) {
	for i := range out.TaxTotal {
		for j := range out.TaxTotal[i].TaxSubtotal {
			tc := &out.TaxTotal[i].TaxSubtotal[j].TaxCategory
			if tc.ID == nil {
				continue
			}
			ext := tax.ExtensionsOf(cbc.CodeMap{untdid.ExtKeyTaxCategory: cbc.Code(tc.ID.Value)})
			if tc.TaxExemptionReasonCode != nil && *tc.TaxExemptionReasonCode != "" {
				ext = ext.Set(cef.ExtKeyVATEX, cbc.Code(*tc.TaxExemptionReasonCode))
			}
			tc.TaxExemptionReason = nil
			if r, ok := exemptionReason(inv, ext); ok {
				tc.TaxExemptionReason = &r
			}
		}
	}
}

// importExemptionReasons gives each line, charge and allowance its own VATEX
// code, where gobl.ubl gives its breakdown entry's, and reads each exemption
// reason text into a VAT note with its tax category and code: the
// breakdown's first, then the lines', then the charges' and allowances'.
func importExemptionReasons(in *goblubl.Invoice, inv *bill.Invoice, lines []goblubl.InvoiceLine) {
	if inv.Tax != nil {
		inv.Tax.Notes = slices.DeleteFunc(inv.Tax.Notes, func(n *tax.Note) bool {
			return n != nil && n.Category == tax.CategoryVAT && n.Ext.Get(untdid.ExtKeyTaxCategory).In(exemptTaxCategories...)
		})
	}
	for _, tt := range in.TaxTotal {
		for _, st := range tt.TaxSubtotal {
			if tc := st.TaxCategory; tc.ID != nil {
				cat, code := cbc.Code(tc.ID.Value), codeOf(tc.TaxExemptionReasonCode)
				if cat == en16931.TaxCategoryExempt && code == cbc.CodeEmpty && !hasVATCategory(inv, cat) {
					// The entry for amounts left out of the VAT base: its
					// reason applies to no exempt line, charge or allowance.
					code = vatexOutsideVAT
				}
				addExemptionNote(inv, cat, code, tc.TaxExemptionReason)
			}
		}
	}
	for i, ul := range lines {
		if ul.Item != nil && ul.Item.ClassifiedTaxCategory != nil {
			ctc := ul.Item.ClassifiedTaxCategory
			importOwnReason(inv, inv.Lines[i].Taxes, ctc.TaxExemptionReasonCode, ctc.TaxExemptionReason)
		}
	}
	documentCharges(in, inv, func(ac *goblubl.AllowanceCharge, c documentCharge) {
		if len(ac.TaxCategory) > 0 && ac.TaxCategory[0] != nil {
			importOwnReason(inv, c.taxes, ac.TaxCategory[0].TaxExemptionReasonCode, ac.TaxCategory[0].TaxExemptionReason)
		}
	})
}

// importOwnReason sets the VATEX code of a line, charge or allowance on its
// VAT combo, and adds its reason text as a note with the combo's code.
func importOwnReason(inv *bill.Invoice, taxes tax.Set, code, reason *string) {
	combo := taxes.Get(tax.CategoryVAT)
	if combo == nil {
		return
	}
	if c := codeOf(code); c != cbc.CodeEmpty {
		combo.Ext = combo.Ext.Set(cef.ExtKeyVATEX, c)
	}
	addExemptionNote(inv, combo.Ext.Get(untdid.ExtKeyTaxCategory), combo.Ext.Get(cef.ExtKeyVATEX), reason)
}

// addExemptionNote adds a reason text as a VAT note with its tax category and
// VATEX code, unless the category takes no reason or such a note is there.
func addExemptionNote(inv *bill.Invoice, cat, code cbc.Code, reason *string) {
	if reason == nil || !cat.In(exemptTaxCategories...) {
		return
	}
	// As gobl.ubl cleans the texts it reads.
	text := strings.ReplaceAll(*reason, "\uFFFD", "")
	if text == "" {
		return
	}
	ext := tax.ExtensionsOf(cbc.CodeMap{untdid.ExtKeyTaxCategory: cat})
	if code != cbc.CodeEmpty {
		ext = ext.Set(cef.ExtKeyVATEX, code)
	}
	if inv.Tax != nil && slices.ContainsFunc(inv.Tax.Notes, func(n *tax.Note) bool {
		return n != nil && n.Category == tax.CategoryVAT && n.Ext.Equals(ext)
	}) {
		return
	}
	inv.Tax = inv.Tax.MergeNotes(&tax.Note{Category: tax.CategoryVAT, Text: text, Ext: ext})
}

func codeOf(s *string) cbc.Code {
	if s == nil {
		return cbc.CodeEmpty
	}
	// Upper case, as the addon writes the codes of combos and notes.
	return cbc.Code(strings.ToUpper(*s))
}

// hasVATCategory reports whether a line, charge or allowance of the invoice
// has a VAT combo with this UNTDID tax category.
func hasVATCategory(inv *bill.Invoice, cat cbc.Code) bool {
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
		if c := ts.Get(tax.CategoryVAT); c != nil && c.Ext.Get(untdid.ExtKeyTaxCategory) == cat {
			return true
		}
	}
	return false
}
