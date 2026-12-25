package i18n

// P3Features holds all user-visible strings for P3 features: Load Testing,
// Local Capture Proxy, Editor Enhancements, and Plugin Manager.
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
	LoadTestExportJTL   string
	LoadTestExportHTML  string
	LoadTestImportJMX   string
	LoadTestExportJMX   string
	LoadTestJMXImported string
	LoadTestJMXExported string
	LoadTestImportCol   string
	LoadTestColImported string
	LoadTestDeletePlan  string
	LoadTestMode        string
	LoadTestModeFixed   string
	LoadTestModeRampUp  string
	LoadTestModeStairs  string
	LoadTestModeSpike   string
	LoadTestPlanName    string
	LoadTestConcurrency string
	LoadTestDurationMs  string
	LoadTestIterations  string
	LoadTestStartupMs   string
	LoadTestTargetTPS   string
	LoadTestOnError     string
	LoadTestErrContinue string
	LoadTestErrNextLoop string
	LoadTestErrStopVU   string
	LoadTestErrStopTest string
	LoadTestCookieMgr   string
	LoadTestCookieClear string
	LoadTestRampUpMs    string
	LoadTestStairSteps  string
	LoadTestStairHoldMs string
	LoadTestSpikeBase   string
	LoadTestSpikePeak   string
	LoadTestSpikeAtMs   string
	LoadTestSpikeDurMs  string
	LoadTestTabSteps    string
	LoadTestTabData     string
	LoadTestSteps       string
	LoadTestAddStep     string
	LoadTestImportTab   string
	LoadTestStepName    string
	LoadTestStepURL     string
	LoadTestStepDetail  string
	LoadTestThinkMs     string
	LoadTestTimerKind   string
	LoadTestTimerConst  string
	LoadTestTimerUnif   string
	LoadTestTimerGauss  string
	LoadTestTimerPoiss  string
	LoadTestTimerRange  string
	LoadTestSyncUsers   string
	LoadTestSyncTimeout string
	LoadTestFlowControl string
	LoadTestStepDisable string
	LoadTestOnceOnly    string
	LoadTestLoopCount   string
	LoadTestWeight      string
	LoadTestCondition   string
	LoadTestAssertions  string
	LoadTestAddAssert   string
	LoadTestAssertKind  string
	LoadTestAssertOp    string
	LoadTestAssertField string
	LoadTestAssertVal   string
	LoadTestAssertNot   string
	LoadTestAssumeOK    string
	LoadTestExtractors  string
	LoadTestAddExtract  string
	LoadTestExtName     string
	LoadTestExtKind     string
	LoadTestExtSource   string
	LoadTestExtRight    string
	LoadTestExtDefault  string
	LoadTestCSVTitle    string
	LoadTestCSVEnable   string
	LoadTestCSVPath     string
	LoadTestCSVPick     string
	LoadTestCSVInline   string
	LoadTestCSVVars     string
	LoadTestCSVDelim    string
	LoadTestCSVRecycle  string
	LoadTestCSVStopEOF  string
	LoadTestCSVShareAll string
	LoadTestCSVShareVU  string
	LoadTestHTTPDef     string
	LoadTestBaseURL     string
	LoadTestTimeoutMs   string
	LoadTestDefHeaders  string
	LoadTestAddHeader   string
	LoadTestVariables   string
	LoadTestAddVar      string
	LoadTestThresholds  string
	LoadTestMaxErrPct   string
	LoadTestMaxAvgMs    string
	LoadTestMaxP95Ms    string
	LoadTestMaxP99Ms    string
	LoadTestMinTPS      string
	LoadTestMinApdex    string
	LoadTestApdexSat    string
	LoadTestApdexTol    string
	LoadTestWorkers     string
	LoadTestWorkersHint string
	LoadTestTotalReqs   string
	LoadTestTPS         string
	LoadTestErrorRate   string
	LoadTestApdex       string
	LoadTestRecvKB      string
	LoadTestAvgMs       string
	LoadTestP50         string
	LoadTestP90         string
	LoadTestP95         string
	LoadTestP99         string
	LoadTestMaxMs       string
	LoadTestSLAPass     string
	LoadTestSLAFail     string
	LoadTestAggregate   string
	LoadTestTopErrors   string
	LoadTestTrend       string
	LoadTestResultTree  string
	LoadTestNoResults   string
	LoadTestSaved       string
	LoadTestExported    string

	// Capture Proxy
	CaptureTitle           string
	CaptureListenAddr      string
	CaptureStart           string
	CaptureStop            string
	CaptureRunning         string
	CaptureStopped         string
	CaptureFilter          string
	CaptureMethod          string
	CaptureClear           string
	CaptureRefresh         string
	CaptureOpenTab         string
	CaptureSaveCol         string
	CaptureSendLoadTest    string
	CaptureSendAllLoadTest string
	CaptureSentLoadTest    string
	CaptureEmpty           string
	CaptureReqHeaders      string
	CaptureReqBody         string
	CaptureResHeaders      string
	CaptureResBody         string
	CaptureSavedCol        string

	// Editor Enhancements
	EditorFind         string
	EditorReplace      string
	EditorReplaceOne   string
	EditorReplaceAll   string
	EditorCase         string
	EditorPrevious     string
	EditorNext         string
	EditorWholeWord    string
	EditorRegex        string
	EditorInvalidRegex string
	EditorQuery        string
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
	LoadTestExportJTL:   "导出 JTL",
	LoadTestExportHTML:  "导出 HTML 报告",
	LoadTestImportJMX:   "导入 JMX",
	LoadTestExportJMX:   "导出 JMX",
	LoadTestJMXImported: "已导入 JMeter 计划",
	LoadTestJMXExported: "已导出 JMeter .jmx 文件",
	LoadTestImportCol:   "导入集合请求",
	LoadTestColImported: "已从集合导入请求步骤",
	LoadTestDeletePlan:  "删除计划",
	LoadTestMode:        "负载模式与线程组",
	LoadTestModeFixed:   "固定并发",
	LoadTestModeRampUp:  "递增式",
	LoadTestModeStairs:  "阶梯式",
	LoadTestModeSpike:   "尖刺式",
	LoadTestPlanName:    "计划名称",
	LoadTestConcurrency: "并发线程数",
	LoadTestDurationMs:  "持续时长 (ms)",
	LoadTestIterations:  "每线程循环次数",
	LoadTestStartupMs:   "启动延迟 (ms)",
	LoadTestTargetTPS:   "恒定吞吐限制 (TPS)",
	LoadTestOnError:     "错误策略",
	LoadTestErrContinue: "继续",
	LoadTestErrNextLoop: "下一次循环",
	LoadTestErrStopVU:   "停止当前线程",
	LoadTestErrStopTest: "停止整个测试",
	LoadTestCookieMgr:   "启用每 VU Cookie 管理器",
	LoadTestCookieClear: "每次迭代清空 Cookie",
	LoadTestRampUpMs:    "递增时长 (ms)",
	LoadTestStairSteps:  "阶梯数",
	LoadTestStairHoldMs: "每阶梯时长 (ms)",
	LoadTestSpikeBase:   "基线并发",
	LoadTestSpikePeak:   "峰值并发",
	LoadTestSpikeAtMs:   "尖刺开始 (ms)",
	LoadTestSpikeDurMs:  "尖刺持续 (ms)",
	LoadTestTabSteps:    "场景步骤与断言",
	LoadTestTabData:     "CSV 数据 / 默认配置 / SLA",
	LoadTestSteps:       "压测步骤",
	LoadTestAddStep:     "添加步骤",
	LoadTestImportTab:   "导入当前请求",
	LoadTestStepName:    "步骤名称",
	LoadTestStepURL:     "目标 URL",
	LoadTestStepDetail:  "选中步骤高级配置",
	LoadTestThinkMs:     "思考时间 / 延迟 (ms)",
	LoadTestTimerKind:   "定时器类型",
	LoadTestTimerConst:  "固定定时器",
	LoadTestTimerUnif:   "均匀随机",
	LoadTestTimerGauss:  "高斯随机",
	LoadTestTimerPoiss:  "泊松随机",
	LoadTestTimerRange:  "随机抖动/偏差 (ms)",
	LoadTestSyncUsers:   "集合点人数 (SyncTimer)",
	LoadTestSyncTimeout: "集合点超时 (ms)",
	LoadTestFlowControl: "逻辑控制器",
	LoadTestStepDisable: "禁用步骤",
	LoadTestOnceOnly:    "仅执行一次",
	LoadTestLoopCount:   "步骤循环次数",
	LoadTestWeight:      "吞吐权重 (%)",
	LoadTestCondition:   "执行条件 (IfController)",
	LoadTestAssertions:  "响应断言",
	LoadTestAddAssert:   "添加断言",
	LoadTestAssertKind:  "断言类型",
	LoadTestAssertOp:    "运算符",
	LoadTestAssertField: "字段 / JSONPath",
	LoadTestAssertVal:   "期望值",
	LoadTestAssertNot:   "取反",
	LoadTestAssumeOK:    "忽略状态码",
	LoadTestExtractors:  "关联提取器",
	LoadTestAddExtract:  "添加提取器",
	LoadTestExtName:     "变量名",
	LoadTestExtKind:     "提取方式",
	LoadTestExtSource:   "表达式 / 左边界 / Header",
	LoadTestExtRight:    "右边界",
	LoadTestExtDefault:  "默认值",
	LoadTestCSVTitle:    "CSV 数据集配置 (CSVDataSet)",
	LoadTestCSVEnable:   "启用 CSV 参数化数据驱动",
	LoadTestCSVPath:     "CSV 文件路径",
	LoadTestCSVPick:     "选择 CSV",
	LoadTestCSVInline:   "或直接粘贴内联 CSV（首行为变量名）",
	LoadTestCSVVars:     "变量名（可选，逗号分隔）",
	LoadTestCSVDelim:    "分隔符",
	LoadTestCSVRecycle:  "EOF 循环复用",
	LoadTestCSVStopEOF:  "EOF 停止线程",
	LoadTestCSVShareAll: "所有线程共享",
	LoadTestCSVShareVU:  "每线程独立游标",
	LoadTestHTTPDef:     "HTTP 请求默认值与全局 Header",
	LoadTestBaseURL:     "默认 Base URL",
	LoadTestTimeoutMs:   "默认超时 (ms)",
	LoadTestDefHeaders:  "全局请求头 (HeaderManager)",
	LoadTestAddHeader:   "添加请求头",
	LoadTestVariables:   "用户自定义变量",
	LoadTestAddVar:      "添加变量",
	LoadTestThresholds:  "SLA 阈值门禁与 Apdex 配置",
	LoadTestMaxErrPct:   "最大错误率 (%)",
	LoadTestMaxAvgMs:    "最大平均耗时 (ms)",
	LoadTestMaxP95Ms:    "最大 P95 (ms)",
	LoadTestMaxP99Ms:    "最大 P99 (ms)",
	LoadTestMinTPS:      "最小 TPS",
	LoadTestMinApdex:    "最小 Apdex (0-1)",
	LoadTestApdexSat:    "Apdex 满意阈值 T (ms)",
	LoadTestApdexTol:    "Apdex 容忍阈值 F (ms)",
	LoadTestWorkers:     "分布式 Worker 节点",
	LoadTestWorkersHint: "可选，逗号分隔的 Worker URL（如 http://127.0.0.1:9091）",
	LoadTestTotalReqs:   "总请求数",
	LoadTestTPS:         "TPS",
	LoadTestErrorRate:   "错误率",
	LoadTestApdex:       "Apdex 评分",
	LoadTestRecvKB:      "吞吐带宽",
	LoadTestAvgMs:       "平均耗时",
	LoadTestP50:         "P50",
	LoadTestP90:         "P90",
	LoadTestP95:         "P95",
	LoadTestP99:         "P99",
	LoadTestMaxMs:       "最大耗时",
	LoadTestSLAPass:     "SLA 通过",
	LoadTestSLAFail:     "SLA 未通过",
	LoadTestAggregate:   "聚合报告（按步骤统计）",
	LoadTestTopErrors:   "高频错误 Top Errors",
	LoadTestTrend:       "实时趋势（按秒请求量）",
	LoadTestResultTree:  "结果树（最近 200 条）",
	LoadTestNoResults:   "点击「开始压测」以查看实时指标、聚合报告与趋势图。",
	LoadTestSaved:       "已保存压测配置",
	LoadTestExported:    "已导出压测报告",

	CaptureTitle:           "代理抓包",
	CaptureListenAddr:      "监听地址",
	CaptureStart:           "启动代理",
	CaptureStop:            "停止代理",
	CaptureRunning:         "运行中",
	CaptureStopped:         "已停止",
	CaptureFilter:          "过滤 URL / 主机",
	CaptureMethod:          "请求方法",
	CaptureClear:           "清空",
	CaptureRefresh:         "刷新",
	CaptureOpenTab:         "在标签页打开",
	CaptureSaveCol:         "保存到集合",
	CaptureSendLoadTest:    "发送到压测计划",
	CaptureSendAllLoadTest: "录制全部到压测",
	CaptureSentLoadTest:    "已添加到压测计划",
	CaptureEmpty:           "暂无抓包记录。启动代理后将客户端 HTTP 代理指向监听地址即可捕获流量。",
	CaptureReqHeaders:      "请求头",
	CaptureReqBody:         "请求体",
	CaptureResHeaders:      "响应头",
	CaptureResBody:         "响应体",
	CaptureSavedCol:        "已保存到集合",

	EditorFind:         "查找",
	EditorReplace:      "替换",
	EditorReplaceOne:   "替换当前",
	EditorReplaceAll:   "全部替换",
	EditorCase:         "区分大小写",
	EditorPrevious:     "向上搜索",
	EditorNext:         "向下搜索",
	EditorWholeWord:    "全词匹配",
	EditorRegex:        "正则表达式",
	EditorInvalidRegex: "正则表达式无效",
	EditorQuery:        "查找内容",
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
	LoadTestExportJTL:   "Export JTL",
	LoadTestExportHTML:  "Export HTML",
	LoadTestImportJMX:   "Import JMX",
	LoadTestExportJMX:   "Export JMX",
	LoadTestJMXImported: "JMeter plan imported",
	LoadTestJMXExported: "JMeter .jmx exported",
	LoadTestImportCol:   "Import Collection",
	LoadTestColImported: "Collection requests added as steps",
	LoadTestDeletePlan:  "Delete Plan",
	LoadTestMode:        "Load Mode & Thread Group",
	LoadTestModeFixed:   "Fixed",
	LoadTestModeRampUp:  "Ramp-up",
	LoadTestModeStairs:  "Stairs",
	LoadTestModeSpike:   "Spike",
	LoadTestPlanName:    "Plan Name",
	LoadTestConcurrency: "Concurrency (VUs)",
	LoadTestDurationMs:  "Duration (ms)",
	LoadTestIterations:  "Iterations / VU",
	LoadTestStartupMs:   "Startup Delay (ms)",
	LoadTestTargetTPS:   "Target TPS Limit",
	LoadTestOnError:     "On Sample Error",
	LoadTestErrContinue: "Continue",
	LoadTestErrNextLoop: "Start Next Loop",
	LoadTestErrStopVU:   "Stop Thread",
	LoadTestErrStopTest: "Stop Test",
	LoadTestCookieMgr:   "Enable per-VU Cookie Manager",
	LoadTestCookieClear: "Clear cookies each iteration",
	LoadTestRampUpMs:    "Ramp-up (ms)",
	LoadTestStairSteps:  "Stair Steps",
	LoadTestStairHoldMs: "Hold per Step (ms)",
	LoadTestSpikeBase:   "Base VUs",
	LoadTestSpikePeak:   "Peak VUs",
	LoadTestSpikeAtMs:   "Spike At (ms)",
	LoadTestSpikeDurMs:  "Spike Duration (ms)",
	LoadTestTabSteps:    "Steps & Assertions",
	LoadTestTabData:     "CSV Data / Defaults / SLA",
	LoadTestSteps:       "Scenario Steps",
	LoadTestAddStep:     "Add Step",
	LoadTestImportTab:   "Import Active Tab",
	LoadTestStepName:    "Step Name",
	LoadTestStepURL:     "Target URL",
	LoadTestStepDetail:  "Selected Step Details",
	LoadTestThinkMs:     "Think Time / Delay (ms)",
	LoadTestTimerKind:   "Timer Kind",
	LoadTestTimerConst:  "Constant",
	LoadTestTimerUnif:   "Uniform Random",
	LoadTestTimerGauss:  "Gaussian Random",
	LoadTestTimerPoiss:  "Poisson Random",
	LoadTestTimerRange:  "Random Range / Dev (ms)",
	LoadTestSyncUsers:   "Rendezvous VUs (SyncTimer)",
	LoadTestSyncTimeout: "Sync Timeout (ms)",
	LoadTestFlowControl: "Logic Controllers",
	LoadTestStepDisable: "Disabled",
	LoadTestOnceOnly:    "Once Only",
	LoadTestLoopCount:   "Loop Count",
	LoadTestWeight:      "Weight (%)",
	LoadTestCondition:   "Condition (IfController)",
	LoadTestAssertions:  "Response Assertions",
	LoadTestAddAssert:   "Add Assertion",
	LoadTestAssertKind:  "Kind",
	LoadTestAssertOp:    "Operator",
	LoadTestAssertField: "Field / JSONPath",
	LoadTestAssertVal:   "Expected",
	LoadTestAssertNot:   "Not",
	LoadTestAssumeOK:    "Ignore Status",
	LoadTestExtractors:  "Extractors",
	LoadTestAddExtract:  "Add Extractor",
	LoadTestExtName:     "Variable",
	LoadTestExtKind:     "Kind",
	LoadTestExtSource:   "Expr / Left Bound / Header",
	LoadTestExtRight:    "Right Bound",
	LoadTestExtDefault:  "Default",
	LoadTestCSVTitle:    "CSV Data Set Config",
	LoadTestCSVEnable:   "Enable CSV Data-Driven Testing",
	LoadTestCSVPath:     "CSV File Path",
	LoadTestCSVPick:     "Pick CSV",
	LoadTestCSVInline:   "Or paste inline CSV (first row headers)",
	LoadTestCSVVars:     "Variable Names (optional, comma-separated)",
	LoadTestCSVDelim:    "Delimiter",
	LoadTestCSVRecycle:  "Recycle on EOF",
	LoadTestCSVStopEOF:  "Stop Thread on EOF",
	LoadTestCSVShareAll: "All Threads",
	LoadTestCSVShareVU:  "Current Thread",
	LoadTestHTTPDef:     "HTTP Defaults & Global Headers",
	LoadTestBaseURL:     "Default Base URL",
	LoadTestTimeoutMs:   "Default Timeout (ms)",
	LoadTestDefHeaders:  "Global Headers (HeaderManager)",
	LoadTestAddHeader:   "Add Header",
	LoadTestVariables:   "User Defined Variables",
	LoadTestAddVar:      "Add Variable",
	LoadTestThresholds:  "SLA Thresholds & Apdex",
	LoadTestMaxErrPct:   "Max Error Rate (%)",
	LoadTestMaxAvgMs:    "Max Avg (ms)",
	LoadTestMaxP95Ms:    "Max P95 (ms)",
	LoadTestMaxP99Ms:    "Max P99 (ms)",
	LoadTestMinTPS:      "Min TPS",
	LoadTestMinApdex:    "Min Apdex (0-1)",
	LoadTestApdexSat:    "Apdex Satisfied T (ms)",
	LoadTestApdexTol:    "Apdex Tolerated F (ms)",
	LoadTestWorkers:     "Distributed Workers",
	LoadTestWorkersHint: "Optional comma-separated worker URLs (e.g. http://127.0.0.1:9091)",
	LoadTestTotalReqs:   "Total Requests",
	LoadTestTPS:         "TPS",
	LoadTestErrorRate:   "Error Rate",
	LoadTestApdex:       "Apdex",
	LoadTestRecvKB:      "Received",
	LoadTestAvgMs:       "Avg Latency",
	LoadTestP50:         "P50",
	LoadTestP90:         "P90",
	LoadTestP95:         "P95",
	LoadTestP99:         "P99",
	LoadTestMaxMs:       "Max Latency",
	LoadTestSLAPass:     "SLA PASS",
	LoadTestSLAFail:     "SLA FAIL",
	LoadTestAggregate:   "Aggregate Report (Per Step)",
	LoadTestTopErrors:   "Top Errors",
	LoadTestTrend:       "Throughput Trend (req/s)",
	LoadTestResultTree:  "Result Tree (latest 200)",
	LoadTestNoResults:   "Click Start Load Test to inspect live metrics, aggregate stats, and report.",
	LoadTestSaved:       "Load test plan saved",
	LoadTestExported:    "Load test report exported",

	CaptureTitle:           "Proxy Capture",
	CaptureListenAddr:      "Listen Address",
	CaptureStart:           "Start Proxy",
	CaptureStop:            "Stop Proxy",
	CaptureRunning:         "Running",
	CaptureStopped:         "Stopped",
	CaptureFilter:          "Filter URL / Host",
	CaptureMethod:          "Method",
	CaptureClear:           "Clear",
	CaptureRefresh:         "Refresh",
	CaptureOpenTab:         "Open in Tab",
	CaptureSaveCol:         "Save to Collection",
	CaptureSendLoadTest:    "Send to Load Test",
	CaptureSendAllLoadTest: "Record All to Load Test",
	CaptureSentLoadTest:    "Added to load test plan",
	CaptureEmpty:           "No captured traffic yet. Start the proxy and point an HTTP client to the listen address.",
	CaptureReqHeaders:      "Request Headers",
	CaptureReqBody:         "Request Body",
	CaptureResHeaders:      "Response Headers",
	CaptureResBody:         "Response Body",
	CaptureSavedCol:        "Saved to collection",

	EditorFind:         "Find",
	EditorReplace:      "Replace",
	EditorReplaceOne:   "Replace",
	EditorReplaceAll:   "Replace All",
	EditorCase:         "Match Case",
	EditorPrevious:     "Find Previous",
	EditorNext:         "Find Next",
	EditorWholeWord:    "Whole Word",
	EditorRegex:        "Regex",
	EditorInvalidRegex: "Invalid regular expression",
	EditorQuery:        "Find text",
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
