package client_test

// 2026-12-08 review, item 2. The payment header carries the whole request URL
// and the seller refuses one over 16 KiB. The client presented it anyway: the
// seller answered with an error, and the price stayed held against the session
// budget as an unconfirmed payment for a request that could never be paid.

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DV1-321/scalpstream-mcp/client"
)

// headerLimitSeller refuses a payment header line over 16 KiB, as the live
// sellers do, and records how many payments it was shown and the longest.
func headerLimitSeller(t *testing.T) (srv *httptest.Server, presented *atomic.Int32, longest *atomic.Int64) {
	t.Helper()
	presented, longest = new(atomic.Int32), new(atomic.Int64)
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig := r.Header.Get("PAYMENT-SIGNATURE")
		if sig == "" {
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(usdcChallenge))
			return
		}
		presented.Add(1)
		n := int64(len("PAYMENT-SIGNATURE: ") + len(sig))
		if n > longest.Load() {
			longest.Store(n)
		}
		if n > 16<<10 {
			http.Error(w, "payment header too large", http.StatusRequestHeaderFieldsTooLarge)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, presented, longest
}

func TestARequestWhosePaymentHeaderIsTooLongIsRefusedUnsigned(t *testing.T) {
	srv, presented, _ := headerLimitSeller(t)
	c := &client.Client{Signer: testSigner(t)}

	resp, err := c.FetchResponse(context.Background(), srv.URL+"/basis?trades="+strings.Repeat("a", 13000))
	var tooLarge *client.ErrRequestTooLarge
	if !errors.As(err, &tooLarge) {
		t.Fatalf("want ErrRequestTooLarge, got %v", err)
	}
	if tooLarge.HeaderBytes <= client.MaxPaymentHeaderBytes {
		t.Errorf("HeaderBytes = %d, want over %d", tooLarge.HeaderBytes, client.MaxPaymentHeaderBytes)
	}
	if len(err.Error()) > 400 {
		t.Errorf("the refusal is %d bytes: it must not repeat the URL that is too long", len(err.Error()))
	}
	if resp.Paid || presented.Load() != 0 {
		t.Errorf("a payment was presented (%d) for a request the seller cannot accept", presented.Load())
	}
	if held, n := c.Unconfirmed(); held != "0" || n != 0 {
		t.Errorf("the refusal left %s atomic units held over %d calls, want nothing", held, n)
	}
	if spent, n := c.Spent(); spent != "0" || n != 0 {
		t.Errorf("spent = %s over %d calls, want nothing", spent, n)
	}
}

// The check is exact: across the boundary, every request the client presents is
// inside the seller's limit, the longest of them is within a few bytes of it,
// and none is refused by the seller.
func TestThePaymentHeaderLimitIsExact(t *testing.T) {
	srv, presented, longest := headerLimitSeller(t)
	c := &client.Client{Signer: testSigner(t), Budget: big.NewInt(1_000_000_000)}

	paid, refused := 0, 0
	for pad := 11300; pad <= 11900; pad++ {
		resp, err := c.FetchResponse(context.Background(), srv.URL+"/basis?trades="+strings.Repeat("a", pad))
		var tooLarge *client.ErrRequestTooLarge
		switch {
		case err == nil && resp.Paid:
			paid++
			if refused > 0 {
				t.Fatalf("pad %d was paid after a shorter request was refused", pad)
			}
		case errors.As(err, &tooLarge):
			refused++
		default:
			t.Fatalf("pad %d: %v", pad, err)
		}
	}
	if paid == 0 || refused == 0 {
		t.Fatalf("paid %d, refused %d: the range does not cross the limit", paid, refused)
	}
	if int(presented.Load()) != paid {
		t.Errorf("%d payments presented for %d paid calls", presented.Load(), paid)
	}
	if got := longest.Load(); got > 16<<10 || got < 16<<10-4 {
		t.Errorf("the longest header presented was %d bytes, want within 4 of %d and not over", got, 16<<10)
	}
	if _, n := c.Unconfirmed(); n != 0 {
		t.Errorf("%d payments were left unconfirmed", n)
	}
}
