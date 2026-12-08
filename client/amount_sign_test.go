package client_test

// 2026-12-08 review, item 6. A quoted amount of zero or less was only refused
// at signing (pay.uintWord), after it had been through the cap check and into
// the held total. A negative amount passes any cap, and reserving it lowers
// what is held: for as long as that call is in flight the budget has room it
// should not have. Zero was signed and presented as a payment of nothing.

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/DV1-321/scalpstream-mcp/client"
)

func TestANonPositiveQuoteIsRefusedBeforeItIsReservedOrSigned(t *testing.T) {
	for _, amount := range []string{"0", "-0", "-1", "-10000", "-99999999999999999999"} {
		t.Run(amount, func(t *testing.T) {
			srv, presented := quotingSeller(t, map[string]any{"amount": amount})
			c := &client.Client{Signer: testSigner(t), Budget: big.NewInt(20_000)}
			resp, err := c.FetchResponse(context.Background(), srv.URL)
			if err == nil || resp.Paid {
				t.Fatalf("a quote of %s was accepted: %+v", amount, resp)
			}
			// Refused as a quote, not by the signer: "authorize" in the error
			// means the amount was reserved first and only signing stopped it.
			if !strings.Contains(err.Error(), "not a positive amount") || strings.Contains(err.Error(), "authorize") {
				t.Errorf("err = %v, want the quote refused as not positive, before the reservation and the signer", err)
			}
			var refusal *client.ErrPaymentRequired
			if errors.As(err, &refusal) {
				t.Errorf("a malformed quote is reported as a payable one: %v", err)
			}
			if presented.Load() != 0 {
				t.Errorf("a payment of %s was presented", amount)
			}
			if held, n := c.Unconfirmed(); held != "0" || n != 0 {
				t.Errorf("held = %s over %d calls, want nothing", held, n)
			}
			if spent, n := c.Spent(); spent != "0" || n != 0 {
				t.Errorf("spent = %s over %d calls, want nothing", spent, n)
			}
		})
	}
	// A positive amount is unaffected.
	srv, presented := quotingSeller(t, map[string]any{"amount": "1"})
	c := &client.Client{Signer: testSigner(t)}
	if resp, err := c.FetchResponse(context.Background(), srv.URL); err != nil || !resp.Paid || presented.Load() != 1 {
		t.Fatalf("a quote of 1 atomic unit was not paid: %+v, %v", resp, err)
	}
}
