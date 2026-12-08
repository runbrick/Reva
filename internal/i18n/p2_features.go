package i18n

// MockServer holds UI copy for the built-in Mock Server manager.
type MockServer struct {
	Title          string
	NewServer      string
	ServerName     string
	Host           string
	Port           string
	APIKey         string
	APIKeyHint     string
	CORS           string
	DefaultDelayMs string
	GlobalScript   string
	Start          string
	Stop           string
	Running        string
	Stopped        string
	Save           string
	Delete         string
	CopyCLI        string
	Copied         string
	Routes         string
	AddRoute       string
	RouteName      string
	Method         string
	Path           string
	MatchBody      string
	ResponseStatus string
	ResponseBody   string
	RouteScript    string
	LinkedCols     string
	CallLogs       string
	RefreshLogs    string
	ClearLogs      string
	NoServers      string
	NoLogs         string
	Saved          string
}

// MCP holds UI copy for the built-in MCP Server integration panel.
type MCP struct {
	Title       string
	Description string
	CopyConfig  string
	Copied      string
	ToolsLabel  string
	StdioHint   string
}

var mockServerZh = MockServer{
	Title:          "Mock 服务",
	NewServer:      "新建 Mock 服务",
	ServerName:     "服务名称",
	Host:           "监听地址",
	Port:           "端口",
	APIKey:         "访问密钥 (x-api-key)",
	APIKeyHint:     "留空则不校验密钥",
	CORS:           "启用 CORS",
	DefaultDelayMs: "默认延迟 (ms)",
	GlobalScript:   "全局 Code Mock 脚本 (JS)",
	Start:          "启动",
	Stop:           "停止",
	Running:        "运行中",
	Stopped:        "已停止",
	Save:           "保存配置",
	Delete:         "删除服务",
	CopyCLI:        "复制无头启动命令",
	Copied:         "已复制",
	Routes:         "路由规则",
	AddRoute:       "添加路由",
	RouteName:      "路由名称",
	Method:         "方法",
	Path:           "路径 (支持 :param)",
	MatchBody:      "匹配请求体 (可选)",
	ResponseStatus: "响应状态码",
	ResponseBody:   "响应体",
	RouteScript:    "路由 Code Mock 脚本 (JS)",
	LinkedCols:     "关联集合",
	CallLogs:       "调用日志",
	RefreshLogs:    "刷新日志",
	ClearLogs:      "清空日志",
	NoServers:      "暂无 Mock 服务，点击上方按钮新建。",
	NoLogs:         "暂无调用记录。",
	Saved:          "Mock 配置已保存",
}

var mockServerEn = MockServer{
	Title:          "Mock Server",
	NewServer:      "New Mock Server",
	ServerName:     "Server Name",
	Host:           "Host",
	Port:           "Port",
	APIKey:         "API Key (x-api-key)",
	APIKeyHint:     "Leave empty to disable auth",
	CORS:           "Enable CORS",
	DefaultDelayMs: "Default Delay (ms)",
	GlobalScript:   "Global Code Mock Script (JS)",
	Start:          "Start",
	Stop:           "Stop",
	Running:        "Running",
	Stopped:        "Stopped",
	Save:           "Save Config",
	Delete:         "Delete Server",
	CopyCLI:        "Copy Headless CLI",
	Copied:         "Copied",
	Routes:         "Routes",
	AddRoute:       "Add Route",
	RouteName:      "Route Name",
	Method:         "Method",
	Path:           "Path (supports :param)",
	MatchBody:      "Match Body (optional)",
	ResponseStatus: "Status Code",
	ResponseBody:   "Response Body",
	RouteScript:    "Route Code Mock Script (JS)",
	LinkedCols:     "Linked Collections",
	CallLogs:       "Call Logs",
	RefreshLogs:    "Refresh Logs",
	ClearLogs:      "Clear Logs",
	NoServers:      "No Mock Servers yet. Click New Mock Server to create one.",
	NoLogs:         "No calls recorded yet.",
	Saved:          "Mock config saved",
}

var mcpZh = MCP{
	Title:       "MCP 服务 (AI 客户端集成)",
	Description: "通过标准 STDIO JSON-RPC 2.0 接入 Codex、Claude Desktop、Cursor 等本地 AI 客户端，只读发现集合/环境（不暴露变量明文）并受控执行请求。",
	CopyConfig:  "复制 MCP 客户端配置",
	Copied:      "已复制 MCP 配置",
	ToolsLabel:  "内置工具：list_collections, list_environments, list_requests, run_request, run_collection",
	StdioHint:   "命令入口：reva-mcp --data-dir <目录>",
}

var mcpEn = MCP{
	Title:       "MCP Server (AI Client Integration)",
	Description: "Connect Codex, Claude Desktop, or Cursor over standard STDIO JSON-RPC 2.0 to discover collections/environments (without leaking secrets) and run requests.",
	CopyConfig:  "Copy MCP Client Config",
	Copied:      "MCP config copied",
	ToolsLabel:  "Tools: list_collections, list_environments, list_requests, run_request, run_collection",
	StdioHint:   "Entrypoint: reva-mcp --data-dir <dir>",
}
