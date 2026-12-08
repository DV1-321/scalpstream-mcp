package client_test

// 2026-12-08 review, item 4. The client signs to whatever payTo the 402 names.
// AllowedPayees is an optional pin: set, a payment goes only to a listed
// address; nil, nothing changes.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DV1-321/scalpstream-mcp/client"
)

func TestAPinnedClientPaysOnlyAListedPayee(t *testing.T) {
	const seller = "0x1111111111111111111111111111111111111111" // challengeServer's payTo
	const mixed = "0xAbCdEfabcdefABCDEFabcdefabcdefABCDEFabcd"
	const other = "0x2222222222222222222222222222222222222222"

	for name, tc := range map[string]struct {
		pin      []string
		payTo    string
		wantPaid bool
	}{
		"no pin pays as before":                {nil, seller, true},
		"the listed payee is paid":             {[]string{other, seller}, seller, true},
		"case does not matter":                 {[]string{strings.ToLower(mixed)}, mixed, true},
		"an unlisted payee is refused":         {[]string{other}, seller, false},
		"an empty pin refuses every payee":     {[]string{}, seller, false},
		"a listed prefix is not the address":   {[]string{seller[:40]}, seller, false},
		"a longer payee is not the listed one": {[]string{seller}, seller + "00", false},
	} {
		t.Run(name, func(t *testing.T) {
			srv, paid := quotingSeller(t, map[string]any{"payTo": tc.payTo})
			c := &client.Client{Signer: testSigner(t), AllowedPayees: tc.pin}
			resp, err := c.FetchResponse(context.Background(), srv.URL)
			if tc.wantPaid {
				if err != nil || !resp.Paid || paid.Load() != 1 {
					t.Fatalf("not paid: %+v, %v (payments %d)", resp, err, paid.Load())
				}
				return
			}
			var refusal *client.ErrPaymentRequired
			if !errors.As(err, &refusal) {
				t.Fatalf("want a refusal, got %+v, %v", resp, err)
			}
			if paid.Load() != 0 {
				t.Errorf("%d payments were presented to a payee outside the pin", paid.Load())
			}
			if !strings.Contains(refusal.Reason, "SCALPMCP_ALLOWED_PAYEES") || !strings.Contains(refusal.Reason, "nothing was signed") {
				t.Errorf("reason = %q, want it to name the pin and say nothing was signed", refusal.Reason)
			}
			if held, n := c.Unconfirmed(); held != "0" || n != 0 {
				t.Errorf("the refusal left %s held over %d calls", held, n)
			}
		})
	}
}
