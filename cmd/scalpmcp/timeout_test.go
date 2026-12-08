package main

import (
	"testing"
	"time"

	"github.com/DV1-321/scalpstream-mcp/client"
)

// 2026-12-08 review, item 7. A tool call is bounded by callTimeout (170 s) and
// makes up to two fetches, each of which had its own 150 s: an unpaid request
// that took 30 s left the paid one 140 s of a 150 s allowance, and the call's
// deadline abandoned it mid-handler, after settlement. The two fetch timeouts
// must fit inside the call's together, with the long one on the paid request.
func TestTheTwoFetchesOfACallFitInsideItsTimeout(t *testing.T) {
	if callTimeout != 170*time.Second {
		t.Errorf("callTimeout = %s: the fix lowers the fetch timeouts, it does not raise the call's", callTimeout)
	}
	// unpaid GET, then the paid retry
	if sum := client.UnpaidFetchTimeout + client.PaidFetchTimeout; sum >= callTimeout {
		t.Errorf("unpaid %s + paid %s = %s, which does not fit inside the %s call timeout",
			client.UnpaidFetchTimeout, client.PaidFetchTimeout, sum, callTimeout)
	}
	// unpaid GET, then the free preview (another unpaid request)
	if sum := 2 * client.UnpaidFetchTimeout; sum >= callTimeout {
		t.Errorf("two unpaid fetches take %s, which does not fit inside the %s call timeout", sum, callTimeout)
	}
	if client.PaidFetchTimeout <= client.UnpaidFetchTimeout {
		t.Errorf("paid %s is not longer than unpaid %s: abandoning the paid request is what loses money",
			client.PaidFetchTimeout, client.UnpaidFetchTimeout)
	}
	if client.UnpaidFetchTimeout < 10*time.Second {
		t.Errorf("unpaid %s leaves a slow 402 no time", client.UnpaidFetchTimeout)
	}
}
