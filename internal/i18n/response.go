package i18n

// Response holds the strings of the response viewer. Owned by that feature's PR.
type Response struct {
	Title              string
	EmptyHint          string
	SendShortcut       string
	MacSendShortcut    string
	Sending            string
	ErrorTitle         string
	TLSErrorTitle      string
	TLSErrorHint       string
	TLSDisableAndRetry string
	TLSOpenSettings    string
	Success            string
	Received           string
	Duration           string
	Size               string
	Truncated          string
	Body               string
	Headers            string
	Tests              string
	TestsCount         string
	Pretty             string
	Raw                string
	Copy               string
	CopyError          string
	DisplayLimit       string
	HeaderName         string
	HeaderValue        string
	NoHeaders          string
	Cookies            string
	Timeline           string
	Trace              string
	TraceCount         string
	Preview            string
	Wrap               string
	CollapseAll        string
	ExpandAll          string
	CollapseLine       string
	ExpandLine         string
	OpenLink           string
	OpenLinkHint       string
	CodeBody           string
	Search             string
	SearchHint         string
	NextMatch          string
	PreviousMatch      string
	CloseSearch        string
	MatchCount         string
	NoMatches          string
	NoCookies          string
	CookieDomain       string
	CookiePath         string
	CookieExpires      string
	CookieHTTPOnly     string
	CookieSecure       string
	Yes                string
	No                 string
	SessionCookie      string
	NoTimeline         string
	Total              string
	PhaseDNS           string
	PhaseConnect       string
	PhaseTLS           string
	PhaseSend          string
	PhaseWait          string
	PhaseDownload      string
	PhaseOther         string
	PhaseDuration      string
	PreviewUnavailable string
	EmptyPreview       string
	SSEEvents          string
	SSEConnected       string
	SSEDisconnect      string
	SSEDisconnected    string
	SSEEnded           string
	SSETimedOut        string
	SSEFailed          string
	SSEOverflow        string
	SSEEmpty           string
	SSEEventNumber     string
	SSEEventType       string
	SSEEventID         string
	TraceDetail        ResponseTrace
}

type ResponseTrace struct {
	Empty, Title, SummarySingle, SummaryMulti                   string
	FinalURL, CopyURL, CopyTrace, CopiedURL, CopiedTrace        string
	CopyError, HopTitle, FinalHop, RedirectHop, FailedHop       string
	RequestURL, Host, RemoteAddr, DNS, Proxy, Direct            string
	Protocol, Connection, ConnReused, ConnNew, TLS, TLSInsecure string
	RedirectTo, RequestHeaders, NoRequestHeaders                string
	RequestBody, BodyTruncated                                  string
	ResponseHeaders, ShowResponseHeaders, HideResponseHeaders   string
	Error                                                       string
}

var responseZh = Response{
	SSEEvents: "SSE 事件", SSEConnected: "流已连接", SSEDisconnect: "断开连接", SSEDisconnected: "已断开连接",
	SSEEnded: "流已结束", SSETimedOut: "流已超时", SSEFailed: "读取事件流失败",
	SSEOverflow: "部分事件超出查看上限，无法显示。", SSEEmpty: "暂无完整事件。",
	SSEEventNumber: "事件 %d", SSEEventType: "类型：%s", SSEEventID: "ID：%s",
	Title: "响应", EmptyHint: "发送请求后，响应会显示在这里", SendShortcut: "Ctrl + Enter", MacSendShortcut: "⌘ + Enter",
	Sending: "正在发送请求…", ErrorTitle: "请求失败",
	TLSErrorTitle:      "TLS 证书校验失败",
	TLSErrorHint:       "常见于自签名证书、内网私有 CA 或抓包/代理证书。你可以为当前请求关闭 TLS 验证并重试，或在设置中添加受信任的 CA 证书。",
	TLSDisableAndRetry: "关闭此请求 TLS 验证并重试",
	TLSOpenSettings:    "打开 TLS 与证书设置",
	Success:            "请求成功", Received: "接口响应已返回",
	Duration: "耗时", Size: "大小", Truncated: "响应内容已被截断。",
	Body: "响应", Headers: "响应头", Tests: "测试", TestsCount: "测试 (%d)",
	Pretty: "美化", Raw: "原生", Copy: "复制正文", CopyError: "无法复制正文",
	DisplayLimit: "仅显示正文的前 2 MiB；复制按钮可复制完整的已接收正文。",
	HeaderName:   "名称", HeaderValue: "值", NoHeaders: "没有响应头。",
	Cookies: "Cookie", Timeline: "时间线", Trace: "请求链路", TraceCount: "请求链路 (%d)", Preview: "预览", Wrap: "自动换行",
	CollapseAll: "全部折叠", ExpandAll: "全部展开", CollapseLine: "折叠第 %d 行", ExpandLine: "展开第 %d 行",
	OpenLink: "点击以新请求打开 %s", OpenLinkHint: "点击生成新请求",
	CodeBody: "响应正文",
	Search:   "查找正文", SearchHint: "查找…", NextMatch: "下一个匹配", PreviousMatch: "上一个匹配", CloseSearch: "关闭查找", MatchCount: "%d / %d", NoMatches: "没有匹配项",
	NoCookies: "没有响应 Cookie。", CookieDomain: "域名", CookiePath: "路径", CookieExpires: "过期时间", CookieHTTPOnly: "HttpOnly", CookieSecure: "Secure",
	Yes: "是", No: "否", SessionCookie: "会话", NoTimeline: "没有时间线数据。", Total: "总耗时",
	PhaseDNS: "DNS 查询", PhaseConnect: "建立连接", PhaseTLS: "TLS 握手", PhaseSend: "发送请求", PhaseWait: "等待响应", PhaseDownload: "下载响应", PhaseOther: "其他",
	PhaseDuration:      "%.2f ms",
	PreviewUnavailable: "此响应无法预览。", EmptyPreview: "HTML 中没有可显示的文本。",
	TraceDetail: ResponseTrace{
		Empty:               "此响应没有请求链路记录。",
		Title:               "请求链路",
		SummarySingle:       "共 1 跳（无重定向）",
		SummaryMulti:        "共 %d 跳（含 %d 次重定向）",
		FinalURL:            "最终请求 URL",
		CopyURL:             "复制 URL",
		CopyTrace:           "复制完整链路",
		CopiedURL:           "已复制最终 URL",
		CopiedTrace:         "已复制完整请求链路",
		CopyError:           "无法复制到剪贴板",
		HopTitle:            "第 %d 跳",
		FinalHop:            "最终响应",
		RedirectHop:         "重定向",
		FailedHop:           "请求失败",
		RequestURL:          "实际请求 URL",
		Host:                "Host",
		RemoteAddr:          "远端地址",
		DNS:                 "DNS 解析",
		Proxy:               "代理",
		Direct:              "直连",
		Protocol:            "协议",
		Connection:          "连接",
		ConnReused:          "复用连接",
		ConnNew:             "新建连接",
		TLS:                 "TLS",
		TLSInsecure:         "跳过证书校验",
		RedirectTo:          "跳转 Location",
		RequestHeaders:      "实际发送的请求头 (%d)",
		NoRequestHeaders:    "无请求头",
		RequestBody:         "实际发送的请求体 (%s，%s)",
		BodyTruncated:       "仅展示前 8 KiB",
		ResponseHeaders:     "该跳响应头 (%d)",
		ShowResponseHeaders: "展开该跳响应头 (%d)",
		HideResponseHeaders: "收起该跳响应头 (%d)",
		Error:               "错误",
	},
}

var responseEn = Response{
	SSEEvents: "SSE events", SSEConnected: "Stream connected", SSEDisconnect: "Disconnect", SSEDisconnected: "Disconnected",
	SSEEnded: "Stream ended", SSETimedOut: "Stream timed out", SSEFailed: "Could not read the event stream",
	SSEOverflow: "Some events exceeded the inspection limits and could not be shown.", SSEEmpty: "No complete events yet.",
	SSEEventNumber: "Event %d", SSEEventType: "Type: %s", SSEEventID: "ID: %s",
	Title: "Response", EmptyHint: "Send a request to see the response", SendShortcut: "Ctrl + Enter", MacSendShortcut: "⌘ + Enter",
	Sending: "Sending request…", ErrorTitle: "Request failed",
	TLSErrorTitle:      "TLS certificate verification failed",
	TLSErrorHint:       "This commonly happens with self-signed certificates, private or corporate CAs, or HTTPS proxies. You can disable TLS verification for this request and retry, or add a trusted CA certificate in Settings.",
	TLSDisableAndRetry: "Disable TLS verification & retry",
	TLSOpenSettings:    "Open TLS & certificate settings",
	Success:            "Request succeeded", Received: "Response received",
	Duration: "Time", Size: "Size", Truncated: "The response body was truncated.",
	Body: "Response", Headers: "Headers", Tests: "Tests", TestsCount: "Tests (%d)",
	Pretty: "Pretty", Raw: "Raw", Copy: "Copy body", CopyError: "Could not copy body",
	DisplayLimit: "Showing only the first 2 MiB of the body; Copy copies the full received body.",
	HeaderName:   "Name", HeaderValue: "Value", NoHeaders: "No response headers.",
	Cookies: "Cookies", Timeline: "Timeline", Trace: "Trace", TraceCount: "Trace (%d)", Preview: "Preview", Wrap: "Word wrap",
	CollapseAll: "Collapse all", ExpandAll: "Expand all", CollapseLine: "Collapse line %d", ExpandLine: "Expand line %d",
	OpenLink: "Open in new request: %s", OpenLinkHint: "Click to create a new request",
	CodeBody: "Response body",
	Search:   "Find in body", SearchHint: "Find…", NextMatch: "Next match", PreviousMatch: "Previous match", CloseSearch: "Close find", MatchCount: "%d / %d", NoMatches: "No matches",
	NoCookies: "No response cookies.", CookieDomain: "Domain", CookiePath: "Path", CookieExpires: "Expires", CookieHTTPOnly: "HttpOnly", CookieSecure: "Secure",
	Yes: "Yes", No: "No", SessionCookie: "Session", NoTimeline: "No timeline data.", Total: "Total",
	PhaseDNS: "DNS lookup", PhaseConnect: "Connect", PhaseTLS: "TLS handshake", PhaseSend: "Send request", PhaseWait: "Wait for response", PhaseDownload: "Download", PhaseOther: "Other",
	PhaseDuration:      "%.2f ms",
	PreviewUnavailable: "Preview is not available for this response.", EmptyPreview: "This HTML has no visible text.",
	TraceDetail: ResponseTrace{
		Empty:               "No request trace is available for this response.",
		Title:               "Request chain",
		SummarySingle:       "1 hop (no redirects)",
		SummaryMulti:        "%d hops (%d redirects)",
		FinalURL:            "Final URL",
		CopyURL:             "Copy URL",
		CopyTrace:           "Copy trace",
		CopiedURL:           "Final URL copied",
		CopiedTrace:         "Request trace copied",
		CopyError:           "Could not copy to clipboard",
		HopTitle:            "Hop %d",
		FinalHop:            "Final",
		RedirectHop:         "Redirect",
		FailedHop:           "Failed",
		RequestURL:          "Wire URL",
		Host:                "Host",
		RemoteAddr:          "Remote",
		DNS:                 "DNS",
		Proxy:               "Proxy",
		Direct:              "Direct",
		Protocol:            "Protocol",
		Connection:          "Connection",
		ConnReused:          "Reused",
		ConnNew:             "New",
		TLS:                 "TLS",
		TLSInsecure:         "Verify off",
		RedirectTo:          "Location",
		RequestHeaders:      "Sent request headers (%d)",
		NoRequestHeaders:    "No request headers",
		RequestBody:         "Sent request body (%s, %s)",
		BodyTruncated:       "Showing first 8 KiB",
		ResponseHeaders:     "Hop response headers (%d)",
		ShowResponseHeaders: "Show hop response headers (%d)",
		HideResponseHeaders: "Hide hop response headers (%d)",
		Error:               "Error",
	},
}
