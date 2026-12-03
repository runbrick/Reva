package i18n

// Shell holds the strings of the window shell: the navigation rail, status bar,
// inspector, and page names. Owned by the shell (app.go).
type Shell struct {
	// Rail items and group labels.
	APIs, Collections, Environments, Settings string
	RailCore, RailLabs                        string
	// Titlebar navigation items.
	Workbench, History, Ready string
	// Accessible names of the navigation regions.
	RailLabel, NavLabel, SidebarLabel, SplitLabel string
	// Status bar strings.
	StatusWorkspace, StatusMockRunning, StatusMockStopped string
	StatusProxyDirect, StatusProxyActive                  string
	StatusCookiesOn, StatusCookiesOff                     string
	StatusTheme, StatusLocalBadge                         string
	// Inspector strings.
	InspectorVariables, InspectorAllResolved, InspectorNoVars string
}

var shellZh = Shell{
	APIs: "接口", Collections: "集合", Environments: "环境", Settings: "设置",
	RailCore: "CORE", RailLabs: "LABS",
	Workbench: "工作台", History: "历史记录", Ready: "就绪",
	RailLabel: "主导航", NavLabel: "页面导航", SidebarLabel: "调整侧栏宽度", SplitLabel: "调整请求与响应高度",
	StatusWorkspace: "默认工作区", StatusMockRunning: "Mock 运行中", StatusMockStopped: "Mock 已停止",
	StatusProxyDirect: "代理：直连", StatusProxyActive: "代理：已配置",
	StatusCookiesOn: "Cookie：持久化", StatusCookiesOff: "Cookie：仅内存",
	StatusTheme: "主题：%s", StatusLocalBadge: "纯本地 · Go + Viva",
	InspectorVariables: "活动变量解析", InspectorAllResolved: "已解析", InspectorNoVars: "未引用变量",
}

var shellEn = Shell{
	APIs: "APIs", Collections: "Collections", Environments: "Environments", Settings: "Settings",
	RailCore: "CORE", RailLabs: "LABS",
	Workbench: "Workbench", History: "History", Ready: "Ready",
	RailLabel: "Main navigation", NavLabel: "Page navigation", SidebarLabel: "Resize sidebar", SplitLabel: "Resize request and response",
	StatusWorkspace: "Default", StatusMockRunning: "Mock running", StatusMockStopped: "Mock stopped",
	StatusProxyDirect: "Proxy: Direct", StatusProxyActive: "Proxy: Active",
	StatusCookiesOn: "Cookies: Persistent", StatusCookiesOff: "Cookies: Session",
	StatusTheme: "Theme: %s", StatusLocalBadge: "Local-only · Go + Viva",
	InspectorVariables: "Active variables", InspectorAllResolved: "Resolved", InspectorNoVars: "No variables referenced",
}
