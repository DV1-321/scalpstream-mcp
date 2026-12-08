package client_test

// 2026-12-08 review, item 5. The paid request stops at a redirect; the unpaid
// one followed it to any host. It carries the query (the caller's arguments)
// and the attestation, and whatever answers it is believed: a 402 from the far
// end of a redirect was quoted, and with a key paid, as the seller's own.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DV1-321/scalpstream-mcp/client"
)

func TestAnUnpaidRequestIsNotFollowedToAnotherHost(t *testing.T) {
	// The other host is a working seller: it quotes, and delivers when paid.
	var reached, paid atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		if r.Header.Get("PAYMENT-SIGNATURE") != "" {
			paid.Add(1)
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(usdcChallenge))
	}))
	t.Cleanup(other.Close)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/crossings?"+r.URL.RawQuery, http.StatusFound)
	}))
	t.Cleanup(front.Close)

	for name, fetch := range map[string]func(*client.Client, string) (client.Response, error){
		"FetchResponse": func(c *client.Client, u string) (client.Response, error) {
			return c.FetchResponse(context.Background(), u)
		},
		"FetchFree": func(c *client.Client, u string) (client.Response, error) {
			return c.FetchFree(context.Background(), u)
		},
	} {
		t.Run(name, func(t *testing.T) {
			reached.Store(0)
			paid.Store(0)
			c := &client.Client{Signer: testSigner(t), Attestation: "not-sanctioned-party"}
			resp, err := fetch(c, front.URL+"/crossings?lat=32.7157")
			if err == nil {
				t.Fatalf("a redirect to another host was followed and reported as a success: %+v", resp)
			}
			var refusal *client.ErrPaymentRequired
			if errors.As(err, &refusal) {
				t.Fatalf("the other host's 402 was taken as the seller's quote: %v", err)
			}
			if resp.Status != http.StatusFound || !strings.Contains(err.Error(), "HTTP 302") {
				t.Errorf("status = %d, err = %v: want the seller's own 302 reported", resp.Status, err)
			}
			if reached.Load() != 0 || paid.Load() != 0 {
				t.Errorf("%d requests reached the other host, %d of them paid", reached.Load(), paid.Load())
			}
			if spent, n := c.Spent(); spent != "0" || n != 0 {
				t.Errorf("spent %s over %d calls on a redirect", spent, n)
			}
		})
	}
}

// Within the host first asked, a redirect is still followed; a downgrade from
// https to http on that host is not, and a redirect loop still ends.
func TestAnUnpaidRedirectWithinTheSameHostIsFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			_, _ = w.Write([]byte(`{"moved":true}`))
		}
	}))
	t.Cleanup(srv.Close)

	c := &client.Client{}
	if body, err := c.Fetch(context.Background(), srv.URL+"/old"); err != nil || string(body) != `{"moved":true}` {
		t.Fatalf("a same-host redirect was not followed: %q, %v", body, err)
	}
	if _, err := c.Fetch(context.Background(), srv.URL+"/loop"); err == nil || !strings.Contains(err.Error(), "10 redirects") {
		t.Fatalf("a redirect loop: err = %v, want it stopped after 10", err)
	}

	var cleartext atomic.Int32
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Same host and port, http: nothing answers in cleartext there, and the
		// client must not try.
		http.Redirect(w, r, "http://"+r.Host+"/plain", http.StatusFound)
	}))
	t.Cleanup(tlsSrv.Close)
	hc := tlsSrv.Client()
	inner := hc.Transport
	hc.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			cleartext.Add(1)
		}
		return inner.RoundTrip(r)
	})
	resp, err := (&client.Client{HTTP: hc}).FetchResponse(context.Background(), tlsSrv.URL+"/x")
	if err == nil || resp.Status != http.StatusFound || cleartext.Load() != 0 {
		t.Fatalf("an https to http redirect: status %d, err %v, %d cleartext requests; want the 302 and none", resp.Status, err, cleartext.Load())
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
