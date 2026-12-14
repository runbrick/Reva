package i18n

// Titlebar holds the window controls' accessible strings.
type Titlebar struct {
	Title, Minimize, Maximize, Restore, Close string
	LightTheme, DarkTheme, NewRequestTab      string
	ThemePicker, ToggleInspector, GitHub      string
	SwitchLanguage, LangToggle                string
	CloseConfirmTitle, CloseConfirmMessage    string
	CloseConfirmMore                          string
	CloseCancel, CloseDiscardExit             string
	CloseSaveExit                             string
}

var titlebarZh = Titlebar{
	Title: "标题栏", Minimize: "最小化", Maximize: "最大化", Restore: "还原", Close: "关闭",
	LightTheme: "切换到浅色主题", DarkTheme: "切换到深色主题", NewRequestTab: "打开新请求标签页",
	ThemePicker: "切换主题皮肤", ToggleInspector: "切换右侧接口信息面板", GitHub: "GitHub 主页",
	SwitchLanguage: "切换界面语言", LangToggle: "中 / EN",
	CloseConfirmTitle:   "退出前保存更改？",
	CloseConfirmMessage: "以下内容有未保存的更改。直接退出将丢失这些更改。",
	CloseConfirmMore:    "还有 %d 项未保存更改…",
	CloseCancel:         "取消",
	CloseDiscardExit:    "放弃并退出",
	CloseSaveExit:       "保存并退出",
}

var titlebarEn = Titlebar{
	Title: "Title bar", Minimize: "Minimize", Maximize: "Maximize", Restore: "Restore", Close: "Close",
	LightTheme: "Switch to light theme", DarkTheme: "Switch to dark theme", NewRequestTab: "Open a new request tab",
	ThemePicker: "Switch theme skin", ToggleInspector: "Toggle request details panel", GitHub: "GitHub homepage",
	SwitchLanguage: "Switch language", LangToggle: "EN / 中",
	CloseConfirmTitle:   "Save changes before exiting?",
	CloseConfirmMessage: "The following items have unsaved changes. Exiting now will discard them.",
	CloseConfirmMore:    "+%d more unsaved items…",
	CloseCancel:         "Cancel",
	CloseDiscardExit:    "Discard & Exit",
	CloseSaveExit:       "Save & Exit",
}
