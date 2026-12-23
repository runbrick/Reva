# Offline Orders quick start

English | [简体中文](README.zh-CN.md)

This optional example uses synthetic orders. Create returns HTTP 201 with
`{"id":"42"}`; Read returns HTTP 200 with `{"id":"42","count":2}`. The first CSV
row deliberately expects 3. Run the commands from the repository root with the
Go toolchain and project dependencies already available. The example requests
use only IPv4 loopback. For a fully offline desktop session, disconnect from
external networks before launch because the desktop can check for updates.

## 1. Copy the example and start the Mock

In terminal A, make a fresh temporary copy. Keep the printed directory for
terminal B and cleanup. The collection ID is `orders`, with request IDs
`orders-create` and `orders-read`. The Mock ID is `orders-mock`. These files
can coexist with collections of the same name or ID in your everyday workspace.

**PowerShell**

```powershell
$demo = Join-Path ([IO.Path]::GetTempPath()) ("reva-orders-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $demo -ErrorAction Stop | Out-Null
Copy-Item -LiteralPath examples/orders/reva-data -Destination $demo -Recurse -ErrorAction Stop
Copy-Item -LiteralPath examples/orders/rows.csv -Destination $demo -ErrorAction Stop
$demo
go build -o "$demo/reva-mock.exe" ./cmd/reva-mock
go build -o "$demo/reva-run.exe" ./cmd/reva-run
& "$demo/reva-mock.exe" --data-dir "$demo/reva-data" --server orders-mock
```

**macOS or Linux**

```sh
demo=$(mktemp -d "${TMPDIR:-/tmp}/reva-orders.XXXXXXXX")
cp -R examples/orders/reva-data "$demo/"
cp examples/orders/rows.csv "$demo/"
printf '%s\n' "$demo"
go build -o "$demo/reva-mock" ./cmd/reva-mock
go build -o "$demo/reva-run" ./cmd/reva-run
"$demo/reva-mock" --data-dir "$demo/reva-data" --server orders-mock
```

Wait for `serving ... on http://127.0.0.1:18080`. If the port is occupied,
restart the same command with `--port 18081` (or `--port 0` for an assigned
port), then change only `baseUrl` in the temporary
`reva-data/collections/orders.json` to the printed URL. Do this before opening
the desktop or close the demo window before editing the file. If your shell
sets `REVA_MOCK_API_KEY`, clear it in the demo terminal before starting the
Mock. The sample sends requests without an API key.

## 2. Run and locate the failure

In terminal B, assign `$demo` (PowerShell) or `demo` (shell) to the printed
absolute path. Run the CLI command for your platform.

```powershell
& "$demo/reva-run.exe" --data-dir "$demo/reva-data" --collection orders --data-file "$demo/rows.csv"
```

```sh
"$demo/reva-run" --data-dir "$demo/reva-data" --collection orders --data-file "$demo/rows.csv"
```

The CLI exits 1 and the report has 3 passing assertions and 1 failing assertion.
Find request ordinal 2, iteration 1. Its HTTP status is 200 and its
`assertion_failed` code identifies the failed test. The report stage is
`complete` because the assertion ran to completion. Ordinal 4 is the same Read
request in iteration 2, which passes. Add `--stop-on-failure` to repeat with one
pass, one failure and two skips. The original positions stay in the report.

For the desktop, start Reva from a terminal with its data directory scoped to
this copy. In PowerShell, run these three lines in a child `powershell -NoProfile`
session and exit that shell afterward. In the shell below, the override applies
to this command.

```powershell
$demo = 'PASTE THE PRINTED ABSOLUTE PATH HERE'
$env:REVA_HOME = Join-Path $demo 'reva-data'
go run ./cmd/reva
```

```sh
REVA_HOME="$demo/reva-data" go run ./cmd/reva
```

Open **Orders (sample data)** in **Collections**, then **Run collection**. Use
the whole collection with **No environment**, choose the temporary `rows.csv`,
clear **Stop on failure**, and click **Start run**. In the result table, check
iteration 1, request 2, and compare it with iteration 2, request 4. If your
build has **Failures only**, use it to locate the first Read result while
retaining its iteration and ordinal. On a row where the first response is no
longer available, use the recorded status and assertion result. Repeat with
**Stop on failure** enabled to compare skipped positions with the CLI.

The collection already includes these tests. Create captures the response ID
for the next request in the same iteration.

```js
pm.test("Capture order ID", () => {
  pm.expect(pm.response.captureJSON("/id", "orderId")).to.equal(true)
})
```

Read compares the Mock count with the current CSV row.

```js
pm.test("Order count", () => {
  const expected = Number(pm.iterationData.get("expectedCount"))
  pm.expect(pm.response.json().count).to.equal(expected)
})
```

## 3. Fix, stop, and remove

In the temporary `rows.csv`, change the first data value from 3 to 2, then
rerun. Expect four passing assertions, no skips, and CLI exit 0. Leave the
repository CSV as supplied so the original failure remains reproducible.
Label any release screenshots **Sample data** and show the failure before the
corrected result.

Press **Ctrl+C** in terminal A to stop the Mock and release its port. Close the
demo Reva window if open, then delete the exact temporary directory printed in
step 1. It contains this run's example files, binaries, and any desktop files
created during the demo. Keep your regular Reva workspace and the repository
fixtures for future use.
