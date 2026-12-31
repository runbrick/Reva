# Agent instructions for Reva

## Project context (read first)

Repo: Reva, a local Postman-like API client in Go 1.26 using the Viva GUI framework
(github.com/vivaui/viva v0.7.1, pure Go, self-drawn UI, no WebView). Module path
`github.com/runbrick/reva`. Read `README.md`, `TASK.md`, and
`.agents/skills/building-with-viva/SKILL.md` (the Viva rules; follow them strictly) before coding.
Viva source with examples is in the Go module cache:
`$(go env GOMODCACHE)/github.com/vivaui/viva@v0.7.1` (see `examples/guides/*`, `examples/recipes/*`,
and `ui/*.go` doc comments). Read the real API there instead of guessing.

Foundation already on main (do not redesign it):
- `internal/model` data types (Request, Response, KV, Body, Auth, Collection, Item, Environment, Settings, HistoryEntry) + tree helpers.
- `internal/storage` (Dir(), ReadJSON, WriteJSON atomic, NewID; `REVA_HOME` env overrides data dir).
- `internal/vars` ({{var}} Expand / Apply / Unresolved).
- `internal/service/service.go` interfaces; `internal/service/fake` in-memory implementations.
- `internal/i18n`: typed string tables, zh (default) + en. Each feature owns ONE section file.
- `internal/gui/app.go`: the App shell (layout, tabs slice, send pipeline via ui.Effect, toasts). One file per feature with stub functions whose signatures the shell calls.
- `internal/gui/harness_test.go`: headless app.Driver test harness (newHarness, click, typeInto, shows, waitFor, pump).

## Visual design (round 2)

The target look is the screenshot `docs/design/target.png`: a clean, light, blue-accented
desktop client. Layout, owned by `app.go`: custom titlebar strip on top (`titlebar.go`), a
72 px icon rail on the left (APIs / Collections / Environments / Settings), a list sidebar,
and the workbench (request tabs, request editor, response) or a full-width History /
Settings page (`App.Main`).

- Colors: ONLY from `ui.PageTheme()` and `a.palette` (`internal/gui/theme.go`: Rail, Sidebar,
  Surface, RailActive, TableHeader, method colors, Warning, Code* colors). Light and dark
  must both look finished. No RGB literals in feature files.
- Lengths: the `Space1..Space6` tokens (4/8/12/16/24) and `theme.Metrics` (radii, font sizes,
  control height). Method badges: `a.MethodBadge(method)`; status colors:
  `a.palette.StatusColor(theme, code)`.
- Icons: `internal/gui/icons` (Lucide, ISC license, compiled with `go tool viva icons`):
  `ui.Icon(icons.Send).Size(16, 16).Color(...)`, `ui.Button(label).Icon(icons.Plus)`.
  To add an icon, download its SVG from
  `https://cdn.jsdelivr.net/npm/lucide-static@0.460.0/icons/<name>.svg` into
  `internal/gui/icons/svg/`, run
  `go tool viva icons -o icons.go -pkg icons -license LICENSE-lucide.txt svg` inside
  `internal/gui/icons`, and commit the SVG and `icons.go`. List added icons in your report:
  `icons.go` is generated, so on a merge conflict the coordinator regenerates it from all SVGs.
- Model fields added for round 2: `KV.Description`, `Response.Cookies`, `Response.Timeline`,
  `Request.Options` (`RequestOptions`, resolved with `Options.Resolve(settings)`),
  `Settings.RequestTimeoutSec / NoFollowRedirects / InsecureTLS`, `Settings.Theme` may be
  `"system"`.

## Rules for every feature PR

1. Work only in your own worktree/branch. Commit your work on that branch with clear messages. Do NOT push, do NOT merge into main, do NOT touch main.
2. Edit ONLY the files listed under "You own". If you truly need a change in a file you do not own (app.go, model, service.go, harness_test.go, another feature's file), do not make it: make the smallest workaround inside your files and describe the needed change in your final report. Exception: you may add a new field/helper to `internal/model` ONLY if your task spec explicitly allows it.
3. All user-visible text goes in your i18n section file, as struct fields set in BOTH zh and en values (Chinese first-class). No hard-coded UI strings in gui files except technical tokens (HTTP method names, "JSON", header names).
4. State: keep your feature's UI state in your `xxxState` struct in your gui file (already declared, empty). Never keep a `ui.Box` in a struct. No goroutines/timers/polling in UI code; async work uses ui.Effect. Rows built in loops use `ui.Key`/`ui.KeyInt`.
5. Tests: write behavior tests a user depends on. GUI tests use the harness in `internal/gui` (headless app.Driver), never a real window. Service/library tests use `t.TempDir()`, `t.Setenv("REVA_HOME", ...)`, `net/http/httptest`. No network access to the internet in tests.
6. Do not add third-party dependencies unless your task spec explicitly allows it.
7. Before finishing, ALL of these must pass in your worktree, and paste their tails in your report:
   `gofmt -l .` (empty), `go vet ./...`, `go tool viva vet ./...`, `go test ./... -count=1`.
   A failing check means the Task failed unless you explain why it is outside your files.
8. Final report (worker_done): branch name, commit hash(es), files changed, what you built, test names added, check output, and any requested changes to files you do not own.

<!-- BEGIN GPT-6.3 ASTRA RULES -->
## GPT-6.3 Astra 专用规则

### 生效条件

仅当当前使用的模型被明确标识为 GPT-6.3 Astra 或 gpt-6.3-astra 时，才启用以下规则。其他模型继续遵循原有行为，不受这些规则影响。

不得仅为了识别当前模型而额外调用工具。

### Token 效率与任务执行规则

合理控制推理深度根据任务复杂程度调整推理深度和规划开销。简单任务直接执行，避免不必要的任务拆解、过度规划和重复推理。

精准获取上下文只检索与当前任务直接相关的信息。优先使用定向搜索、符号引用和相关文件片段，避免不必要的全仓库扫描和整文件读取。

复用已有信息充分利用当前上下文中已经验证的信息。除非确实需要新信息，否则不要重复搜索、读取文件或进行相同分析。

优先使用模型原生能力在原生能力足以完成任务时，优先直接使用。适当合并相互独立的工具调用，尽量减少不必要的模型与工具之间的往返交互。

控制输出规模限制命令输出、搜索结果、日志和文件读取范围，只保留与任务相关的信息。同时，必须保留关键错误信息和必要的诊断上下文。

按需加载资源仅在需要时加载 Skills、文档和辅助资源。除非用户明确要求，或确实能够显著改善任务结果，否则不要主动调用插件、MCP 服务、外部集成或子智能体。

严格控制任务范围始终围绕用户明确提出的目标执行。避免无关重构、推测性功能开发、未经要求的文档编写，以及不必要的架构调整。

先诊断，再重试遇到执行失败时，先分析原因，再调整方案。根据新证据选择下一步操作，避免重复执行无效命令、重复搜索或陷入无意义的推理循环。

按风险决定验证强度根据任务风险选择合适的验证方式。在有充分依据的情况下优先执行针对性测试，只有在依赖关系、项目要求或回归风险确实需要时，才扩大验证范围。

保留长期任务的关键上下文对于持续时间较长的任务，及时保留核心目标、约束条件、已验证事实、当前实施进度和未解决问题。避免反复重建或重复陈述已经明确的信息。

保持进度与汇报简洁进度更新和最终回复应简明扼要。重点汇报实际完成的工作、验证结果及尚未解决的阻碍，避免重复叙述和不必要的总结。

完成后及时停止当用户要求的目标已经实现，并且通过了充分验证后，立即结束任务。不要继续进行未经要求的优化或重复验证。

### 优先级与最终原则

以上规则必须服从更高优先级的指令、安全要求、仓库约束和用户的明确要求。

绝不能为了减少 Token 消耗而牺牲必要的推理、正确性、代码质量或验证过程。

### 最终优化目标

优化的是一次成功完成任务所需的总 Token 成本，而不是单次回复的 Token 数量。

以更少的无效上下文、更少的重复操作和更高的执行效率，完成同样甚至更高质量的任务交付。
<!-- END GPT-6.3 ASTRA RULES -->
