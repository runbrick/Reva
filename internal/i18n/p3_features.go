package i18n

// P3Features holds all user-visible strings for P3 features: Load Testing,
// Toolbox extras & Middleware clients, Local Capture Proxy, Editor Enhancements,
// and Plugin Manager.
type P3Features struct {
	// Load Test
	LoadTestTitle       string
	LoadTestNewPlan     string
	LoadTestSavePlan    string
	LoadTestRun         string
	LoadTestStop        string
	LoadTestRunning     string
	LoadTestExportJSON  string
	LoadTestExportCSV   string
	LoadTestMode        string
	LoadTestModeFixed   string
	LoadTestModeRampUp  string
	LoadTestModeStairs  string
	LoadTestModeSpike   string
	LoadTestPlanName    string
	LoadTestConcurrency string
	LoadTestDurationMs  string
	LoadTestRampUpMs    string
	LoadTestStairSteps  string
	LoadTestStairHoldMs string
	LoadTestSpikeBase   string
	LoadTestSpikePeak   string
	LoadTestSpikeAtMs   string
	LoadTestSpikeDurMs  string
	LoadTestSteps       string
	LoadTestAddStep     string
	LoadTestImportTab   string
	LoadTestStepURL     string
	LoadTestThinkMs     string
	LoadTestExtractors  string
	LoadTestWorkers     string
	LoadTestWorkersHint string
	LoadTestTotalReqs   string
	LoadTestTPS         string
	LoadTestErrorRate   string
	LoadTestAvgMs       string
	LoadTestP50         string
	LoadTestP90         string
	LoadTestP95         string
	LoadTestP99         string
	LoadTestMaxMs       string
	LoadTestTrend       string
	LoadTestResultTree  string
	LoadTestNoResults   string
	LoadTestSaved       string
	LoadTestExported    string

	// Toolbox Extras & Middleware
	ToolboxExtras     string
	ToolboxMiddleware string
	ToolCron          string
	ToolDiff          string
	ToolSQLFormat     string
	ToolMarkdown      string
	CronExpr          string
	CronNextRuns      string
	CronHint          string
	DiffLeft          string
	DiffRight         string
	DiffCompare       string
	DiffSummary       string
	SQLInput          string
	SQLFormatBtn      string
	MarkdownInput     string
	MarkdownPreview   string
	MWEndpoint        string
	MWUsername        string
	MWPassword        string
	MWToken           string
	MWOrg             string
	MWBucket          string
	MWMethod          string
	MWPath            string
	MWQueryBody       string
	MWModeQuery       string
	MWModeWrite       string
	MWCommand         string
	MWTopic           string
	MWActionMetadata  string
	MWActionProduce   string
	MWActionFetch     string
	MWExecute         string
	MWSaveProfile     string
	MWProfileSaved    string
	MWResult          string

	// Capture Proxy
	CaptureTitle      string
	CaptureListenAddr string
	CaptureStart      string
	CaptureStop       string
	CaptureRunning    string
	CaptureStopped    string
	CaptureFilter     string
	CaptureClear      string
	CaptureRefresh    string
	CaptureOpenTab    string
	CaptureSaveCol    string
	CaptureEmpty      string
	CaptureReqHeaders string
	CaptureReqBody    string
	CaptureResHeaders string
	CaptureResBody    string
	CaptureSavedCol   string

	// Editor Enhancements
	EditorFind         string
	EditorReplace      string
	EditorReplaceOne   string
	EditorReplaceAll   string
	EditorCase         string
	EditorFoldAll      string
	EditorUnfoldAll    string
	EditorMatches      string
	EditorDropFiles    string
	EditorDropHint     string
	EditorFileAttached string

	// Plugins
	PluginsTitle        string
	PluginsAdd          string
	PluginsEnabled      string
	PluginsDisabled     string
	PluginsID           string
	PluginsName         string
	PluginsVersion      string
	PluginsCommand      string
	PluginsArgs         string
	PluginsAction       string
	PluginsInput        string
	PluginsRun          string
	PluginsRemove       string
	PluginsResult       string
	PluginsCapabilities string
	PluginsEmpty        string
	PluginsRegistered   string
}

var p3Zh = P3Features{
	LoadTestTitle:       "性能压测",
	LoadTestNewPlan:     "新建计划",
	LoadTestSavePlan:    "保存计划",
	LoadTestRun:         "开始压测",
	LoadTestStop:        "停止压测",
	LoadTestRunning:     "压测运行中…",
	LoadTestExportJSON:  "导出 JSON",
	LoadTestExportCSV:   "导出 CSV",
	LoadTestMode:        "负载模式",
	LoadTestModeFixed:   "固定并发",
	LoadTestModeRampUp:  "递增式",
	LoadTestModeStairs:  "阶梯式",
	LoadTestModeSpike:   "尖刺式",
	LoadTestPlanName:    "计划名称",
	LoadTestConcurrency: "并发线程数",
	LoadTestDurationMs:  "持续时长 (ms)",
	LoadTestRampUpMs:    "递增时长 (ms)",
	LoadTestStairSteps:  "阶梯数",
	LoadTestStairHoldMs: "每阶梯时长 (ms)",
	LoadTestSpikeBase:   "基线并发",
	LoadTestSpikePeak:   "峰值并发",
	LoadTestSpikeAtMs:   "尖刺开始 (ms)",
	LoadTestSpikeDurMs:  "尖刺持续 (ms)",
	LoadTestSteps:       "压测步骤",
	LoadTestAddStep:     "添加步骤",
	LoadTestImportTab:   "导入当前请求",
	LoadTestStepURL:     "目标 URL",
	LoadTestThinkMs:     "思考时间 (ms)",
	LoadTestExtractors:  "提取器",
	LoadTestWorkers:     "分布式 Worker 节点",
	LoadTestWorkersHint: "可选，逗号分隔的 Worker URL（如 http://127.0.0.1:9091）",
	LoadTestTotalReqs:   "总请求数",
	LoadTestTPS:         "TPS",
	LoadTestErrorRate:   "错误率",
	LoadTestAvgMs:       "平均耗时",
	LoadTestP50:         "P50",
	LoadTestP90:         "P90",
	LoadTestP95:         "P95",
	LoadTestP99:         "P99",
	LoadTestMaxMs:       "最大耗时",
	LoadTestTrend:       "实时趋势（按秒请求量）",
	LoadTestResultTree:  "结果树（最近 200 条）",
	LoadTestNoResults:   "点击「开始压测」以查看实时指标与报告。",
	LoadTestSaved:       "已保存压测配置",
	LoadTestExported:    "已导出压测报告",

	ToolboxExtras:     "扩展工具",
	ToolboxMiddleware: "中间件客户端",
	ToolCron:          "Cron 表达式",
	ToolDiff:          "文本 Diff",
	ToolSQLFormat:     "SQL 格式化",
	ToolMarkdown:      "Markdown 预览",
	CronExpr:          "Cron 表达式（5 位或 6 位）",
	CronNextRuns:      "未来触发时间预览",
	CronHint:          "支持 5 位（分 时 日 月 周）或 6 位（秒 分 时 日 月 周）",
	DiffLeft:          "原始文本",
	DiffRight:         "对比文本",
	DiffCompare:       "开始对比",
	DiffSummary:       "变更统计",
	SQLInput:          "SQL 语句",
	SQLFormatBtn:      "格式化 SQL",
	MarkdownInput:     "Markdown 源码",
	MarkdownPreview:   "结构化预览",
	MWEndpoint:        "服务地址",
	MWUsername:        "用户名",
	MWPassword:        "密码",
	MWToken:           "Token / API Key",
	MWOrg:             "Org",
	MWBucket:          "Bucket",
	MWMethod:          "HTTP 方法",
	MWPath:            "请求路径",
	MWQueryBody:       "查询 / 请求体",
	MWModeQuery:       "查询 (Flux/InfluxQL)",
	MWModeWrite:       "写入 (Line Protocol)",
	MWCommand:         "命令（如 PING / GET key / SET k v）",
	MWTopic:           "Topic",
	MWActionMetadata:  "元数据 / Topics",
	MWActionProduce:   "发送消息",
	MWActionFetch:     "拉取消息",
	MWExecute:         "执行",
	MWSaveProfile:     "保存连接配置",
	MWProfileSaved:    "已保存中间件配置",
	MWResult:          "执行结果",

	CaptureTitle:      "代理抓包",
	CaptureListenAddr: "监听地址",
	CaptureStart:      "启动代理",
	CaptureStop:       "停止代理",
	CaptureRunning:    "运行中",
	CaptureStopped:    "已停止",
	CaptureFilter:     "过滤 URL / 主机",
	CaptureClear:      "清空",
	CaptureRefresh:    "刷新",
	CaptureOpenTab:    "在标签页打开",
	CaptureSaveCol:    "保存到集合",
	CaptureEmpty:      "暂无抓包记录。启动代理后将客户端 HTTP 代理指向监听地址即可捕获流量。",
	CaptureReqHeaders: "请求头",
	CaptureReqBody:    "请求体",
	CaptureResHeaders: "响应头",
	CaptureResBody:    "响应体",
	CaptureSavedCol:   "已保存到集合",

	EditorFind:         "查找",
	EditorReplace:      "替换",
	EditorReplaceOne:   "替换当前",
	EditorReplaceAll:   "全部替换",
	EditorCase:         "区分大小写",
	EditorFoldAll:      "折叠块",
	EditorUnfoldAll:    "展开块",
	EditorMatches:      "匹配",
	EditorDropFiles:    "拖拽或选择文件上传",
	EditorDropHint:     "支持将本地文件附加到当前请求体",
	EditorFileAttached: "已附加文件",

	PluginsTitle:        "插件管理",
	PluginsAdd:          "注册外部插件",
	PluginsEnabled:      "已启用",
	PluginsDisabled:     "已禁用",
	PluginsID:           "插件 ID",
	PluginsName:         "名称",
	PluginsVersion:      "版本",
	PluginsCommand:      "可执行命令",
	PluginsArgs:         "命令参数（空格分隔）",
	PluginsAction:       "调用动作",
	PluginsInput:        "测试输入",
	PluginsRun:          "运行插件",
	PluginsRemove:       "移除",
	PluginsResult:       "插件输出",
	PluginsCapabilities: "扩展能力",
	PluginsEmpty:        "暂无已注册插件。",
	PluginsRegistered:   "已注册插件",
}

var p3En = P3Features{
	LoadTestTitle:       "Load Test",
	LoadTestNewPlan:     "New Plan",
	LoadTestSavePlan:    "Save Plan",
	LoadTestRun:         "Start Load Test",
	LoadTestStop:        "Stop",
	LoadTestRunning:     "Load test running…",
	LoadTestExportJSON:  "Export JSON",
	LoadTestExportCSV:   "Export CSV",
	LoadTestMode:        "Load Mode",
	LoadTestModeFixed:   "Fixed",
	LoadTestModeRampUp:  "Ramp-up",
	LoadTestModeStairs:  "Stairs",
	LoadTestModeSpike:   "Spike",
	LoadTestPlanName:    "Plan Name",
	LoadTestConcurrency: "Concurrency (VUs)",
	LoadTestDurationMs:  "Duration (ms)",
	LoadTestRampUpMs:    "Ramp-up (ms)",
	LoadTestStairSteps:  "Stair Steps",
	LoadTestStairHoldMs: "Hold per Step (ms)",
	LoadTestSpikeBase:   "Base VUs",
	LoadTestSpikePeak:   "Peak VUs",
	LoadTestSpikeAtMs:   "Spike At (ms)",
	LoadTestSpikeDurMs:  "Spike Duration (ms)",
	LoadTestSteps:       "Scenario Steps",
	LoadTestAddStep:     "Add Step",
	LoadTestImportTab:   "Import Active Tab",
	LoadTestStepURL:     "Target URL",
	LoadTestThinkMs:     "Think Time (ms)",
	LoadTestExtractors:  "Extractors",
	LoadTestWorkers:     "Distributed Workers",
	LoadTestWorkersHint: "Optional comma-separated worker URLs (e.g. http://127.0.0.1:9091)",
	LoadTestTotalReqs:   "Total Requests",
	LoadTestTPS:         "TPS",
	LoadTestErrorRate:   "Error Rate",
	LoadTestAvgMs:       "Avg Latency",
	LoadTestP50:         "P50",
	LoadTestP90:         "P90",
	LoadTestP95:         "P95",
	LoadTestP99:         "P99",
	LoadTestMaxMs:       "Max Latency",
	LoadTestTrend:       "Throughput Trend (req/s)",
	LoadTestResultTree:  "Result Tree (latest 200)",
	LoadTestNoResults:   "Click Start Load Test to inspect live metrics and report.",
	LoadTestSaved:       "Load test plan saved",
	LoadTestExported:    "Load test report exported",

	ToolboxExtras:     "Extra Tools",
	ToolboxMiddleware: "Middleware Clients",
	ToolCron:          "Cron Parser",
	ToolDiff:          "Text Diff",
	ToolSQLFormat:     "SQL Formatter",
	ToolMarkdown:      "Markdown Preview",
	CronExpr:          "Cron Expression (5 or 6 fields)",
	CronNextRuns:      "Upcoming Trigger Times",
	CronHint:          "Supports 5-field (min hour dom mon dow) and 6-field (sec min hour dom mon dow)",
	DiffLeft:          "Original Text",
	DiffRight:         "Modified Text",
	DiffCompare:       "Compare",
	DiffSummary:       "Diff Summary",
	SQLInput:          "SQL Query",
	SQLFormatBtn:      "Format SQL",
	MarkdownInput:     "Markdown Source",
	MarkdownPreview:   "Structured Preview",
	MWEndpoint:        "Endpoint",
	MWUsername:        "Username",
	MWPassword:        "Password",
	MWToken:           "Token / API Key",
	MWOrg:             "Org",
	MWBucket:          "Bucket",
	MWMethod:          "HTTP Method",
	MWPath:            "Request Path",
	MWQueryBody:       "Query / Body",
	MWModeQuery:       "Query (Flux/InfluxQL)",
	MWModeWrite:       "Write (Line Protocol)",
	MWCommand:         "Command (e.g. PING / GET key / SET k v)",
	MWTopic:           "Topic",
	MWActionMetadata:  "Metadata / Topics",
	MWActionProduce:   "Produce",
	MWActionFetch:     "Fetch",
	MWExecute:         "Execute",
	MWSaveProfile:     "Save Profile",
	MWProfileSaved:    "Middleware profile saved",
	MWResult:          "Result",

	CaptureTitle:      "Proxy Capture",
	CaptureListenAddr: "Listen Address",
	CaptureStart:      "Start Proxy",
	CaptureStop:       "Stop Proxy",
	CaptureRunning:    "Running",
	CaptureStopped:    "Stopped",
	CaptureFilter:     "Filter URL / Host",
	CaptureClear:      "Clear",
	CaptureRefresh:    "Refresh",
	CaptureOpenTab:    "Open in Tab",
	CaptureSaveCol:    "Save to Collection",
	CaptureEmpty:      "No captured traffic yet. Start the proxy and point an HTTP client to the listen address.",
	CaptureReqHeaders: "Request Headers",
	CaptureReqBody:    "Request Body",
	CaptureResHeaders: "Response Headers",
	CaptureResBody:    "Response Body",
	CaptureSavedCol:   "Saved to collection",

	EditorFind:         "Find",
	EditorReplace:      "Replace",
	EditorReplaceOne:   "Replace",
	EditorReplaceAll:   "Replace All",
	EditorCase:         "Match Case",
	EditorFoldAll:      "Fold Blocks",
	EditorUnfoldAll:    "Unfold All",
	EditorMatches:      "Matches",
	EditorDropFiles:    "Drop or Choose File to Upload",
	EditorDropHint:     "Attach local files directly to the request body",
	EditorFileAttached: "File attached",

	PluginsTitle:        "Plugins",
	PluginsAdd:          "Register External Plugin",
	PluginsEnabled:      "Enabled",
	PluginsDisabled:     "Disabled",
	PluginsID:           "Plugin ID",
	PluginsName:         "Name",
	PluginsVersion:      "Version",
	PluginsCommand:      "Executable Command",
	PluginsArgs:         "Args (space-separated)",
	PluginsAction:       "Action",
	PluginsInput:        "Test Input",
	PluginsRun:          "Run Plugin",
	PluginsRemove:       "Remove",
	PluginsResult:       "Plugin Output",
	PluginsCapabilities: "Capabilities",
	PluginsEmpty:        "No plugins registered.",
	PluginsRegistered:   "Plugin registered",
}
