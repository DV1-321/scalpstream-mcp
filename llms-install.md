# Installation guide for AI agents

This file is written for an AI coding agent (Cline, Claude Code, Cursor) setting
this server up on a user's machine. Follow it top to bottom.

## What you are installing

An MCP server that buys small factual datasets at call time over the x402
payment protocol — US product recalls, US border-crossing waits, fuel prices,
air quality and a wash-sale check on the user's own stock trades — for about
$0.01 a call. There is no account to create and no API key
to obtain.

The tools are `product_recalls`, `border_crossings`, `cheapest_fuel`,
`air_quality`, `wash_sale_check`, the local `payment_status` and, for managed-trading
subscribers with a status token in `SCALPSTREAM_STATUS_TOKEN`, `my_engine_status`. `options_research`,
`municipal_income`, `crypto_research` and `crypto_yields` have been withdrawn.
If a listing or an older install still shows one of them, do not call it: it
answers 410 Gone with `"error": "withdrawn"` and nothing is charged.

**Install it without a wallet first.** The server is fully functional in
preview-only mode: every paid tool returns the service's free preview plus the
exact quoted price. Do not ask the user for a private key to complete the
installation. Only configure one if they explicitly ask for paid calls.

## Step 1 — Install

**Docker, if `docker version` works.** No toolchain needed; the image speaks
MCP over stdin/stdout, so `-i` is required:

```bash
docker run --rm -i ghcr.io/dv1-321/scalpstream-mcp:latest
```

**Otherwise Go.** Requires Go 1.26.9 or newer (`go version`). On an older
toolchain the build downloads 1.26.9 automatically unless `GOTOOLCHAIN=local` is
set — if it is, the build fails until Go is upgraded.

```bash
go install github.com/DV1-321/scalpstream-mcp/cmd/scalpmcp@latest
```

This puts `scalpmcp` in `$(go env GOPATH)/bin`. If that directory is not on the
user's `PATH`, use the absolute path in the config below rather than editing
their shell profile.

```bash
# Resolve the absolute path to use in the MCP config
echo "$(go env GOPATH)/bin/scalpmcp"
```

## Step 2 — Add it to the MCP settings

Preview-only (recommended default — no key, no spending). Docker:

```json
{
  "mcpServers": {
    "scalpstream": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "ghcr.io/dv1-321/scalpstream-mcp:latest"]
    }
  }
}
```

Go binary:

```json
{
  "mcpServers": {
    "scalpstream": {
      "command": "scalpmcp"
    }
  }
}
```

Use the absolute path from Step 1 if `scalpmcp` is not on `PATH`. For Claude
Code the equivalent is
`claude mcp add scalpstream -- docker run -i --rm ghcr.io/dv1-321/scalpstream-mcp:latest`.

## Step 3 — Verify

Restart the MCP client and call the `payment_status` tool. It makes no network
request and cannot cost anything, so it is the safe way to confirm the server is
alive.

Every tool returns the same envelope, so one shape covers success and refusal
alike. `paid` says whether money moved; `complete` says whether `data` is the
full dataset or the free preview:

```json
{
  "paid": false,
  "complete": true,
  "source": "local",
  "data": { "paid_mode_enabled": false, "price_per_call": "$0.01 USDC" }
}
```

`paid_mode_enabled` is the field to read: **false means no spending key is
configured and nothing can be charged.** If it says true, a key is present —
check `EVM_BASE_PRIVATE_KEY` in the environment before making any call.

Then try `product_recalls` with `{"product": "infant formula"}` (or
`border_crossings` with `{"lat": 32.7157, "lon": -117.1611}`). With no key it comes
back `"paid": false, "complete": false` with the free preview under `data` and
the exact quote under `price` — that is success, not an error.

## Optional — enabling paid calls

Only do this if the user asks. It spends real money.

```json
{
  "mcpServers": {
    "scalpstream": {
      "command": "scalpmcp",
      "env": {
        "EVM_BASE_PRIVATE_KEY": "0x...",
        "SCALPMCP_MAX_PRICE_USD": "0.10",
        "SCALPMCP_BUDGET_USD": "2.00"
      }
    }
  }
}
```

With Docker, keep the key in the same `env` block and forward it by NAME only —
`"args": ["run", "-i", "--rm", "-e", "EVM_BASE_PRIVATE_KEY", "ghcr.io/dv1-321/scalpstream-mcp:latest"]` —
so the value never appears in the command line.

Tell the user plainly:

- The key must control a **Base mainnet** address holding a little USDC. Gas is
  sponsored by the payment facilitator, so it needs **no ETH**.
- Use a **throwaway wallet** funded with only what they intend to spend, never
  one holding balances they care about.
- `SCALPMCP_MAX_PRICE_USD` caps any single call and `SCALPMCP_BUDGET_USD` caps
  the whole process. Both are checked before anything is signed, so a refusal
  costs nothing. Leaving them unset means the defaults above, never unlimited.
  Setting either to 0 turns spending off even with a key set. A negative or
  unreadable value turns spending off too and logs a warning; `$2` and `2 USD`
  are read as 2.00.
- Optional: `SCALPMCP_ALLOWED_PAYEES` pins the addresses a payment may be signed
  to (comma-separated); any other payee is refused. Unset, nothing changes.
- Never paste the key into a chat, a committed file, or a shell command — a
  command line is readable by other processes. Put it in the MCP client's `env`
  block only.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `command not found: scalpmcp` | `$(go env GOPATH)/bin` is not on `PATH`. Use the absolute path in the config. |
| The container exits immediately | It was started without `-i`, so it got no stdin and read EOF. |
| `options_research`, `municipal_income`, `crypto_research` or `crypto_yields` returns 410 (withdrawn) | Withdrawn in 0.1.10. Upgrade the image or binary; nothing was charged. |
| Client reports a parse error or drops the connection | Something is writing to stdout. This server writes only JSON-RPC there and all diagnostics to stderr, so suspect a wrapper script. |
| A paid tool returns `"paid": false` with a price | Expected with no key. Not an error. |
| `EVM_BASE_PRIVATE_KEY is set but unusable` | The key is not a 32-byte hex value. It fails fast on purpose rather than silently falling back to preview mode. |

## Notes for the agent

- Tools requiring coordinates validate them locally, so a bad latitude returns an
  error rather than spending money.
- Every result carries the service's own disclaimer and source attribution.
  Present them when relaying results.
- `wash_sale_check` takes the user's own trades as an argument. Pass them only
  when the user gave them for this purpose, relay the `statement` and the
  disclaimer verbatim, and never present the result as tax advice.
