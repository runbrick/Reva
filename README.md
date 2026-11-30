# Reva

A local, account-free API client. Written in Go with [Viva](https://github.com/vivaui/viva):
no WebView, no Electron, a single native binary (about 5 MB stripped on Windows).

## Build and run

```sh
go run ./cmd/reva                                    # development
go build -ldflags="-s -w" -o bin/reva ./cmd/reva     # release binary
go tool viva build                                   # packaged app (see `go tool viva help build`)
```

Data lives in `<user config dir>/Reva` (`%AppData%\Reva` on Windows,
`~/Library/Application Support/Reva` on macOS). Set `REVA_HOME` to use another
directory. Every file is indented JSON, so the directory can be kept in Git:

```
settings.json
history.json
collections/<id>.json
environments/<id>.json
```

For data created before the naming correction, copy the existing data directory
to the new location or set `REVA_HOME` to its current location. This rename does
not move existing user data. Backups now use `.revabak` and the
`reva-backup-v1` envelope; backups from earlier builds must be re-exported from
their local data with this build.

## Collection workbench

Use the collection picker in the top bar to focus the **APIs** sidebar on one
collection. The sidebar filter searches that collection. Global search can
still open requests in any collection. Opening a saved request brings its
collection into view. Switching collections keeps open tabs and their drafts.

On first desktop launch with no collections, Reva creates one collection in
the current app language. If you later delete every collection, the sidebar
offers **New collection** and **Import**.

## Collection environments

Open **Collection settings > Collection environments** to choose which
environments appear in that collection's picker and runner. Create shared
environments on the main **Environments** page and reuse them in any collection.
Collection-only environments are edited in collection settings and included in
native collection exports, including their variable values. Shared environments
are referenced by ID; their values are not included in collection exports.

Each collection remembers its own selection in the top bar, including **No
environment**. Saving a list that hides the active environment clears that
selection. Requests outside a collection keep a separate shared selection.
Existing collections keep their previous global selection until their list or
active environment is first changed. New collections start with no active
environment and show all shared environments until the list is customized.

## Cookie sessions

In request settings, enable **Use temporary cookie sessions** to carry server
cookies between manual sends in the same collection and environment. Use
**Clear manual cookie sessions** to empty them; disabling the option also
clears them. Manual sessions
stay in memory and are separate from collection runs.

In the desktop **Run collection** dialog, check **Use cookie session for this
run** to carry cookies between requests. In the CLI, use `--cookie-session`.
The option defaults to off. With cookies enabled, each run gets a fresh,
private session, or a fresh session per data row. Reva discards each session
after use. Explicit `Cookie` headers take precedence over automatic cookies.

## Response tools

Open **Response tools** after a manual HTTP send. Choose **Set as baseline**,
then send another request and select **Compare with baseline**. The baseline
stays in memory for the current app session and works across request tabs.
The comparison shows the two HTTP status codes and JSON changes by field path.
Object key order is ignored and arrays are compared by position. To skip a field
and its descendants, enter one JSON Pointer per line, such as `/timestamp` or
`/data/requestId`.

In **JSON fields**, select a field to add an existence check, an equality check
for a scalar value, or a capture rule. Reva adds editable code to the request's
response test script. Equality checks store the selected value in the script.
These field actions use complete JSON responses up to 512 KiB.

Save the request with the capture rule and reference its variable, for example
`{{orderId}}`, in a later request in the same collection. The desktop runner and
`reva-run` make captures from successful steps available for the rest of that
run, with precedence over environment and collection values. A missing capture
fails its generated test. Enable **Stop on failure** if later requests depend on
the value. The collection retains the rule and the captured value stays in run
memory.

The response footer also lets you save one response example per saved HTTP
request, reopen it offline, or delete it. Use **Export WireMock** to review and
save a static mapping from a current response or saved example. Examples use
local plaintext files and the response body is opt-in. See
[Saved response examples and WireMock export](docs/research/response-examples.md)
for body limits, matching behavior, and manual backup instructions.

## GraphQL schema

In a GraphQL request's **Body** tab, choose **Load schema** to browse and
filter Query, Mutation, and Subscription fields and their return types. See
[Browse GraphQL root fields](docs/research/graphql-schema.md) for how the
request uses the current endpoint, variables, and authentication.

## Server-sent events

In the **APIs** sidebar, choose **Add collection item (+) > New SSE request**.
Reva starts with a `GET` request and an `Accept: text/event-stream` header.
Enter an endpoint URL and send the request to see incoming events in **SSE
events**. Use **Disconnect** to end the stream.

## gRPC and SOAP

In the **APIs** sidebar, open **Add collection item (+)** to create a gRPC
or SOAP request. Both request types can be saved in a collection.

- **gRPC** supports unary HTTP/2 calls. Enter the full RPC URL, for example
  `http://localhost:50051/example.Echo/Send`, and paste the serialized
  Protobuf message as hexadecimal bytes. Reva displays the response bytes,
  gRPC status and elapsed time. Messages are limited to 1 MiB. Streaming,
  compression, schema-based editing, server reflection, and the HTTP collection
  runner are not supported for gRPC requests.
- **SOAP** uses HTTP POST with an editable XML envelope. Choose **New SOAP
  Request** for SOAP 1.1 or **New SOAP 1.2 Request** for SOAP 1.2. In the
  **Body** tab, enter the optional SOAP action. The standard HTTP workbench
  displays the response. WSDL import is not supported.

## Headless collection CLI

Run an existing native collection without opening a window:

```sh
go run ./cmd/reva-run --data-dir ./reva-data --collection 0123456789abcdef
go run ./cmd/reva-run --collection 0123456789abcdef --environment fedcba9876543210 --stop-on-failure
go build -o bin/reva-run ./cmd/reva-run
```

For automation, use the built `bin/reva-run` (`bin/reva-run.exe` on Windows):
`go run` wraps nonzero program exits and may add its own `exit status` diagnostic.
Use `-h` or `--help` for usage in Chinese followed by English; help succeeds
without reading data or selecting a language from saved settings.

`--collection ID` is required and selects `collections/<ID>.json`; IDs are the
native stored IDs, not display names or input file paths. `--data-dir` overrides
`REVA_HOME`, then the normal user config directory/Reva location. The directory
must already exist. Only `settings.json`, the selected collection, and an
explicitly selected shared `environments/<ID>.json` are read. `--environment`
looks first for that ID in the collection's own environments, then in the shared
directory. **No environment is used by default**, regardless of the GUI's
picker settings. Explicit environment rows override collection variables;
disabled rows fall back to enabled collection values. Use `--folder ID` to run
one folder in saved order and `--data-file PATH` to repeat the selected scope
for each CSV or JSON row. The desktop runner also supports both options. See
[Native runner workflows](docs/research/runner-workflows.md) for limits and
variable precedence.

The CLI creates no data directories and saves no settings, collection,
environment, or history files, on success, error, or cancellation. An absent
`settings.json` uses the model's safe defaults (60-second request timeout,
redirects enabled, TLS verification enabled). A present malformed/unreadable
settings file aborts; it never silently falls back. Selected files must use
native schema version 1, with exact known field names and types; duplicate
JSON keys, missing required fields, duplicate item IDs, inconsistent item trees,
invalid transport toggles/timeouts, and future schema versions are rejected
before scripts or HTTP run. Limits are 32 MiB of UTF-8 JSON per file, 1,024 JSON
container levels, 256 item levels, 10,000 tree nodes, and 100,000 variable/table/form
rows per collection (or environment). Unselected files and history are ignored.

Execution uses the shared collection runner: serial depth-first native order,
inherited collection/folder auth, request options over saved settings, pre-request
scripts, one variable expansion, HTTP, then response tests. Default behavior
continues after failures; `--stop-on-failure` marks subsequent requests skipped.
HTTP 4xx/5xx alone do not fail a run; assert the desired status in a response
test. Ordinary script variable edits are local to one request. Explicit response
capture rules can pass values to later requests. Pre-script failure prevents
sending. The existing bounded ES5
script sandbox is used; a running script may take up to its two-second limit
to observe cancellation. Enabled binary/multipart upload references can read
local files and send them, as in the GUI. This command runs trusted native
collections; it is not an import preview or a filesystem/network sandbox.

After a run, stdout contains a report, including failures and partial
cancellation. The default is one compact JSON object plus a newline. Use
`--report-format junit` to generate JUnit XML for CI. Input/load errors produce
no report. Help prints usage text. Stderr uses fixed diagnostic codes. Example
JSON for an empty collection (the measured `durationNs` varies):

```json
{"version":1,"outcome":"passed","durationNs":1200,"counts":{"total":0,"passed":0,"failed":0,"cancelled":0,"skipped":0},"assertions":{"passed":0,"failed":0},"requests":[]}
```

Report version 1 is independent of the native data schema. Reports contain only
fixed outcome/stage/diagnostic codes, one-based request ordinals, sender-invoked
flags, optional HTTP status codes, nonnegative nanosecond timings, request counts,
and assertion pass/fail counts. Data runs also report iteration counts and
ordinals. Reports omit all entity IDs/names, URLs, methods,
headers, bodies, credentials, variables, script sources/logs, assertion names,
and arbitrary error messages. Locate a reported ordinal using the collection's
depth-first request order. Counts/order, HTTP status, timings, and execution
outcomes are intentionally visible; there is no raw/debug report flag.

| Exit code | Meaning |
| --- | --- |
| `0` | All requests passed (including an empty collection), or help |
| `1` | Transport/auth/script/assertion/unsupported-request failure, or report write failure |
| `2` | Invalid arguments, unavailable data directory, or invalid/missing selected data |
| `130` | Parent context cancelled, including Ctrl+C or SIGTERM where supported |

Cancellation prevents subsequent sends and includes skipped request positions
in the report. A per-request timeout is a run failure (`1`); it does not cancel
the parent run. If stdout cannot be written, the report may be incomplete and
the exit code is `1` with `reva-run: output_failed` on stderr.

## Collection share templates

Open a collection's **Settings > Overview > Export share template** to
preview and save a Reva share template, Postman Collection v2.1, Hurl HTTP
template, or k6 single-flow script. Templates replace stored URLs and values
with input variables, omit credentials and local file paths, and list skipped
requests and fields. Review collection and field names before sharing. See
[Collection share templates](docs/research/share-exports.md) for format limits.

## Layout

```
cmd/reva/              main: builds the services and opens the window
internal/model/        plain data types (Request, Response, Collection, Environment, ...)
internal/storage/      data directory, atomic JSON read/write, IDs
internal/vars/         {{variable}} substitution
internal/service/      service interfaces (the contract between UI and back end)
  fake/                in-memory services for tests
  request/             HTTP sending                       (PR: svc-http)
  store/               history, collections, envs, settings on disk (PR: svc-storage)
internal/importer/     bounded collection/environment, HAR and curl import
internal/script/       pre-request / test JavaScript      (PR: scripts)
internal/i18n/         every user-visible string, zh + en, one file per feature
internal/gui/          Viva UI: app.go is the shell, one file per feature
  themes/              light and dark palettes and shared metrics
```

The UI depends only on the interfaces in `internal/service`; Viva is pure Go, so
the UI calls Go methods directly and types are checked by the compiler. Network
calls run in a `ui.Effect` off the UI thread and can be cancelled.

## Appearance

Choose **Light**, **Dark**, or **Follow system** in **Settings > Appearance**.
The workbench uses a compact navigation rail and shows request and environment
details on wider windows. The theme applies immediately and is saved without
closing open tabs. Settings saved with an older layout use the current workbench
and keep their light, dark, or system preference.

## Toolbox

Open **Toolbox** from the left rail. The collapsible groups contain Base64,
URL, JWT, JSON string escaping, Unicode escapes, hashes, HMAC, AES-GCM, JSON,
XML, Hex, image preview, colors, timestamps, UUIDs, regular expressions, and
QR code generation.
Each tool retains its own draft while Reva is open. Input, keys, and results
are processed locally and are not saved. Click **Copy result** to put text on
the clipboard, or **Clear** to remove the current draft and result.

JWT inspection does not verify signatures. AES-GCM uses a hex key and emits
Base64 containing the random nonce, ciphertext, and authentication tag. Regex
uses Go's RE2 syntax and reports UTF-8 byte offsets. XML validates and displays
the original text without loading external resources. Image preview accepts
local PNG, JPEG and GIF files, Base64, and image data URLs; it never fetches URLs.

## HTTP authentication

Collections and folders can store shared Bearer, Basic, or API-key credentials.
Requests explicitly set to inherit use their nearest configured folder, then
the collection; folder **None** stops inheritance. Existing requests with empty
auth or **None** continue to send without generated authentication. Enabled
explicit headers, including empty values, take precedence over generated auth.
Cross-origin redirects strip Authorization and the configured API-key header
for the remainder of that send; query API keys are applied only to the initial URL.

Postman v2 imports retain collection/folder auth and request inheritance.
These fields are additive within native schema version 1; older binaries cannot
preserve their semantics. Native exports include configured shared credentials.
Secure input masking is presentation, not a credential vault. History keeps
unexpanded variable placeholders. OAuth2 lifecycle and WebSocket Auth (manual
headers remain available) are deferred.

## Import and migration

In the **APIs** sidebar, open **Add collection item (+) > Import**. Paste content
or open a `.json`, `.har`, or other text file, then choose **Review import**.
Review the detected format, destination, request/folder/variable counts,
and compatibility notices before **Confirm import**. Every notice requires an
explicit acknowledgement. Nothing is saved or opened during review. Errors keep
the input available; save failures preserve the review for retry.

Supported inputs create one new entity, without replacing existing data:

- Swagger 2.0 and OpenAPI 3.0/3.1 **JSON**, through **Swagger** (file/paste),
  **Swagger URL**, or automatic format detection. URL import accepts a directly
  accessible HTTP(S) JSON document, rather than a Swagger UI HTML page. Only
  clicking **Review import** fetches it, with cancellation, a 30-second timeout,
  a 32 MiB response limit, and at most nine followed redirects. Confirmation
  saves the reviewed result without another fetch. Relative OpenAPI servers
  resolve against the final document URL after redirects.
  Operations become request templates, grouped by their first tag. Summary,
  operation ID, method/path, simple path/query/header parameters, examples and
  defaults, JSON/text bodies and supported text forms are converted. Query objects
  using `form` style with `explode: true` become individual query rows; nested
  objects and custom object serialization remain unsupported. Local JSON
  Pointer references are resolved; external references are never fetched.
  Basic, Bearer and header/query API-key security become configurable auth with
  credential placeholders; explicit empty operation security disables auth.
  Path parameters become collection variables. Optional parameters without
  examples/defaults start disabled. **Add basePath** and **Add host** independently
  include the base path and scheme/host (OpenAPI uses the selected server URL);
  both initially start off in the dialog. Other formats retain their URLs.
  Multiple servers, media types, examples or security alternatives produce a
  selection notice: the first array entry is used; maps use sorted key order,
  and request-body media types prefer `application/json`. An empty selected server
  URL keeps paths relative (URL imports resolve against the document origin) and
  warns; another environment is never chosen automatically. Full URLs, base URL
  variables and host:port addresses in vendor path fields are retained verbatim
  with a review notice, without prepending a server. JSON examples stored as text
  are decoded when the schema is not a string; empty JSON-body placeholders with
  empty schemas become no body. Multipart binary fields are retained as disabled
  file references: import never opens them; reselect and enable before sending.
  `oneOf`/`anyOf` use the first branch with a notice. Missing local request-body
  schema definitions use `null` placeholders with a notice; the operation is kept
  for editing. Generated templates
  always require acknowledgement: review values, path variables and credentials
  before sending. Responses, documentation, schema constraints, callbacks and
  extensions are omitted. Unsupported auth, combined security requirements,
  cookie/custom-serialized parameters, binary bodies outside supported multipart
  file references, form encodings, `allOf` without explicit examples, recursive
  refs, external refs and missing parameter or requestBody object references block import.
  YAML is not supported. Generated output and reference expansion
  are bounded as well as the source document.
- Reva schema-v1 collection and standalone environment JSON. Current fields,
  shared auth, request options, disabled rows, descriptions, and empty folders
  are retained. Native scripts are retained but never executed by import.
  Unknown native fields and future versions are rejected to avoid silent loss.
- Postman Collection v2.0/v2.1 JSON and single Postman environment exports.
  Nested requests/folders, repeated rows, variables, Bearer/Basic/API-key auth,
  inheritance and explicit no-auth barriers are preserved. Supported bodies are
  raw/JSON, URL-encoded, multipart text/file references, and binary file references.
  GraphQL bodies and OAuth1/OAuth2/Digest/AWS/NTLM or unknown auth block import.
  Postman scripts, saved responses/examples, and unsupported metadata are omitted
  with notices. Dynamic/vault and request-local path variables remain literal
  and need attention before sending. Only values present in an export can be
  imported; secret fields do not gain vault protection.
- HAR 1.2 request extraction into a new collection. Requests retain order,
  repeated headers/query rows and supported textual, URL-encoded or multipart
  text bodies. Captured explicit auth/Cookie headers remain headers; auth is not
  inferred. Responses, timings and pages are omitted, not restored as history.
  Cookie lists without a Cookie header warn. Missing file payloads, encoded or
  binary bodies, and conflicting body representations block import.
- A single supported curl command opens a new unsaved request after confirmation.
  TLS, redirect and compression flags that are not applied generate notices.
  Commands are never executed. Local upload paths remain references: import
  never reads them, and files must be checked/reselected before sending.

For **Apifox**, use **Settings > Export data > Postman**. For **ApiPost**, use
**Project settings > Export project > Postman 2.1** (or copy one request as curl).
Import the resulting Postman file; Swagger/OpenAPI JSON exports can also use the
Swagger entry. Proprietary Apifox/ApiPost project exports are
unsupported. This is a compatibility route, not a lossless migration or vendor
version certification. Inspect all notices and review requests before sending.

File and pasted input share a **32 MiB** UTF-8 limit. One JSON object is accepted;
invalid JSON, duplicate object keys and ambiguous formats are rejected. Limits
are 256 nested item levels, 10,000 aggregate tree nodes/requests, 100,000 aggregate
key/value/form rows, and a defensive 1,024 JSON-container nesting cap. Split
larger exports. JSON/BOM whitespace is supported; Insomnia, YAML,
bulk dumps and backup restore are outside this importer. Encrypted backup/sync
restore remains a separate feature.

Imported collections and environments get fresh IDs. Environments are saved
without automatic activation; existing drafts and preferences remain unchanged.
Imported credentials remain configured credentials in local JSON, not a vault.
Import does not resolve Reva variables, send imported requests, or execute scripts.
Only the explicitly selected Swagger URL flow fetches a schema; file/paste parsing
stays offline. Native scripts may execute later through the normal explicit send flow.

Choose **Existing collection** to append imported requests in a separate folder,
preserving existing items and the imported auth scope. Imported variables are
shared with the destination; conflicting variable values block append and can
instead be imported as a new project. Import native collections that contain
collection-only environments as a new project to preserve those environments.

## Checks

```sh
gofmt -l . && go vet ./... && go tool viva vet ./... && go test ./... -count=1
```

## Packaging

Use Go 1.26 and the project-pinned `go tool viva` (Viva 0.6.7). Application
identity, version, icon, output directory, and minimum macOS version are in
[`viva.toml`](viva.toml); update `[app] version` for a release.
[`assets/icon.svg`](assets/icon.svg) depicts a stylized blue R inside a rounded
tile; its 1024 x 1024 PNG rendition (`assets/icon.png`) supplies all platforms'
icons. No additional Go dependencies or icon/resource compiler are needed.

Run the following from the repository root on the corresponding host:

| Host | Release command | Outputs |
| --- | --- | --- |
| Windows | `./scripts/build.ps1 -Arch amd64` in PowerShell | `dist/windows-amd64/reva-<version>-windows-amd64-setup.exe` (installer), `reva.exe`, and a portable ZIP |
| macOS | `sh ./scripts/build.sh` | `dist/darwin-<host-arch>/reva`, `Reva.app`, a DMG, and an app ZIP for updates |

Windows packaging requires NSIS (`makensis`). Install it with
`winget install --id NSIS.NSIS --exact`, then run the Windows build command.
If NSIS is unpacked elsewhere, set `NSIS_HOME` to its `Bin` directory.
The installer installs for the current user without administrator access and
provides Start Menu shortcuts and an uninstaller. User data in `%AppData%\Reva`
is stored separately from the program.

Both scripts accept `arm64` or `amd64` (on macOS, for example,
`sh ./scripts/build.sh amd64`). macOS requires Xcode command-line tools
(`xcode-select --install`) for Viva's Objective-C Metal bridge. **Cross-building
macOS from Windows does not work:** Viva explicitly requires a macOS host for
both `build --target darwin` and `package --target darwin`. A Mac can build
either macOS architecture with its Apple toolchain; CI builds its runner's
native architecture, and Windows CI builds amd64.

Viva release builds use `-trimpath`, `-s -w`, and an empty build ID. Windows
builds also use the GUI subsystem and embed the PNG as an icon plus name,
publisher, and version resources in the executable. The Windows script keeps
`reva-stripped.exe` as a bare stripped baseline and packages the resource-bearing
`reva.exe` into an NSIS installer and a portable ZIP. The macOS package contains
`Info.plist`, an `.icns` generated from the PNG, and the executable; its DMG includes an
Applications shortcut for drag-to-install. These commands are equivalent to
the main packaging steps (replace the architecture as needed):

```powershell
# Windows host
go tool viva build --target windows --arch amd64 -o dist/reva.exe
go tool viva package --target windows --arch amd64 --format nsis,zip --no-sign --program dist/reva.exe -o dist
```

```sh
# macOS host
go tool viva build --target darwin --arch arm64 -o dist/reva
go tool viva package --target darwin --arch arm64 --format app,dmg,zip --no-sign --program dist/reva -o dist/Reva.app
```

The scripts and CI create unsigned artifacts. Distribution signing is separate:
Viva supports Windows certificates and Apple signing/notarization credentials
(see `go tool viva help package`); omit `--no-sign` when using those credentials.
Downloaded unsigned apps may be blocked by macOS Gatekeeper or flagged by
Windows SmartScreen. The portable Windows ZIP remains available without running
an installer.

On every push and pull request, [CI](.github/workflows/ci.yml) runs Go 1.26 on
`windows-latest` and `macos-latest`: formatting, Go vet, Viva vet, all tests,
the stripped release build, and packaging. CI disables Git's automatic CRLF
conversion before checkout so `gofmt` sees LF on both hosts. Each build script
prints artifact sizes without enforcing a size limit; the macOS script also
reports the sum of all files in `Reva.app`.
CI installs NSIS on Windows and uploads the installer, ZIP, or DMG as workflow
artifacts.

To publish a release, set `[app] version` in `viva.toml` and the matching
`internal/update/update.go` `Current` constant, then push a matching `vX.Y.Z`
tag. The [Release workflow](.github/workflows/release.yml) verifies the tag,
runs the full test suite on Windows and macOS, packages their native artifacts,
and publishes the Windows amd64 installer and ZIP, macOS amd64 and arm64 DMGs
and app ZIPs, and `SHA256SUMS` to GitHub Releases. A release already published
under that tag is never overwritten.

In **Settings > About**, click **Check for updates**, then **Download update**
and confirm **Install and restart**. Reva checks the official GitHub release
asset's byte length and SHA-256 digest before handing it to a helper. The helper
waits for Reva to exit, runs the per-user installer or replaces the portable
Windows executable or writable macOS app bundle, and reopens Reva. After a
successful Windows update, Reva asks Explorer to refresh cached shortcut icons
without changing the shortcuts. If replacement or launch fails, Reva attempts
to restore the previous program. Saved data is
separate; save unsaved edits before confirming. The download page remains
available for manual updates, including missing packages or digests, read-only
locations, and macOS apps running directly from a disk image.

Measured on Windows/amd64 with Go 1.26.3 and Viva 0.6.0 using
`./scripts/build.ps1` on this branch:

| Artifact | Bytes | Decimal MB |
| --- | ---: | ---: |
| Stripped `cmd/reva`, before app resources (`reva-stripped.exe`) | 14,998,016 | 15.00 |
| Packaged Windows executable, with icon and version resources (`reva.exe`) | 15,032,320 | 15.03 |
| Portable Windows package (`reva-0.2.0-windows-amd64.zip`) | 6,369,720 | 6.37 |

The Windows app resources add 34,304 bytes. Sizes change as features are added;
rerun the scripts for current measurements. macOS packaging is configured for
its native CI runner and has not been executed on this Windows development
host.
