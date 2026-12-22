package i18n

// Request holds the strings of the request editor. Owned by that feature's PR.
type Request struct {
	Bearer, AuthInherit, AuthMissingContext, AuthParentNone                              string
	AuthFromCollection, AuthFromFolder, AuthError, AuthInvalid                           string
	CURLFailed, AuthUnsupported                                                          string
	Title, Method, Send, SendCaption, SendAccessible, Save, Cancel                       string
	Params, Headers, Body, Auth, Scripts                                                 string
	None, Raw, FormData, URLEncoded, Binary                                              string
	BodyText, BodyTextPlaceholder, ContentType, Format, InvalidJSON, InvalidXML          string
	Text, File, FilePath, FilePathPlaceholder, Browse, Enabled                           string
	Basic, APIKey, Token, TokenPlaceholder, Username, UsernamePlaceholder, Password      string
	PasswordPlaceholder, APIKeyName, APIKeyNamePlaceholder, APIKeyValue                  string
	APIKeyValuePlaceholder, APIKeyLocation, InHeader, InQuery                            string
	URL, SendMenu, SendDownload, CopyCURL, DownloadName, DownloadAllFiles                string
	Settings, Timeout, FollowRedirects, VerifyTLS                                        string
	CookieSessionEnabled, CookieSessionClear, CookieSessionHistoryError                  string
	Inherit, On, Off, TimeoutHelp                                                        string
	ParamName, ParamValue, HeaderName, HeaderValue                                       string
	Description, AddParam, AddHeader, BulkEdit, TableEdit                                string
	BulkContent, BulkHelp, BulkPlaceholder                                               string
	GraphQLQuery, GraphQLQueryPlaceholder, GraphQLVariables, GraphQLRaw, GraphQLEdit     string
	GraphQLSchemaLoad, GraphQLSchemaCancel, GraphQLSchemaLoading, GraphQLSchemaCanceled  string
	GraphQLSchemaFilter, GraphQLSchemaNoMatches, GraphQLSchemaEmpty                      string
	GraphQLSchemaFailed, GraphQLSchemaEndpoint, GraphQLSchemaTooLarge, GraphQLSchemaHTTP string
	GraphQLSchemaInvalid, GraphQLSchemaRejected                                          string
	QueryParameters                                                                      string
	VarValue, VarRawValue, VarEmptyValue                                                 string
	VarScopeEnv, VarScopeCollectionEnv, VarScopeGlobalEnv                                string
	VarScopeCollection, VarScopeGlobal, VarScopeDynamic, VarScopeUnresolved              string
	VarDefineValue, VarAddTo, VarNoCollection, VarChooseEnv, VarCreateEnv                string
	VarURLVariables, VarSaveConflict, VarSaveFailed, VarSaved                            string
	VarUnresolvedHint, VarUnresolvedNoEnv                                                string
	DefaultHeadersHidden, DefaultHeadersShow, DefaultHeadersHide                         string
	DefaultHeaderBadge, DefaultHeaderEditedBadge, DefaultHeaderReset, DefaultHeaderAuto  string
	DefaultHeaderDescUA, DefaultHeaderDescHost, DefaultHeaderDescEncoding                string
	DefaultHeaderDescConnection, DefaultHeaderDescContentType                            string
}

var requestZh = Request{
	CookieSessionEnabled: "使用临时 Cookie 会话", CookieSessionClear: "清空手动 Cookie 会话", CookieSessionHistoryError: "请求失败（未保存错误详情）",
	QueryParameters: "查询参数",
	Bearer:          "Bearer", AuthInherit: "继承父级认证", AuthMissingContext: "无法继承认证：所属集合或请求项已不存在，请重新打开请求或选择独立认证。",
	AuthParentNone: "父级已禁用认证，不会自动添加凭据。", AuthFromCollection: "%s · 来自集合「%s」", AuthFromFolder: "%s · 来自文件夹「%s」",
	AuthError: "认证错误", AuthInvalid: "认证配置无效，请检查认证类型、密钥位置及请求头名称和值。", CURLFailed: "无法生成 cURL，请检查 URL 查询参数。",
	AuthUnsupported: "不支持的认证类型",
	GraphQLQuery:    "GraphQL 查询", GraphQLQueryPlaceholder: "query {\n  ...\n}", GraphQLVariables: "GraphQL 变量（JSON）", GraphQLRaw: "编辑 JSON", GraphQLEdit: "编辑 GraphQL",
	GraphQLSchemaLoad: "加载模式", GraphQLSchemaCancel: "取消加载模式", GraphQLSchemaLoading: "正在加载 GraphQL 模式…", GraphQLSchemaCanceled: "已取消加载模式。",
	GraphQLSchemaFilter: "筛选根字段", GraphQLSchemaNoMatches: "没有匹配的根字段。", GraphQLSchemaEmpty: "此模式没有可显示的根字段。",
	GraphQLSchemaFailed: "无法加载 GraphQL 模式，请检查端点与网络连接。", GraphQLSchemaEndpoint: "请输入 GraphQL 端点 URL。", GraphQLSchemaTooLarge: "模式响应超过 512 KiB。",
	GraphQLSchemaHTTP: "端点返回了非成功 HTTP 状态。", GraphQLSchemaInvalid: "端点未返回有效的 GraphQL 内省结果。", GraphQLSchemaRejected: "GraphQL 端点返回了内省错误，可能已禁用内省。",
	Title: "请求", Method: "方法", Send: "Send / 发送", SendCaption: "发送", SendAccessible: "Send / 发送", Save: "保存", Cancel: "取消",
	Params: "参数", Headers: "请求头", Body: "请求体", Auth: "认证", Scripts: "脚本",
	None: "无", Raw: "原始文本", FormData: "表单数据", URLEncoded: "网址编码表单", Binary: "二进制",
	BodyText: "请求体内容", BodyTextPlaceholder: "输入请求体内容…", ContentType: "内容类型", Format: "格式化", InvalidJSON: "JSON 格式无效", InvalidXML: "XML 格式无效",
	Text: "文本", File: "文件", FilePath: "文件路径", FilePathPlaceholder: "选择或输入本地文件路径", Browse: "浏览", Enabled: "启用",
	Basic: "基本认证", APIKey: "API 密钥", Token: "令牌", TokenPlaceholder: "输入 Bearer 令牌（支持 {{变量}}）", Username: "用户名", UsernamePlaceholder: "输入用户名", Password: "密码", PasswordPlaceholder: "输入密码",
	APIKeyName: "密钥名称", APIKeyNamePlaceholder: "例如 X-API-Key", APIKeyValue: "密钥值", APIKeyValuePlaceholder: "输入 API 密钥值", APIKeyLocation: "密钥位置", InHeader: "请求头", InQuery: "查询参数",
	URL: "URL", SendMenu: "发送选项", SendDownload: "发送并下载", CopyCURL: "复制为 cURL", DownloadName: "响应.bin", DownloadAllFiles: "所有文件",
	Settings: "请求设置", Timeout: "超时（毫秒）", FollowRedirects: "跟随重定向", VerifyTLS: "验证 TLS 证书",
	Inherit: "继承", On: "开启", Off: "关闭", TimeoutHelp: "留空以继承全局设置；输入大于 0 的毫秒数。",
	ParamName: "参数名", ParamValue: "参数值", HeaderName: "请求头名称", HeaderValue: "请求头值",
	Description: "描述", AddParam: "添加参数", AddHeader: "添加请求头", BulkEdit: "批量编辑", TableEdit: "表格编辑",
	BulkContent: "批量参数", BulkHelp: "每行 key: value，禁用的行以 // 开头。描述保留在表格中。", BulkPlaceholder: "key: value\n// disabled: value",
	VarValue: "当前值", VarRawValue: "原始模板", VarEmptyValue: "（空值）",
	VarScopeEnv: "环境 · %s", VarScopeCollectionEnv: "集合环境 · %s", VarScopeGlobalEnv: "全局环境 · %s",
	VarScopeCollection: "集合 · %s", VarScopeGlobal: "全局变量",
	VarScopeDynamic: "动态变量", VarScopeUnresolved: "未定义",
	VarDefineValue: "?????", VarAddTo: "???", VarNoCollection: "?????", VarChooseEnv: "??????", VarCreateEnv: "????",
	VarURLVariables: "URL ????", VarSaveConflict: "?????????????????????",
	VarSaveFailed: "???????????", VarSaved: "?????",
	VarUnresolvedHint:            "当前环境、集合和全局变量中均未定义此变量。",
	VarUnresolvedNoEnv:           "当前未选择环境，请切换环境或在集合/全局变量中定义。",
	DefaultHeadersHidden:         "%d 个隐藏的默认请求头",
	DefaultHeadersShow:           "显示默认请求头",
	DefaultHeadersHide:           "隐藏默认请求头",
	DefaultHeaderBadge:           "默认",
	DefaultHeaderEditedBadge:     "已修改",
	DefaultHeaderReset:           "恢复默认",
	DefaultHeaderAuto:            "根据 URL 自动计算",
	DefaultHeaderDescUA:          "Reva 默认 User-Agent",
	DefaultHeaderDescHost:        "根据请求 URL 自动计算",
	DefaultHeaderDescEncoding:    "自动支持 gzip 压缩响应",
	DefaultHeaderDescConnection:  "复用 HTTP 连接",
	DefaultHeaderDescContentType: "根据请求体类型自动设置",
}

var requestEn = Request{
	CookieSessionEnabled: "Use temporary cookie sessions", CookieSessionClear: "Clear manual cookie sessions", CookieSessionHistoryError: "Request failed (details not saved)",
	QueryParameters: "Query parameters",
	Bearer:          "Bearer", AuthInherit: "Inherit", AuthMissingContext: "Cannot inherit authentication: the collection or request item is missing. Reopen the request or select its own authentication.",
	AuthParentNone: "Authentication is disabled by the parent; no credentials will be generated.", AuthFromCollection: "%s · From collection “%s”", AuthFromFolder: "%s · From folder “%s”",
	AuthError: "Authentication error", AuthInvalid: "Invalid authentication configuration. Check the scheme, API key placement, and header name and value.", CURLFailed: "Cannot generate cURL. Check the URL query parameters.",
	AuthUnsupported: "Unsupported authentication",
	GraphQLQuery:    "GraphQL query", GraphQLQueryPlaceholder: "query {\n  ...\n}", GraphQLVariables: "GraphQL variables (JSON)", GraphQLRaw: "Edit JSON", GraphQLEdit: "Edit GraphQL",
	GraphQLSchemaLoad: "Load schema", GraphQLSchemaCancel: "Cancel schema load", GraphQLSchemaLoading: "Loading GraphQL schema…", GraphQLSchemaCanceled: "Schema load canceled.",
	GraphQLSchemaFilter: "Filter root fields", GraphQLSchemaNoMatches: "No matching root fields.", GraphQLSchemaEmpty: "This schema has no root fields to display.",
	GraphQLSchemaFailed: "Could not load the GraphQL schema. Check the endpoint and connection.", GraphQLSchemaEndpoint: "Enter a GraphQL endpoint URL.", GraphQLSchemaTooLarge: "The schema response exceeds 512 KiB.",
	GraphQLSchemaHTTP: "The endpoint returned an unsuccessful HTTP status.", GraphQLSchemaInvalid: "The endpoint did not return a valid GraphQL introspection result.", GraphQLSchemaRejected: "The endpoint returned GraphQL introspection errors. Introspection may be disabled.",
	Title: "Request", Method: "Method", Send: "Send", SendCaption: "Send", SendAccessible: "Send", Save: "Save", Cancel: "Cancel",
	Params: "Params", Headers: "Headers", Body: "Body", Auth: "Authorization", Scripts: "Scripts",
	None: "None", Raw: "Raw", FormData: "Form data", URLEncoded: "URL encoded", Binary: "Binary",
	BodyText: "Body content", BodyTextPlaceholder: "Enter request body...", ContentType: "Content type", Format: "Format", InvalidJSON: "Invalid JSON", InvalidXML: "Invalid XML",
	Text: "Text", File: "File", FilePath: "File path", FilePathPlaceholder: "Choose or enter a local file path", Browse: "Browse", Enabled: "Enabled",
	Basic: "Basic", APIKey: "API key", Token: "Token", TokenPlaceholder: "Enter Bearer token (supports {{var}})", Username: "Username", UsernamePlaceholder: "Enter username", Password: "Password", PasswordPlaceholder: "Enter password",
	APIKeyName: "API key name", APIKeyNamePlaceholder: "e.g. X-API-Key", APIKeyValue: "API key value", APIKeyValuePlaceholder: "Enter API key value", APIKeyLocation: "API key location", InHeader: "In header", InQuery: "In query",
	URL: "URL", SendMenu: "Send options", SendDownload: "Send and download", CopyCURL: "Copy as cURL", DownloadName: "response.bin", DownloadAllFiles: "All files",
	Settings: "Request settings", Timeout: "Timeout (ms)", FollowRedirects: "Follow redirects", VerifyTLS: "Verify TLS",
	Inherit: "Inherit", On: "On", Off: "Off", TimeoutHelp: "Leave empty to inherit global settings; enter a positive number of milliseconds.",
	ParamName: "Name", ParamValue: "Value", HeaderName: "Name", HeaderValue: "Value",
	Description: "Description", AddParam: "Add parameter", AddHeader: "Add header", BulkEdit: "Bulk edit", TableEdit: "Table edit",
	BulkContent: "Bulk parameters", BulkHelp: "One key: value per line; prefix disabled rows with //. Descriptions stay in the table.", BulkPlaceholder: "key: value\n// disabled: value",
	VarValue: "Value", VarRawValue: "Raw template", VarEmptyValue: "(empty)",
	VarScopeEnv: "Env · %s", VarScopeCollectionEnv: "Collection env · %s", VarScopeGlobalEnv: "Global env · %s",
	VarScopeCollection: "Collection · %s", VarScopeGlobal: "Global",
	VarScopeDynamic: "Dynamic", VarScopeUnresolved: "Unresolved",
	VarDefineValue: "Enter variable value", VarAddTo: "Add to", VarNoCollection: "No collection available", VarChooseEnv: "Choose existing environment", VarCreateEnv: "Create environment",
	VarURLVariables: "Variables in URL", VarSaveConflict: "Save or discard the pending variable edits in this scope first.",
	VarSaveFailed: "Could not save the variable. Try again.", VarSaved: "Variable saved",
	VarUnresolvedHint:            "Not defined in the active environment, collection, or global variables.",
	VarUnresolvedNoEnv:           "No active environment selected. Switch environments or define it in collection or global variables.",
	DefaultHeadersHidden:         "%d hidden default headers",
	DefaultHeadersShow:           "Show default headers",
	DefaultHeadersHide:           "Hide default headers",
	DefaultHeaderBadge:           "Default",
	DefaultHeaderEditedBadge:     "Modified",
	DefaultHeaderReset:           "Reset to default",
	DefaultHeaderAuto:            "Calculated from URL",
	DefaultHeaderDescUA:          "Reva default User-Agent",
	DefaultHeaderDescHost:        "Calculated from request URL",
	DefaultHeaderDescEncoding:    "Automatic gzip decompression",
	DefaultHeaderDescConnection:  "HTTP persistent connection",
	DefaultHeaderDescContentType: "Calculated from request body",
}
