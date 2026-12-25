package i18n

// Settings holds every label and description on the settings page.
type Settings struct {
	Title, Appearance, Requests, History, Data                           string
	ThemePreview, PreviewTheme                                           string
	ThemeGallery, ThemeGalleryHint                                       string
	ThemeLightGroup, ThemeDarkGroup                                      string
	ThemeActiveBadge, ThemeLightSlotBadge, ThemeDarkSlotBadge            string
	ThemeSystemAutoHint                                                  string
	ThemeObsidian, ThemeObsidianTag                                      string
	ThemePorcelain, ThemePorcelainTag                                    string
	ThemeNord, ThemeNordTag                                              string
	ThemeTokyo, ThemeTokyoTag                                            string
	ThemeLatte, ThemeLatteTag                                            string
	ThemeEmerald, ThemeEmeraldTag                                        string
	ThemeSolarized, ThemeSolarizedTag                                    string
	ThemeGitHub, ThemeGitHubTag                                          string
	ThemeRosePine, ThemeRosePineTag                                      string
	ThemeDracula, ThemeDraculaTag                                        string
	ThemeOneDark, ThemeOneDarkTag                                        string
	ThemeGruvbox, ThemeGruvboxTag                                        string
	ThemeMonokai, ThemeMonokaiTag                                        string
	Theme, ThemeDescription, Light, Dark, System                         string
	FontSize, FontSizeDescription                                        string
	FontSizeSmall, FontSizeMedium, FontSizeLarge                         string
	FolderClickMode, FolderSingleClick, FolderDoubleClick                string
	WorkbenchLayout, WorkbenchLayoutDescription                          string
	LayoutHorizontal, LayoutVertical                                     string
	Language, LanguageDescription, Chinese, English                      string
	AllowMultipleInstances, AllowMultipleInstancesDescription            string
	RestorePages, RestorePagesDescription                                string
	SystemTray, CloseToTray, CloseToTrayDescription                      string
	NavigationRail, NavigationRailDescription                            string
	ShowRailItem, ResetRail, CustomizeRail, Experimental                 string
	Timeout, TimeoutDescription, NoTimeout                               string
	ModuleURLs, ModuleURLsDescription, ModuleURLsDisabled                string
	FollowRedirects, FollowRedirectsDescription                          string
	VerifyTLS, VerifyTLSDescription, TLSWarning                          string
	HistoryLimit, HistoryDescription                                     string
	DataDirectory, OpenFolder, ChangeFolder, About, Close                string
	DataDirCustomBadge, DataDirEnvOverride                               string
	DataDirDialogTitle, DataDirCurrent, DataDirTarget                    string
	DataDirTargetPlaceholder, DataDirBrowse, DataDirUseDefault           string
	DataDirMode, DataDirModeMigrate, DataDirModeSwitch                   string
	DataDirModeMigrateDesc, DataDirModeSwitchDesc, DataDirRemoveOld      string
	DataDirWarnOverwrite, DataDirHintExisting, DataDirHintEmpty          string
	DataDirApplyMigrate, DataDirApplySwitch                              string
	DataDirMigrating, DataDirSwitching                                   string
	DataDirUpdated, DataDirCleanupWarning                                string
	DataDirErrEmpty, DataDirErrNotAbsolute, DataDirErrSame               string
	DataDirErrNested, DataDirErrParent, DataDirErrNotDirectory           string
	DataDirErrInUse                                                      string
	BuildInfo, Version, Runtime                                          string
	CopyDiagnostics, DiagnosticsCopied, CopyDiagnosticsError             string
	AboutTagline, AboutCopied, AboutPlatform, AboutFramework             string
	AboutUpdateTitle, AboutCheckUpdates, AboutCheckUpdatesDescription    string
	AboutProjectTitle                                                    string
	AboutRepo, AboutRepoDescription                                      string
	AboutIssues, AboutIssuesDescription                                  string
	AboutReleases, AboutReleasesDescription                              string
	AboutViva, AboutVivaDescription                                      string
	CheckUpdates, CheckingUpdates, UpdateAvailable, OpenRelease          string
	AutoUpdate, AutoUpdateDescription, AutoUpdateYes, AutoUpdateNo       string
	UpToDate, NoRelease, UpdateFailed                                    string
	UpdateRateLimited, UpdateRateLimitedAt                               string
	DownloadUpdate, InstallUpdate, UpdateConfirm, RestartWarning         string
	UpdateNotesTitle, UpdateNotesEmpty, UpdateCurrentVersion             string
	ViewUpdateNotes                                                      string
	InstallingUpdate, InstallFailed, UpdateRestored, UpdateManualOnly    string
	UpdateProgress, UpdateConnecting                                     string
	UpdateDownloading, UpdatePreparing                                   string
	BackupSync, BackupFile, BackupDescription, Export, Restore           string
	Sync, Server, ServerDescription, WebDAV, AutoSync                    string
	AutoSyncDescription, SyncNow, RestoreRemote, Configure               string
	Address, Username, RemoteFile, ServerPassword, BackupPassword        string
	Save, Cancel, Working, SyncDone, BackupDone, RestoreDone             string
	NotConfigured, PasswordHint, ConfirmRestore, RestoreWarning          string
	SyncError, FileType, FileError, ShortPassword, LocalChanges          string
	ConfigSaved                                                          string
	S3, GitHub, Gitee, Endpoint, Region, Bucket, ObjectKey               string
	AccessKey, SecretKey, SnippetID, SnippetFile, APIAddress, PathStyle  string
	BucketPlaceholder, AccessKeyPlaceholder, SecretKeyPlaceholder        string
	SnippetIDPlaceholder, APIAddressPlaceholder, UsernamePlaceholder     string
	ServerPasswordPlaceholder, AccessTokenPlaceholder                    string
	BackupPasswordPlaceholder                                            string
	CloudSync, CloudSyncSetupHint, SyncProviderLabel                     string
	EditSyncConfig, SaveAndSync, DisconnectSync                          string
	DisconnectConfirmTitle, DisconnectConfirmDesc, DisconnectConfirmBtn  string
	SyncDisconnected, RestoreRemoteConfirm                               string
	TestConnection, TestingConnection                                    string
	TestSuccessEmpty, TestSuccessWithBackup, TestPasswordMismatch        string
	SyncStatusConnected, SyncStatusSyncedAt, SyncStatusError             string
	SyncStatusWorking, LastSyncAt, NeverSynced, AutoCreateSnippet        string
	RetrySync, DismissError, PasswordSavedPlaceholder                    string
	ExportTitle, ExportConfirm, ExportSummary, ExportPasswordWarning     string
	BackupPath, BackupPathPlaceholder, BrowseSave, BrowseOpen            string
	ConfirmPassword, ConfirmPasswordPlaceholder, PasswordMismatch        string
	UseSyncPassword                                                      string
	RestoreTitle, RestoreConfirm, RestoreFilePlaceholder                 string
	RestorePasswordPlaceholder, RestoreFileRequired, LocalRestoreWarning string
	WrongBackupPassword                                                  string
	WorkingExport, WorkingRestore, WorkingSync, WorkingRemoteRestore     string
	RemoteTargetLabel                                                    string
}

var settingsZh = Settings{
	ThemePreview: "主题预览", PreviewTheme: "预览主题：%s",
	ThemeGallery: "多主题皮肤", ThemeGalleryHint: "浅色与深色可分别配置",
	ThemeLightGroup: "浅色主题", ThemeDarkGroup: "深色主题",
	ThemeActiveBadge: "当前生效", ThemeLightSlotBadge: "浅色已选", ThemeDarkSlotBadge: "深色已选",
	ThemeSystemAutoHint: "跟随系统时自动切换",
	ThemeObsidian:       "Obsidian Dark", ThemeObsidianTag: "默认深色",
	ThemePorcelain: "Linear Light", ThemePorcelainTag: "纯净浅色",
	ThemeNord: "Nord Frost", ThemeNordTag: "极地灰蓝",
	ThemeTokyo: "Tokyo Night", ThemeTokyoTag: "靛蓝霓虹",
	ThemeLatte: "Catppuccin Latte", ThemeLatteTag: "暖纸浅色",
	ThemeEmerald: "Emerald Terminal", ThemeEmeraldTag: "森炭薄荷",
	ThemeSolarized: "Solarized Light", ThemeSolarizedTag: "暖纸青蓝",
	ThemeGitHub: "GitHub Light", ThemeGitHubTag: "简洁白昼",
	ThemeRosePine: "Rosé Pine Dawn", ThemeRosePineTag: "晨雾玫瑰",
	ThemeDracula: "Dracula", ThemeDraculaTag: "暗夜紫魅",
	ThemeOneDark: "One Dark", ThemeOneDarkTag: "石墨蓝调",
	ThemeGruvbox: "Gruvbox Dark", ThemeGruvboxTag: "复古暖棕",
	ThemeMonokai: "Monokai", ThemeMonokaiTag: "霓虹青柠",
	Title: "设置", Appearance: "外观", Requests: "请求", History: "历史记录", Data: "数据",
	Theme: "主题", ThemeDescription: "跟随系统时自动使用已选的浅色与深色主题。", Light: "浅色", Dark: "深色", System: "跟随系统",
	FontSize: "字体大小", FontSizeDescription: "选择界面文字大小。", FontSizeSmall: "小", FontSizeMedium: "中", FontSizeLarge: "大",
	FolderClickMode: "目录展开方式", FolderSingleClick: "单击", FolderDoubleClick: "双击",
	WorkbenchLayout: "工作台布局", WorkbenchLayoutDescription: "选择请求参数区与响应区的排列方式。", LayoutHorizontal: "左右排列", LayoutVertical: "上下排列",
	Language: "语言", LanguageDescription: "选择界面显示语言。", Chinese: "中文", English: "English",
	AllowMultipleInstances: "允许多开", AllowMultipleInstancesDescription: "允许同时运行多个 Reva 窗口实例；关闭时再次启动将唤起已打开的窗口。",
	RestorePages: "恢复上次打开的页面", RestorePagesDescription: "启动时重新打开退出前的页面和已保存的标签页。未保存的更改不会恢复。",
	SystemTray: "系统托盘", CloseToTray: "允许关闭到托盘", CloseToTrayDescription: "在关闭确认中提供「留在后台」，可将窗口隐藏到系统托盘。",
	NavigationRail: "左侧导航栏", NavigationRailDescription: "自定义左侧导航栏显示的功能图标。接口与设置始终显示，也可在导航栏右键快捷配置。",
	ShowRailItem: "显示%s", ResetRail: "恢复默认", CustomizeRail: "在设置中管理…", Experimental: "实验性",
	Timeout: "默认超时（秒）", TimeoutDescription: "未单独设置时，请求等待响应的最长时间。", NoTimeout: "不超时",
	ModuleURLs: "模块前置 URL", ModuleURLsDescription: "按模块和环境为相对路径添加地址前缀。关闭后保留配置，发送时需填写完整 URL。", ModuleURLsDisabled: "模块前置 URL 已关闭。请填写完整 URL，或在「设置 → 请求」中开启。",
	FollowRedirects: "跟随重定向", FollowRedirectsDescription: "自动跟随服务器返回的重定向。",
	VerifyTLS: "验证 TLS 证书", VerifyTLSDescription: "验证 HTTPS 服务器的证书。", TLSWarning: "证书验证已关闭，HTTPS 连接可能不安全。",
	HistoryLimit: "历史记录上限", HistoryDescription: "保留的最近请求数量。",
	DataDirectory: "数据目录", OpenFolder: "打开文件夹", ChangeFolder: "更改目录", About: "关于", Close: "关闭",
	DataDirCustomBadge:       "自定义",
	DataDirEnvOverride:       "当前由环境变量 REVA_HOME 指定，无法在应用内修改。",
	DataDirDialogTitle:       "修改数据目录",
	DataDirCurrent:           "当前目录",
	DataDirTarget:            "目标目录",
	DataDirTargetPlaceholder: "选择或输入新的数据目录绝对路径",
	DataDirBrowse:            "选择文件夹",
	DataDirUseDefault:        "恢复默认目录",
	DataDirMode:              "变更方式",
	DataDirModeMigrate:       "迁移当前数据",
	DataDirModeSwitch:        "仅切换目录",
	DataDirModeMigrateDesc:   "将当前目录中的集合、环境、设置、历史记录等数据复制到新目录并立即切换。",
	DataDirModeSwitchDesc:    "不复制当前数据，直接切换到目标目录并加载其中的数据。",
	DataDirRemoveOld:         "迁移完成后删除原目录中的旧数据",
	DataDirWarnOverwrite:     "目标目录中已存在 Reva 数据，迁移将覆盖其中的同名数据文件。",
	DataDirHintExisting:      "目标目录中检测到已有 Reva 数据，切换后将直接加载。",
	DataDirHintEmpty:         "目标目录尚无 Reva 数据，切换后将在该目录创建新数据。",
	DataDirApplyMigrate:      "迁移并切换",
	DataDirApplySwitch:       "切换目录",
	DataDirMigrating:         "正在迁移数据并切换目录…",
	DataDirSwitching:         "正在切换数据目录…",
	DataDirUpdated:           "数据目录已更新",
	DataDirCleanupWarning:    "数据目录已切换，但清理原目录旧数据失败",
	DataDirErrEmpty:          "请输入或选择目标目录。",
	DataDirErrNotAbsolute:    "请输入有效的绝对路径。",
	DataDirErrSame:           "目标目录与当前数据目录相同。",
	DataDirErrNested:         "目标目录不能位于当前数据目录内部。",
	DataDirErrParent:         "目标目录不能包含当前数据目录。",
	DataDirErrNotDirectory:   "目标路径已存在且不是文件夹。",
	DataDirErrInUse:          "目标目录正在被另一个 Reva 实例使用。",
	BuildInfo:                "版本信息", Version: "版本", Runtime: "运行时",
	CopyDiagnostics: "复制", DiagnosticsCopied: "版本信息已复制", CopyDiagnosticsError: "复制版本信息失败",
	AboutTagline: "HTTP、GraphQL、gRPC、WebSocket 与工具箱，都在一个原生窗口里。", AboutCopied: "已复制",
	AboutPlatform: "运行平台", AboutFramework: "界面框架",
	AboutUpdateTitle: "更新", AboutCheckUpdates: "检查更新",
	AboutCheckUpdatesDescription: "到 GitHub 查找新版本，支持应用内更新或打开下载页。",
	AboutProjectTitle:            "项目与反馈",
	AboutRepo:                    "开源仓库", AboutRepoDescription: "查看源码、文档与项目说明。",
	AboutIssues: "问题反馈", AboutIssuesDescription: "报告 Bug 或提交功能建议。",
	AboutReleases: "版本发布", AboutReleasesDescription: "查看历史版本与安装包下载。",
	AboutViva: "Viva", AboutVivaDescription: "驱动 Reva 原生窗口界面的纯 Go 框架。",
	CheckUpdates: "立即检查", CheckingUpdates: "正在检查更新…", UpdateAvailable: "发现新版本", OpenRelease: "打开下载页",
	AutoUpdate: "自动更新", AutoUpdateDescription: "启动时发现新版本自动弹出更新提示；关闭时在左侧栏底部显示下载按钮。", AutoUpdateYes: "是", AutoUpdateNo: "否",
	UpToDate: "已是最新版本", NoRelease: "尚无已发布版本", UpdateFailed: "检查更新失败",
	UpdateRateLimited:   "GitHub API 请求频率受限，请稍后再试",
	UpdateRateLimitedAt: "GitHub API 请求频率受限，预计 %s 后恢复",
	DownloadUpdate:      "下载更新", InstallUpdate: "安装并重启", UpdateConfirm: "安装 Reva 更新",
	UpdateNotesTitle: "更新内容", UpdateNotesEmpty: "此版本未提供更新说明。", UpdateCurrentVersion: "当前版本 v%s",
	ViewUpdateNotes:  "查看更新内容",
	RestartWarning:   "下载并校验后，Reva 会关闭、安装更新并重新打开。继续前请保存未保存的修改。",
	InstallingUpdate: "正在下载并校验更新，完成后将重启 Reva…", InstallFailed: "安装更新失败",
	UpdateRestored:   "已重新打开更新前的版本。可重试，或从下载页手动安装。",
	UpdateManualOnly: "当前安装没有可用的应用内更新包，请从下载页手动安装。",
	UpdateProgress:   "更新进度", UpdateConnecting: "正在连接下载服务器…", UpdateDownloading: "正在下载更新…", UpdatePreparing: "正在校验并准备重启…",
	BackupSync: "备份与同步", BackupFile: "本地加密备份", BackupDescription: "使用密码加密导出集合、环境、设置与历史记录为 .revabak 文件，或从本地备份恢复。",
	Export: "导出备份", Restore: "从文件恢复", Sync: "同步", Server: "服务器", ServerDescription: "将加密备份存放在远端服务器。",
	WebDAV: "WebDAV", AutoSync: "自动同步", AutoSyncDescription: "集合、环境或设置保存变更后，自动与远端服务器加密同步。",
	SyncNow: "立即同步", RestoreRemote: "从远端恢复", Configure: "配置云端同步", Address: "服务器地址", Username: "用户名",
	RemoteFile: "远端文件", ServerPassword: "服务器密码", BackupPassword: "备份密码", Save: "保存", Cancel: "取消", Working: "正在处理…",
	SyncDone: "同步完成", BackupDone: "备份已导出", RestoreDone: "数据已恢复", NotConfigured: "尚未配置",
	PasswordHint: "至少 8 个字符；数据上传前使用此密码端到端加密，换机同步时需输入相同密码。", ConfirmRestore: "确认从远端恢复",
	RestoreWarning: "将用远端备份替换当前本机数据。执行前会在数据目录自动保存一份本地安全副本（before-restore.revabak）。",
	SyncError:      "同步失败", FileType: "Reva 加密备份", FileError: "文件操作失败",
	ShortPassword: "备份密码至少需要 8 个字符", LocalChanges: "操作期间本机数据发生变化，请再次同步",
	ConfigSaved: "同步配置已保存",
	S3:          "S3", GitHub: "GitHub Gist", Gitee: "Gitee", Endpoint: "端点", Region: "区域", Bucket: "存储桶", ObjectKey: "对象路径",
	AccessKey: "访问密钥 ID", SecretKey: "访问密钥", SnippetID: "代码片段 ID", SnippetFile: "代码片段文件", APIAddress: "API 地址", PathStyle: "路径式存储桶",
	BucketPlaceholder: "例如 my-reva-backups", AccessKeyPlaceholder: "输入访问密钥 ID", SecretKeyPlaceholder: "输入访问密钥",
	SnippetIDPlaceholder: "留空将自动创建新代码片段", APIAddressPlaceholder: "可选，留空使用默认官方地址", UsernamePlaceholder: "输入服务器用户名",
	ServerPasswordPlaceholder: "输入服务器密码", AccessTokenPlaceholder: "输入个人访问令牌 (PAT)", BackupPasswordPlaceholder: "输入加密密码（至少 8 位）",
	CloudSync: "云端同步", CloudSyncSetupHint: "选择存储服务，以端到端加密方式在多台设备间同步集合、环境与配置。", SyncProviderLabel: "同步服务",
	EditSyncConfig: "修改配置", SaveAndSync: "保存并同步", DisconnectSync: "断开连接",
	DisconnectConfirmTitle: "断开云端同步", DisconnectConfirmDesc: "将清除本机保存的同步服务器配置、密码与同步基线，并关闭自动同步。本机业务数据与远端已上传的备份文件不会被删除。", DisconnectConfirmBtn: "确认断开",
	SyncDisconnected: "已断开云端同步", RestoreRemoteConfirm: "确认远端恢复",
	TestConnection: "测试连接", TestingConnection: "正在测试连接并检查远端备份…",
	TestSuccessEmpty: "连接成功，远端暂无备份文件，首次同步将自动创建。", TestSuccessWithBackup: "连接成功，已验证远端备份（%d 个集合，%d 个环境）。", TestPasswordMismatch: "服务器连接成功，但当前备份密码无法解密远端备份，请核对密码。",
	SyncStatusConnected: "已配置", SyncStatusSyncedAt: "已同步 · %s", SyncStatusError: "同步异常",
	SyncStatusWorking: "同步中…", LastSyncAt: "上次同步 %s", NeverSynced: "尚未同步", AutoCreateSnippet: "首次同步时自动创建代码片段",
	RetrySync: "重试", DismissError: "关闭错误提示", PasswordSavedPlaceholder: "已保存，留空保持不变",
	ExportTitle: "导出加密备份", ExportConfirm: "确认导出", ExportSummary: "将导出 %d 个集合、%d 个环境、%d 条历史记录及应用设置。", ExportPasswordWarning: "请牢记此密码，遗失后备份文件将无法解密恢复。",
	BackupPath: "保存路径", BackupPathPlaceholder: "选择路径（留空则导出时选择）", BrowseSave: "选择路径…", BrowseOpen: "选择文件…",
	ConfirmPassword: "确认密码", ConfirmPasswordPlaceholder: "再次输入加密密码", PasswordMismatch: "两次输入的密码不一致",
	UseSyncPassword: "使用当前云端同步密码",
	RestoreTitle:    "从备份文件恢复", RestoreConfirm: "确认恢复", RestoreFilePlaceholder: "选择 .revabak 备份文件",
	RestorePasswordPlaceholder: "输入导出时设置的备份密码", RestoreFileRequired: "请先选择要恢复的备份文件", LocalRestoreWarning: "恢复将用备份内容替换当前本机数据。执行前会自动保存安全副本（before-restore.revabak）。",
	WrongBackupPassword: "备份密码不正确或备份文件已损坏，请核对后重试。",
	WorkingExport:       "正在加密并导出备份…", WorkingRestore: "正在解密并恢复数据…", WorkingSync: "正在与远端同步…", WorkingRemoteRestore: "正在从远端恢复…",
	RemoteTargetLabel: "远端备份位置",
}

var settingsEn = Settings{
	ThemePreview: "Theme preview", PreviewTheme: "Preview theme: %s",
	ThemeGallery: "Theme skins", ThemeGalleryHint: "Configure light & dark presets",
	ThemeLightGroup: "Light themes", ThemeDarkGroup: "Dark themes",
	ThemeActiveBadge: "Active", ThemeLightSlotBadge: "Light preset", ThemeDarkSlotBadge: "Dark preset",
	ThemeSystemAutoHint: "Auto-switches with OS",
	ThemeObsidian:       "Obsidian Dark", ThemeObsidianTag: "Carbon Dark",
	ThemePorcelain: "Linear Light", ThemePorcelainTag: "Studio Light",
	ThemeNord: "Nord Frost", ThemeNordTag: "Arctic Slate",
	ThemeTokyo: "Tokyo Night", ThemeTokyoTag: "Twilight Indigo",
	ThemeLatte: "Catppuccin Latte", ThemeLatteTag: "Warm Paper",
	ThemeEmerald: "Emerald Terminal", ThemeEmeraldTag: "Forest Mint",
	ThemeSolarized: "Solarized Light", ThemeSolarizedTag: "Warm Paper",
	ThemeGitHub: "GitHub Light", ThemeGitHubTag: "Crisp Daylight",
	ThemeRosePine: "Rosé Pine Dawn", ThemeRosePineTag: "Misty Rose",
	ThemeDracula: "Dracula", ThemeDraculaTag: "Midnight Purple",
	ThemeOneDark: "One Dark", ThemeOneDarkTag: "Graphite Blue",
	ThemeGruvbox: "Gruvbox Dark", ThemeGruvboxTag: "Retro Warm",
	ThemeMonokai: "Monokai", ThemeMonokaiTag: "Neon Lime",
	Title: "Settings", Appearance: "Appearance", Requests: "Requests", History: "History", Data: "Data",
	Theme: "Theme", ThemeDescription: "Follow system uses your light & dark presets.", Light: "Light", Dark: "Dark", System: "Follow system",
	FontSize: "Font size", FontSizeDescription: "Choose the interface text size.", FontSizeSmall: "Small", FontSizeMedium: "Medium", FontSizeLarge: "Large",
	FolderClickMode: "Folder activation", FolderSingleClick: "Single click", FolderDoubleClick: "Double click",
	WorkbenchLayout: "Workbench layout", WorkbenchLayoutDescription: "Choose how the request editor and response viewer are arranged.", LayoutHorizontal: "Side by side", LayoutVertical: "Stacked",
	Language: "Language", LanguageDescription: "Choose the interface language.", Chinese: "中文", English: "English",
	AllowMultipleInstances: "Allow multiple instances", AllowMultipleInstancesDescription: "Allow running multiple Reva windows at the same time; when off, launching again focuses the existing window.",
	RestorePages: "Restore previous pages", RestorePagesDescription: "Reopen the last page and saved tabs on startup. Unsaved edits are discarded.",
	SystemTray: "System tray", CloseToTray: "Allow closing to tray", CloseToTrayDescription: "Offer to keep Reva running in the system tray when closing the main window.",
	NavigationRail: "Navigation rail", NavigationRailDescription: "Choose which feature icons appear in the left navigation rail. APIs and Settings are always shown; you can also right-click the rail.",
	ShowRailItem: "Show %s", ResetRail: "Reset to defaults", CustomizeRail: "Customize in Settings…", Experimental: "Experimental",
	Timeout: "Default timeout (seconds)", TimeoutDescription: "Maximum wait for requests without their own timeout.", NoTimeout: "No timeout",
	ModuleURLs: "Module base URLs", ModuleURLsDescription: "Prefix relative paths by module and environment. Turning this off keeps your settings and requires full URLs.", ModuleURLsDisabled: "Module base URLs are off. Enter a full URL or enable them in Settings → Requests.",
	FollowRedirects: "Follow redirects", FollowRedirectsDescription: "Automatically follow server redirects.",
	VerifyTLS: "Verify TLS certificates", VerifyTLSDescription: "Validate the HTTPS server certificate.", TLSWarning: "Certificate verification is off. HTTPS connections may be unsafe.",
	HistoryLimit: "History limit", HistoryDescription: "Number of recent requests to keep.",
	DataDirectory: "Data directory", OpenFolder: "Open folder", ChangeFolder: "Change folder", About: "About", Close: "Close",
	DataDirCustomBadge:       "Custom",
	DataDirEnvOverride:       "Controlled by the REVA_HOME environment variable; cannot be changed in the app.",
	DataDirDialogTitle:       "Change data directory",
	DataDirCurrent:           "Current directory",
	DataDirTarget:            "Target directory",
	DataDirTargetPlaceholder: "Choose or enter an absolute directory path",
	DataDirBrowse:            "Browse",
	DataDirUseDefault:        "Use default",
	DataDirMode:              "Action",
	DataDirModeMigrate:       "Migrate current data",
	DataDirModeSwitch:        "Switch directory only",
	DataDirModeMigrateDesc:   "Copy collections, environments, settings, history and other Reva data to the new directory and switch immediately.",
	DataDirModeSwitchDesc:    "Do not copy current data; switch directly to the target directory and load its data.",
	DataDirRemoveOld:         "Remove old Reva data from the previous directory after migration",
	DataDirWarnOverwrite:     "Existing Reva data found in the target directory. Migrating will overwrite matching data files.",
	DataDirHintExisting:      "Existing Reva data detected in the target directory. Switching will load it directly.",
	DataDirHintEmpty:         "No Reva data found in the target directory. Switching will initialize fresh data there.",
	DataDirApplyMigrate:      "Migrate & switch",
	DataDirApplySwitch:       "Switch directory",
	DataDirMigrating:         "Migrating data and switching directory…",
	DataDirSwitching:         "Switching data directory…",
	DataDirUpdated:           "Data directory updated",
	DataDirCleanupWarning:    "Data directory switched, but cleaning up old data failed",
	DataDirErrEmpty:          "Please enter or choose a target directory.",
	DataDirErrNotAbsolute:    "Please enter a valid absolute path.",
	DataDirErrSame:           "Target directory is the same as the current data directory.",
	DataDirErrNested:         "Target directory cannot be inside the current data directory.",
	DataDirErrParent:         "Target directory cannot contain the current data directory.",
	DataDirErrNotDirectory:   "Target path exists and is not a directory.",
	DataDirErrInUse:          "Target directory is already in use by another Reva instance.",
	BuildInfo:                "Version info", Version: "Version", Runtime: "Runtime",
	CopyDiagnostics: "Copy", DiagnosticsCopied: "Version info copied", CopyDiagnosticsError: "Failed to copy version info",
	AboutTagline: "HTTP, GraphQL, gRPC, WebSocket and developer tools, in one native window.", AboutCopied: "Copied",
	AboutPlatform: "Platform", AboutFramework: "Framework",
	AboutUpdateTitle: "Updates", AboutCheckUpdates: "Check for updates",
	AboutCheckUpdatesDescription: "Check GitHub for new releases, with in-app updates or manual download.",
	AboutProjectTitle:            "Project & feedback",
	AboutRepo:                    "Source repository", AboutRepoDescription: "Browse the source code and documentation.",
	AboutIssues: "Report an issue", AboutIssuesDescription: "Report a bug or suggest a new feature.",
	AboutReleases: "Releases", AboutReleasesDescription: "Browse release notes and downloads.",
	AboutViva: "Viva", AboutVivaDescription: "The pure Go desktop GUI framework powering Reva.",
	CheckUpdates: "Check now", CheckingUpdates: "Checking for updates…", UpdateAvailable: "New version available", OpenRelease: "Open download page",
	AutoUpdate: "Auto update", AutoUpdateDescription: "Automatically prompt when a new version is found on startup; when off, show a download button in the rail instead.", AutoUpdateYes: "Yes", AutoUpdateNo: "No",
	UpToDate: "You're up to date", NoRelease: "No published release yet", UpdateFailed: "Update check failed",
	UpdateRateLimited:   "GitHub API rate limit exceeded. Please try again later.",
	UpdateRateLimitedAt: "GitHub API rate limit exceeded. Try again after %s.",
	DownloadUpdate:      "Download update", InstallUpdate: "Install and restart", UpdateConfirm: "Install Reva update",
	UpdateNotesTitle: "What's new", UpdateNotesEmpty: "No release notes were published for this version.", UpdateCurrentVersion: "Current version v%s",
	ViewUpdateNotes:  "What's new",
	RestartWarning:   "Reva will download and verify the update, then close, install it, and reopen. Save any unsaved work before continuing.",
	InstallingUpdate: "Downloading and verifying the update. Reva will restart when ready…", InstallFailed: "Update installation failed",
	UpdateRestored:   "Reva reopened the previous version. Try again or use the download page to install manually.",
	UpdateManualOnly: "No in-app update is available for this installation. Use the download page to update manually.",
	UpdateProgress:   "Update progress", UpdateConnecting: "Connecting to download server…", UpdateDownloading: "Downloading update…", UpdatePreparing: "Verifying and preparing to restart…",
	BackupSync: "Backup & sync", BackupFile: "Local encrypted backup", BackupDescription: "Export collections, environments, settings and history to an encrypted .revabak file, or restore from one.",
	Export: "Export backup", Restore: "Restore file", Sync: "Sync", Server: "Server", ServerDescription: "Store the encrypted backup on a remote server.",
	WebDAV: "WebDAV", AutoSync: "Automatic sync", AutoSyncDescription: "Automatically sync encrypted changes to the remote server when collections, environments, or settings are saved.",
	SyncNow: "Sync now", RestoreRemote: "Restore from remote", Configure: "Configure cloud sync", Address: "Server address", Username: "Username",
	RemoteFile: "Remote file", ServerPassword: "Server password", BackupPassword: "Backup password", Save: "Save", Cancel: "Cancel", Working: "Working…",
	SyncDone: "Sync complete", BackupDone: "Backup exported", RestoreDone: "Data restored", NotConfigured: "Not configured",
	PasswordHint: "At least 8 characters. Data is end-to-end encrypted before upload; use the same password on other devices.", ConfirmRestore: "Confirm remote restore",
	RestoreWarning: "Remote data will replace local data. An encrypted safety copy (before-restore.revabak) will be saved in the data directory first.",
	SyncError:      "Sync failed", FileType: "Reva encrypted backup", FileError: "File operation failed",
	ShortPassword: "Backup password needs at least 8 characters", LocalChanges: "Local data changed during the operation; sync again",
	ConfigSaved: "Sync configuration saved",
	S3:          "S3", GitHub: "GitHub Gist", Gitee: "Gitee", Endpoint: "Endpoint", Region: "Region", Bucket: "Bucket", ObjectKey: "Object key",
	AccessKey: "Access key ID", SecretKey: "Secret key", SnippetID: "Snippet ID", SnippetFile: "Snippet file", APIAddress: "API address", PathStyle: "Path-style bucket",
	BucketPlaceholder: "e.g. my-reva-backups", AccessKeyPlaceholder: "Enter access key ID", SecretKeyPlaceholder: "Enter secret key",
	SnippetIDPlaceholder: "Leave blank to create a new snippet", APIAddressPlaceholder: "Optional; leave blank for the default endpoint", UsernamePlaceholder: "Enter server username",
	ServerPasswordPlaceholder: "Enter server password", AccessTokenPlaceholder: "Enter Personal Access Token (PAT)", BackupPasswordPlaceholder: "Enter encryption password (at least 8 characters)",
	CloudSync: "Cloud sync", CloudSyncSetupHint: "Choose a remote storage provider to end-to-end encrypt and sync collections, environments and settings across devices.", SyncProviderLabel: "Sync provider",
	EditSyncConfig: "Edit config", SaveAndSync: "Save & sync", DisconnectSync: "Disconnect",
	DisconnectConfirmTitle: "Disconnect cloud sync", DisconnectConfirmDesc: "Removes the saved sync server configuration, passwords and sync baseline on this device and disables automatic sync. Local data and remote backup files are kept.", DisconnectConfirmBtn: "Confirm disconnect",
	SyncDisconnected: "Cloud sync disconnected", RestoreRemoteConfirm: "Confirm remote restore",
	TestConnection: "Test connection", TestingConnection: "Testing connection and checking remote backup…",
	TestSuccessEmpty: "Connected. No remote backup yet; the first sync will create one.", TestSuccessWithBackup: "Connected. Verified remote backup (%d collections, %d environments).", TestPasswordMismatch: "Connected to server, but this backup password cannot decrypt the remote backup.",
	SyncStatusConnected: "Configured", SyncStatusSyncedAt: "Synced · %s", SyncStatusError: "Sync error",
	SyncStatusWorking: "Syncing…", LastSyncAt: "Last synced %s", NeverSynced: "Not synced yet", AutoCreateSnippet: "Create new snippet on first sync",
	RetrySync: "Retry", DismissError: "Dismiss error", PasswordSavedPlaceholder: "Saved — leave blank to keep",
	ExportTitle: "Export encrypted backup", ExportConfirm: "Confirm export", ExportSummary: "Exports %d collections, %d environments, %d history entries and app settings.", ExportPasswordWarning: "Remember this password — the backup cannot be decrypted without it.",
	BackupPath: "Save path", BackupPathPlaceholder: "Choose path (or pick on export)", BrowseSave: "Browse…", BrowseOpen: "Choose file…",
	ConfirmPassword: "Confirm password", ConfirmPasswordPlaceholder: "Re-enter encryption password", PasswordMismatch: "Passwords do not match",
	UseSyncPassword: "Use current cloud sync password",
	RestoreTitle:    "Restore from backup file", RestoreConfirm: "Confirm restore", RestoreFilePlaceholder: "Choose a .revabak backup file",
	RestorePasswordPlaceholder: "Enter the password used when exporting", RestoreFileRequired: "Choose a backup file to restore first", LocalRestoreWarning: "Restoring replaces current local data. A safety copy (before-restore.revabak) will be saved first.",
	WrongBackupPassword: "Incorrect backup password or damaged backup file. Check the password and try again.",
	WorkingExport:       "Encrypting and exporting backup…", WorkingRestore: "Decrypting and restoring backup…", WorkingSync: "Syncing with remote server…", WorkingRemoteRestore: "Restoring from remote…",
	RemoteTargetLabel: "Remote backup location",
}
