# 混合方向表单布局器 · Mixed-Direction (LTR/RTL) Form Layout

A bidirectional form layout engine. Labels, inputs, required markers and error
messages follow the document direction, while English emails, codes and
numbers stay pinned to LTR. A Go local service serves the UI and the matching
business-number data used for replay.

## Run

```bash
go run ./cmd/server -addr :8080 -web web
# open http://localhost:8080
```

The page defaults to RTL (`<html dir="rtl">`). Use the **LTR / RTL** buttons to
switch document direction and **Exit preview** to restore the original
direction and the previously focused field.

## Tests

```bash
# Pure Go logic (diff + tab order)
go test ./...

# Browser-level behavior via jsdom (no real browser needed)
npm install        # if the local proxy is down: npm install --proxy=null --https-proxy=null
bash test/run.sh
```

`test/run.sh` builds the server, picks a free port, and runs 32 assertions
covering direction switching, focus restoration, value retention, LTR pinning,
stable tab order, error positioning and diff coordinates.

## Requirements map

- **Direction-aware layout** — `web/css/app.css` uses logical properties
  (`inline-*`, `block-*`, logical radii) and a two-column grid that mirrors
  automatically under `dir=rtl`; labels, required markers and errors reorder
  with the document.
- **LTR-pinned values** — fields with `ltrHint` (email, order/postal codes)
  get `.ltr-pin` (`direction:ltr; unicode-bidi:isolate`) so email, code and
  numbers always render LTR, even inside an RTL page.
- **Stable logical Tab order** — `internal/layout/order.go` derives tab order
  from schema order; the renderer assigns explicit `tabIndex` 1..N, unchanged
  by direction switches.
- **Error positioning** — validation returns field-keyed errors; the client
  focuses the first error in logical (schema) order and scrolls it into view.
- **No input squeeze** — the control column is `minmax(0, 1fr)`; labels use
  `overflow-wrap: anywhere` and errors wrap inside the control column, so long
  labels or long error text can never push or shrink the input.
- **Value retention** — edited values are cached per business number
  (`editsByRecord` in `web/js/app.js`) and survive direction changes, language
  switches and record round-trips; server snapshots seed replay data.
- **Preview exit** — `exitPreview()` restores the base direction and re-focuses
  the field that was focused before the preview.
- **Go local service for replay** — `cmd/server` + `internal/server` serve the
  static UI and JSON APIs keyed by the same business numbers, including a
  prefilled snapshot (`internal/store/seed.go`).
- **Diff with source + todo coordinates** — `GET /api/diff?from=...&to=...`
  (`internal/layout/diff.go`) returns added/removed/changed/unchanged entries,
  each carrying `source` (contributing record) and `coord` (`field#ordinal`).
  The side panel renders both and clicking an entry focuses that field.

## HTTP API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/records` | list business numbers |
| GET | `/api/records/{businessNo}` | schema, tab order and replay snapshot |
| PUT | `/api/records/{businessNo}/snapshot` | save values/errors |
| POST | `/api/records/{businessNo}/validate` | required + email validation |
| GET | `/api/diff?from=&to=` | schema diff with source and todo coords |

## Layout

```
cmd/server/main.go        entrypoint
internal/store/           schemas, snapshots, seed data
internal/layout/          tab order + diff engine (unit-tested)
internal/server/          HTTP handlers and static file serving
web/index.html            shell
web/css/app.css           bidi grid, LTR pinning, error/diff styles
web/js/app.js             rendering, direction/focus state, API client
test/browser_harness.mjs  jsdom end-to-end assertions
```
