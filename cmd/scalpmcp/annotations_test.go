package main

import (
	"context"
	"encoding/json"
	"testing"
)

// 2026-12-08 review, item 1. Every tool was listed with readOnlyHint true, the
// ones that sign a USDC payment included, so a host that auto-approves
// read-only tools could spend the user's money without asking.
//
// This does not trust the catalogue's own flags: it calls every listed tool
// through a paying toolset against a stub seller and watches for a payment.
// A tool that presented one must not be listed as read-only or idempotent.
func TestAToolThatCanPayIsNotListedAsReadOnly(t *testing.T) {
	seller := newStubSeller(t, []byte(`{"ok":true}`), []byte(`{"preview":true}`), false)
	ts := payingToolset(t, seller.URL)
	ts.statusToken = func() string { return "" } // my_engine_status: no token, no request

	args := map[string]string{
		"cheapest_fuel":    `{"country":"US","region":"CA"}`,
		"air_quality":      `{"lat":32.7157,"lon":-117.1611}`,
		"border_crossings": `{"lat":32.7157,"lon":-117.1611}`,
		"product_recalls":  `{"product":"widget"}`,
		"wash_sale_check":  `{"trades":"fid,taxable,2026-08-01,PLTR,buy,100,10"}`,
		"payment_status":   `{}`,
		"my_engine_status": `{}`,
	}
	captureLog(t)
	paying := 0
	for _, entry := range ts.list() {
		name := entry["name"].(string)
		a, known := args[name]
		if !known {
			t.Fatalf("%s is listed and this test has no arguments for it: add them, so its annotations are checked", name)
		}
		before := seller.payments.Load()
		if _, _, err := ts.call(context.Background(), name, json.RawMessage(a)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		paid := seller.payments.Load() > before
		ann := entry["annotations"].(map[string]any)
		if !paid {
			if ann["readOnlyHint"] != true {
				t.Errorf("%s never spends and should stay read-only: %v", name, ann)
			}
			continue
		}
		paying++
		if ann["readOnlyHint"] != false {
			t.Errorf("%s signed a payment and is listed with readOnlyHint=%v: a host may auto-approve it", name, ann["readOnlyHint"])
		}
		if ann["destructiveHint"] != false || ann["idempotentHint"] != false || ann["openWorldHint"] != true {
			t.Errorf("%s pays: want destructiveHint=false idempotentHint=false openWorldHint=true, got %v", name, ann)
		}
	}
	if paying != 5 {
		t.Errorf("%d tools paid, want the five data tools", paying)
	}
}
