# 20261205

Repository initialized for 20261205.

# Multilingual Address Format Editor

A region-aware address editor that switches field order, required fields,
postal-code rules, and RTL labels per target region, with a local sample
preview and a deterministic Go data simulator.

## Run

```bash
go run ./cmd/server            # serves on :8080 (override with -addr)
# open http://localhost:8080
```

The web client is embedded into the Go binary (`internal/httpx/web`), so the
single built binary serves both the API and the static assets.

## Test

```bash
go test ./...                  # Go unit + HTTP tests
npm test                       # Node tests for the pure browser modules
```

## Architecture

- `internal/region` — the single source of truth: field order, required flags,
  localized labels/placeholders, RTL direction, postal regex, preview layout
  for 8 regions (US, CN, JP, DE, SA, AE, IL, IN).
- `internal/simulator` — reproducible sample generator. Output is fully
  determined by `(region, seed)` and carries a SHA-256 checksum for
  re-checking; generation honors `context.Context`, so each request is
  independently cancelable. Fields with no source data stay empty — no
  fabricated defaults.
- `internal/httpx` — HTTP API, memoized postal validation, and the embedded
  client. `GET /api/regions`, `GET /api/sample?region=&seed=`,
  `POST /api/validate`.
- `internal/httpx/web/js` — vanilla ES modules:
  - `switch.js` — region-switch transactions (pending → confirm/cancel),
    recoverable holding area, exact snapshot restore.
  - `postal.js` — memoized regex validation mirrored from the Go validator.
  - `preview.js` — line-based local preview with affected-line recomputation.
  - `sim-client.js` — `AbortController`-based cancelable requests and the
    data-source dependency ledger.
  - `store.js`, `app.js` — state and DOM rendering.

## Requirements coverage

- **Region switching** changes field order, required markers, postal rule, and
  RTL labels/direction (`<html dir>` and per-input `dir`).
- **No silent data loss.** A switch opens a pending banner; incompatible fields
  move to the recoverable area on confirm and are restored verbatim on cancel.
  Submission is blocked while a switch is pending.
- **Recoverable fields.** Held values can be restored when the layout supports
  the key again, or explicitly discarded.
- **Selective recomputation.** Postal regexes are memoized; preview lines only
  recompute for lines touched by the changed field; reordering reuses keyed
  input nodes so values, cursor, and direction survive.
- **Independent cancellation.** Every sample request has its own
  `AbortController`; removing the simulator source aborts in-flight work and
  marks dependent records as missing-dependency rather than inventing data.
- **Immutable confirmed addresses.** Saved entries are frozen and appended;
  later edits, switches, or samples never overwrite them.
- **No fake defaults.** Missing required fields are reported as validation
  errors; empty source records stay empty until dependencies are restored.
