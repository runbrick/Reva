package i18n

type ResponseCompare struct {
	Pin, Open, Title, Replace, Clear, Unknown, Unnamed            string
	BaselineEnv, CurrentEnv, SameStatus, ChangedStatus            string
	SameBody, Counts, LimitedRows, Root, Added, Removed, Modified string
	Missing, Truncated, JSONLimit, Invalid, PinLimit              string
	BaselineIssue, CurrentIssue, Locate, LocateFailed             string
}

func ResponseCompareFor(lang Lang) *ResponseCompare {
	if lang == En {
		return &responseCompareEn
	}
	return &responseCompareZh
}

var responseCompareZh = ResponseCompare{
	Pin: "固定为基准", Open: "对比基准", Title: "响应对比", Replace: "替换基准", Clear: "清除基准", Unknown: "未知", Unnamed: "未命名环境",
	BaselineEnv: "基准环境：%s", CurrentEnv: "当前环境：%s",
	SameStatus: "状态码无变化（%d）", ChangedStatus: "状态码变化 1（%d → %d）",
	SameBody: "正文无变化", Counts: "正文：新增 %d、删除 %d、修改 %d", LimitedRows: "仅显示前 %d 项差异",
	Root: "根节点", Added: "新增 %s", Removed: "删除 %s", Modified: "修改 %s",
	Missing: "没有可用正文", Truncated: "正文已截断", JSONLimit: "JSON 超过 512 KiB 或结构限制", Invalid: "正文不是有效且无歧义的 JSON",
	PinLimit: "正文超过 1 MiB，无法固定为基准", BaselineIssue: "基准正文：%s", CurrentIssue: "当前正文：%s",
	Locate: "定位 %s", LocateFailed: "无法在当前正文中定位该字段。",
}

var responseCompareEn = ResponseCompare{
	Pin: "Pin baseline", Open: "Compare baseline", Title: "Compare responses", Replace: "Replace baseline", Clear: "Clear baseline", Unknown: "Unknown", Unnamed: "Unnamed environment",
	BaselineEnv: "Baseline environment: %s", CurrentEnv: "Current environment: %s",
	SameStatus: "Status unchanged (%d)", ChangedStatus: "Status changed (1): %d → %d",
	SameBody: "Body unchanged", Counts: "Body: %d added, %d removed, %d modified", LimitedRows: "Showing the first %d changes",
	Root: "Root", Added: "Added %s", Removed: "Removed %s", Modified: "Modified %s",
	Missing: "No body available", Truncated: "Body was truncated", JSONLimit: "JSON exceeds 512 KiB or a structure limit", Invalid: "Body is not valid, unambiguous JSON",
	PinLimit: "Bodies over 1 MiB cannot be pinned", BaselineIssue: "Baseline body: %s", CurrentIssue: "Current body: %s",
	Locate: "Go to %s", LocateFailed: "This field could not be located in the current body.",
}
