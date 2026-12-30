# GOBL ➡️ Croatia eRačun

Croatian eRačun addon and UBL format for [GOBL](https://github.com/invopop/gobl).

Released under the Apache 2.0 [LICENSE](https://github.com/invopop/gobl.hr.eracun/blob/main/LICENSE), Copyright 2026 [Invopop S.L.](https://invopop.com).

[![Lint](https://github.com/invopop/gobl.hr.eracun/actions/workflows/lint.yaml/badge.svg)](https://github.com/invopop/gobl.hr.eracun/actions/workflows/lint.yaml)
[![Test Go](https://github.com/invopop/gobl.hr.eracun/actions/workflows/test.yaml/badge.svg)](https://github.com/invopop/gobl.hr.eracun/actions/workflows/test.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/invopop/gobl.hr.eracun)](https://goreportcard.com/report/github.com/invopop/gobl.hr.eracun)
[![codecov](https://codecov.io/gh/invopop/gobl.hr.eracun/graph/badge.svg)](https://codecov.io/gh/invopop/gobl.hr.eracun)
[![GoDoc](https://godoc.org/github.com/invopop/gobl.hr.eracun?status.svg)](https://godoc.org/github.com/invopop/gobl.hr.eracun)
![Latest Tag](https://img.shields.io/github/v/tag/invopop/gobl.hr.eracun)
[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/invopop/gobl.hr.eracun)

This module implements the Croatian eRačun, the electronic invoice that
domestic businesses exchange under Fiscalization 2.0 (Zakon o fiskalizaciji,
NN 89/25). An eRačun follows EN 16931 with the HR CIUS 2025 specification and
its national extension (CustomizationID
`urn:cen.eu:en16931:2017#compliant#urn:mfin.gov.hr:cius-2025:1.0#conformant#urn:mfin.gov.hr:ext-2025:1.0`).
The module provides:

- the GOBL addon `hr-eracun-v1`, which requires `eu-en16931-v2017`;
- the UBL format `ubl+hr-eracun-v1` for invoices and credit notes, validated
  with the Tax Administration's rules `hr.gov.porezna.eracun:ubl-invoice:1.0.4`
  and `hr.gov.porezna.eracun:ubl-creditnote:1.0.4`;
- the application response a buyer sends about an eRačun
  (`urn:mfin.gov.hr:AplikacijskiOdgovor-2025:1.0`), mapped to `bill.Status`:
  the rejection, and by agreement between the parties the other Peppol invoice
  response codes.

The Croatian tax regime itself (`regimes/hr`) lives in GOBL core. This module
only carries the eRačun addon and format, so that only projects handling
Croatian eRačuni take on their weight.

## Layout

- `addon/` — the GOBL addon: extensions, normalizers and validation rules that
  register into GOBL on import. This package is kept dependency-light so
  importing it never pulls in conversion tooling.
- `ubl/` — the HR CIUS UBL format, built on the base import and export of
  [gobl.ubl](https://github.com/invopop/gobl.ubl) and registered with gobl.ubl
  and GOBL's `convert` register on import. Export writes the business process,
  the HR tax categories, the operator (`SellerContact`) and the
  `hrextac:HRFISK20Data` extension; import reads the process, operator, HR
  tax categories and cash-basis flag back into GOBL.
- the module root is reserved for other eRačun tooling built on top of the
  addon.

## Usage

Add a blank import of the **addon** so it registers itself, then use GOBL as
normal:

```go
import (
	"github.com/invopop/gobl"
	_ "github.com/invopop/gobl.hr.eracun/addon"
)
```

Declare `hr-eracun-v1` on a document and `Calculate` + `Validate` will run the
eRačun normalization and rules. To import and export UBL, also add
`_ "github.com/invopop/gobl.hr.eracun/ubl"` and use `ubl.Import`/`ubl.Export`
from gobl.ubl, or `convert.Import`/`convert.Export`.

> **Note**: `hr-eracun-v1` is not yet in GOBL core's approved external-addon
> registry. It is added there once this module is released.

## Extensions

| Key | Description |
| --- | --- |
| `hr-eracun-process` | Business process (BT-23), written to the UBL `ProfileID`: `P1` to `P12`, or `P99:` followed by a label agreed with the buyer. |
| `hr-eracun-tax-category` | HR tax category (HR-TB-2). On a VAT combo, one of `PDV25`, `PDV13`, `PDV5`, `Z`, `K`, `G`, `AE`, `E` or `O`, set from the tax key and rate. On a line or charge without taxes, the category of an amount left out of the VAT base: `POVNAK`, `PP`, `PPMV` or `N` (see [Amounts left out of the VAT base](#amounts-left-out-of-the-vat-base) and [Consumption tax (PP)](#consumption-tax-pp)). |
| `hr-eracun-vat-status` | Whether the supplier is registered for VAT: `registered` or `not-registered`. Required on the supplier of every invoice (see [Supplier](#supplier)). |
| `hr-eracun-rejection-reason` | Kind of reason for rejecting an invoice (AR-BT-12): `N`, `U` or `O`, the same code the buyer reports to the Tax Administration. The application response carries only this code for the reason, so the reason's key is `other`, set when left empty; another key is refused. |
| `hr-eracun-response-code` | Response code of an application response (AR-BT-10), on its status line: `AB`, `IP`, `UQ`, `CA`, `RE`, `AP` or `PD`. Import keeps the code received, so a conditional acceptance stays `CA` with the key `accepted`, and export writes it. When missing it is set from the key (`AP` for `accepted`). It must agree with the key: `AB` acknowledged, `IP` processing, `UQ` querying, `CA` or `AP` accepted, `RE` rejected, `PD` paid. |

The `hr` regime's invoice tag `cash-basis` marks VAT accounted for when the
invoice is paid. The regime adds the legal VAT note, and the UBL export writes
`HRObracunPDVPoNaplati`.

## Amounts left out of the VAT base

Some amounts on an invoice are not the price of a supply and carry no VAT:
the return fee on drink packaging (`POVNAK`), the consumption tax on drinks
(`PP`, which may also be a tax on the lines, see
[Consumption tax (PP)](#consumption-tax-pp)), the special tax on
motor vehicles (`PPMV`), or any other fee that is not taxed (`N`), such as a
tourist tax. The HR CIUS calls them pass-through items (Art. 33(3) of the VAT
Act).

Write one with no `taxes`, and its HR tax category in its own extensions:

- as a **line of its own** when it has a quantity and a unit price. The line
  must name its category, and needs a KPD code like any other line;
- as a **document level charge** when it is one amount. The charge's `reason`
  is the name of the fee or tax, and a charge with no category is taken as
  `N`.

```yaml
lines:
  - quantity: 240
    item:
      name: "Povratna naknada"
      price: "0.10"
      identities:
        - label: CG
          code: "22.22.19"
    ext:
      hr-eracun-tax-category: "POVNAK"
charges:
  - reason: "Turistička pristojba"
    amount: "10.00"
```

Never write it as a charge on a line: a line charge is part of the line's
amount and takes the line's VAT. Nor as a VAT combo: a tax combo with one of
these categories is rejected.

EN 16931 has no place for an amount outside the VAT base beside taxed ones,
so the UBL export writes it the way the HR CIUS does: VAT category `E` named
`HR:<category>`, with the exemption reason code `VATEX-EU-79-C`, in the one
exempt entry of the VAT breakdown, and as category `O` under its own scheme in
the HR breakdown. Importing an eRačun takes that encoding away again, from
a line or charge whose exempt category has one of those names, so a received
amount has the same shape as an issued one.

Limits:

- An invoice with amounts not subject to VAT (O) can't have one: EN 16931
  allows no exempt amount beside them (BR-O-11).
- A document level discount can't be one: a discount has taxes (BR-32) and
  lowers the VAT base, so one with the extension is rejected. Give back such
  an amount, a returned deposit for example, as a line without taxes with a
  negative quantity. A received allowance named as one keeps its exempt tax
  combo with the category, which the rules reject.
- A charge without taxes can't have the key `tax`, natural as it is for
  PPMV: EN 16931 writes that key as the charge reason code `TX`, which its
  code list for charges doesn't have (BR-CL-20), so it is rejected. Name the
  tax in the charge's `reason`.

## Exemption reasons

Every exempt (E) or not taxable (O) line and document level charge needs an
exemption reason, as a text or a code (HR-BR-13, HR-BR-36), and so does each
such entry of the VAT breakdown (BR-E-10 and the rules like it).

Give the reason as the VATEX code of the tax combo, in the extension
`cef-vatex`:

```yaml
taxes:
  - cat: VAT
    key: exempt
    ext:
      cef-vatex: "VATEX-EU-132-1B"
```

The code must be one the Tax Administration takes when the invoice is
fiscalized (Fiskalizacija eRačuna i eIzvještavanje, appendix 16), in upper or
lower case: the EN 16931 schematron accepts other VATEX codes that the
fiscalization would refuse. The addon writes the code of a combo or a note in
upper case, and the export writes it on the line or charge and on the VAT
breakdown.
The code belongs to the tax combo, so two exempt lines may have different
grounds. EN 16931 allows one exempt entry in the VAT breakdown (BR-E-01),
which states one ground: the code and the text of the first exempt supply,
never the code of one amount beside the text of another. The HR breakdown
has an entry for each set of exempt lines with the same code, with the reason
text when a VAT note gives one; it doesn't state the code.

A reason text is optional: a VAT note in `tax.notes` with the combo's key
and, to give one ground its own text, the same `cef-vatex` code:

```yaml
tax:
  notes:
    - cat: VAT
      key: exempt
      text: "Oslobođeno PDV-a, čl. 39. Zakona o PDV-u"
      ext:
        cef-vatex: "VATEX-EU-132-1B"
```

The export writes a note's text on each line, charge and breakdown entry it
applies to: those of its category with its code, or with any code when the
note has none; a note with the code wins over one without. The addon
refuses an exempt line, charge or discount with neither a code nor a note
that applies to it, as the schematron does (HR-BR-36, HR-BR-13, and BR-E-10
when the discount is the only exempt amount). It refuses the same for a
reverse charge (AE), intra-community (K) or export (G) line, charge or
discount, whose breakdown entry would otherwise state no reason (BR-AE-10,
BR-IC-10, BR-G-10).

On import, the reason of an exempt breakdown entry with no code and no
exempt line, charge or discount, such as the entry for amounts left out of
the VAT base, becomes a note with the code `VATEX-EU-79-C`, so it states no
other exemption.

An amount left out of the VAT base needs neither: the export gives it the
code `VATEX-EU-79-C`, and a charge its own `reason` as the text, without the
HR tax category the official examples start that reason with
(`#HR:PP#Porez na potrošnju` gives `Porez na potrošnju`). A line gets no
text. That code shows in the VAT breakdown only on an invoice with no exempt
supply; beside one, the exempt entry states the supply's ground. Without
one, amounts that share one HR tax category give the entry a text that names
it, as the official examples do (`#HR:PP#Porez na potrošnju`), unless a VAT
note gives one.

Importing an eRačun keeps each line, charge and allowance's own code, and
each reason text as a VAT note with the category and code it came with, the
breakdown's first. A received line or charge whose text differs from the
note of its code, or an amount left out of the VAT base, gets the export's
text, or none, when it is converted back.

## Consumption tax (PP)

The consumption tax (porez na potrošnju) on drinks served in catering is due
at the rate the municipality or city sets, up to 3%, on the drinks' amount
without VAT. Give it in one of two forms, never both on one invoice:

1. **As a tax on the lines**, the way a till charges it: a `PP` combo beside
   the VAT of each line that carries it, with the rate as its percent. GOBL
   works out PP from the lines.

   ```yaml
   lines:
     - quantity: 10
       item:
         name: "Točeno pivo 0,5 l"
         price: "3.20"
       taxes:
         - cat: VAT
           rate: general
         - cat: PP
           percent: "3%"
   ```

2. **As a document level charge** without taxes, with the HR tax category
   `PP`, the way the HR CIUS carries it (example 5.2): the rate as its
   percent and the drinks' amount as its base, one charge per rate. The base
   is more than zero, except on a corrective invoice: a storno has the
   negative amounts of the invoice it cancels, PP's base too.

   ```yaml
   charges:
     - reason: "Porez na potrošnju"
       base: "32.00"
       percent: "3%"
       ext:
         hr-eracun-tax-category: "PP"
   ```

Both forms give the same eRačun. The UBL export writes PP as a charge per
rate, exempt from VAT (`E`, named `HR:PP`, with the code `VATEX-EU-79-C`),
joins its amount to the exempt entry of the VAT breakdown, and adds an entry
out of the VAT scope (`O`) under the `LOC` scheme in the HR breakdown. The
HR CIUS has no element that ties PP to the lines it is charged on, so
importing an eRačun always gives the charges.
[invoice-consumption-tax-lines-hr-hr-eracun.yaml](examples/invoice-consumption-tax-lines-hr-hr-eracun.yaml)
and
[invoice-consumption-tax-hr-hr-eracun.yaml](examples/invoice-consumption-tax-hr-hr-eracun.yaml)
state the same invoice in each form.

PP may also be a line of its own, like any amount left out of the VAT base
(FAQ Izdavanje i primanje eRačuna, question 19), which a received eRačun can
have. A supplier not registered for VAT charges PP the same way as any other
supplier. An invoice with amounts not subject to VAT (O) can't have PP in
either form: EN 16931 allows no exempt amount beside them (BR-O-11).

Limits:

- A `PP` combo goes on lines only, beside a VAT combo: a document level
  discount or charge with one is rejected, since the eRačun states PP on the
  amounts of the lines.
- With a charge, GOBL doesn't know which lines it covers: the issuer works
  out its base, from the drinks' amounts without VAT and after their
  discounts, and a document level discount doesn't lower it.
- `totals.taxes` and `totals.tax` include PP given on the lines, and leave
  out PP given as a charge, which `totals.total` includes instead.

## Supplier

Every Croatian business has an OIB, whether or not it is registered for VAT,
and a Croatian VAT number is `HR` followed by the OIB. So the supplier always
gives its OIB as the code of its `tax_id`, and says whether it is registered
for VAT in the extension `hr-eracun-vat-status`:

```yaml
supplier:
  tax_id:
    country: "HR"
    code: "12345678903"
  ext:
    hr-eracun-vat-status: "not-registered"
```

| Value | The supplier | The export writes its OIB as |
| --- | --- | --- |
| `registered` | is registered for VAT | its VAT identifier (BT-31), `HR<OIB>` |
| `not-registered` | is not, such as a small taxpayer | its tax registration (BT-32) with the scheme `FRE` and its legal registration (BT-30), as in the official example "eRacun-Nije u sustavu PDV" |

An invoice without the extension, or whose supplier `tax_id` has no code or
is not Croatian, is rejected. So is a supplier identity with the `tax` scope
that is not the supplier's OIB, written as in its `tax_id`: the export writes
it as a tax registration (BT-32) as it is, and a Croatian seller has one, a
valid OIB (HR-BR-53, UBL-SR-13). A
supplier that is not registered must not charge VAT. An invoice
with an amount not subject to VAT (O) shows no VAT identifier (BR-O-02), so
on one the export leaves out a registered supplier's VAT identifier and
writes its OIB as its legal registration alone, as in the official example
"Neoporezivi racun".

Importing an eRačun reads the status from where the seller's OIB is written:
a VAT identifier means registered, and a tax registration without one means
not registered. A seller with neither, as on an invoice not subject to VAT,
has its OIB read from its legal registration and is taken as registered,
since a seller that isn't gives a tax registration.

The `hr-fiskal-b2c-v1` addon takes the same party, with its own extension
`hr-fiskal-vat-status`.

## eRačun addresses and buyers

Both parties need an eRačun address, written as the UBL `EndpointID` (BT-34,
BT-49). Every participant is registered in AMS under its OIB, as
`iso6523-actorid-upis::9934:<OIB>`, and may also be registered under other
ISO 6523 identifiers, such as a GLN (`0088`). The addon gives a party with an
OIB, from its Croatian VAT number or an `OIB` identity, and no address the
address `9934:<OIB>`. An address given with the scheme `9934` must be a valid
OIB, the party's own when it has one. Other schemes are accepted as given.

An eRačun goes only to a taxpayer established in Croatia (Fiscalisation Act,
Art. 2(24) and 38), so a customer with a foreign tax ID is refused, even though
the HR schematron accepts foreign parties. The customer also needs its OIB,
which CIS records for every eRačun: a Croatian VAT number, an `OIB` identity or
a `9934:<OIB>` address. An intra-community supply, or any invoice to a foreign
buyer, is issued on paper or in another form the tax rules accept (Tax
Administration FAQ, eRačun fiscalization, question 8). An export (`G`) to a
Croatian buyer is still an eRačun.

## Operator

An eRačun names its operator, the person who issued it: a label in
`SellerContact/Name` (HR-BT-4) and their OIB in `SellerContact/ID` (HR-BT-5).
The OIB is also reported to the Tax Administration when the invoice is
fiscalized. Give the operator the `operator` key, a name and an `OIB` identity:

```yaml
supplier:
  people:
    - key: operator
      name:
        given: "Operater1"
      identities:
        - type: OIB
          code: "12345678903"
```

An invoice with no person with the key, more than one, or an operator
without a name or an OIB is rejected; no other person is taken in their place.
Article 8(4) of the Fiscalisation Act lets the supplier's own OIB stand in for
the operator's for a natural person's business, invoices issued through
self-service devices, and other cases where the operator's OIB can't be given.
In those cases, give the supplier's OIB as the operator's identity, as the
examples do. The operator is not written as the seller's contact (BG-6).
Correcting an invoice with GOBL leaves out the original operator, so the
corrective document needs its own.

## Issue time

An eRačun gives the time it was issued (HR-BR-2). An invoice with no
`issue_time` that is dated today in Croatia, or not dated at all, is given the
current date and time in Croatia (Europe/Zagreb). An invoice dated another day
is rejected until its `issue_time` is given. Correcting an invoice with GOBL
issues the corrective document now, so it doesn't keep the original's issue
time; if the correction is given an issue date other than today, set its
`issue_time` too.

## Rounding

An eRačun's VAT total must be the sum of its VAT breakdown amounts, each one
its base times its rate, rounded to the cent (BR-CO-14, BR-CO-17). GOBL's
default `precise` rounding rounds the VAT once, on the sum of the unrounded
amounts, which can leave the total a cent off the breakdown on an invoice with
more than one VAT rate. An invoice with no `tax.rounding` is given `currency`,
which rounds each amount before adding them up, and an invoice that sets any
other rule is rejected.

## KPD classification

A line item gives its KPD 2025 code (Klasifikacija proizvoda po
djelatnostima) as an identity with the label `CG`, which the export writes to
the item's classification code (BT-158) with `listID="CG"`:

```yaml
item:
  name: "Proizvod"
  identities:
    - label: CG
      code: "62.20.20"
```

Every line needs one, except on advance invoices and credit notes (HR-BR-25).
A `CG` code on any document type must be written as the official code list
writes it, three pairs of digits joined by dots, or the invoice is rejected.
Only that form is checked: a well-formed code that is not in the list passes
GOBL, and the Tax Administration's schematron refuses it (HR-BR-CL-2).

## Validation

Rules register under the `HR-ERACUN` namespace, guarded so they apply only when
`hr-eracun-v1` is active. HR rules that GOBL cannot express stay with the
Tax Administration's schematron, which the tests run (see below).

## Development

### Releases

The `release.yaml` workflow, the same as in the other GOBL modules, tags every
push to `main` with the next patch version and creates its GitHub Release.
Keep `go.mod` free of `replace` directives: no consumer can build a tag that
has one.

### Tests

```sh
go test ./...
```

### Examples

`examples/` holds GOBL documents (an invoice, a credit note and a rejection),
with their expected JSON envelopes under `examples/out/`. They are verified
via GOBL's shared `pkg/examples` helpers. Regenerate the golden output after
intentional changes with:

```sh
go test . -run TestExamples -update
```

### UBL fixtures

`ubl/testdata/hr/` holds the 20 official HR CIUS examples of the Tax
Administration, patched so that they pass the HR rules: a valid OIB in place
of the placeholder, 2026 dates and a KPD on the leasing line.
[ubl/testdata/hr/README.md](ubl/testdata/hr/README.md) lists the changes.
`ubl/testdata/hr-ar/` holds the rejection example of the application response
specification and an acceptance and a query built from it, with placeholder
OIBs
([README](ubl/testdata/hr-ar/README.md)). They are official sample values,
not customer data.

Each fixture is imported into GOBL and exported back to UBL; both results are
compared with the files under `out/`. Regenerate them after intentional
changes, and review the diff:

```sh
go test ./ubl/ -update
```

### Schematron

Generated invoices and credit notes are validated with
[phorm](https://github.com/phax/phorm) 2.2.11 or newer, the first release with
the HR rules 1.0.4. Each rule set runs the UBL 2.1 schema, the CEN EN 16931
schematron and the HR CIUS extension schematron. Run phorm locally, bound to
the loopback interface only:

```sh
docker run -d --rm --name phorm -p 127.0.0.1:8080:8080 phelger/phorm:2.2.11
PHORM_URL=http://127.0.0.1:8080 go test ./ubl/ -validate
```

The `-validate` flag is declared in the `ubl` package only, so scope the run
to `./ubl/`. Warnings are not failures: every HR document gets EN 16931
warnings for elements the HR CIUS requires, such as `UBL-CR-006` (IssueTime),
`UBL-CR-200` (SellerContact) and `UBL-CR-597` (tax category name on lines).

### Application response schema

phorm has no rule set for the HR application response, and its specification
publishes no schema of its own: the message is a plain UBL 2.1
ApplicationResponse. The test checks the values the specification fixes, and
with `-xsd` also validates the export against the OASIS UBL 2.1 schema in
`ubl/testdata/schema/` with xmllint, run in an `alpine` container. It needs
Docker:

```sh
go test ./ubl/ -run TestApplicationResponse -xsd
```

CI runs all three: the tests with coverage, the schematron against a phorm
service container, and the schema check.

## Sources

- [Porezna uprava - eRačun](https://porezna.gov.hr/fiskalizacija/bezgotovinski-racuni/eracun)
- [Specifikacija osnovne uporabe eRačuna s proširenjima](https://porezna.gov.hr/fiskalizacija/api/dokumenti/196) (HR CIUS 2025 and the national extension)
- [Tehnička specifikacija: Fiskalizacija eRačuna i eIzvještavanje v1.15](https://porezna.gov.hr/fiskalizacija/api/dokumenti/186) (CIS fiscalization and eReporting, including the rejection reason codes)
- [HR UBL schematron of 13.03.2026](https://porezna.gov.hr/fiskalizacija/api/dokumenti/197) (rules 1.0.4)
- [Aplikacijski odgovor v1.1](https://porezna.gov.hr/fiskalizacija/api/dokumenti/206) (application response)

## License

Apache 2.0 — see [LICENSE](./LICENSE).
