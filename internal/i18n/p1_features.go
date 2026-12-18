package i18n

// P1Features holds all user-visible strings for P1 capabilities:
// global variables, script variable persistence, proxy, mTLS client certs,
// persistent cookie manager, network event log, and response statistics summary.
type P1Features struct {
	// Global Variables
	GlobalsTitle       string
	GlobalsDescription string
	GlobalsPrecedence  string
	GlobalsSaved       string

	// Script Variable Write-back
	PersistScriptVars     string
	PersistScriptVarsDesc string

	// Proxy
	ProxySection       string
	ProxyURL           string
	ProxyURLDesc       string
	ProxyURLHint       string
	NoProxy            string
	NoProxyDesc        string
	NoProxyHint        string
	RequestProxy       string
	RequestProxyHint   string
	RequestNoProxy     string
	RequestNoProxyHint string

	// Client Certificates / mTLS
	CertsSection    string
	CertsDesc       string
	CertsAdd        string
	CertsEmpty      string
	CertHost        string
	CertHostHint    string
	CertPort        string
	CertPortHint    string
	CertPEM         string
	CertPEMHint     string
	CertKeyPEM      string
	CertKeyPEMHint  string
	CertCAPEM       string
	CertCAPEMHint   string
	CertNote        string
	CertNoteHint    string
	CertDelete      string
	CertEnabled     string
	CertSaved       string
	CertInvalid     string
	CertPrivateHint string
	CertCAOnlyHint  string

	// Persistent Cookie Manager
	CookiesPersistent     string
	CookiesPersistentDesc string
	CookiesManager        string
	CookiesManagerTitle   string
	CookiesFilter         string
	CookiesEmpty          string
	CookiesAdd            string
	CookiesEdit           string
	CookiesDelete         string
	CookiesClearAll       string
	CookiesClearDomain    string
	CookiesDomain         string
	CookiesPath           string
	CookiesName           string
	CookiesValue          string
	CookiesSecure         string
	CookiesHTTPOnly       string
	CookiesSave           string
	CookiesCancel         string
	CookiesInvalid        string

	// History / Network Log / Stats sub-views
	HistoryTabHistory string
	HistoryTabNetLog  string
	HistoryTabStats   string

	// Global Network Event Log
	NetLogTitle           string
	NetLogEmpty           string
	NetLogFilter          string
	NetLogErrorsOnly      string
	NetLogClear           string
	NetLogDetail          string
	NetLogSelect          string
	NetLogRequestHeaders  string
	NetLogResponseHeaders string
	NetLogTimeline        string
	NetLogDiagnostics     string
	NetLogNoHeaders       string
	NetLogNoTimeline      string
	NetLogProxy           string
	NetLogTLS             string
	NetLogClientCert      string
	NetLogSize            string
	NetLogCategory        string

	// Response Statistics Summary
	StatsTitle        string
	StatsEmpty        string
	StatsTotal        string
	StatsSuccessRate  string
	StatsAvgLatency   string
	StatsP50          string
	StatsP90          string
	StatsP95          string
	StatsP99          string
	StatsMinMax       string
	StatsTotalSize    string
	StatsAvgSize      string
	StatsStatusDist   string
	StatsLatencyDist  string
	StatsErrorCats    string
	StatsExportJSON   string
	StatsExportCSV    string
	StatsExportCopied string
	StatsNoErrors     string
}

var p1Zh = P1Features{
	GlobalsTitle:       "全局变量",
	GlobalsDescription: "跨集合与环境共享的变量，优先级：全局 < 集合 < 环境 < 脚本/捕获。",
	GlobalsPrecedence:  "优先级：全局 < 集合 < 环境 < 脚本",
	GlobalsSaved:       "全局变量已保存",

	PersistScriptVars:     "持久化脚本变量写回",
	PersistScriptVarsDesc: "允许 pm.environment.set 和 pm.globals.set 将变更写回活动环境或全局变量存储。",

	ProxySection:       "代理配置",
	ProxyURL:           "代理地址",
	ProxyURLDesc:       "全局 HTTP / HTTPS / SOCKS5 代理地址，留空则直连。",
	ProxyURLHint:       "例如 http://127.0.0.1:8080 或 socks5://127.0.0.1:1080",
	NoProxy:            "代理绕过规则",
	NoProxyDesc:        "逗号分隔的主机名、后缀或 CIDR，匹配时不走代理。",
	NoProxyHint:        "例如 localhost,127.0.0.1,.internal,10.0.0.0/8",
	RequestProxy:       "请求级代理覆盖",
	RequestProxyHint:   "留空继承全局代理；输入 direct 强制直连",
	RequestNoProxy:     "请求级绕过规则",
	RequestNoProxyHint: "留空继承全局绕过规则",

	CertsSection:    "TLS 与客户端证书（CA / mTLS）",
	CertsDesc:       "按主机和端口配置受信任的自定义 CA 证书（用于自签名或内网签发机构）或双向 TLS（mTLS）客户端证书。私钥仅保存在本机，不会随分享导出。",
	CertsAdd:        "添加证书",
	CertsEmpty:      "尚未配置 TLS 或客户端证书。",
	CertHost:        "目标主机",
	CertHostHint:    "例如 *（所有主机）、api.example.com 或 *.example.com",
	CertPort:        "端口（可选）",
	CertPortHint:    "留空匹配任意端口",
	CertPEM:         "客户端证书（可选，mTLS 时填写，PEM 或文件路径）",
	CertPEMHint:     "粘贴 PEM 内容或输入本地 .crt/.pem 路径",
	CertKeyPEM:      "客户端私钥（可选，mTLS 时填写，PEM 或文件路径）",
	CertKeyPEMHint:  "粘贴 PEM 内容或输入本地 .key/.pem 路径",
	CertCAPEM:       "CA 证书（PEM / DER 或文件路径）",
	CertCAPEMHint:   "粘贴 PEM 内容或输入本地 .crt/.pem/.cer 路径，用于信任自签名或私有 CA",
	CertNote:        "备注",
	CertNoteHint:    "可选备注，例如测试环境证书或公司根 CA",
	CertDelete:      "删除",
	CertEnabled:     "启用",
	CertSaved:       "证书已保存",
	CertInvalid:     "请填写主机，并提供有效的 CA 证书或客户端证书与私钥。",
	CertPrivateHint: "私钥已保存（已隐藏）",
	CertCAOnlyHint:  "受信任 CA 证书",

	CookiesPersistent:     "启用持久化 Cookie 存储",
	CookiesPersistentDesc: "跨请求按域名自动发送和保存 Cookie。",
	CookiesManager:        "Cookie 管理器",
	CookiesManagerTitle:   "持久化 Cookie 管理器",
	CookiesFilter:         "按域名或名称筛选",
	CookiesEmpty:          "暂无持久化 Cookie。",
	CookiesAdd:            "新增 Cookie",
	CookiesEdit:           "编辑",
	CookiesDelete:         "删除",
	CookiesClearAll:       "清空全部",
	CookiesClearDomain:    "清空当前域名",
	CookiesDomain:         "域名",
	CookiesPath:           "路径",
	CookiesName:           "名称",
	CookiesValue:          "值",
	CookiesSecure:         "Secure",
	CookiesHTTPOnly:       "HttpOnly",
	CookiesSave:           "保存",
	CookiesCancel:         "取消",
	CookiesInvalid:        "域名和名称不能为空。",

	HistoryTabHistory: "历史记录",
	HistoryTabNetLog:  "网络事件日志",
	HistoryTabStats:   "响应统计汇总",

	NetLogTitle:           "全局网络事件日志",
	NetLogEmpty:           "暂无网络事件。发送请求后会在此记录请求头、耗时阶段与错误诊断。",
	NetLogFilter:          "按 URL、方法或错误筛选",
	NetLogErrorsOnly:      "仅显示错误",
	NetLogClear:           "清空日志",
	NetLogDetail:          "事件诊断详情",
	NetLogSelect:          "选择一条网络事件查看请求/响应头与耗时阶段",
	NetLogRequestHeaders:  "请求头",
	NetLogResponseHeaders: "响应头",
	NetLogTimeline:        "连接阶段耗时",
	NetLogDiagnostics:     "错误诊断",
	NetLogNoHeaders:       "无",
	NetLogNoTimeline:      "无阶段耗时数据",
	NetLogProxy:           "代理",
	NetLogTLS:             "TLS 验证",
	NetLogClientCert:      "客户端证书",
	NetLogSize:            "响应大小",
	NetLogCategory:        "错误分类",

	StatsTitle:        "响应统计汇总",
	StatsEmpty:        "暂无可用于统计的请求记录。",
	StatsTotal:        "总请求数",
	StatsSuccessRate:  "成功率",
	StatsAvgLatency:   "平均耗时",
	StatsP50:          "P50",
	StatsP90:          "P90",
	StatsP95:          "P95",
	StatsP99:          "P99",
	StatsMinMax:       "最小 / 最大耗时",
	StatsTotalSize:    "累计响应大小",
	StatsAvgSize:      "平均响应大小",
	StatsStatusDist:   "状态码分布",
	StatsLatencyDist:  "响应时间分布",
	StatsErrorCats:    "错误自动分类",
	StatsExportJSON:   "导出 JSON",
	StatsExportCSV:    "导出 CSV",
	StatsExportCopied: "统计结果已复制到剪贴板",
	StatsNoErrors:     "无错误记录",
}

var p1En = P1Features{
	GlobalsTitle:       "Globals",
	GlobalsDescription: "Shared variables across all collections and environments. Precedence: Global < Collection < Environment < Script/Capture.",
	GlobalsPrecedence:  "Precedence: Global < Collection < Environment < Script",
	GlobalsSaved:       "Global variables saved",

	PersistScriptVars:     "Persist script variable updates",
	PersistScriptVarsDesc: "Allow pm.environment.set and pm.globals.set to write back to the active environment or global store.",

	ProxySection:       "Proxy",
	ProxyURL:           "Proxy URL",
	ProxyURLDesc:       "Global HTTP / HTTPS / SOCKS5 proxy URL. Leave empty for direct connections.",
	ProxyURLHint:       "e.g. http://127.0.0.1:8080 or socks5://127.0.0.1:1080",
	NoProxy:            "Bypass rules (No Proxy)",
	NoProxyDesc:        "Comma-separated hosts, suffixes, or CIDRs that bypass the proxy.",
	NoProxyHint:        "e.g. localhost,127.0.0.1,.internal,10.0.0.0/8",
	RequestProxy:       "Request proxy override",
	RequestProxyHint:   "Leave empty to inherit global proxy; enter 'direct' to bypass",
	RequestNoProxy:     "Request bypass rules",
	RequestNoProxyHint: "Leave empty to inherit global bypass rules",

	CertsSection:    "TLS & Client Certificates (CA / mTLS)",
	CertsDesc:       "Configure trusted custom CA certificates (for self-signed or private CAs) and/or mutual TLS (mTLS) client certificates by host and port. Private keys stay local and are never exported.",
	CertsAdd:        "Add certificate",
	CertsEmpty:      "No TLS or client certificates configured.",
	CertHost:        "Host",
	CertHostHint:    "e.g. * (all hosts), api.example.com, or *.example.com",
	CertPort:        "Port (optional)",
	CertPortHint:    "Leave empty to match any port",
	CertPEM:         "Client certificate (optional for CA-only; PEM or file path)",
	CertPEMHint:     "Paste PEM text or enter a local .crt/.pem path",
	CertKeyPEM:      "Private key (optional for CA-only; PEM or file path)",
	CertKeyPEMHint:  "Paste PEM text or enter a local .key/.pem path",
	CertCAPEM:       "CA certificate (PEM / DER or file path)",
	CertCAPEMHint:   "Paste PEM text or enter a local .crt/.pem/.cer path to trust a custom or self-signed CA",
	CertNote:        "Note",
	CertNoteHint:    "Optional note, e.g. staging cert or corporate root CA",
	CertDelete:      "Delete",
	CertEnabled:     "Enabled",
	CertSaved:       "Certificate saved",
	CertInvalid:     "Enter a host and a valid CA certificate or client certificate/key pair.",
	CertPrivateHint: "Private key stored (hidden)",
	CertCAOnlyHint:  "Trusted CA certificate",

	CookiesPersistent:     "Use persistent cookie jar",
	CookiesPersistentDesc: "Automatically send and store domain cookies across requests.",
	CookiesManager:        "Cookie Manager",
	CookiesManagerTitle:   "Persistent Cookie Manager",
	CookiesFilter:         "Filter by domain or name",
	CookiesEmpty:          "No persistent cookies stored.",
	CookiesAdd:            "Add cookie",
	CookiesEdit:           "Edit",
	CookiesDelete:         "Delete",
	CookiesClearAll:       "Clear all",
	CookiesClearDomain:    "Clear domain",
	CookiesDomain:         "Domain",
	CookiesPath:           "Path",
	CookiesName:           "Name",
	CookiesValue:          "Value",
	CookiesSecure:         "Secure",
	CookiesHTTPOnly:       "HttpOnly",
	CookiesSave:           "Save",
	CookiesCancel:         "Cancel",
	CookiesInvalid:        "Domain and name are required.",

	HistoryTabHistory: "History",
	HistoryTabNetLog:  "Network Log",
	HistoryTabStats:   "Response Stats",

	NetLogTitle:           "Global Network Event Log",
	NetLogEmpty:           "No network events yet. Sent requests will log headers, timing phases, and error diagnostics here.",
	NetLogFilter:          "Filter by URL, method, or error",
	NetLogErrorsOnly:      "Errors only",
	NetLogClear:           "Clear log",
	NetLogDetail:          "Event Diagnostics",
	NetLogSelect:          "Select a network event to inspect headers and connection timings",
	NetLogRequestHeaders:  "Request Headers",
	NetLogResponseHeaders: "Response Headers",
	NetLogTimeline:        "Connection Timeline",
	NetLogDiagnostics:     "Error Diagnostics",
	NetLogNoHeaders:       "None",
	NetLogNoTimeline:      "No timing breakdown recorded",
	NetLogProxy:           "Proxy",
	NetLogTLS:             "TLS verify",
	NetLogClientCert:      "Client cert",
	NetLogSize:            "Size",
	NetLogCategory:        "Error category",

	StatsTitle:        "Response Statistics Summary",
	StatsEmpty:        "No recorded requests available for statistics.",
	StatsTotal:        "Total Requests",
	StatsSuccessRate:  "Success Rate",
	StatsAvgLatency:   "Avg Latency",
	StatsP50:          "P50",
	StatsP90:          "P90",
	StatsP95:          "P95",
	StatsP99:          "P99",
	StatsMinMax:       "Min / Max Latency",
	StatsTotalSize:    "Total Response Size",
	StatsAvgSize:      "Avg Response Size",
	StatsStatusDist:   "Status Distribution",
	StatsLatencyDist:  "Latency Distribution",
	StatsErrorCats:    "Error Categorization",
	StatsExportJSON:   "Export JSON",
	StatsExportCSV:    "Export CSV",
	StatsExportCopied: "Statistics copied to clipboard",
	StatsNoErrors:     "No errors recorded",
}
