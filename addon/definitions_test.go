package eracun_test

import (
	"reflect"
	"strings"
	"testing"

	eracun "github.com/invopop/gobl.hr.eracun/addon"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/head"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/schema"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The extension and stamp definitions follow GOBL's expectations of an addon
// (gobl addons/README.md, "Extensions and stamps"): a name prefixed with the
// issuer in every language and a usage with the addon key and, for an
// extension, the schemas whose ext holds it.

const issuerPrefix = "eRačun: "

func TestExtensionDefinitions(t *testing.T) {
	ad := tax.AddonForKey(eracun.V1)
	require.NotNil(t, ad)
	require.NotEmpty(t, ad.Extensions)
	for _, ed := range ad.Extensions {
		t.Run(ed.Key.String(), func(t *testing.T) {
			assertDefinition(t, ed)
			assert.Same(t, ed, tax.ExtensionForKey(ed.Key), "registered")
			if !assert.NotNil(t, ed.Usage) {
				return
			}
			assert.NotEmpty(t, ed.Usage.Schemas)
			for _, s := range ed.Usage.Schemas {
				typ := schema.Type(schema.GOBL.Add(s))
				if assert.NotNil(t, typ, "schema %s not registered", s) {
					assert.True(t, hasExtensions(typ), "schema %s has no ext", s)
				}
			}
		})
	}
}

func TestStampDefinitions(t *testing.T) {
	ad := tax.AddonForKey(eracun.V1)
	require.NotNil(t, ad)
	keys := make([]cbc.Key, 0, len(ad.Stamps))
	for _, sd := range ad.Stamps {
		keys = append(keys, sd.Key)
		t.Run(sd.Key.String(), func(t *testing.T) {
			assertDefinition(t, sd)
			assert.Same(t, sd, head.StampDefFor(sd.Key), "registered")
		})
	}
	assert.ElementsMatch(t, []cbc.Key{eracun.StampCISID, eracun.StampCISDate}, keys)
}

func assertDefinition(t *testing.T, d *cbc.Definition) {
	t.Helper()
	assert.NoError(t, rules.Validate(d))
	assert.NotEmpty(t, d.Name)
	for lang, name := range d.Name {
		assert.True(t, strings.HasPrefix(name, issuerPrefix), "name in %s must start with %q: %q", lang, issuerPrefix, name)
	}
	if assert.NotNil(t, d.Usage) {
		assert.Equal(t, []cbc.Key{eracun.V1}, d.Usage.Keys)
	}
}

var extensionsType = reflect.TypeOf(tax.Extensions{})

// hasExtensions reports whether the struct type has an ext field.
func hasExtensions(typ reflect.Type) bool {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return false
	}
	for i := range typ.NumField() {
		if typ.Field(i).Type == extensionsType {
			return true
		}
	}
	return false
}
