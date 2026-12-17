package ubl_test

import (
	"testing"

	"github.com/invopop/gobl"
	eracun "github.com/invopop/gobl.hr.eracun/addon"
	hrubl "github.com/invopop/gobl.hr.eracun/ubl"
	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/cef"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTwoExemptReasonsRoundTrip checks that a received eRačun with two
// exemption reasons gives each line, charge and discount its own VATEX code,
// and a note per code, though its one exempt breakdown entry names only one.
func TestTwoExemptReasonsRoundTrip(t *testing.T) {
	inv := scenarioInvoice()
	twoExemptReasons(inv)
	got := fromERacun(t, toERacun(t, envelope(t, inv))).Extract().(*bill.Invoice)

	vatex := func(ts tax.Set) cbc.Code { return ts.Get(tax.CategoryVAT).Ext.Get(cef.ExtKeyVATEX) }
	assert.Equal(t, cbc.Code("VATEX-EU-132-1B"), vatex(got.Lines[0].Taxes))
	assert.Equal(t, cbc.Code("VATEX-EU-132-1I"), vatex(got.Lines[1].Taxes))
	assert.Equal(t, cbc.Code("VATEX-EU-132-1B"), vatex(got.Charges[0].Taxes))
	assert.Equal(t, cbc.Code("VATEX-EU-132-1I"), vatex(got.Discounts[0].Taxes))
	notes := map[cbc.Code]string{}
	for _, n := range got.Tax.Notes {
		notes[n.Ext.Get(cef.ExtKeyVATEX)] = n.Text
	}
	assert.Equal(t, map[cbc.Code]string{"VATEX-EU-132-1B": reasonMedical, "VATEX-EU-132-1I": reasonEducation}, notes)
}

// TestPassThroughReasonsRoundTrip checks that the reasons the export writes on
// pass-through charges give no note: the eRačun converted back states the
// reasons the first one did.
func TestPassThroughReasonsRoundTrip(t *testing.T) {
	inv := scenarioInvoice()
	inv.Charges = []*bill.Charge{
		{Reason: "Porez na potrošnju", Amount: num.MakeAmount(300, 2), Ext: outsideVAT(eracun.TaxLabelPP)},
		{Reason: "Turistička pristojba", Amount: num.MakeAmount(1000, 2)},
	}
	first := toERacun(t, envelope(t, inv))
	second := toERacun(t, fromERacun(t, first))
	for _, doc := range []*goblubl.Invoice{first, second} {
		assert.Empty(t, exemptRow("13.00", "VATEX-EU-79-C", "")(doc))
	}
	assert.Equal(t, hrExemptTexts(first), hrExemptTexts(second))
}

func envelope(t *testing.T, inv *bill.Invoice) *gobl.Envelope {
	t.Helper()
	env, err := gobl.Envelop(inv)
	require.NoError(t, err)
	require.NoError(t, env.Calculate())
	return env
}

// toERacun exports the envelope as an eRačun and reads it back, as received.
func toERacun(t *testing.T, env *gobl.Envelope) *goblubl.Invoice {
	t.Helper()
	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	data, err := goblubl.Encode(out)
	require.NoError(t, err)
	doc, err := goblubl.Decode(data)
	require.NoError(t, err)
	return doc.(*goblubl.Invoice)
}

func fromERacun(t *testing.T, doc *goblubl.Invoice) *gobl.Envelope {
	t.Helper()
	env, err := goblubl.Import(doc)
	require.NoError(t, err)
	return env
}
