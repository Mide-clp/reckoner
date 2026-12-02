package cg

import (
	"encoding/json"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// eventTimes reads each liquidity event's block time from the raw answer,
// keyed by transaction.
func eventTimes(r *clients.Resp) map[string]time.Time {
	out := map[string]time.Time{}
	if r == nil {
		return out
	}
	var doc struct {
		Data []struct {
			Attributes struct {
				TxHash string `json:"tx_hash"`
				At     string `json:"block_timestamp"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if json.Unmarshal(r.Body, &doc) != nil {
		return out
	}
	for _, d := range doc.Data {
		if t := parseTime(d.Attributes.At); t != nil {
			out[d.Attributes.TxHash] = *t
		}
	}
	return out
}
