package i18n

// Scripts holds the strings of the pre-request / test scripts feature.
// Owned by that feature's PR.
type Scripts struct {
	BeforeHint, AfterHint, HelpLabel, TimestampSnippetLabel                                            string
	Visualizer                                                                                         string
	Title, PreRequest, Tests, Help, CollectionHelp, Snippets                                           string
	AddScript, RemoveScript, RenameScript, ScriptName                                                  string
	ScriptNamePlaceholder, UntitledScript, MoveUp, MoveDown                                            string
	StatusSnippetLabel, TimeSnippetLabel, VariableSnippetLabel                                         string
	ScriptBadge, ScriptLanguage, ScriptEnabled, AddOperation, EditScript, ExpandScript, CollapseScript string
	TimestampSnippet, StatusSnippet, TimeSnippet, VariableSnippet                                      string
	PreScriptError, TestScriptError, PassedSummary, Empty, Console                                     string
	PassMarker, FailMarker                                                                             string
	ResizeEditor                                                                                       string
}

var scriptsZh = Scripts{
	Visualizer: "可视化结果（纯文本）",
	Title:      "脚本", PreRequest: "请求前", Tests: "响应后",
	AddScript: "添加脚本", RemoveScript: "删除脚本", RenameScript: "重命名脚本", ScriptName: "脚本名称",
	ScriptNamePlaceholder: "输入脚本名称", UntitledScript: "未命名脚本", MoveUp: "上移", MoveDown: "下移",
	BeforeHint: "用 JavaScript 设置请求头、参数或变量",
	AfterHint:  "用 JavaScript 验证响应或提取变量",
	HelpLabel:  "脚本帮助", TimestampSnippetLabel: "设置时间戳变量",
	Help:           "支持 const、let、箭头函数和模板字符串。用 pm.request 编辑请求，await pm.sendRequest() 发送子请求，moment() 处理日期，pm.test 和 pm.expect 检查响应。脚本限时 2 秒，pm.environment.set 与 pm.collectionVariables.set 默认写回当前环境和集合。请求前脚本读取 pm.request.body.raw 时，已知变量会替换为实际值。",
	CollectionHelp: "保存后对集合内的每个 HTTP 请求生效。请求前先执行集合脚本，响应后先执行请求自己的脚本。",
	Snippets:       "插入片段", StatusSnippetLabel: "状态码为 200", TimeSnippetLabel: "响应时间低于 500 毫秒", VariableSnippetLabel: "从 JSON 字段设置变量",
	TimestampSnippet: `pm.variables.set("timestamp", Date.now());`,
	StatusSnippet:    "pm.test(\"状态码为 200\", function() { pm.response.to.have.status(200); });",
	TimeSnippet:      "pm.test(\"响应时间低于 500 毫秒\", function() { pm.expect(pm.response.responseTime).to.be.below(500); });",
	VariableSnippet:  "pm.variables.set(\"token\", pm.response.json().token);",
	PreScriptError:   "预请求脚本错误", TestScriptError: "测试脚本错误", PassedSummary: "%d/%d 通过",
	Empty: "尚无测试结果。添加测试脚本并发送请求。", Console: "控制台", PassMarker: "✓", FailMarker: "✗",
	ResizeEditor: "拖动调整脚本编辑器高度",
	ScriptBadge:  "脚本", ScriptLanguage: "JavaScript", ScriptEnabled: "已启用", AddOperation: "添加操作项", EditScript: "编辑脚本", ExpandScript: "展开脚本", CollapseScript: "收起脚本",
}

var scriptsEn = Scripts{
	Visualizer: "Visualizer (plain text)",
	Title:      "Scripts", PreRequest: "Before request", Tests: "After response",
	AddScript: "Add script", RemoveScript: "Delete script", RenameScript: "Rename script", ScriptName: "Script name",
	ScriptNamePlaceholder: "Enter a script name", UntitledScript: "Untitled script", MoveUp: "Move up", MoveDown: "Move down",
	BeforeHint: "Use JavaScript to configure the request",
	AfterHint:  "Use JavaScript to check the response",
	HelpLabel:  "Script help", TimestampSnippetLabel: "Set a timestamp variable",
	Help:           "Supports const, let, arrow functions, and template literals. Edit requests with pm.request, send subrequests with await pm.sendRequest(), work with dates using moment(), and check responses with pm.test and pm.expect. The script limit is 2 seconds. pm.environment.set and pm.collectionVariables.set write back to the active environment and collection by default. In pre-request scripts, pm.request.body.raw reads with known variables filled in.",
	CollectionHelp: "Collection scripts run for every HTTP request sent in this collection: pre-request scripts run before the request pre-request script, and collection tests run after the request tests. Changes take effect after saving.",
	Snippets:       "Insert snippet", StatusSnippetLabel: "Status is 200", TimeSnippetLabel: "Response time below 500 ms", VariableSnippetLabel: "Set a variable from a JSON field",
	TimestampSnippet: `pm.variables.set("timestamp", Date.now());`,
	StatusSnippet:    "pm.test(\"Status is 200\", function() { pm.response.to.have.status(200); });",
	TimeSnippet:      "pm.test(\"Response time below 500 ms\", function() { pm.expect(pm.response.responseTime).to.be.below(500); });",
	VariableSnippet:  "pm.variables.set(\"token\", pm.response.json().token);",
	PreScriptError:   "Pre-request script error", TestScriptError: "Test script error", PassedSummary: "%d/%d passed",
	Empty: "No test results yet. Add a test script and send the request.", Console: "Console", PassMarker: "✓", FailMarker: "✗",
	ResizeEditor: "Drag to resize script editor",
	ScriptBadge:  "Script", ScriptLanguage: "JavaScript", ScriptEnabled: "Enabled", AddOperation: "Add action", EditScript: "Edit script", ExpandScript: "Expand script", CollapseScript: "Collapse script",
}
