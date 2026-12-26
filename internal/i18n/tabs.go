package i18n

// Tabs holds the strings of the request tabs bar. Owned by that feature's PR.
type Tabs struct {
	Title          string
	New            string
	NewSymbol      string
	Close          string
	CloseSymbol    string
	CloseOthers    string
	CloseAll       string
	CloseRight     string
	CloseSaved     string
	CopyURL        string
	CopyError      string
	AllTabs        string
	Duplicate      string
	DirtySymbol    string
	ConfirmTitle   string
	ConfirmDiscard string
	Save           string
	Discard        string
	Cancel         string
}

var tabsZh = Tabs{
	Title: "新标签页", New: "新建标签页", NewSymbol: "+",
	Close: "关闭", CloseSymbol: "×", CloseOthers: "关闭其他标签页", CloseAll: "关闭所有标签页", Duplicate: "复制标签页",
	CloseRight: "关闭右侧标签页", CloseSaved: "关闭已保存的标签页", CopyURL: "复制 URL", CopyError: "复制失败", AllTabs: "所有标签页",
	DirtySymbol: "●", ConfirmTitle: "保存更改？",
	ConfirmDiscard: "此标签页有未保存的更改。关闭前是否保存？",
	Save:           "保存", Discard: "放弃更改", Cancel: "取消",
}

var tabsEn = Tabs{
	Title: "New tab", New: "New tab", NewSymbol: "+",
	Close: "Close", CloseSymbol: "×", CloseOthers: "Close others", CloseAll: "Close all tabs", Duplicate: "Duplicate",
	CloseRight: "Close tabs to the right", CloseSaved: "Close saved tabs", CopyURL: "Copy URL", CopyError: "Copy failed", AllTabs: "All tabs",
	DirtySymbol: "●", ConfirmTitle: "Save changes?",
	ConfirmDiscard: "This tab has unsaved changes. Save them before closing?",
	Save:           "Save", Discard: "Discard", Cancel: "Cancel",
}
