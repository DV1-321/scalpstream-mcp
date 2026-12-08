package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DV1-321/scalpstream-mcp/client"
)

// 2026-12-08 review, item 4. The five data-feed overrides were used verbatim,
// so an http:// override sent the request, the signed payment included, in
// cleartext, and paid whoever the answer named. They follow the engine
// override's rule now: https, or http to this machine.
func TestADataToolOnlyCallsAnHTTPSOriginOrThisMachine(t *testing.T) {
	for origin, allowed := range map[string]bool{
		"https://borderscout.scalpstream.com": true,
		"https://stub.example.com":            true,
		"http://127.0.0.1:8080":               true,
		"http://localhost:8080":               true,
		"http://[::1]:8080":                   true,
		"http://borderscout.scalpstream.com":  false,
		"http://192.168.1.50:8080":            false,
		"http://localhost.example.com":        false,
		"ftp://borderscout.scalpstream.com":   false,
		"borderscout.scalpstream.com":         false,
	} {
		t.Run(origin, func(t *testing.T) {
			var sent atomic.Int32
			c := &client.Client{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				sent.Add(1)
				return nil, errors.New("stub transport: no network in tests")
			})}}
			ts := newToolset(c, endpoints{Border: origin})
			captureLog(t)
			_, _, err := ts.call(context.Background(), "border_crossings", json.RawMessage(`{"lat":32.7157,"lon":-117.1611,"place":"private place"}`))
			if allowed {
				if sent.Load() == 0 {
					t.Fatalf("no request was made to an allowed origin: %v", err)
				}
				return
			}
			if sent.Load() != 0 {
				t.Fatalf("%d requests were sent to %s", sent.Load(), origin)
			}
			if err == nil || !strings.Contains(err.Error(), "https") || !strings.Contains(err.Error(), "SCALPMCP_") {
				t.Fatalf("err = %v, want a refusal naming https and the override", err)
			}
			if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "32.7157") {
				t.Errorf("the refusal repeats the call's arguments: %v", err)
			}
		})
	}
}

func TestAnUnsafeDataFeedOverrideIsWarnedAboutAtStart(t *testing.T) {
	for _, name := range []string{"SCALPMCP_FUEL_URL", "SCALPMCP_AIR_URL", "SCALPMCP_BORDER_URL", "SCALPMCP_RECALL_URL", "SCALPMCP_BASIS_URL", "SCALPMCP_ENGINE_URL"} {
		t.Setenv(name, "")
	}
	buf := captureLog(t)
	endpointsFromEnv()
	t.Setenv("SCALPMCP_AIR_URL", "http://127.0.0.1:9/")
	t.Setenv("SCALPMCP_FUEL_URL", "https://stub.example.com")
	endpointsFromEnv()
	if buf.Len() != 0 {
		t.Fatalf("the defaults, a local stub and an https origin were warned about: %q", buf.String())
	}
	t.Setenv("SCALPMCP_BASIS_URL", "http://basis.example.com")
	endpointsFromEnv()
	if got := buf.String(); !strings.Contains(got, "WARNING: SCALPMCP_BASIS_URL") || strings.Count(got, "WARNING") != 1 {
		t.Fatalf("log = %q, want one warning naming SCALPMCP_BASIS_URL", got)
	}
}

func TestThePayeePinIsReadFromTheEnvironment(t *testing.T) {
	const a = "0x1111111111111111111111111111111111111111"
	const b = "0xAbCdEfabcdefABCDEFabcdefabcdefABCDEFabcd"
	for raw, want := range map[string]struct {
		list  []string
		warns bool
	}{
		"":                         {nil, false},
		"   ":                      {nil, false},
		a:                          {[]string{a}, false},
		a + "," + b:                {[]string{a, b}, false},
		" " + a + " ; " + b + "\n": {[]string{a, b}, false},
		a + ",0x1234":              {[]string{a}, true},
		"my seller":                {[]string{}, true}, // unreadable: the pin stays on and matches nothing
		a[2:]:                      {[]string{}, true},
	} {
		got, warn := parsePayees(raw)
		if !reflect.DeepEqual(got, want.list) || (got == nil) != (want.list == nil) {
			t.Errorf("parsePayees(%q) = %#v, want %#v", raw, got, want.list)
		}
		if (warn != "") != want.warns {
			t.Errorf("parsePayees(%q) warning = %q, want one: %v", raw, warn, want.warns)
		}
		if warn != "" && !strings.Contains(warn, "SCALPMCP_ALLOWED_PAYEES") {
			t.Errorf("the warning does not name the variable: %q", warn)
		}
	}
}

// The pin is documented where the other variables are.
func TestThePayeePinIsDocumented(t *testing.T) {
	for _, doc := range []string{"README.md", "llms-install.md"} {
		if !strings.Contains(readRepoFile(t, doc), allowedPayeesEnv) {
			t.Errorf("%s does not mention %s", doc, allowedPayeesEnv)
		}
	}
}
