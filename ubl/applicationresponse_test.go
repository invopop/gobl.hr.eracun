package ubl_test

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/invopop/gobl"
	eracun "github.com/invopop/gobl.hr.eracun/addon"
	hrubl "github.com/invopop/gobl.hr.eracun/ubl"
	goblubl "github.com/invopop/gobl.ubl"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/convert"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestApplicationResponse round-trips the application responses in
// testdata/hr-ar, built from the rejection example of the HR application
// response specification, and checks each export against the values the
// specification fixes. With -xsd the export must also pass the UBL 2.1 schema.
func TestApplicationResponse(t *testing.T) {
	examples, err := filepath.Glob(filepath.Join("testdata", "hr-ar", "*.xml"))
	require.NoError(t, err)
	require.NotEmpty(t, examples)

	for _, example := range examples {
		name := strings.TrimSuffix(filepath.Base(example), ".xml")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(example)
			require.NoError(t, err)
			doc, err := goblubl.Decode(data)
			require.NoError(t, err)
			env, err := goblubl.Import(doc)
			require.NoError(t, err)
			env.Head.UUID = staticUUID
			st, ok := env.Extract().(*bill.Status)
			require.True(t, ok, "document is not a status")
			st.UUID = staticUUID
			require.NoError(t, env.Calculate())
			require.NoError(t, env.Validate())
			assert.Contains(t, st.GetAddons(), eracun.V1)

			js, err := json.MarshalIndent(st, "", "\t")
			require.NoError(t, err)
			jsonPath := filepath.Join("testdata", "hr-ar", "out", name+".json")
			if *updateOut {
				require.NoError(t, os.WriteFile(jsonPath, js, 0644))
			}
			expected, err := os.ReadFile(jsonPath)
			require.NoError(t, err)
			assert.JSONEq(t, string(expected), string(js), "Status should match the expected JSON. Update with --update flag.")

			out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
			require.NoError(t, err)
			xmlData, err := goblubl.Encode(out)
			require.NoError(t, err)
			xmlPath := filepath.Join("testdata", "hr-ar", "out", name+".xml")
			if *updateOut {
				require.NoError(t, os.WriteFile(xmlPath, xmlData, 0644))
			}
			checkResponseSpec(t, xmlData)
			if *validateXSD {
				validateSchema(t, xmlData)
			}
			expected, err = os.ReadFile(xmlPath)
			require.NoError(t, err)
			assert.Equal(t, string(expected), string(xmlData), "Output should match the expected XML. Update with --update flag.")
		})
	}
}

// TestDetectApplicationResponse checks that GOBL's convert register, which
// silo imports with, takes an application response for this format by its
// CustomizationID alone: the example of the specification has a line break in
// it, and a sender may give another ProfileID.
func TestDetectApplicationResponse(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "hr-ar", "odbijanje.xml"))
	require.NoError(t, err)
	x := string(data)
	const (
		id      = "urn:mfin.gov.hr:AplikacijskiOdgovor-2025:1.0"
		profile = "<cbc:ProfileID>" + id + "</cbc:ProfileID>"
	)
	require.Contains(t, x, id+"\n\t</cbc:CustomizationID>")
	require.Contains(t, x, profile)
	oneLine := strings.Replace(x, id+"\n\t</cbc:CustomizationID>", id+"</cbc:CustomizationID>", 1)

	for name, doc := range map[string]string{
		"on one line":                       oneLine,
		"line break in the CustomizationID": x,
		"another ProfileID":                 strings.Replace(oneLine, profile, "<cbc:ProfileID>P1</cbc:ProfileID>", 1),
		"no ProfileID":                      strings.Replace(oneLine, profile, "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			res, err := convert.Import([]byte(doc), convert.WithFormats(hrubl.KeyHRCIUS))
			require.NoError(t, err)
			assert.Equal(t, hrubl.KeyHRCIUS, res.Format.Key)
			st, ok := res.Envelope.Extract().(*bill.Status)
			require.True(t, ok, "document is not a status")
			assert.Contains(t, st.GetAddons(), eracun.V1)
			assert.Equal(t, bill.StatusLineRejected, st.Lines[0].Key)
			assert.False(t, st.Lines[0].Reasons[0].Ext.IsZero(), "the HR rejection reason is kept")
			require.NoError(t, res.Envelope.Validate())
		})
	}

	t.Run("an invoice with a line break in the CustomizationID", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("testdata", "convert", "invoice.xml"))
		require.NoError(t, err)
		require.Contains(t, string(data), hrubl.CustomizationID+"<")
		doc := strings.Replace(string(data), hrubl.CustomizationID+"<", hrubl.CustomizationID+"\n\t<", 1)
		res, err := convert.Import([]byte(doc), convert.WithFormats(hrubl.KeyHRCIUS))
		require.NoError(t, err)
		inv, ok := res.Envelope.Extract().(*bill.Invoice)
		require.True(t, ok, "document is not an invoice")
		assert.Contains(t, inv.GetAddons(), eracun.V1)
	})

	t.Run("not another ApplicationResponse", func(t *testing.T) {
		const peppol = "urn:fdc:peppol.eu:poacc:trns:invoice_response:3"
		_, err := convert.Import([]byte(strings.Replace(oneLine, id+"</cbc:CustomizationID>", peppol+"</cbc:CustomizationID>", 1)),
			convert.WithFormats(hrubl.KeyHRCIUS))
		assert.Error(t, err)
	})
}

// TestApplicationResponseCodes takes each response code of the Peppol invoice
// response list, which the HR specification allows by agreement besides the
// rejection, through import and export. Each code is kept on the status line
// and written back as it came, so a conditional acceptance (CA) stays CA.
func TestApplicationResponseCodes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "hr-ar", "odbijanje.xml"))
	require.NoError(t, err)
	var base arDocument
	require.NoError(t, xml.Unmarshal(data, &base))
	require.Len(t, base.Responses, 1)
	description := base.Responses[0].Description
	reason := base.Responses[0].Reasons[0].Value

	tests := []struct {
		code string
		key  cbc.Key
	}{
		{"AB", bill.StatusLineAcknowledged},
		{"IP", bill.StatusLineProcessing},
		{"UQ", bill.StatusLineQuerying},
		{"AP", bill.StatusLineAccepted},
		{"CA", bill.StatusLineAccepted},
		{"PD", bill.StatusLinePaid},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			// Without the rejection's description and reason, which only a
			// rejection requires.
			x := string(data)
			x = strings.Replace(x, ">RE<", ">"+tt.code+"<", 1)
			x = strings.Replace(x, "<cbc:Description>"+description+"</cbc:Description>", "", 1)
			start := strings.Index(x, "<cac:Status>")
			end := strings.Index(x, "</cac:Status>")
			require.True(t, start > 0 && end > start, "rejection reason not found")
			require.Contains(t, x[start:end], reason)
			x = x[:start] + x[end+len("</cac:Status>"):]

			doc, err := goblubl.Decode([]byte(x))
			require.NoError(t, err)
			env, err := goblubl.Import(doc)
			require.NoError(t, err)
			st, ok := env.Extract().(*bill.Status)
			require.True(t, ok, "document is not a status")
			require.Len(t, st.Lines, 1)
			assert.Equal(t, tt.key, st.Lines[0].Key)
			assert.Equal(t, cbc.Code(tt.code), st.Lines[0].Ext.Get(eracun.ExtKeyResponseCode))
			assert.Empty(t, st.Lines[0].Reasons)
			require.NoError(t, env.Validate())

			out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
			require.NoError(t, err)
			xmlData, err := goblubl.Encode(out)
			require.NoError(t, err)
			checkResponseSpec(t, xmlData)
			var res arDocument
			require.NoError(t, xml.Unmarshal(xmlData, &res))
			assert.Equal(t, tt.code, res.Responses[0].Code.Value)
			if *validateXSD {
				validateSchema(t, xmlData)
			}
		})
	}

	// A response other than a rejection may carry one Peppol status reason or
	// action agreed between the parties, as the one status of the response.
	upit, err := os.ReadFile(filepath.Join("testdata", "hr-ar", "upit.xml"))
	require.NoError(t, err)
	reasonStatus := `<cbc:StatusReasonCode listID="OPStatusReason">REF</cbc:StatusReasonCode>`
	require.Contains(t, string(upit), reasonStatus)

	roundTrip := func(t *testing.T, x string) (*bill.StatusLine, arAnswer) {
		t.Helper()
		doc, err := goblubl.Decode([]byte(x))
		require.NoError(t, err)
		env, err := goblubl.Import(doc)
		require.NoError(t, err)
		require.NoError(t, env.Validate())
		out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
		require.NoError(t, err)
		xmlData, err := goblubl.Encode(out)
		require.NoError(t, err)
		checkResponseSpec(t, xmlData)
		var res arDocument
		require.NoError(t, xml.Unmarshal(xmlData, &res))
		return env.Extract().(*bill.Status).Lines[0], res.Responses[0]
	}
	refused := func(t *testing.T, x string, code string) {
		t.Helper()
		doc, err := goblubl.Decode([]byte(x))
		require.NoError(t, err)
		env, err := goblubl.Import(doc)
		require.NoError(t, err)
		err = env.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), code)
	}

	t.Run("query with a reason", func(t *testing.T) {
		line, res := roundTrip(t, string(upit))
		assert.Equal(t, bill.StatusLineQuerying, line.Key)
		assert.Equal(t, []*bill.Reason{{Key: bill.ReasonKeyReferences}}, line.Reasons)
		assert.Empty(t, line.Actions)
		assert.Equal(t, []arCode{{ListID: "OPStatusReason", Value: "REF"}}, res.Reasons)
	})
	t.Run("query with an action", func(t *testing.T) {
		x := strings.Replace(string(upit), reasonStatus,
			`<cbc:StatusReasonCode listID="OPStatusAction">PIN</cbc:StatusReasonCode>`, 1)
		line, res := roundTrip(t, x)
		assert.Empty(t, line.Reasons)
		assert.Equal(t, []*bill.Action{{Key: bill.ActionKeyProvide}}, line.Actions)
		assert.Equal(t, []arCode{{ListID: "OPStatusAction", Value: "PIN"}}, res.Reasons)
	})
	t.Run("query with two statuses", func(t *testing.T) {
		x := strings.Replace(string(upit), "</cac:Status>",
			`</cac:Status><cac:Status><cbc:StatusReasonCode listID="OPStatusAction">PIN</cbc:StatusReasonCode></cac:Status>`, 1)
		refused(t, x, "GOBL-HR-ERACUN-BILL-STATUS-11")
	})
	t.Run("rejection with another status", func(t *testing.T) {
		x := strings.Replace(string(data), "</cac:Status>",
			`</cac:Status><cac:Status><cbc:StatusReasonCode listID="OPStatusAction">NIN</cbc:StatusReasonCode></cac:Status>`, 1)
		refused(t, x, "GOBL-HR-ERACUN-BILL-STATUS-11")
	})

	// Codes, lists and text the HR application response doesn't define are
	// refused by name.
	for _, tt := range []struct{ name, old, new, code string }{
		{"unknown response code", ">RE<", ">XX<", "XX"},
		{"unknown status list", `listID="MFINVrstaRazlogaOdbijanja"`, `listID="FOO"`, "FOO"},
		{"unknown status reason", "MFINVrstaRazlogaOdbijanja\">U", "OPStatusReason\">ZZZ", "ZZZ"},
		{"status text", "</cbc:StatusReasonCode>", "</cbc:StatusReasonCode><cbc:StatusReason>Tekst</cbc:StatusReason>", "Tekst"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			x := strings.Replace(string(data), tt.old, tt.new, 1)
			require.NotEqual(t, string(data), x)
			doc, err := goblubl.Decode([]byte(x))
			require.NoError(t, err)
			_, err = goblubl.Import(doc)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.code)
		})
	}

	t.Run("acceptance with a rejection reason", func(t *testing.T) {
		doc, err := goblubl.Decode([]byte(strings.Replace(string(data), ">RE<", ">AP<", 1)))
		require.NoError(t, err)
		env, err := goblubl.Import(doc)
		require.NoError(t, err)
		err = env.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "GOBL-HR-ERACUN-BILL-STATUS-10")
	})
}

// TestApplicationResponseFromGOBL takes statuses written in GOBL through
// export and import. Each comes back with the lines it was calculated with:
// the response code kept on the line, and a rejection reason with the key
// other, set when it was left empty.
func TestApplicationResponseFromGOBL(t *testing.T) {
	rejectionReason := func(key cbc.Key) []*bill.Reason {
		return []*bill.Reason{{Key: key, Ext: tax.ExtensionsOf(cbc.CodeMap{eracun.ExtKeyRejectionReason: eracun.RejectionReasonU})}}
	}
	tests := []struct {
		name string
		line *bill.StatusLine
		code string
	}{
		{"rejection", &bill.StatusLine{
			Key: bill.StatusLineRejected, Description: "Tekst razloga odbijanja", Reasons: rejectionReason(bill.ReasonKeyOther),
		}, "RE"},
		{"rejection reason without a key", &bill.StatusLine{
			Key: bill.StatusLineRejected, Description: "Tekst razloga odbijanja", Reasons: rejectionReason(cbc.KeyEmpty),
		}, "RE"},
		{"acknowledgement", &bill.StatusLine{Key: bill.StatusLineAcknowledged}, "AB"},
		{"in process", &bill.StatusLine{Key: bill.StatusLineProcessing}, "IP"},
		{"query", &bill.StatusLine{
			Key: bill.StatusLineQuerying, Description: "Nedostaje broj narudžbenice.", Reasons: []*bill.Reason{{Key: bill.ReasonKeyReferences}},
		}, "UQ"},
		{"acceptance", &bill.StatusLine{Key: bill.StatusLineAccepted}, "AP"},
		{"conditional acceptance", &bill.StatusLine{
			Key: bill.StatusLineAccepted, Ext: tax.ExtensionsOf(cbc.CodeMap{eracun.ExtKeyResponseCode: eracun.ResponseCodeCA}),
		}, "CA"},
		{"payment", &bill.StatusLine{Key: bill.StatusLinePaid}, "PD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := goblResponse(t, tt.line)
			require.NoError(t, env.Validate())
			sent := env.Extract().(*bill.Status).Lines

			out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
			require.NoError(t, err)
			xmlData, err := goblubl.Encode(out)
			require.NoError(t, err)
			checkResponseSpec(t, xmlData)
			var res arDocument
			require.NoError(t, xml.Unmarshal(xmlData, &res))
			assert.Equal(t, tt.code, res.Responses[0].Code.Value)
			if *validateXSD {
				validateSchema(t, xmlData)
			}

			doc, err := goblubl.Decode(xmlData)
			require.NoError(t, err)
			back, err := goblubl.Import(doc)
			require.NoError(t, err)
			require.NoError(t, back.Validate())
			want, err := json.Marshal(sent)
			require.NoError(t, err)
			got, err := json.Marshal(back.Extract().(*bill.Status).Lines)
			require.NoError(t, err)
			assert.JSONEq(t, string(want), string(got))
		})
	}
}

// TestApplicationResponseWithoutResponseCode exports a status line without
// hr-eracun-response-code, as one calculated and signed before the extension
// existed: it is sent with the code of its key.
func TestApplicationResponseWithoutResponseCode(t *testing.T) {
	env := goblResponse(t, &bill.StatusLine{Key: bill.StatusLineAccepted})
	line := env.Extract().(*bill.Status).Lines[0]
	line.Ext = line.Ext.Delete(eracun.ExtKeyResponseCode)

	out, err := goblubl.Export(env, goblubl.WithFormat(hrubl.FormatHRCIUS))
	require.NoError(t, err)
	xmlData, err := goblubl.Encode(out)
	require.NoError(t, err)
	checkResponseSpec(t, xmlData)
	var res arDocument
	require.NoError(t, xml.Unmarshal(xmlData, &res))
	assert.Equal(t, "AP", res.Responses[0].Code.Value)
}

// goblResponse provides a calculated envelope of an application response
// with the line, about the invoice of the HR examples.
func goblResponse(t *testing.T, line *bill.StatusLine) *gobl.Envelope {
	t.Helper()
	line.Doc = &org.DocumentRef{Code: "123-1-1", IssueDate: cal.NewDate(2026, 7, 10)}
	env, err := gobl.Envelop(&bill.Status{
		Addons:    tax.WithAddons(eracun.V1),
		Type:      bill.StatusTypeResponse,
		Code:      "789",
		IssueDate: cal.MakeDate(2026, 7, 13),
		Supplier:  &org.Party{Inboxes: []*org.Inbox{{Scheme: "9934", Code: "12345678903"}}},
		Customer:  &org.Party{Inboxes: []*org.Inbox{{Scheme: "9934", Code: "11111111119"}}},
		Lines:     []*bill.StatusLine{line},
	})
	require.NoError(t, err)
	return env
}
