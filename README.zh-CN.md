<div align="center">
  <p><a href="README.md">English</a> | 简体中文</p>

  <p>
    <img src="assets/icon.png" width="96" alt="Reva" />
  </p>
  <h1>Reva</h1>
  <p><sub>基于 Go 和 Viva 构建的本地、免账号桌面 API 客户端。</sub></p>
</div>

Reva 是一个桌面 API 客户端。HTTP、GraphQL、WebSocket、Server-Sent Events、
一元 gRPC、SOAP、脚本、集合运行器、Mock 服务、压测以及本地开发者工具箱
全部放在同一个原生窗口里——没有 Electron、没有内嵌 WebView，也不需要注册账号。

所有数据都以带缩进的 JSON 保存在 `<用户配置目录>/Reva`（或 `REVA_HOME`），
集合与环境可以直接放进 Git 管理。

## 为什么选择 Reva？

<table>
  <tr>
    <td width="50%" valign="top">
      <p><strong>原生、本地优先。</strong>使用纯 Go 基于
      <a href="https://github.com/vivaui/viva">Viva</a>（Metal、Direct3D、Vulkan）
      构建，没有 Electron 运行时和 WebView。集合、环境和设置都存在可读的本地
      JSON 文件中——无需登录，没有云端绑定。</p>
    </td>
    <td width="50%" valign="top">
      <p><strong>多协议统一工作台。</strong>在多标签页中同时调试 HTTP/REST、
      GraphQL（含 Schema 浏览）、WebSocket、SSE、一元 gRPC 和 SOAP 1.1/1.2，
      支持认证继承、Cookie 会话、mTLS 客户端证书和 <code>{{变量}}</code> 替换。</p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <p><strong>桌面与 CI 一致自动化。</strong>既可以在窗口内运行，也可以通过
      <code>reva-run</code>、<code>reva-mock</code>
      和 <code>reva-load</code> 无头执行集合、Mock 服务和分布式压测，
      输出 JSON、CSV、JTL、HTML 与 JUnit XML 报告。</p>
    </td>
    <td width="50%" valign="top">
      <p><strong>导入先审后存，分享默认脱敏。</strong>导入 Swagger/OpenAPI JSON、
      Postman v2.0/v2.1、HAR 1.2、curl 和 Reva 原生 JSON 前会展示完整的兼容性提示；
      支持导出脱敏分享模板（Reva、Postman、Hurl、k6）和 WireMock 映射。</p>
    </td>
  </tr>
</table>

**键盘优先。**发送请求、保存修改、全局搜索和标签切换都有常用快捷键。**通过 MCP 接入
AI 客户端：**`reva-mcp` 零第三方依赖提供 STDIO JSON-RPC 2.0 MCP 服务，向 AI 编码
助手开放集合、环境及请求执行能力。**对边界说实话：**导入器、gRPC、SOAP 和
无头运行器明确说明支持范围，遇到不支持的格式直接报错而不是静默丢数据。**不往外发数
据：**无账号、无统计上报；更新检查仅访问 GitHub Releases，可在设置中关闭。

## 安装

从 [Releases](https://github.com/runbrick/Reva/releases) 下载对应平台的安装包：

| 平台 | 包 |
| --- | --- |
| Windows（amd64） | `.exe` 当前用户安装程序（`-setup.exe`）、便携版 `.zip` |
| macOS（arm64、amd64） | `.dmg`、`.zip` |
| Linux（amd64） | `.deb`、`.rpm`、`.tar.gz`（含 `reva`、`reva-run`、`reva-load`） |

当前发布产物尚未签名，首次启动时 macOS Gatekeeper 或 Windows SmartScreen 可能会弹出
提示。如果不想运行安装程序，Windows 可直接使用便携版 `.zip`。每个版本都会同时发布
`SHA256SUMS` 校验文件。

在 **设置 > 关于** 中点击 **检查更新**，随后点击 **下载更新** 并确认 **安装并重
启**。Reva 会先校验 GitHub Release 产物的字节长度和 SHA-256 摘要，再交给更新助手
等待程序退出、应用更新（在 Windows 上同步刷新快捷方式图标缓存）并重新启动。用户数据
与程序分离；若替换失败，Reva 会尝试恢复旧版程序。对于只读目录或直接从 macOS 磁盘映
像运行的应用，仍可通过下载页手动更新。

数据默认保存在 `<用户配置目录>/Reva`：

- Windows：`%AppData%\Reva`
- macOS：`~/Library/Application Support/Reva`
- Linux：`~/.config/Reva`

设置环境变量 `REVA_HOME` 可指定其他目录。每个文件都是带缩进的 JSON：

```text
settings.json
history.json
collections/<id>.json
```

如果是更名之前创建的旧数据，请手动复制数据目录到新路径或将 `REVA_HOME` 指向原目录。
加密备份现使用 `.revabak` 后缀和 `reva-backup-v1` 封装格式。

## 快速开始

试用[离线订单示例](examples/orders/README.zh-CN.md)，在独立的临时工作区中用回环 Mock 运行原生集合，定位一条失败的断言，再修正 CSV 数据。

1. 启动 Reva。首次启动且本地没有集合时，Reva 会按当前语言创建一个初始集合。
2. 选择请求方法、输入 URL（支持 `{{变量}}` 占位符），配置查询参数、请求头、认证或
   请求体。
3. 按 **Command+Enter**（macOS）或 **Control+Enter**（Windows / Linux）发送请求，
   查看响应体、响应头、Cookie、重定向记录与耗时。
4. 按 **Command+S** / **Control+S** 将请求保存到当前集合，或通过 **添加集合项 (+) >
   导入** 导入已有的 Swagger/OpenAPI、Postman、HAR 或 curl。
5. 在 **环境** 页面为集合创建环境，并在请求标签栏右侧的选择器切换当前环境。

| 操作 | macOS | Windows / Linux |
| --- | --- | --- |
| 发送请求 | Command+Enter | Control+Enter |
| 保存请求 / 设置 | Command+S | Control+S |
| 全局搜索 | Command+K | Control+K |
| 新建标签页 | Command+T | Control+T |
| 关闭标签页 | Command+W | Control+W |
| 重新打开已关闭标签页 | Command+Shift+T | Control+Shift+T |
| 下一个 / 上一个标签页 | Control+Tab / Control+Shift+Tab | Control+Tab / Control+Shift+Tab |
| 在编辑器 / 响应中查找 | Command+F | Control+F |
| 打开设置 | Command+, | Control+, |

## 功能

### 集合与环境

使用顶栏的集合选择器可以让 **API** 侧栏聚焦到单个集合，同时保留已打开的标签页和未保
存草稿。全局搜索（**Command/Control+K**）可跨集合打开任意请求并自动切换对应集合。

环境属于各自的集合，随集合一起存储和导出。在 **环境** 页面选择集合后新建、重命名、复制
和删除环境，并直接编辑其前置 URL 与变量。每个集合独立记住当前环境（含 **无环境**）。

旧版本的全局环境会在首次启动时自动复制到原先能看到它的集合中，全局变量复制到每个
集合的变量中（同名时保留集合的值）。原文件保留在 `environments.migrated/` 和
`globals.json.migrated`。脚本中的 `pm.globals` 读写集合变量。

在 **设置 > 外观** 中可选择 **浅色**、**深色** 或 **跟随系统**，以及主题预设与字
号。切换主题立即生效且不会关闭已打开的标签页。

### 多协议：HTTP、GraphQL、WebSocket、SSE、gRPC 与 SOAP

- **HTTP / REST：** 完整的请求工作台，支持查询参数、请求头、raw/JSON、URL 编码、
  multipart 表单和二进制文件体，支持可折叠 JSON 响应、重定向链路和响应下载。
- **GraphQL：** 专用 Query / Variables 编辑器，可在 **请求体** 标签点击 **加载
  Schema** 通过当前地址、变量与认证自省并筛选 `Query`、`Mutation`、`Subscription`。
- **WebSocket：** 交互式 WebSocket 标签页，支持连接、发送和查看消息帧。
- **Server-Sent Events（SSE）：** 通过 **添加集合项 (+) > 新建 SSE 请求** 创建（默
  认 `GET` + `Accept: text/event-stream`），在 **SSE 事件** 中实时查看推送并用
  **断开连接** 结束流。
- **gRPC：** 支持可保存在集合中的一元 HTTP/2 调用。输入完整 RPC 地址（如
  `http://localhost:50051/example.Echo/Send`）和十六进制 Protobuf 字节，展示响应字
  节、gRPC 状态码和耗时。单条消息上限 1 MiB；暂不支持流式、压缩、Schema 编辑、服务
  端反射及 HTTP 集合运行器。
- **SOAP：** 基于 HTTP POST 的 SOAP 1.1 / 1.2 请求，支持编辑 XML 信封与可选 SOAP
  Action。暂不支持 WSDL 导入。

### 认证、Cookie 与 mTLS

集合和文件夹可配置共享的 Bearer、Basic 或 API Key 凭据。设为继承的请求按最近文件夹
再到集合的顺序解析；文件夹设为 **无** 时阻断继承。显式启用的请求头（含空值）优先级
高于自动生成的认证头。跨域重定向会剥离 `Authorization` 和已配置的 API Key 请求头，
Query 形式的 API Key 仅作用于初始 URL。Postman v2 导入会保留集合/文件夹认证与继承
关系。OAuth2 生命周期流程和 WebSocket 专用认证助手暂未内置（可手动设置请求头）。

在请求设置中开启 **使用临时 Cookie 会话** 可在同一集合和环境的手动发送之间传递服务
端 Cookie（仅保存在内存，可通过 **清空手动 Cookie 会话** 或关闭开关清除）。同时支
持持久化 Cookie 管理与按主机配置 mTLS 客户端证书。集合运行支持在界面勾选 **本次运行
使用 Cookie 会话** 或在 CLI 传入 `--cookie-session`，按运行或按数据行隔离会话；显式
`Cookie` 请求头优先。

### 导入、迁移与分享模板

通过 **添加集合项 (+) > 导入** 粘贴文本或打开文件，然后点击 **审查导入**。保存前会
展示识别到的格式、目标位置、请求/文件夹/变量数量以及兼容性提示，所有提示都需要显式
确认。既可以导入为新集合，也可以选择 **现有集合** 以子文件夹方式追加（变量冲突时会
阻止追加）。

支持的输入格式（统一 **32 MiB** UTF-8 上限、最多 256 层嵌套、10,000 节点、100,000
行、1,024 层 JSON 容器；仅接受单个 JSON 对象，拒绝重复键和 YAML）：

- **Swagger 2.0 与 OpenAPI 3.0 / 3.1 JSON：** 支持文件、粘贴或 **Swagger URL**
  （仅在点击 **审查导入** 时请求，30 秒超时、32 MiB 上限、最多 9 次重定向，相对服务
  地址按最终 URL 解析）。按首个 tag 分组，提供 **添加 basePath** / **添加 host**
  开关、本地 `$ref` 解析（绝不拉取外部引用）、安全方案占位符和路径变量提取。
- **Reva schema-v1** 原生集合与单个环境（保留脚本但不执行；拒绝未知字段和未来版
  本）。
- **Postman Collection v2.0 / v2.1** 与单环境 JSON。也可作为 **Apifox**（**设置 >
  导出数据 > Postman**）和 **ApiPost**（**项目设置 > 导出项目 > Postman 2.1** 或
  复制 curl）的兼容导入路径。不支持厂商专有项目格式；不支持的认证/请求体会阻止导入，
  被忽略的 Postman 脚本和示例会给出提示。
- **HAR 1.2：** 提取请求为新集合（保留顺序、重复请求头/查询参数和文本/表单体，忽略
  响应与时间线）。
- **单条 curl 命令：** 确认后打开为新的未保存请求（不会执行命令；本地上传文件路径仅
  保留为引用，发送前需重新确认选择）。

在 **集合设置 > 概览 > 导出分享模板** 中，可以预览并导出 **Reva 分享模板**、
**Postman Collection v2.1**、**Hurl HTTP 模板** 或 **k6 单流程脚本**。导出会自动将
URL 与值替换为输入变量、移除凭据和本地文件路径，并列出被跳过的项。

### 测试、Mock与压测

请求支持前置脚本和响应测试脚本，运行在受限的 Goja JavaScript 沙箱（支持 `const`、`let`、箭头函数和模板字符串，单次
限时 2 秒）。通过 `pm.request` 读取或编辑请求，也可以通过旧版 `request` 对象读取 URL、
方法、请求头和请求体数据。`pm.sendRequest()` 支持回调和 `await`，并展开子请求 URL、
请求头和请求体中的变量。子请求在脚本限时内串行执行。`pm.test()` 支持使用 `done`
的回调或返回 Promise 的测试函数。

用 `pm.variables.replaceIn("{{host}}/users/{{$uuid}}")` 按优先级解析变量。
`pm.environment`、`pm.collectionVariables`、`pm.iterationData`
各自只读取本作用域和内置动态变量。四种作用域均提供 `get`、`set`、`has`、`unset`、
`clear`、`toObject` 和 `replaceIn`。`pm.globals` 是 `pm.collectionVariables` 的别名，
但它的 `clear` 不做任何操作。模板支持字符串、数组和对象，未知占位符原样保留。
集合、数据行和局部变量的修改仅在本次发送内有效。数据驱动运行时，优先级从高到低为
局部变量、当前数据行、环境变量、集合变量。

以下库随程序离线打包，可通过 `require()` 按需加载。

- `lodash`（也可用 `_`）、`uuid`、`crypto-js`（`CryptoJS`）、`json5`（`JSON5`）、
  `chai`、`moment`（英文）、`dayjs`、`jsencrypt`（`JSEncrypt`）和
  `sm-crypto`（`sm.sm2`、`sm.sm3`、`sm.sm4`）。RSA 密钥生成支持 1024 至 4096 位，
  公钥指数为 65537。AES 口令加密改用 CryptoJS 加盐格式，解密仍可读取旧版 Reva 的口令密文。
- `jsonpath` 基于 JSONPath Plus 提供 `query`、`value`、`paths`、`nodes`、`parent`。
  XML 转换可用 `x2js`、`xml2Json(xml)` 和 `json2Xml(obj)`。
- `path`、`assert`、`buffer`、`util`、`url`、`punycode`、`querystring`、
  `string_decoder`、`stream`、`timers`、`events` 提供浏览器兼容子集。
  定时器共用脚本时限，脚本无法调用 Node 进程或文件系统接口。
- 全局函数包括 `md5`、`base64`、`unbase64`、`encodeURIComponent`、
  `decodeURIComponent`、`lower`、`length`、`substr`、`concat`。

`pm.visualizer.set(template, data)` 用 Handlebars 渲染模板，在测试页以纯文本展示，
不执行网页脚本或加载外部资源。`pm.vault.get`、`set`、`unset` 是异步方法，
仅在本次发送的各脚本阶段共享内存中的值，不提供持久化密钥存储。请避免将密钥输出到
日志或写入会保存的变量。

成功步骤的捕获规则可将变量（如 `{{orderId}}`）传递给同一集合运行中的
后续请求，优先级高于环境与集合变量。

Reva 提供多个用于自动化与 CI 的无头命令行工具：

- **集合运行器（`cmd/reva-run`）：** 按深度优先顺序执行原生 schema-v1 集合，支持
  `--folder`、`--environment`、`--data-file`（CSV/JSON）、`--cookie-session`、
  `--stop-on-failure` 以及 `--report-format json|junit`：

  ```sh
  go run ./cmd/reva-run --data-dir ./reva-data --collection 0123456789abcdef
  go run ./cmd/reva-run --collection 0123456789abcdef --environment fedcba9876543210 --stop-on-failure
  ```

  `reva-run` 不会创建目录或修改任何已保存文件，默认不启用环境（除非显式传入
  `--environment`），输出的 version-1 报告经过脱敏，仅包含结果、序号、HTTP 状态码、
  耗时与断言计数（不包含实体 ID/名称、URL、请求头、请求体、凭据、变量或脚本日志）。

  | 退出码 | 含义 |
  | --- | --- |
  | `0` | 全部请求通过（含空集合），或输出帮助 |
  | `1` | 传输、认证、脚本、断言、不支持请求类型或报告写入失败 |
  | `2` | 参数无效、数据目录不可用，或所选数据缺失/非法 |
  | `130` | 父上下文取消（`Ctrl+C` 或 `SIGTERM`） |

- **Mock 服务（`cmd/reva-mock`）：** 本地或无头运行已配置的 Mock 服务（`--server`、
  `--host`、`--port`、`REVA_MOCK_API_KEY`）。
- **压力测试（`cmd/reva-load`）：** 类 JMeter 的压测工作台与 CLI，支持 `fixed`、
  `ramp-up`、`stairs`、`spike` 模式、分布式 Worker（`--worker-listen` /
  `--workers`）以及 JSON / CSV 报告。

### 面向 AI 客户端的 MCP 服务器

`cmd/reva-mcp` 是内置的零第三方依赖 JSON-RPC 2.0 STDIO MCP 服务器，可接入 Codex、
Claude Desktop、Cursor 等 AI 客户端：

```sh
go run ./cmd/reva-mcp --data-dir ./reva-data
```

标准输出严格只输出 JSON-RPC 帧，诊断信息写入标准错误。已暴露的工具包括
`list_collections`、`list_environments`、`list_requests`、
`run_request` 和 `run_collection`。

### 工具箱

从左侧导航栏打开 **工具箱** 可使用完全离线的本地开发工具：Base64、URL 编解码、JWT
解析（不验签）、JSON 字符串与 Unicode 转义、哈希、HMAC、AES-GCM（十六进制密钥，输出
含随机 nonce、密文和认证标签的 Base64）、JSON 与 XML 格式化/校验（不加载外部实体）、
Hex、本地图片预览（支持本地 PNG/JPEG/GIF、Base64 和 data URL，绝不请求远程 URL）、
颜色、时间戳、UUID、Go RE2 正则表达式以及二维码生成。所有草稿仅保存在内存中，不会写
入磁盘。

### 备份与同步

在 **设置 > 备份与同步** 中支持导出和恢复密码加密的 `.revabak` 快照
（`reva-backup-v1`，PBKDF2-SHA256 + AES-GCM），并支持通过 **WebDAV**、**S3 兼容对
象存储**、**GitHub Gist** 或 **Gitee** 代码片段在多台设备间同步加密快照。

## 从源码构建

环境要求：

- Go 1.26 或更高版本。
- 项目锁定的 `go tool viva`（Viva `v0.7.1`，由 `go.mod` 自动管理）。
- 各平台打包工具链：
  - Windows：NSIS（`makensis`，例如 `winget install --id NSIS.NSIS --exact`，或将
    `NSIS_HOME` 指向其 `Bin` 目录）。
  - macOS：Xcode 命令行工具（`xcode-select --install`），用于 Viva 的 Metal 桥接。
    不支持在 Windows 或 Linux 上交叉打包 macOS。
  - Linux：`dpkg-deb`（用于 `.deb`）和 `rpmbuild` / `rpm`（用于 `.rpm`）。

```sh
git clone https://github.com/runbrick/Reva
cd Reva
go run ./cmd/reva                                # 运行桌面应用
go build -ldflags="-s -w" -o bin/reva ./cmd/reva # 构建精简二进制
```

构建无头 CLI：

```sh
go build -o bin/reva-run ./cmd/reva-run
go build -o bin/reva-mock ./cmd/reva-mock
go build -o bin/reva-load ./cmd/reva-load
go build -o bin/reva-mcp ./cmd/reva-mcp
```

运行检查：

```sh
gofmt -l .
go vet ./...
go tool viva vet ./...
go test ./... -count=1
```

### 打包与发布

应用元数据、版本号、图标与平台配置在 [`viva.toml`](viva.toml) 中维护。请在对应宿主
机上运行打包脚本：

| 宿主机 | 命令 | 产物 |
| --- | --- | --- |
| Windows | `./scripts/build.ps1 -Arch amd64` | `dist/windows-amd64/reva-<version>-windows-amd64-setup.exe`、`reva.exe`、便携 `.zip` |
| macOS | `sh ./scripts/build.sh`（可选 `arm64` 或 `amd64`） | `dist/darwin-<arch>/reva`、`Reva.app`、`.dmg`、`.zip` |
| Linux | `sh ./scripts/build-linux.sh`（可选 `amd64` 或 `arm64`） | `dist/linux-<arch>/reva-<version>-linux-<arch>.{tar.gz,deb,rpm}` |

Windows 和 macOS 上等价的 Viva 打包命令：

```powershell
# Windows 宿主机
go tool viva build --target windows --arch amd64 -o dist/reva.exe
go tool viva package --target windows --arch amd64 --format nsis,zip --no-sign --program dist/reva.exe -o dist
```

```sh
# macOS 宿主机
go tool viva build --target darwin --arch arm64 -o dist/reva
go tool viva package --target darwin --arch arm64 --format app,dmg,zip --no-sign --program dist/reva -o dist/Reva.app
```

每次推送和 Pull Request 都会触发 [CI](.github/workflows/ci.yml)，在 Windows、macOS
和 Linux 上执行格式化检查、`go vet`、`go tool viva vet`、全量测试与原生打包。发布
新版本时，更新 [`viva.toml`](viva.toml) 中的 `[app] version` 和
`internal/update/update.go` 中的 `Current`，与 `docs/releases/X.Y.Z.md` 一起提交。
为该提交打上 `vX.Y.Z` 标签，使用 `git push --atomic origin HEAD:refs/heads/main refs/tags/vX.Y.Z`
同时推送到主分支和标签。[Release 工作流](.github/workflows/release.yml) 会确认
版本提交已进入 `main`，校验标签、测试并打包全平台产物、
生成 `SHA256SUMS` 并发布到 GitHub Releases（不会覆盖已发布的同名版本）。

## 安全

- 本地集合、环境和已保存的认证字段以明文 JSON 存储在本地数据目录中；界面中的掩码仅
  为显示遮罩，并非系统密钥库，请妥善保护本地数据目录。
- `.revabak` 导出和云同步快照在写入或上传前都会使用 PBKDF2-SHA256 密钥派生与
  AES-GCM 加密。
- 跨域重定向会在后续跳转中剥离 `Authorization` 和已配置的 API Key 请求头。
- 导入器默认离线运行（仅显式选择的 **Swagger URL** 会发起网络请求，并受 30 秒超时、
  32 MiB 大小上限和最多 9 次重定向限制），绝不执行导入的脚本或 curl 命令。
- `reva-run` 与桌面运行器在受限的 JavaScript 沙箱中执行受信任的原生集合；已启用的二进制 /
  multipart 文件引用会读取本地文件。CLI 报告不包含凭据、URL、请求头、请求体、变量
  或脚本源码。
- 没有统计上报；更新检查仅访问 GitHub Releases，并在安装前校验文件大小与 SHA-256
  摘要。

漏洞请通过 GitHub 的 private vulnerability reporting 报告，不要在公开 Issue 中粘贴
凭据、内网地址或敏感数据。

## 架构

Reva 使用 Go 基于 [Viva](https://github.com/vivaui/viva) 编写，直接通过 Metal、
Direct3D 和 Vulkan 绘制界面，没有 Electron 或内嵌浏览器。UI 仅依赖 `internal/service`
中的接口；网络和后台任务通过 `ui.Effect` 在 UI 线程之外执行并支持取消。

| 路径 | 内容 |
| --- | --- |
| `cmd/reva` | 桌面应用入口、单实例锁与更新助手 |
| `cmd/reva-run` | 无头集合运行器 CLI |
| `cmd/reva-mock`、`cmd/reva-load`、`cmd/reva-mcp` | 无头 Mock 服务、压测运行器/Worker 与 STDIO MCP 服务 |
| `internal/model`、`internal/storage`、`internal/vars` | 纯数据模型、原子 JSON 存储与 `{{变量}}` 替换 |
| `internal/service` | 服务接口及 `fake`、`request`（HTTP/SSE）、`store` 实现 |
| `internal/execution`、`internal/runner`、`internal/script` | 请求执行管线、集合运行器与受限 JavaScript 沙箱 |
| `internal/auth`、`internal/cookies`、`internal/mtls` | 认证继承、Cookie 会话/持久化与 mTLS 客户端证书 |
| `internal/websocket`、`internal/grpcclient` | WebSocket 与一元 HTTP/2 gRPC 客户端 |
| `internal/importer`、`internal/shareexport`、`internal/responsejson` | 有界导入器、脱敏分享模板与 JSON 路径筛选 |
| `internal/mockserver`、`internal/loadtest`、`internal/mcp` | Mock 服务、压测引擎与 MCP 服务器 |
| `internal/syncing`、`internal/cloudsync`、`internal/s3`、`internal/gist` | 加密 `.revabak` 快照与 WebDAV / S3 / Gist / Gitee 同步 |
| `internal/toolbox`、`internal/update` | 离线工具箱与自更新 |
| `internal/i18n`、`internal/gui` | 类型化中英双语字符串表、Viva UI 外壳、主题与图标 |
| `tools/issuecommands`、`scripts`、`assets`、`docs` | GitHub Issue 命令机器人、打包脚本、品牌图标与文档 |

## 故障排查

- **诊断信息：** 在 **设置 > 关于** 中点击 **复制诊断信息**，即可复制 Reva 版本、操作
  系统/架构、Viva 版本和 Go 运行时信息，方便附在 Issue 中。
- **隔离本地数据：** 使用 `REVA_HOME=/path/to/clean-dir` 启动 Reva，可在不影响现有集合
  的情况下用干净目录复现问题。
- **未签名提示：** 当前发布包未签名。Windows 可使用便携 `.zip`；macOS 首次打开可能需
  要在 **系统设置 > 隐私与安全性** 中手动放行。

## 社区

欢迎在这里提问、反馈 Bug 或提出功能建议：

- Bug 与功能请求：[GitHub Issues](https://github.com/runbrick/Reva/issues)
- 安全报告：GitHub private vulnerability reporting

## 贡献

欢迎 Issue 和 Pull Request。较大的改动请先开 Issue 讨论方案。

在 Issue 下评论 `/claim` 认领：机器人会把你设为 assignee 并回复确认。评论 `/unclaim`
释放认领，关联 PR 合并后评论 `/close` 关闭。命令被拒绝的原因以及如何用 GitHub App
运行机器人见 [docs/issue-commands.md](docs/issue-commands.md)。

提交 PR 前请运行：

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool viva vet ./...
go test ./... -count=1
```

API 协议、运行器与产品逻辑留在本仓库；属于桌面框架的通用能力请在 Viva 中提出。

## 贡献者

<a href="https://github.com/runbrick/Reva/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=runbrick/Reva&max=300&columns=15" alt="贡献者" />
</a>

## 致谢

- [Viva](https://github.com/vivaui/viva) — 驱动 Reva 的纯 Go 桌面 UI 框架。
- [otto](https://github.com/robertkrimen/otto) — 用于代码 Mock 的 JavaScript 引擎。
- [Goja](https://github.com/dop251/goja) — 用于前置脚本与响应测试脚本的 JavaScript 引擎。
- [Lucide](https://lucide.dev) — 界面图标（ISC 许可证，见 [`internal/gui/icons/LICENSE-lucide.txt`](internal/gui/icons/LICENSE-lucide.txt)）。
- [LINUX DO](https://linux.do/) - 学AI，上L站！
- [Antigravity](https://antigravity.google) — 协助 Reva 开发的智能体 AI 编程助手。
- [T3 Code](https://t3.codes/) — AI 智能体工作区与多任务编排环境。
