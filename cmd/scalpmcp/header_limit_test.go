package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 2026-12-08 review, item 2. The payment header carries the whole request URL
// and the seller refuses one over 16 KiB, so wash_sale_check could not be paid
// above about 210 rows though its schema promised 500. Each attempt was quoted,
// presented, refused, and left its price held against the session budget.

func washRows(n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = "fid,taxable,2026-08-01,PLTR,buy,100,10.25"
	}
	return strings.Join(rows, ";")
}

func TestWashSaleRowsThatCannotBePaidForAreRefusedBeforeAnyRequest(t *testing.T) {
	seller := newStubSeller(t, []byte(`{"ok":true}`), []byte(`{"preview":true}`), false)
	ts := payingToolset(t, seller.URL)
	captureLog(t)

	call := func(rows int) (map[string]any, error) {
		args, _ := json.Marshal(map[string]any{"trades": washRows(rows)})
		_, out, err := ts.call(context.Background(), "wash_sale_check", args)
		return out, err
	}

	_, err := call(300)
	if err == nil {
		t.Fatal("300 rows were accepted; their payment header is over the seller's limit")
	}
	m := regexp.MustCompile(`trades is 300 rows.*About (\d+) rows of this size fit`).FindStringSubmatch(err.Error())
	if m == nil {
		t.Fatalf("the refusal does not state the rows sent and the rows that fit: %v", err)
	}
	if seller.payments.Load() != 0 {
		t.Errorf("%d payments were presented for a request that cannot be paid", seller.payments.Load())
	}
	if held, n := ts.client.Unconfirmed(); held != "0" || n != 0 {
		t.Errorf("the refusal left %s atomic units held over %d calls, want nothing", held, n)
	}

	// The stated limit is one that works: that many rows are paid for, and the
	// header the seller receives is inside its limit.
	fit, _ := strconv.Atoi(m[1])
	if fit < 150 || fit >= 300 {
		t.Fatalf("stated limit = %d rows, want a few hundred at most and under 300", fit)
	}
	out, err := call(fit)
	if err != nil || out["paid"] != true {
		t.Fatalf("%d rows, the stated limit, were not paid for: %v %v", fit, out, err)
	}
	if got := seller.maxHeader.Load(); got == 0 || got > 16<<10 {
		t.Errorf("the payment header for %d rows was %d bytes, want 1..16384", fit, got)
	}
}

// The schema states the limit that holds, not the service's 500.
func TestWashSaleSchemaStatesTheRowLimitThatCanBePaidFor(t *testing.T) {
	tl := previewOnlyToolset().byName["wash_sale_check"]
	desc := tl.Schema["properties"].(map[string]any)["trades"].(map[string]any)["description"].(string)
	if strings.Contains(desc, "500") {
		t.Errorf("the trades description still promises 500 rows: %q", desc)
	}
	m := regexp.MustCompile(`about (\d+) rows`).FindStringSubmatch(desc)
	if m == nil {
		t.Fatalf("the trades description states no row limit: %q", desc)
	}
	stated, _ := strconv.Atoi(m[1])
	if _, err := tl.BuildURL(map[string]any{"trades": washRows(stated)}); err != nil {
		t.Errorf("the description says about %d rows fit, and %d ordinary rows are refused: %v", stated, stated, err)
	}
	if _, err := tl.BuildURL(map[string]any{"trades": washRows(stated + stated/4)}); err == nil {
		t.Errorf("the description says about %d rows fit, and a quarter more were accepted: it understates the limit", stated)
	}
}
