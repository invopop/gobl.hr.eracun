package eracun

import (
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/i18n"
)

// Stamps added to an invoice once the Croatian fiscalization system (CIS)
// has accepted its record. CIS gives no fiscalization code for an eRačun:
// its answer carries only its own identifier for the request and the time
// it answered (T1 v1.15, §5.7.1).
const (
	// StampCISID is idZahtjeva, the UUID CIS gave the request that
	// fiscalized the invoice.
	StampCISID cbc.Key = "eracun-cis-id"
	// StampCISDate is when CIS answered that request, in RFC 3339 with
	// the offset.
	StampCISDate cbc.Key = "eracun-cis-date"
)

var stampUsage = &cbc.Usage{
	Keys: []cbc.Key{V1},
}

var stamps = []*cbc.Definition{
	{
		Key: StampCISID,
		Name: i18n.String{
			i18n.EN: "eRačun: CIS Request ID",
			i18n.HR: "eRačun: CIS identifikator zahtjeva",
		},
		Desc: i18n.String{
			i18n.EN: "Identifier (idZahtjeva) that CIS gave the request that fiscalized the invoice.",
		},
		Usage: stampUsage,
	},
	{
		Key: StampCISDate,
		Name: i18n.String{
			i18n.EN: "eRačun: CIS Answer Date",
			i18n.HR: "eRačun: CIS datum odgovora",
		},
		Desc: i18n.String{
			i18n.EN: "Date and time, in RFC 3339 with the offset, when CIS answered the request that fiscalized the invoice.",
		},
		Usage: stampUsage,
	},
}
