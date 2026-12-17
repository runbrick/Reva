package i18n

// Titlebar holds the window controls' accessible strings.
type Titlebar struct {
	Title, Minimize, Maximize, Restore, Close string
	LightTheme, DarkTheme, NewRequestTab      string
	ThemePicker, GitHub                       string
	SwitchLanguage, LangToggle                string
	CloseWindowTitle, CloseKeepRunning        string
	CloseExit, CloseExitDescription           string
	CloseBackgroundDescription                string
	CloseNothingToSave, CloseUnsavedChanges   string
	CloseConfirmTitle, CloseConfirmMessage    string
	CloseConfirmMore                          string
	CloseCancel, CloseDiscardExit             string
	CloseSaveExit                             string
}

var titlebarZh = Titlebar{
	Title: "标题栏", Minimize: "最小化", Maximize: "最大化", Restore: "还原", Close: "关闭",
	LightTheme: "切换到浅色主题", DarkTheme: "切换到深色主题", NewRequestTab: "打开新请求标签页",
	ThemePicker: "切换主题皮肤", GitHub: "GitHub 主页",
	SwitchLanguage: "切换界面语言", LangToggle: "中 / EN",
	CloseWindowTitle:           "关闭主窗口",
	CloseKeepRunning:           "留在后台",
	CloseExit:                  "完全退出",
	CloseExitDescription:       "退出 Reva 将停止正在运行的请求和后台任务。",
	CloseBackgroundDescription: "留在后台会将窗口隐藏到系统托盘。完全退出会停止正在运行的请求和后台任务。",
	CloseNothingToSave:         "当前没有未保存的更改。",
	CloseUnsavedChanges:        "当前有未保存的更改。退出前可以选择保存。",
	CloseConfirmTitle:          "退出前保存更改？",
	CloseConfirmMessage:        "以下内容有未保存的更改。直接退出将丢失这些更改。",
	CloseConfirmMore:           "还有 %d 项未保存更改…",
	CloseCancel:                "取消",
	CloseDiscardExit:           "放弃并退出",
	CloseSaveExit:              "保存并退出",
}

var titlebarEn = Titlebar{
	Title: "Title bar", Minimize: "Minimize", Maximize: "Maximize", Restore: "Restore", Close: "Close",
	LightTheme: "Switch to light theme", DarkTheme: "Switch to dark theme", NewRequestTab: "Open a new request tab",
	ThemePicker: "Switch theme skin", GitHub: "GitHub homepage",
	SwitchLanguage: "Switch language", LangToggle: "EN / 中",
	CloseWindowTitle:           "Close main window",
	CloseKeepRunning:           "Keep in background",
	CloseExit:                  "Quit Reva",
	CloseExitDescription:       "Quitting Reva stops running requests and background tasks.",
	CloseBackgroundDescription: "Keep Reva running in the system tray, or quit to stop running requests and background tasks.",
	CloseNothingToSave:         "There are no unsaved changes.",
	CloseUnsavedChanges:        "You have unsaved changes. You can save them before quitting.",
	CloseConfirmTitle:          "Save changes before exiting?",
	CloseConfirmMessage:        "The following items have unsaved changes. Exiting now will discard them.",
	CloseConfirmMore:           "+%d more unsaved items…",
	CloseCancel:                "Cancel",
	CloseDiscardExit:           "Discard & Exit",
	CloseSaveExit:              "Save & Exit",
}
