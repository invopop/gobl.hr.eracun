package ubl_test

import (
	"testing"

	"github.com/invopop/gobl"
	hrubl "github.com/invopop/gobl.hr.eracun/ubl"
	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/cbc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKPDCodeList checks that invoices are validated against the KPD code
// list in force from 1 January 2027. The addon checks only the form of a
// code, so a code that left the list is refused by the rules alone.
func TestKPDCodeList(t *testing.T) {
	pc := phormClient(t)
	for _, tt := range []struct {
		name  string
		code  cbc.Code
		valid bool
	}{
		{"a code that stays", "62.20.20", true},
		{"a code added in 2027", "58.29.50", true},
		{"a code removed in 2027", "63.10.20", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inv := testInvoice()
			inv.IssueDate = cal.MakeDate(2027, 1, 4)
			inv.Payment.Terms.DueDates[0].Date = cal.NewDate(2027, 1, 31)
			for _, l := range inv.Lines {
				l.Item.Identities[0].Code = tt.code
			}
			env, err := gobl.Envelop(inv)
			require.NoError(t, err)
			out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
			require.NoError(t, err)
			data, err := goblubl.Encode(out)
			require.NoError(t, err)

			errs := phormErrors(t, pc, hrubl.FormatHRCIUS.VESID(env.Extract()), data)
			if tt.valid {
				assert.Empty(t, errs)
				return
			}
			require.NotEmpty(t, errs)
			for _, f := range errs {
				assert.Equal(t, "HR-BR-CL-2", f.Rule)
			}
		})
	}
}
