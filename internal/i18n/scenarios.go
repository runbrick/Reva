package i18n

type Scenarios struct {
	Title, Case, Base, New, Name, Expected, Save, Dirty, Discard, Invalid, Missing, Delete, ConfirmDelete, Close, Pass, Fail, Actual, Help string
	Examples, Preview, Privacy, ExampleName, Confirm, Replace, Use, Back                                                                   string
}

func (s *Strings) Scenarios() Scenarios {
	if s.Lang == En {
		return Scenarios{
			"Cases & examples", "Case", "Base request", "New case", "Case name", "Expected status", "Save case", "Save or discard edits before switching.", "Discard changes", "Enter a unique name and an optional HTTP status (100–599).", "Saved request or case unavailable.", "Delete case", "Confirm deletion", "Close", "Passed", "Failed", "Actual", "Edit the base for method, path, scripts and settings. Edited sections replace base values.",
			"Response examples", "Preview response", "Only status and masked JSON structure are saved. Headers, cookies and other bodies are omitted.", "Example name", "Confirm save", "Confirm replacement", "Use as expected status", "Back",
		}
	}
	return Scenarios{
		"用例与示例", "用例", "基础请求", "新建用例", "用例名称", "预期状态码", "保存用例", "切换前请保存或放弃修改。", "放弃修改", "请输入唯一名称，状态码可留空或填 100–599。", "已保存的接口或用例不存在。", "删除用例", "确认删除", "关闭", "通过", "不符", "实际", "方法、路径、脚本和设置在基础请求中修改。用例中改过的部分整组覆盖基础值。",
		"响应示例", "预览响应", "仅保存状态码和脱敏后的 JSON 结构。请求头、响应头、Cookie 和其他正文均省略。", "示例名称", "确认保存", "确认替换", "设为预期状态码", "返回",
	}
}
