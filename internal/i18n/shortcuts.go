package i18n

type Shortcuts struct {
	Title, Description, Edit, Reset, ResetAction, ResetAll, Discard string
	Record, RecordHint, PressKeys, Use, Invalid, Conflict           string
	Send, Save, NewTab, CloseTab, ReopenTab                         string
	NextTab, PreviousTab, Search, Find, Settings                    string
}

var shortcutsZh = Shortcuts{
	Title: "快捷键", Description: "更改 Reva 窗口内的快捷键。保存后生效。",
	Edit: "更改「%s」快捷键", Reset: "恢复默认", ResetAction: "恢复「%s」的默认快捷键",
	ResetAll: "全部恢复默认", Discard: "放弃更改",
	Record: "设置快捷键 · %s", RecordHint: "按下包含 Ctrl 或 Command 的组合键。按 Esc 取消。",
	PressKeys: "请按组合键", Use: "使用此组合键",
	Invalid:  "此组合键不可用，可能由系统或编辑器保留。请尝试其他组合。",
	Conflict: "此组合键已分配给「%s」。",
	Send:     "发送请求", Save: "保存请求或设置", NewTab: "新建标签页", CloseTab: "关闭标签页",
	ReopenTab: "恢复关闭的标签页", NextTab: "下一个标签页", PreviousTab: "上一个标签页",
	Search: "全局搜索", Find: "在编辑器或响应中查找", Settings: "打开设置",
}

var shortcutsEn = Shortcuts{
	Title: "Shortcuts", Description: "Change keyboard shortcuts for the Reva window. Changes take effect after saving.",
	Edit: "Change shortcut for %s", Reset: "Restore default", ResetAction: "Restore default shortcut for %s",
	ResetAll: "Restore all defaults", Discard: "Discard changes",
	Record: "Set shortcut · %s", RecordHint: "Press a combination with Ctrl or Command. Press Esc to cancel.",
	PressKeys: "Press a key combination", Use: "Use shortcut",
	Invalid:  "This combination is unavailable. It may be reserved by the system or editor. Try another combination.",
	Conflict: "This combination is already assigned to %s.",
	Send:     "Send request", Save: "Save request or settings", NewTab: "New tab", CloseTab: "Close tab",
	ReopenTab: "Reopen closed tab", NextTab: "Next tab", PreviousTab: "Previous tab",
	Search: "Global search", Find: "Find in editor or response", Settings: "Open settings",
}
