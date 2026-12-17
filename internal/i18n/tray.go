package i18n

// Tray holds every user-visible string for the system tray icon and menu.
type Tray struct {
	Tooltip     string
	ShowWindow  string
	HideWindow  string
	NewRequest  string
	Settings    string
	CloseToTray string
	Quit        string
}

var trayZh = Tray{
	Tooltip:     "Reva",
	ShowWindow:  "显示 Reva",
	HideWindow:  "隐藏到托盘",
	NewRequest:  "新建请求",
	Settings:    "设置",
	CloseToTray: "允许关闭到托盘",
	Quit:        "退出 Reva",
}

var trayEn = Tray{
	Tooltip:     "Reva",
	ShowWindow:  "Show Reva",
	HideWindow:  "Hide to tray",
	NewRequest:  "New request",
	Settings:    "Settings",
	CloseToTray: "Allow closing to tray",
	Quit:        "Quit Reva",
}
