package ubl_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// indentXML puts each element of data on its own line, as goblubl.Encode
// does, including extension content, which Encode writes on one line.
// Tags and text are copied byte for byte.
func indentXML(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	newline := func(depth int) {
		if out.Len() > 0 {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat("  ", depth))
		}
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	inline := false // the element being written has no child elements yet
	var space []byte
	for {
		from := d.InputOffset()
		tok, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			return out.Bytes()
		}
		require.NoError(t, err)
		raw := data[from:d.InputOffset()]
		switch tok.(type) {
		case xml.StartElement:
			newline(depth)
			out.Write(raw)
			depth++
			inline = true
		case xml.EndElement:
			depth--
			if inline {
				out.Write(space) // an element whose text is only whitespace
			} else {
				newline(depth)
			}
			out.Write(raw)
			inline = false
		case xml.CharData:
			if len(bytes.TrimSpace(raw)) == 0 {
				space = raw
				continue
			}
			out.Write(raw)
		default:
			newline(depth)
			out.Write(raw)
			inline = false
		}
		space = nil
	}
}
