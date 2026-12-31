<div align="center">
  <p>English | <a href="README.zh-CN.md">简体中文</a></p>

  <p>
    <img src="assets/icon.png" width="96" alt="Reva" />
  </p>
  <h1>Reva</h1>
  <p><sub>A local, account-free desktop API client written in Go with Viva.</sub></p>
</div>

Reva is a desktop API client. HTTP, GraphQL, WebSocket, Server-Sent Events,
unary gRPC, SOAP, scripts, collection runners, mock servers, load testing,
and local developer tools share one native window — no Electron,
no embedded WebView, and no account required.

Everything is stored locally as indented JSON in `<user config dir>/Reva` (or
`REVA_HOME`), so collections and environments can live directly in Git.

## Why Reva?

<table>
  <tr>
    <td width="50%" valign="top">
      <p><strong>Native and local-first.</strong> Written in pure Go on
      <a href="https://github.com/vivaui/viva">Viva</a> (Metal, Direct3D and Vulkan)
      with no Electron runtime and no WebView. Collections, environments and
      settings stay in readable local JSON files — no sign-in, no cloud lock-in.</p>
    </td>
    <td width="50%" valign="top">
      <p><strong>Every protocol in one workbench.</strong> Send HTTP/REST,
      GraphQL (with schema browsing), WebSocket, SSE, unary gRPC and SOAP 1.1/1.2
      requests side by side in tabs, with inherited auth, cookie sessions, mTLS
      client certificates and <code>{{variable}}</code> expansion.</p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <p><strong>Desktop and CI automation.</strong> Run collections,
      mock servers and distributed load tests
      from the window or headlessly via <code>reva-run</code>,
      <code>reva-mock</code> and
      <code>reva-load</code> with JSON, CSV, JTL, HTML and JUnit XML reports.</p>
    </td>
    <td width="50%" valign="top">
      <p><strong>Clean imports, safe sharing.</strong> Review Swagger/OpenAPI
      JSON, Postman v2.0/v2.1, HAR 1.2, curl and Reva native JSON with explicit
      compatibility notices before saving; export sanitized share templates
      (Reva, Postman, Hurl, k6) or WireMock mappings.</p>
    </td>
  </tr>
</table>

**Keyboard first.** Send requests, save edits, jump across collections and
manage tabs with standard shortcuts. **AI-ready over MCP:** `reva-mcp` exposes
collections, environments and request execution to AI coding
clients over STDIO JSON-RPC 2.0 with zero third-party dependencies. **Honest
about limits:** importers, gRPC, SOAP and the headless runners document their
boundaries explicitly and reject unsupported shapes instead of silently dropping
data. **Nothing phones home:** no accounts and no analytics; update checks
contact GitHub Releases only and can be disabled in Settings.

## Install

Download the package for your platform from the
[releases page](https://github.com/runbrick/Reva/releases):

| Platform | Packages |
| --- | --- |
| Windows (amd64) | `.exe` per-user installer (`-setup.exe`), portable `.zip` |
| macOS (arm64, amd64) | `.dmg`, `.zip` |
| Linux (amd64) | `.deb`, `.rpm`, `.tar.gz` (includes `reva`, `reva-run`, `reva-load`) |

Release artifacts are currently unsigned; macOS Gatekeeper or Windows
SmartScreen may warn on first launch. A portable Windows ZIP is available if
you prefer not to run the installer. Every release publishes `SHA256SUMS`.

In **Settings > About**, click **Check for updates**, then **Download update**
and confirm **Install and restart**. Reva verifies the GitHub release asset's
byte length and SHA-256 digest before handing it to an update helper that waits
for Reva to exit, applies the update, refreshes Windows shortcut icons where
applicable, and reopens Reva. User data stays separate from the program; if
replacement fails, Reva attempts to restore the previous binary. Manual
downloads remain available for read-only locations and macOS apps launched from
a disk image.

Data lives in `<user config dir>/Reva`:

- Windows: `%AppData%\Reva`
- macOS: `~/Library/Application Support/Reva`
- Linux: `~/.config/Reva`

Set `REVA_HOME` to use another directory. Every file is indented JSON:

```text
settings.json
history.json
collections/<id>.json
```

For data created before the rename to Reva, copy the existing data directory to
the new location or point `REVA_HOME` at it. Encrypted backups use `.revabak`
and the `reva-backup-v1` envelope.

## Quick start

Try the [offline Orders example](examples/orders/README.md) to run a native
collection against a loopback Mock, diagnose one failed assertion, and fix its
CSV input in a disposable workspace.

1. Launch Reva. On first launch with no collections, Reva creates one starter
   collection in the current language.
2. Pick a method, enter a URL (with optional `{{variable}}` placeholders), and
   configure query params, headers, auth or body.
3. Press **Command+Enter** (macOS) or **Control+Enter** (Windows / Linux) to
   send the request and inspect the response body, headers, cookies, redirects
   and timing.
4. Press **Command+S** / **Control+S** to save the request into the active
   collection, or open **Add collection item (+) > Import** to bring in an
   existing Swagger/OpenAPI, Postman, HAR or curl definition.
5. Create environments for a collection on the **Environments** page and pick one
   from the selector beside the request tabs.

| Action | macOS | Windows / Linux |
| --- | --- | --- |
| Send request | Command+Enter | Control+Enter |
| Save request / settings | Command+S | Control+S |
| Global search | Command+K | Control+K |
| New tab | Command+T | Control+T |
| Close tab | Command+W | Control+W |
| Reopen closed tab | Command+Shift+T | Control+Shift+T |
| Next / previous tab | Control+Tab / Control+Shift+Tab | Control+Tab / Control+Shift+Tab |
| Find in editor / response | Command+F | Control+F |
| Open settings | Command+, | Control+, |

## Features

### Collections and environments

Use the collection picker in the top bar to focus the **APIs** sidebar on one
collection while keeping open tabs and drafts intact. Global search
(**Command/Control+K**) opens requests across all collections and brings the
selected collection into view.

Environments belong to a collection and are stored and exported with it. Pick a
collection on the **Environments** page to create, rename, duplicate or delete
its environments and edit their base URLs and variables. Each collection
remembers its own active environment (including **No environment**).

Global environments from earlier versions are copied on first launch into each
collection that showed them, and global variables are copied into every
collection's variables (the collection's own value wins). The originals stay in
`environments.migrated/` and `globals.json.migrated`. In scripts, `pm.globals`
reads and writes collection variables.

Choose **Light**, **Dark**, or **Follow system** (along with theme presets and
font size) in **Settings > Appearance**. Theme changes apply immediately
without closing open tabs.

### Protocols: HTTP, GraphQL, WebSocket, SSE, gRPC, and SOAP

- **HTTP / REST:** Full request workbench with query params, headers, raw/JSON,
  URL-encoded, multipart form-data and binary file bodies, collapsible JSON
  responses, redirect history, and download support.
- **GraphQL:** Dedicated GraphQL query/variables editor and **Load schema**
  introspection in the **Body** tab to browse and filter `Query`, `Mutation`,
  and `Subscription` fields using the current endpoint, variables and auth.
- **WebSocket:** Interactive WebSocket client tabs for connecting, sending and
  inspecting frames.
- **Server-Sent Events (SSE):** Choose **Add collection item (+) > New SSE
  request** (preconfigured as `GET` with `Accept: text/event-stream`), watch
  incoming events live in **SSE events**, and stop with **Disconnect**.
- **gRPC:** Unary HTTP/2 calls saved in collections. Enter the full RPC URL
  (for example `http://localhost:50051/example.Echo/Send`) and serialized
  Protobuf bytes in hexadecimal; Reva shows response bytes, gRPC status and
  elapsed time. Messages are capped at 1 MiB. Streaming, compression,
  schema-based editing, server reflection and the HTTP collection runner are
  not supported for gRPC requests.
- **SOAP:** SOAP 1.1 and SOAP 1.2 requests over HTTP POST with an editable XML
  envelope and optional SOAP action in the **Body** tab. WSDL import is not
  supported.

### Authentication, cookies, and mTLS

Collections and folders can store shared Bearer, Basic, or API-key credentials.
Requests set to inherit resolve from the nearest configured folder, then the
collection; a folder set to **None** stops inheritance. Enabled explicit
headers (including empty values) take precedence over generated auth.
Cross-origin redirects strip `Authorization` and configured API-key headers for
the remainder of the send; query API keys apply only to the initial URL.
Postman v2 imports preserve collection/folder auth and inheritance. OAuth2
lifecycle flows and WebSocket auth helpers (manual headers remain available)
are not included.

In request settings, enable **Use temporary cookie sessions** to carry server
cookies across manual sends in the same collection and environment (in-memory
only, cleared via **Clear manual cookie sessions** or when disabled). You can
also manage persistent cookies and per-host mTLS client certificates in the
workbench. Collection runs support isolated per-run or per-data-row cookie
sessions via **Use cookie session for this run** in the UI or
`--cookie-session` in the CLI; explicit `Cookie` headers take precedence.

### Import, migration, and share templates

Open **Add collection item (+) > Import** to paste text or open a file, then
click **Review import**. Reva shows the detected format, destination, item and
variable counts, and compatibility notices before anything is saved; every
notice requires explicit acknowledgement. Choose **Existing collection** to
append into a new folder (blocking on conflicting variable values) or import as
a new collection.

Supported inputs (shared **32 MiB** UTF-8 limit, max 256 nested item levels,
10,000 tree nodes, 100,000 rows, 1,024 JSON container levels; single JSON
object, rejecting duplicate keys and YAML):

- **Swagger 2.0 & OpenAPI 3.0 / 3.1 JSON** via file, paste, or **Swagger URL**
  (fetched only on **Review import**, 30-second timeout, 32 MiB cap, max 9
  redirects, relative servers resolved against the final URL). Operations group
  by first tag with configurable **Add basePath** / **Add host** toggles,
  local `$ref` resolution (external refs are never fetched), security-scheme
  placeholders, and path variables.
- **Reva schema-v1** native collections and single environments (scripts
  retained without executing; unknown fields and future versions rejected).
- **Postman Collection v2.0 / v2.1** and single environment JSON. Also serves
  as a compatibility route for **Apifox** (**Settings > Export data >
  Postman**) and **ApiPost** (**Project settings > Export project > Postman
  2.1** or copy as curl). Proprietary project formats are unsupported;
  unsupported auth/body types block import and omitted Postman scripts/examples
  produce notices.
- **HAR 1.2** request extraction into a new collection (preserving request order,
  repeated headers/query params and text/form bodies; responses and timings
  omitted).
- **Single curl command** opened as a new unsaved request (never executed;
  local upload paths remain unchecked references until reselected).

From **Collection settings > Overview > Export share template**, preview and
export a **Reva share template**, **Postman Collection v2.1**, **Hurl HTTP
template**, or **k6 single-flow script**. Templates replace stored URLs and
values with input variables, omit credentials and local file paths, and list
skipped items.

### Testing, mocking, and load testing

Requests support pre-request and response test scripts in a bounded Goja
JavaScript sandbox with a 2-second execution budget. Scripts can use `const`,
`let`, arrow functions and template literals. Use `pm.request` to inspect or
edit the request and the legacy `request` object to read its URL, method,
headers and body data. `pm.sendRequest()` supports callbacks and `await`, and
expands variables in the subrequest URL, headers and body. Subrequests run
serially within the script budget. `pm.test()` accepts callbacks using `done`
or functions that return a Promise.

Use `pm.variables.replaceIn("{{host}}/users/{{$uuid}}")` for the effective
values. `pm.environment`, `pm.collectionVariables` and `pm.iterationData` each resolve
only their own scope and dynamic variables. All four support `get`, `set`,
`has`, `unset`, `clear`, `toObject` and `replaceIn`. `pm.globals` is an
alias of `pm.collectionVariables`, except that its `clear` does nothing.
Templates may be strings, arrays or objects. Unknown placeholders stay intact.
Collection, iteration and local edits last for the current send. In data runs
local values override row data, then environment and collection.

The following packages are bundled offline and loaded on demand with `require()`.

- `lodash` (also `_`), `uuid`, `crypto-js` (`CryptoJS`), `json5` (`JSON5`),
  `chai`, `moment` (English), `dayjs`, `jsencrypt` (`JSEncrypt`) and
  `sm-crypto` (`sm.sm2`, `sm.sm3`, `sm.sm4`). RSA generation accepts
  1024–4096 bits and exponent 65537. AES passphrase encryption now uses the
  CryptoJS salted format. Decryption also reads older Reva passphrase output.
- `jsonpath` provides `query`, `value`, `paths`, `nodes` and `parent` via
  JSONPath Plus. Use `x2js`, `xml2Json(xml)` and `json2Xml(obj)` for XML.
- Browser-compatible subsets of `path`, `assert`, `buffer`, `util`, `url`,
  `punycode`, `querystring`, `string_decoder`, `stream`, `timers` and `events`.
  Timers share the script deadline. Scripts have no Node process or filesystem API.
- Global helpers include `md5`, `base64`, `unbase64`, `encodeURIComponent`,
  `decodeURIComponent`, `lower`, `length`, `substr` and `concat`.

`pm.visualizer.set(template, data)` renders Handlebars as plain text in Tests.
The viewer runs no HTML scripts and loads no external content. `pm.vault.get`,
`set` and `unset` are asynchronous. Values live only in memory for one send
and are shared across its script stages. There is no persistent secret store.
Avoid printing secrets or copying them into saved variables.

Capture rules from successful steps pass variables (for example `{{orderId}}`) to later
requests in the same collection run, overriding environment and collection
values.

Reva ships companion headless CLIs for automation and CI:

- **Collection runner (`cmd/reva-run`):** Runs a native schema-v1 collection
  in depth-first order with optional `--folder`, `--environment`, `--data-file`
  (CSV/JSON), `--cookie-session`, `--stop-on-failure`, and `--report-format
  json|junit`:

  ```sh
  go run ./cmd/reva-run --data-dir ./reva-data --collection 0123456789abcdef
  go run ./cmd/reva-run --collection 0123456789abcdef --environment fedcba9876543210 --stop-on-failure
  ```

  `reva-run` never creates directories or mutates saved files, uses no
  environment unless `--environment` is passed, and emits redacted version-1
  reports containing only outcomes, ordinals, HTTP status codes, timings and
  assertion counts (omitting IDs, names, URLs, headers, bodies, credentials,
  variables and script logs).

  | Exit code | Meaning |
  | --- | --- |
  | `0` | All requests passed (including an empty collection), or `--help` |
  | `1` | Transport, auth, script, assertion, unsupported-request, or output write failure |
  | `2` | Invalid arguments, unavailable data directory, or invalid/missing selected data |
  | `130` | Parent context cancelled (`Ctrl+C` or `SIGTERM`) |

- **Mock server (`cmd/reva-mock`):** Serves configured mock endpoints locally
  or headlessly (`--server`, `--host`, `--port`, `REVA_MOCK_API_KEY`).
- **Load testing (`cmd/reva-load`):** JMeter-style load test workbench and CLI
  supporting `fixed`, `ramp-up`, `stairs`, and `spike` profiles, distributed
  worker nodes (`--worker-listen` / `--workers`), and JSON or CSV reports.

### MCP server for AI clients

`cmd/reva-mcp` is a built-in JSON-RPC 2.0 STDIO MCP server with zero
third-party dependencies for AI clients such as Codex, Claude Desktop, and
Cursor:

```sh
go run ./cmd/reva-mcp --data-dir ./reva-data
```

Stdout is strictly reserved for JSON-RPC frames; diagnostics write to stderr.
Available tools: `list_collections`, `list_environments`,
`list_requests`, `run_request`, and `run_collection`.

### Toolbox

Open **Toolbox** from the navigation rail for offline local developer utilities:
Base64, URL encoding, JWT inspection (no signature verification), JSON string
and Unicode escapes, hashes, HMAC, AES-GCM (hex key, Base64 nonce + ciphertext
+ tag), JSON and XML formatting/validation (no external entity loading), Hex,
local image preview (PNG/JPEG/GIF file, Base64 or data URL; never fetches
URLs), colors, timestamps, UUIDs, Go RE2 regular expressions, and QR code
generation. Drafts stay in memory only and are never saved to disk.

### Backup and sync

Export and restore password-encrypted `.revabak` snapshots (`reva-backup-v1`,
PBKDF2-SHA256 + AES-GCM), or synchronize encrypted snapshots across machines
using **WebDAV**, **S3-compatible storage**, **GitHub Gist**, or **Gitee**
snippets from **Settings > Backup & sync**.

## Build from source

Requirements:

- Go 1.26 or newer.
- The project-pinned `go tool viva` (Viva `v0.7.1`, resolved automatically from
  `go.mod`).
- Platform toolchains for packaging:
  - Windows: NSIS (`makensis`, e.g. `winget install --id NSIS.NSIS --exact`, or
    set `NSIS_HOME` to its `Bin` directory).
  - macOS: Xcode command-line tools (`xcode-select --install`) for Viva's
    Metal bridge. Cross-building macOS from Windows or Linux is not supported.
  - Linux: `dpkg-deb` for `.deb` and `rpmbuild` (`rpm`) for `.rpm`.

```sh
git clone https://github.com/runbrick/Reva
cd Reva
go run ./cmd/reva                                # desktop app
go build -ldflags="-s -w" -o bin/reva ./cmd/reva # stripped binary
```

Headless CLIs can be built directly:

```sh
go build -o bin/reva-run ./cmd/reva-run
go build -o bin/reva-mock ./cmd/reva-mock
go build -o bin/reva-load ./cmd/reva-load
go build -o bin/reva-mcp ./cmd/reva-mcp
```

Verification checks:

```sh
gofmt -l .
go vet ./...
go tool viva vet ./...
go test ./... -count=1
```

### Packaging and releases

Application metadata, version, icon and platform settings live in
[`viva.toml`](viva.toml). Run the packaging script on its native host:

| Host | Command | Outputs |
| --- | --- | --- |
| Windows | `./scripts/build.ps1 -Arch amd64` | `dist/windows-amd64/reva-<version>-windows-amd64-setup.exe`, `reva.exe`, portable `.zip` |
| macOS | `sh ./scripts/build.sh` (`arm64` or `amd64`) | `dist/darwin-<arch>/reva`, `Reva.app`, `.dmg`, `.zip` |
| Linux | `sh ./scripts/build-linux.sh` (`amd64` or `arm64`) | `dist/linux-<arch>/reva-<version>-linux-<arch>.{tar.gz,deb,rpm}` |

Equivalent Viva packaging commands on Windows and macOS:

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

[CI](.github/workflows/ci.yml) runs formatting, `go vet`, `go tool viva vet`,
full tests, and native packaging on Windows, macOS and Linux for every push and
pull request. To publish a release, update `[app] version` in
[`viva.toml`](viva.toml) and `Current` in `internal/update/update.go`, then
commit both files with `docs/releases/X.Y.Z.md`. Tag that commit as `vX.Y.Z`
and push both together with `git push --atomic origin HEAD:refs/heads/main refs/tags/vX.Y.Z`.
The [Release workflow](.github/workflows/release.yml) requires the tagged commit on `main`,
verifies the tag, tests and packages all platforms, generates `SHA256SUMS`, and
publishes to GitHub Releases without overwriting an existing release.

## Security

- Local collections, environments, and saved auth fields are stored as plain
  local JSON; masked inputs in the UI are presentation only, not an OS secret
  vault. Protect your data directory accordingly.
- Encrypted `.revabak` exports and cloud sync snapshots use PBKDF2-SHA256 key
  derivation and AES-GCM encryption before writing or uploading.
- Cross-origin redirects strip `Authorization` and configured API-key headers
  for the rest of the request.
- Importers stay offline (except the explicit **Swagger URL** action, which is
  bounded by a 30-second timeout, 32 MiB limit, and max 9 redirects) and never
  execute imported scripts or curl commands.
- `reva-run` and the desktop runner execute trusted native collections in a
  bounded JavaScript sandbox; enabled binary/multipart file references can read
  local files. CLI reports omit credentials, URLs, headers, bodies, variables
  and script sources.
- Reva has no analytics. Update checks contact GitHub Releases only and verify
  asset length and SHA-256 checksums before applying an update.

To report a vulnerability, use GitHub's private vulnerability reporting on the
repository. Please keep credentials, private endpoints and sensitive payloads
out of public issues.

## Architecture

Reva is written in Go on [Viva](https://github.com/vivaui/viva), which renders
directly through Metal, Direct3D and Vulkan without Electron or an embedded
browser. The UI depends only on the interfaces in `internal/service`; network
and background work runs off the UI thread via `ui.Effect` and supports
cancellation.

| Path | Contents |
| --- | --- |
| `cmd/reva` | Desktop application entry point, single-instance lock, updater helper |
| `cmd/reva-run` | Headless collection runner CLI |
| `cmd/reva-mock`, `cmd/reva-load`, `cmd/reva-mcp` | Headless mock server, load test runner/worker, and STDIO MCP server |
| `internal/model`, `internal/storage`, `internal/vars` | Plain data models, atomic JSON storage, and `{{variable}}` expansion |
| `internal/service` | Service interfaces plus `fake`, `request` (HTTP/SSE), and `store` implementations |
| `internal/execution`, `internal/runner`, `internal/script` | Request execution pipeline, collection runner, and bounded JavaScript sandbox |
| `internal/auth`, `internal/cookies`, `internal/mtls` | Auth inheritance, cookie sessions/jar, and mTLS client certificates |
| `internal/websocket`, `internal/grpcclient` | WebSocket and unary HTTP/2 gRPC clients |
| `internal/importer`, `internal/shareexport`, `internal/responsejson` | Bounded importers, sanitized share templates, JSON path filtering |
| `internal/mockserver`, `internal/loadtest`, `internal/mcp` | Mock server, load test engine, and MCP server |
| `internal/syncing`, `internal/cloudsync`, `internal/s3`, `internal/gist` | Encrypted `.revabak` snapshots and WebDAV / S3 / Gist / Gitee sync |
| `internal/toolbox`, `internal/update` | Offline developer tools and self-updater |
| `internal/i18n`, `internal/gui` | Typed `zh` + `en` string tables, Viva UI shell, themes, and icons |
| `tools/issuecommands`, `scripts`, `assets`, `docs` | GitHub issue-command bot, packaging scripts, branding, and documentation |

## Troubleshooting

- **Diagnostic info:** Open **Settings > About** and click **Copy diagnostics**
  to copy your Reva version, OS/architecture, Viva version and Go runtime for
  bug reports.
- **Isolate local state:** Start Reva with `REVA_HOME=/path/to/clean-dir` to
  test with a fresh data directory without touching your existing collections.
- **Unsigned build warnings:** Release builds are currently unsigned. On
  Windows you can use the portable `.zip`; on macOS you may need to allow the
  app explicitly in System Settings > Privacy & Security.

## Community

Questions, bug reports and feature requests are welcome here:

- Bugs and feature requests:
  [GitHub Issues](https://github.com/runbrick/Reva/issues)
- Security reports: GitHub private vulnerability reporting

## Contributing

Issues and pull requests are welcome. Start with an issue for a large change so
the approach can be discussed before the code is written.

Comment `/claim` on an issue to take it: the bot assigns you and posts a
confirmation. Comment `/unclaim` to release it, and `/close` once your linked
pull request has merged. Why a command was refused, and how to run the bot as a
GitHub App: [docs/issue-commands.md](docs/issue-commands.md).

Before sending a pull request:

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool viva vet ./...
go test ./... -count=1
```

Keep API protocol, runner and product logic in this repository. Reusable
desktop framework capabilities belong in Viva instead.

## Contributors

<a href="https://github.com/runbrick/Reva/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=runbrick/Reva&max=300&columns=15" alt="Contributors" />
</a>

## Acknowledgements

- [Viva](https://github.com/vivaui/viva) — pure-Go desktop UI framework powering Reva.
- [otto](https://github.com/robertkrimen/otto) — JavaScript engine for pre-request and response test scripts.
- [Lucide](https://lucide.dev) — interface icons (ISC license; see [`internal/gui/icons/LICENSE-lucide.txt`](internal/gui/icons/LICENSE-lucide.txt)).
- [LINUX DO](https://linux.do/) - 学AI，上L站！
- [Antigravity](https://antigravity.google) — agentic AI coding assistant powering development.
- [T3 Code](https://t3.codes/) — AI agent workspace and orchestration environment.
