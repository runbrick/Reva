# Reva 还缺哪些接口调试与管理功能？

对比 Postman、Apifox、Apipost、Reqable · 2026-12-26 · Reva [0.28.0](../viva.toml)（代码基线 `6dd7845`）

**如果下一版只做一件事，建议让用户在同一个接口下保存、切换和重跑多组用例。** 例如，调通一次 `POST /orders` 后，把「正常下单」「库存不足」「未登录」留在同一个接口下。以后地址改了只改一处，三个场景仍能分别发送、检查和复现。

下文对照 21 项能力。建议先解决以下三个问题。

| 顺序 | 用户现在遇到的问题 | 建议交付 | 为什么排在这里 |
| --- | --- | --- | --- |
| 1 | 为了留下成功和失败两种请求，只能复制请求、翻历史或维护数据文件 | **多用例与命名响应示例** | 直接减少重复请求，后续对比、Mock 和导入都能复用 |
| 2 | 已经在响应里看到订单号，下一步仍要复制或写脚本 | **点选字段提取变量、创建断言** | 让手动调试结果可以直接用于集合运行 |
| 3 | 后端更新了 OpenAPI，再导入会多出一套请求 | **OpenAPI YAML、变更预览、选择性更新** | 集合越大，保留本地参数、脚本和用例的价值越高 |

优先级按个人开发者长期维护本地 HTTP/JSON 集合的场景估算，未经用户使用数据验证。若主要用户接入第三方开放平台，建议将 OAuth 2.0 提到第一批。若主要用户调试微服务，建议优先做 gRPC 服务发现和结构化消息编辑。

## 对比范围与版本

只比较用户主动构造、发送、检查、保存、更新和复用接口的工作。覆盖本地 Mock 和集合回归，排除抓包、流量拦截与改写、团队协作、权限审批、云端文档站和监控平台。Reqable 仅看 API 测试客户端及相关集合能力。

| 产品 | 核对到的公开版本记录 | 对 Reva 最有价值的参考 |
| --- | --- | --- |
| [Postman](https://www.postman.com/release-notes/postman-app/v12/) | 12.41.3，2026-12-17 | 把请求和响应存成一对示例，管理授权，保持集合与规范一致 |
| [Apifox](https://docs.apifox.com/5807637m0) | 2.8.59，2026-12-22。同日的 2.8.61-alpha.1 未计入 | 将接口定义、调试用例、响应校验与导入更新关联起来 |
| [Apipost](https://wiki.apipost.cn/docs/changelog/) | 8.2.7，2026-05-18，[下载页](https://www.apipost.cn/download.html)同版 | 接口下分组运行用例，可视化配置提取与断言 |
| [Reqable](https://reqable.com/zh-CN/docs/changelogs/windows/) | Windows 3.3.19，2026-12-09 | 直接选择 HTTP 版本，按 URL 回看历史，复用集合公共配置 |

版本取核对日官方页面可见的最新非预览记录。下表链接指向官方功能说明或更新日志，未逐一安装实测，也未比较各套餐权益。「—」表示本次未确认同等能力，不代表该产品不支持。不同列的文字说明具体支持到哪一步。

## Reva 已经能做什么

| 场景 | 已有能力与边界 |
| --- | --- |
| 发请求 | HTTP 常用请求体、文件上传下载、cURL 导入与复制、环境与模块前置 URL、认证继承、Cookie 会话、自定义 CA 和 mTLS。已有[请求预览](../internal/i18n/request_preview.go)，脚本可能改变的内容会标记为发送时确定。 |
| 查问题 | 已有[历史响应快照](../internal/service/store/history.go)、[固定基准与 JSON 对比](../internal/gui/response_compare.go)、[JSONPath 筛选](../internal/i18n/response_filter.go)、重定向、耗时分解和错误诊断。历史快照随历史清理，不能代替长期保留的命名用例。 |
| 管集合 | 已有跨集合搜索、文件夹、集合专用环境、变量和[集合批量导出、复制、合并、认证及删除](../internal/i18n/collections.go)。待补的是按标签、状态等条件管理一批**接口**。 |
| 导入接口定义 | [Swagger 2.0 / OpenAPI 3.0、3.1 JSON](../internal/importer/openapi.go) 可通过文件、粘贴或 URL 生成请求模板。当前只保留所选示例，不保留完整文档、响应定义和校验约束。[保存方式](../internal/gui/importer.go)是新建集合或追加到已有集合。 |
| 跑回归 | 已有集合和请求脚本、子请求、[成功步骤传值](../internal/runner/runner.go)、CSV/JSON 数据驱动、运行预设、失败定位和 CLI 报告。[压测面板](../internal/i18n/p3_features.go)也有断言与提取器。普通请求还缺直接从响应创建这些规则的入口。 |
| 模拟服务 | 本地 Mock 已有路由、脚本、响应示例和集合关联。[关联集合生成的兜底路由](../internal/mockserver/matcher.go)默认返回占位 JSON，尚未用上真实调试得到的多组响应。 |
| 用其他协议 | 已有 [GraphQL 根字段浏览](../internal/gui/graphql_schema_fetch.go)、[WebSocket 消息收发](../internal/gui/websocket.go)、SSE、[一问一答的 gRPC 调用（Unary）](../internal/grpcclient/client.go)和 SOAP 1.1/1.2。 |

## 功能差距对照

**P0** 建议优先交付，**P1** 在常用流程中继续补齐，**P2** 根据目标用户的实际需求选择。最后一列是 Reva 的建议增量，包含可在竞品做法上进一步简化的设计。

### 接口与集合管理

| 能力 | Postman | Apifox | Apipost | Reqable | Reva 还缺什么 |
| --- | --- | --- | --- | --- | --- |
| P0 一接口多场景 | [多组请求与响应示例][pm-ex] | [保存为用例][fox-case] | [用例分组与批跑][apt-case]、[保存响应][apt-res] | [请求与响应历史][req-history] | 在接口下命名保存多组输入、预期和响应，支持单独重跑 |
| P0 更新接口定义 | [规范同步到集合][pm-sync] | [合并或覆盖指定字段][fox-import] | [相同请求可导为用例][apt-import] | [导入 Swagger JSON/YAML][req-col] | 加入 YAML、来源绑定、差异预览和选择性更新，保留本地改动 |
| P1 接口说明与分类 | [示例说明][pm-ex] | [批改状态、标签和目录][fox-bulk] | [说明、标签、状态][apt-design]及[批改][apt-bulk] | [集合文档][req-col] | 接口级 Markdown 说明、标签、废弃标记、筛选后批量修改 |
| P1 公共参数与脚本 | [文件夹前后置脚本][pm-script] | [目录脚本、全局参数][fox-folder] | [公共入参][apt-design] | [集合参数、请求头、脚本][req-col] | 集合公共 Header/Query、文件夹脚本，显示每项来源，允许单请求禁用或覆盖 |
| P1 历史与误改恢复 | — | [回收站和版本还原][fox-restore] | [历史版本对比][apt-log] | [按 URL 归组][req-history] | 发送历史按接口归组。另存接口编辑版本，让用户能恢复误删、误改的单项 |
| P1 本地文档与规范导出 | [集合生成 OpenAPI][pm-spec] | [OpenAPI、Markdown、HTML][fox-export] | [接口设计与响应结构][apt-design] | [导出集合文档][req-col] | 从已选接口、说明和脱敏示例导出 Markdown。保留定义后再导出 OpenAPI，标记未定义的字段 |

### 日常请求调试

| 能力 | Postman | Apifox | Apipost | Reqable | Reva 还缺什么 |
| --- | --- | --- | --- | --- | --- |
| P0 从响应提取与断言 | [脚本断言][pm-assert] | [点选提取][fox-extract]、[可视化断言][fox-assert] | [提取变量][apt-extract]、[可视化断言][apt-assert] | — | 在普通请求的响应树点选字段，预览取值、选作用域并保存检查规则 |
| P1 路径参数 | [编辑 `:id`][pm-path] | [独立 Path 参数表][fox-path] | — | — | 支持请求级路径参数、分段编码和缺值提示，避免两个接口的 `id` 共用同一个集合变量 |
| P1 OAuth 2.0 | [PKCE 与令牌刷新][pm-auth] | [获取令牌、PKCE][fox-auth] | [OAuth 2.0][apt-debug] | — | 在继承认证中加入授权码 + PKCE、客户端凭据、到期提示与刷新，减少手动复制 Bearer Token |
| P1 本地敏感值 | [Local Vault 引用][pm-vault] | — | — | — | 将密钥保存到本机凭据库，集合只存引用。现有 [`pm.vault`](../internal/script/scopes.go) 仅在单次发送期间有效 |
| P1 响应结构校验 | [JSON Schema 断言][pm-assert] | [按定义自动校验][fox-check] | [按预定义响应校验][apt-check] | — | 按状态码和媒体类型选择响应定义，标出缺字段、类型错误和实际路径 |
| P1 复制客户端代码 | [多语言代码片段][pm-code] | [客户端请求代码][fox-code] | [Go、Python、Node 等][apt-code] | [更新日志提及 Axios、Python][req-log] | 在现有 cURL 旁提供 Go、JavaScript fetch 和 Python，默认以占位符替换凭据 |
| P2 更多认证方式 | [AWS 签名][pm-aws] | — | [Digest、AWS、NTLM 等][apt-debug] | [Digest][req-auth] | 在[现有 Basic、Bearer 和 API Key](../internal/model/model.go) 基础上，按实际接口需求补 Digest 或 AWS SigV4 |
| P2 HTTP 版本复现 | — | — | — | [指定 HTTP/1.1、2、3][req-proto] | 先支持单请求指定 HTTP/1.1 或 HTTP/2，对照实际协商结果。HTTP/3 单独评估 |

### 复现、自动化与其他协议

| 能力 | Postman | Apifox | Apipost | Reqable | Reva 还缺什么 |
| --- | --- | --- | --- | --- | --- |
| P1 示例转 Mock | [依据保存的示例返回响应][pm-mock] | — | — | — | 把一次真实响应脱敏后存为 Mock 示例，可切换成功和异常结果，不再手填两遍 JSON |
| P1 有条件地运行请求 | [脚本指定下一请求][pm-flow] | [条件、循环与等待][fox-flow] | [循环控制器][apt-loop]、[条件组合][apt-log] | — | 集合运行器支持条件跳过、等待和有限次数轮询，例如最多查询五次异步任务状态 |
| P1 gRPC 消息编辑 | [服务定义与反射][pm-grpc] | [文件、URL、反射][fox-grpc] | [文件与反射][apt-grpc] | [服务反射、方法选择][req-log] | 先让用户导入 `.proto` 或通过反射选方法，用 JSON 编辑和查看消息，免手写 Protobuf 十六进制 |
| P2 gRPC 流 | [三种流式调用][pm-stream] | [三种流式调用][fox-grpc] | [三种流式调用][apt-grpc] | — | 在 Unary 之外增加服务端流、客户端流、双向流，显示逐条消息和结束状态 |
| P2 GraphQL 构造查询 | [勾选嵌套字段生成查询][pm-gql] | — | [嵌套 Schema][apt-log] | — | 从根字段浏览扩展到嵌套类型、参数提示和勾选生成查询 |
| P2 WebSocket 消息复用 | [保存、加载和重发消息][pm-ws] | [多种消息格式][fox-ws] | [保存接收消息为响应][apt-ws] | [保存并恢复消息列表][req-log] | 为同一连接保存「登录、订阅、心跳」等命名消息，支持分别重发和二进制输入 |
| P2 专用协议入口 | [Socket.IO][pm-io] | [Socket.IO 事件][fox-io]、[WSDL 导入][fox-wsdl] | [Socket.IO][apt-log] | — | 有事件调试需求再加 Socket.IO。有存量 SOAP 用户再从 WSDL 生成请求 |

## 从四款工具迁入时，哪些内容还要重做？

以[导入界面实际接受的格式](../internal/gui/importer.go)、[转换分支](../internal/importer/result.go)和[兼容提示](../internal/i18n/import.go)为准。仓库 README 对 Apipost 原生导入的描述落后于当前实现。

| 来源 | 现在能走的路径 | 仍需补齐 |
| --- | --- | --- |
| Postman | v2.0/v2.1 集合与环境 JSON，可保留部分认证继承 | [脚本和保存的响应示例会被省略](../internal/importer/diagnostics.go)。优先把示例转为用例，脚本按兼容性列出并默认禁用。另需识别 [v3 多文件 YAML 集合][pm-v3] |
| Apifox | 导出为 Postman 后导入，或从 Swagger/OpenAPI 入口读 JSON | 尚不能直接解析 Apifox 项目文件。原生用例、数据模型、前后置操作需要单独映射。[Apipost][apt-import] 和 [Reqable][req-col] 均列有 Apifox 导入入口 |
| Apipost | 已有[项目 JSON 转换器](../internal/importer/apipost.go)，也接受 Swagger/OpenAPI 与 Postman 格式 | 前后置任务和响应示例可能被省略。先保留可表达的断言、提取规则与示例，列出剩余不兼容项 |
| Reqable | 已有[集合 JSON 转换器](../internal/importer/reqable.go)，能转换部分 `<<变量>>`，也可经 Postman 中转 | 脚本可能被省略。增强导入预览，逐条说明公共配置、认证和脚本的处理结果 |

**建议把迁移成功定义为能复现原来的请求。** 导入预览分别统计完整保留、需要调整、已忽略和阻止导入的项目，能定位到具体接口。先保证请求、认证引用、用例、断言可核对，再考虑增加更多文件格式。OpenAPI YAML 和 Postman v3 虽都使用 YAML，后者还需要解析集合目录及文件关系。

## 第一批功能怎样验收

可以沿用仓库的[离线订单示例](../examples/orders/README.md)扩充以下场景。下面是建议的验收条件，尚未实现。

### 1. 一个接口，三套可重复的用例

- 在 `POST /orders` 下保存「正常下单 201」「库存不足 409」「未登录 401」。接口共用方法、路径和默认配置，用例只保存各自覆盖的参数、请求体、认证选择与预期。
- 允许单独保存实际响应作为示例。保存前预览并脱敏，用户确认后才用它更新预期。一次失败响应不能自动覆盖已通过的基准。
- 重启或清空发送历史后，三组用例仍可独立发送。修改公共路径后，三组都使用新地址，「未登录」仍禁用继承认证。

### 2. 从响应点选字段，完成下一个请求

- 在创建订单的响应中点选 `$.data.id`，保存为 `orderId`，并给 `$.data.status` 添加「等于 created」的断言。下一条请求直接使用 `GET /orders/{{orderId}}`。
- 明确区分「立即取这一次的值」和「每次发送都重新提取」。默认只在本次调试或运行内生效，写入环境需要明确选择。
- 字段缺失、值为 `null`、类型不符或匹配多项时给出不同提示。提取失败不沿用上一次的订单号。桌面和 `reva-run` 对同一用例给出一致的通过或失败结果。

### 3. 更新 OpenAPI，保住本地调试数据

- 首次导入同一份 JSON 或 YAML 定义，生成一致的请求。记录来源和上次导入的定义，保留响应 Schema，默认不联网读取外部引用。
- 再次导入时按同一来源内唯一的 `operationId` 匹配，缺失时用方法与路径辅助匹配。有歧义的项交给用户选择。预览新增、修改、移除和本地冲突。
- 服务端新增必填字段、移除旧接口时，用户能单独采纳字段变化，保留本地认证、样例值、脚本和用例。默认不删除旧接口。同一文件重复导入不新增副本，取消预览不写盘。

## 排期边界

第一批只需在现有请求、响应、导入预览和集合运行器里增加入口。用例和响应示例稳定后再接入 Mock 与文档导出，保留响应定义后再做结构校验。OAuth 2.0 与本机密钥引用建议一起设计，避免把刷新令牌存入可直接复制的集合、历史或日志。

不建议为了扩大功能清单单独建设云端设计平台、通用流程画布或更多压测模块。如果只能继续投入一个方向，优先让**同一组本地调试数据能反复用于手动发送、回归、Mock 和接口说明**。

<!-- 官方资料按产品分组，表格内直接链接到对应功能。 -->

[pm-ex]: https://learning.postman.com/docs/use/send-requests/response-data/examples
[pm-sync]: https://learning.postman.com/docs/postman-cli/postman-cli-governance/postman-spec-generate/
[pm-spec]: https://learning.postman.com/docs/design-apis/collections/generate-specifications
[pm-script]: https://learning.postman.com/docs/tests-and-scripts/write-scripts/intro-to-scripts/
[pm-assert]: https://learning.postman.com/docs/tests-and-scripts/write-scripts/postman-sandbox-reference/pm-response/
[pm-path]: https://learning.postman.com/docs/use/send-requests/create-requests/parameters
[pm-auth]: https://learning.postman.com/docs/use/send-requests/authorization/oauth-20
[pm-vault]: https://learning.postman.com/docs/use/postman-vault/use-vault-secrets
[pm-code]: https://learning.postman.com/docs/use/send-requests/create-requests/generate-code-snippets
[pm-aws]: https://learning.postman.com/latest-v-12/docs/use/send-requests/authorization/aws-signature
[pm-mock]: https://learning.postman.com/docs/design-apis/mock-apis/mock-servers/matching-algorithm
[pm-flow]: https://learning.postman.com/docs/tests-and-scripts/running-collections/building-workflows/
[pm-grpc]: https://learning.postman.com/docs/use/send-requests/protocols/grpc/using-service-definition
[pm-stream]: https://learning.postman.com/docs/use/send-requests/protocols/grpc/first-grpc-request
[pm-gql]: https://learning.postman.com/docs/use/send-requests/protocols/graphql/graphql-client-first-request
[pm-ws]: https://learning.postman.com/docs/use/send-requests/protocols/websocket/work-with-websocket-messages
[pm-io]: https://learning.postman.com/latest-v-12/docs/use/send-requests/protocols/websocket/create-a-socketio-request
[pm-v3]: https://learning.postman.com/docs/postman-cli/postman-cli-collections/postman-collection-import
[fox-case]: https://docs.apifox.com/send-api-request
[fox-import]: https://docs.apifox.com/import-openapi-swagger
[fox-bulk]: https://docs.apifox.com/bulk-operations
[fox-folder]: https://docs.apifox.com/5880028m0
[fox-restore]: https://docs.apifox.com/5985074m0
[fox-export]: https://docs.apifox.com/export-data
[fox-extract]: https://docs.apifox.com/extract-variables
[fox-assert]: https://docs.apifox.com/assertions
[fox-path]: https://docs.apifox.com/request-params-and-body
[fox-auth]: https://docs.apifox.com/doc-5352170
[fox-check]: https://docs.apifox.com/validate-response
[fox-code]: https://docs.apifox.com/generate-code
[fox-flow]: https://docs.apifox.com/flow-control-conditions
[fox-grpc]: https://docs.apifox.com/grpc
[fox-ws]: https://docs.apifox.com/websocket
[fox-io]: https://docs.apifox.com/socketio
[fox-wsdl]: https://docs.apifox.com/import-wsdl
[apt-case]: https://wiki.apipost.cn/docs/http/cases/
[apt-res]: https://wiki.apipost.cn/docs/saveresponse/
[apt-import]: https://wiki.apipost.cn/docs/project_set/import_project/manual_trigger/
[apt-design]: https://wiki.apipost.cn/docs/http/design/
[apt-bulk]: https://wiki.apipost.cn/docs/folder/list/
[apt-log]: https://wiki.apipost.cn/docs/changelog/
[apt-extract]: https://wiki.apipost.cn/docs/http_debug/set-valuable/
[apt-assert]: https://wiki.apipost.cn/docs/http_debug/assertion/
[apt-debug]: https://wiki.apipost.cn/docs/http/debug/
[apt-check]: https://wiki.apipost.cn/docs/usescript/responseassert/
[apt-code]: https://wiki.apipost.cn/docs/gencode/
[apt-loop]: https://wiki.apipost.cn/docs/test/loop/
[apt-grpc]: https://wiki.apipost.cn/docs/gRPC/
[apt-ws]: https://wiki.apipost.cn/docs/websocket/debug/
[req-history]: https://reqable.com/zh-CN/docs/rest/history
[req-col]: https://reqable.com/zh-CN/docs/rest/collection
[req-log]: https://reqable.com/zh-CN/docs/changelogs/windows/
[req-auth]: https://reqable.com/zh-CN/docs/rest/authorization
[req-proto]: https://reqable.com/zh-CN/docs/rest/protocol
