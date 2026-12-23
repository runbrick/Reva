package i18n

// RequestPreview is the read-only HTTP draft summary and its navigation.
type RequestPreview struct {
	Open, Title, Environment, Module, Target, Query, Authentication string
	Missing, Variables, Status, None, Direct, UnknownTarget         string
	Static, Dynamic, Script, Cycle, Limit, Hidden                   string
	OwnAuth, ManualAuth, URLAuth, MissingAuth                       string
	Define, EditTitle, Back, ChooseEnvironment, Apply               string
	Copy, Copied, CopyError                                         string
}

func RequestPreviewFor(lang Lang) RequestPreview {
	if lang == En {
		return requestPreviewEn
	}
	return requestPreviewZh
}

var requestPreviewZh = RequestPreview{
	Open: "预览", Title: "请求预览", Environment: "环境", Module: "模块",
	Target: "目标", Query: "查询参数名", Authentication: "认证来源",
	Missing: "缺失变量", Variables: "变量来源", Status: "解析状态",
	None: "无", Direct: "直接使用请求地址", UnknownTarget: "当前草稿无法确定目标",
	Static: "静态草稿", Dynamic: "发送时确定", Script: "请求前脚本可能修改草稿，发送时确定",
	Cycle: "循环引用", Limit: "超过解析上限", Hidden: "已隐藏",
	OwnAuth: "当前请求 · %s", ManualAuth: "手动请求头 · %s", URLAuth: "URL 用户信息",
	MissingAuth: "无法解析认证继承",
	Define:      "定义", EditTitle: "定义变量", Back: "返回预览",
	ChooseEnvironment: "选择环境", Apply: "应用",
	Copy: "复制摘要", Copied: "已复制摘要", CopyError: "无法复制摘要",
}

var requestPreviewEn = RequestPreview{
	Open: "Preview", Title: "Request preview", Environment: "Environment", Module: "Module",
	Target: "Target", Query: "Query parameter names", Authentication: "Authentication source",
	Missing: "Missing variables", Variables: "Variable sources", Status: "Resolution",
	None: "None", Direct: "Uses the request URL directly", UnknownTarget: "Target unresolved in this draft",
	Static: "Static draft", Dynamic: "Determined at send time", Script: "A pre-request script may change this draft at send time",
	Cycle: "Circular reference", Limit: "Resolution limit reached", Hidden: "Hidden",
	OwnAuth: "Current request · %s", ManualAuth: "Explicit header · %s", URLAuth: "URL user info",
	MissingAuth: "Cannot resolve inherited authentication",
	Define:      "Define", EditTitle: "Define variable", Back: "Back to preview",
	ChooseEnvironment: "Select environment", Apply: "Apply",
	Copy: "Copy summary", Copied: "Summary copied", CopyError: "Could not copy summary",
}
