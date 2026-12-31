package i18n

// Collections holds the strings of the collections sidebar and save dialog. Owned by that feature's PR.
type Collections struct {
	NewModule, ConvertModule, Module, DefaultModule       string
	BaseURL, ImportBase, InheritedModule, MissingURL      string
	PreviewURL, ModuleCollection, EditURLs, MissingModule string
	PrefixConflict, PrefixHelp                            string

	Settings, FolderSettings, ModuleSettings, SettingsTitle, FolderSettingsTitle, ModuleSettingsTitle     string
	General, DiscardReload, Unsaved, SettingsSaved, SettingsSaveFailed                                    string
	Environments, LocalEnvironments, SharedEnvironments, NewLocalEnvironment                              string
	LocalEnvironmentsHelp, SharedEnvironmentsHelp, NoLocalEnvironments, NoSharedEnvironments              string
	SettingsMissing, SettingsHelp, SettingsNavigation, SettingsContent                                    string
	DiscardHelp, SettingsFor, SettingsForTarget, RequestCount, SidebarCount                               string
	APISection, OrganizeSection, ExportSection, NativeJSON, NativeJSONHelp                                string
	DangerSection, DeleteCollection, DeleteCollectionHelp                                                 string
	GuideSection, GuideIntro, GuideScopeTitle, GuideScope, GuideFolderScope, GuideModuleScope             string
	GuideVariablesTitle, GuideVariables, GuideAuthTitle, GuideAuth                                        string
	GuideEditingTitle, GuideEditing                                                                       string
	RunCollection, RunStart, RunCancel, RunClose, RunSetup, RunViewRequests                               string
	RunEnvironment, RunNoEnvironment, RunStopOnFailure, RunUseCookieSession                               string
	RunRunning, RunCancelling, RunMissingCollection, RunMissingEnvironment                                string
	RunPassed, RunFailed, RunCancelled, RunSkipped, RunCounts, RunAssertions                              string
	RunRows, RunOrdinal, RunStatus, RunOutcome, RunAssertionColumn                                        string
	RunNoStatus, RunEmpty                                                                                 string
	ShareExport, ShareFormat, ShareNative, SharePostman, ShareHurl, ShareK6, ShareJMX                     string
	SharePrivacy, ShareNativeHelp, SharePostmanHelp, ShareHurlHelp, ShareK6Help, ShareJMXHelp             string
	ShareCounts, ShareRequest, ShareSkipped, ShareNotices, ShareFilePreview, ShareConfirm, ShareSave      string
	ShareEmpty, ShareLimit, ShareInvalid, ShareSaveFailed                                                 string
	ShareVariables, ShareEnvironments, ShareCredentials, ShareDescriptions, ShareURL, ShareQuerySyntax    string
	ShareValues, ShareBodyValues, ShareContentType, ShareFiles, ShareScripts, ShareOptions, ShareProtocol string
	ShareBodyMode, ShareMethod, ShareRowName, ShareDisabled, ShareFolders, ShareAuthOverride              string
	ShareUnsupportedAuth, ShareDuplicateHeader, ShareManagedHeader                                        string

	Authentication, AuthSaved, AuthSaveFailed, AuthTargetMissing       string
	Title, NewCollection, NewFolder, NewRequest                        string
	NewGraphQL, NewWebSocket, NewSSE                                   string
	Empty, Name, Collection, Folder, Root                              string
	SaveRequest, Save, Saved, Cancel                                   string
	Rename, Delete, DeleteTitle, DeletePrompt                          string
	Open, Duplicate, CopyName, Create                                  string
	DuplicateFolder, NumberedCopyName                                  string
	InlineCollection, CollectionName                                   string
	NamePlaceholder, RequestNamePlaceholder, CollectionNamePlaceholder string
	FolderNamePlaceholder                                              string
	Add, Filter, NoMatches                                             string
	AllRequests                                                        string
	WorkspaceDefaultName, WorkspaceFilter                              string
	WorkspaceEmpty, WorkspaceNoMatches                                 string
	WorkspaceStart, WorkspaceImport, ClearFilter                       string
	DropBefore, DropAfter                                              string
	ExpandAll, CollapseAll, MoveToRootEnd                              string
	Variables, Export, VariablesSaved, Exported                        string

	ManageTitle, ManageEntry, ManageBack, ManageCount, ManageSelectedCount  string
	ManageSearchPlaceholder, ManageSelectAll, ManageInvert, ManageClear     string
	ManageSort, ManageSortNameAsc, ManageSortNameDesc                       string
	ManageSortReqDesc, ManageSortReqAsc                                     string
	ManageColName, ManageColRequests, ManageColFolders                      string
	ManageColVariables, ManageColAuth, ManageColActions                     string
	ManageActiveBadge, ManageSelectItem, ManageRowOpen                      string
	ManageRowSettings, ManageRowRename, ManageRowDuplicate, ManageRowDelete string
	ManageRequestBreakdown, ManageEmpty, ManageNoMatches                    string
	ManageBatchExport, ManageBatchDuplicate, ManageBatchMerge               string
	ManageBatchAuth, ManageBatchDelete                                      string
	ManageExportDirTitle, ManageExported, ManageExportFailed                string
	ManageDuplicated, ManageDuplicateFailed                                 string
	ManageDeleteTitle, ManageDeletePrompt, ManageDeleteMore                 string
	ManageDeleted, ManageDeleteFailed                                       string
	ManageMergeTitle, ManageMergeSummary, ManageMergeTarget                 string
	ManageMergeNew, ManageMergeExisting, ManageMergeName                    string
	ManageMergeTargetCollection, ManageMergeWrapFolders                     string
	ManageMergeDeleteSources, ManageMergeConfirm                            string
	ManageMerged, ManageMergeFailed, ManageMergeNeedTarget                  string
	ManageAuthTitle, ManageAuthHelp, ManageAuthApply                        string
	ManageAuthApplied, ManageAuthFailed                                     string
}

var collectionsZh = Collections{
	Environments: "集合环境", LocalEnvironments: "集合专用环境", SharedEnvironments: "全局环境（共享）", NewLocalEnvironment: "新建专用环境",
	LocalEnvironmentsHelp: "仅归属于当前集合，不会出现在其他集合中。", SharedEnvironmentsHelp: "勾选可在当前集合的环境选择器中使用的全局环境。",
	NoLocalEnvironments: "尚无集合专用环境，点击“新建专用环境”创建。", NoSharedEnvironments: "尚无全局环境，可在“管理全局环境”中创建。",
	Settings: "集合设置", FolderSettings: "文件夹设置", ModuleSettings: "模块设置", SettingsTitle: "%s · 集合设置", FolderSettingsTitle: "%s · 文件夹设置", ModuleSettingsTitle: "%s · 模块设置",
	General: "概览", DiscardReload: "放弃", DiscardHelp: "放弃更改并重新加载", Unsaved: "有未保存的更改", SettingsSaved: "设置已保存", SettingsSaveFailed: "无法保存设置，请重试。",
	SettingsFor: "%s 的设置", SettingsForTarget: "%s 的设置（%s）", RequestCount: "共 %d 个请求", SidebarCount: "(%d)",
	APISection: "API", OrganizeSection: "组织", ExportSection: "导出", NativeJSON: "Reva JSON 文件", NativeJSONHelp: "导出已保存的集合，包含变量、共享认证和请求。",
	DangerSection: "危险操作", DeleteCollection: "删除集合", DeleteCollectionHelp: "删除此集合及其所有内容，此操作无法撤销。",
	ShareExport: "导出分享模板", ShareFormat: "模板格式", ShareNative: "Reva 分享模板", SharePostman: "Postman Collection v2.1", ShareHurl: "Hurl HTTP 模板", ShareK6: "k6 单流程脚本", ShareJMX: "JMeter 测试计划 (.jmx)",
	SharePrivacy:     "使用已保存的集合。名称和字段键可能含有私密信息，分享前请检查完整预览。",
	ShareNativeHelp:  "可导回 Reva。填写生成的变量，URL 应包含协议、主机和路径，查询参数单独填写。",
	SharePostmanHelp: "可导入支持 v2.1 的客户端。填写生成的变量。目标客户端的认证冲突处理、编码及默认设置可能不同。",
	ShareHurlHelp:    "在 Hurl 中提供 REVA_* 变量。URL 应包含协议、主机和路径。请补充响应断言并检查 Hurl 的默认设置。",
	ShareK6Help:      "通过环境变量提供 REVA_* 值。按顺序发送 GET/HEAD，默认一个虚拟用户、一次迭代。请检查 k6 的默认设置。",
	ShareJMXHelp:     "导出标准 Apache JMeter 5.x .jmx 测试计划（脱敏变量为 ${REVA_*}）。可在 JMeter 或 Reva 压测工作台中直接打开。",
	ShareCounts:      "包含 %d / %d 个请求", ShareRequest: "请求 %d：%s", ShareSkipped: "跳过请求 %d：%s", ShareNotices: "省略项与兼容性", ShareFilePreview: "文件预览", ShareConfirm: "我已检查文件和省略项", ShareSave: "保存模板",
	ShareEmpty: "没有可导出的请求。", ShareLimit: "集合超出分享模板的大小或结构限制。", ShareInvalid: "无法从该集合结构生成模板。", ShareSaveFailed: "未能保存模板。请检查目标位置后重试。",
	ShareVariables: "省略变量值。", ShareEnvironments: "省略环境值、当前选择和共享环境引用。仅 Reva 模板保留专用环境的名称和键。", ShareCredentials: "省略已存的认证凭据；需要时提供生成的变量。", ShareDescriptions: "省略字段备注。",
	ShareURL: "以变量替换完整 URL。路径、主机、用户信息和片段不导出。", ShareQuerySyntax: "省略无等号、格式错误或以分号分隔的 URL 查询项。",
	ShareValues: "使用变量替换非空请求头和查询值。", ShareBodyValues: "省略正文内容，支持的字段或正文以变量代替。", ShareContentType: "省略自定义正文媒体类型。", ShareFiles: "不复制本地文件或路径。", ShareScripts: "不翻译前置脚本、响应测试或捕获规则。", ShareOptions: "省略超时、重定向或 TLS 设置。", ShareProtocol: "此格式仅支持普通 HTTP(S) 请求，排除 WebSocket 和 GraphQL 编辑器请求。",
	ShareBodyMode: "此格式不支持该正文类型。", ShareMethod: "此格式不支持该 HTTP 方法。", ShareRowName: "省略空白、动态或不兼容的字段名及其值。", ShareDisabled: "省略禁用的行。", ShareFolders: "文件夹展开为按深度优先顺序排列的请求。", ShareAuthOverride: "认证与显式字段同名。请检查目标客户端的优先级；文本模板按 Reva 的优先级处理。",
	ShareUnsupportedAuth: "无法转换此认证设置。", ShareDuplicateHeader: "k6 此模板无法表示重复请求头。", ShareManagedHeader: "此模板无法安全转换传输层控制的请求头。",
	GuideSection: "集合指南", GuideIntro: "在同一工作区中组织 API、配置共享变量、认证与脚本。此指南说明配置的作用范围及保存方式。",
	GuideScopeTitle: "集合概览", GuideScope: "左侧统计包含集合及所有子文件夹中已保存的请求。HTTP 包含 GraphQL 请求；空文件夹不计入请求总数。使用加号在当前集合中创建请求。",
	GuideFolderScope:    "左侧统计仅包含当前文件夹及其子文件夹中已保存的请求。HTTP 包含 GraphQL 请求；空文件夹不计入总数。使用加号在当前文件夹中创建请求。",
	GuideModuleScope:    "左侧统计仅包含当前模块及其子文件夹中已保存的请求。HTTP 包含 GraphQL 请求；空文件夹不计入总数。使用加号在当前模块中创建请求。",
	GuideVariablesTitle: "共享变量", GuideVariables: "在“集合变量”中维护键值。请求可通过 {{变量名}} 引用；启用的环境变量会覆盖同名集合变量。文件夹使用所属集合的变量。",
	GuideAuthTitle: "认证与继承", GuideAuth: "集合和文件夹可以配置共享认证。设为继承的 HTTP 请求使用最近的文件夹或集合认证；“无认证”会停止继承。WebSocket 使用手动请求头。",
	GuideEditingTitle: "编辑与保存", GuideEditing: "名称、脚本、变量和认证的修改会保留在当前标签页草稿中。切换分区不会丢失草稿；点击“保存”后才对请求生效。“放弃”会重新加载已保存的值。导出使用已保存的数据，可能包含凭据。",
	SettingsMissing: "集合或文件夹已不存在。无法保存，请关闭此标签页。", SettingsHelp: "在此管理名称、共享认证、脚本和集合变量。更改仅在保存后生效。", SettingsNavigation: "设置导航", SettingsContent: "配置内容",
	RunCollection: "运行集合", RunStart: "开始运行", RunCancel: "取消运行", RunClose: "关闭",
	RunViewRequests: "查看请求标签",
	RunSetup:        "打开请求标签，按集合顺序运行已保存的请求。可以在各标签中查看响应和测试结果。",
	RunEnvironment:  "运行环境", RunNoEnvironment: "不使用环境", RunStopOnFailure: "遇到失败时停止", RunUseCookieSession: "在本次运行中使用 Cookie 会话",
	RunRunning: "正在运行集合…", RunCancelling: "正在取消运行…",
	RunMissingCollection: "此集合已不存在。", RunMissingEnvironment: "所选环境已不存在，请选择其他环境或不使用环境。",
	RunPassed: "通过", RunFailed: "失败", RunCancelled: "已取消", RunSkipped: "已跳过",
	RunCounts: "请求共 %d 项 · 通过 %d · 失败 %d · 取消 %d · 跳过 %d", RunAssertions: "断言：通过 %d · 失败 %d",
	RunRows: "请求结果（按集合顺序）", RunOrdinal: "序号", RunStatus: "HTTP 状态", RunOutcome: "结果", RunAssertionColumn: "断言", RunNoStatus: "—", RunEmpty: "集合中没有已保存的请求。",

	Authentication: "身份认证", AuthSaved: "认证已保存", AuthSaveFailed: "无法保存认证，请重试。", AuthTargetMissing: "集合或文件夹已不存在，无法保存认证。",
	NewWebSocket: "新建 WebSocket",
	NewGraphQL:   "新建 GraphQL 请求",
	NewSSE:       "新建 SSE 请求",
	NewModule:    "新建模块", ConvertModule: "转换为模块", Module: "模块", DefaultModule: "默认模块",
	BaseURL: "前置 URL", ImportBase: "从 baseUrl 导入", InheritedModule: "继承 · ", MissingURL: "请检查当前环境和模块的前置 URL",
	PrefixConflict: "集合设置中有未保存的前置 URL，请先保存或放弃更改。", PrefixHelp: "保存后，当前环境中使用此模块的所有请求都会使用新地址。",
	PreviewURL: "请求地址预览", ModuleCollection: "所属集合", EditURLs: "配置前置 URL", MissingModule: "模块已删除",

	Title: "我的集合", NewCollection: "新建集合", NewFolder: "新建文件夹", NewRequest: "新建请求",
	Empty: "尚无集合，创建集合以保存请求。", Name: "名称", Collection: "集合", Folder: "文件夹", Root: "集合根目录",
	SaveRequest: "保存请求", Save: "保存", Saved: "请求已保存", Cancel: "取消",
	Rename: "重命名", Delete: "删除", DeleteTitle: "确认删除", DeletePrompt: "删除“%s”及其所有内容？",
	Open: "打开", Duplicate: "创建副本", CopyName: "%s 副本", Create: "创建",
	DuplicateFolder: "复制文件夹", NumberedCopyName: "%s (%d)",
	InlineCollection: "创建新集合", CollectionName: "集合名称",
	NamePlaceholder: "输入名称", RequestNamePlaceholder: "输入请求名称", CollectionNamePlaceholder: "输入集合名称", FolderNamePlaceholder: "输入文件夹名称",
	Add: "添加集合项", Filter: "筛选集合与请求", NoMatches: "没有匹配的请求",
	AllRequests:          "全部接口",
	WorkspaceDefaultName: "我的集合", WorkspaceFilter: "筛选当前集合内的请求",
	WorkspaceStart: "保存的请求会显示在这里", WorkspaceImport: "导入请求", ClearFilter: "清除筛选",
	WorkspaceEmpty: "当前没有集合。请新建或导入集合。", WorkspaceNoMatches: "当前集合中没有匹配的请求。",
	DropBefore: "放在「%s」之前", DropAfter: "放在「%s」之后",
	MoveToRootEnd: "移至集合末尾",
	ExpandAll:     "全部展开", CollapseAll: "全部折叠",
	Variables: "集合变量", Export: "导出集合",
	VariablesSaved: "集合变量已保存", Exported: "集合已导出",

	ManageTitle: "集合批量管理", ManageEntry: "管理集合", ManageBack: "返回工作台",
	ManageCount: "共 %d 个集合", ManageSelectedCount: "已选 %d / %d",
	ManageSearchPlaceholder: "按集合名称筛选…", ManageSelectAll: "全选", ManageInvert: "反选", ManageClear: "取消选择",
	ManageSort: "排序方式", ManageSortNameAsc: "名称 A–Z", ManageSortNameDesc: "名称 Z–A",
	ManageSortReqDesc: "请求数从多到少", ManageSortReqAsc: "请求数从少到多",
	ManageColName: "集合名称", ManageColRequests: "请求数", ManageColFolders: "文件夹",
	ManageColVariables: "变量", ManageColAuth: "认证", ManageColActions: "操作",
	ManageActiveBadge: "当前", ManageSelectItem: "选择 %s",
	ManageRowOpen: "在工作台打开 %s", ManageRowSettings: "打开 %s 的集合设置",
	ManageRowRename: "重命名 %s", ManageRowDuplicate: "复制 %s", ManageRowDelete: "删除 %s",
	ManageRequestBreakdown: "HTTP %d · WebSocket %d · gRPC %d",
	ManageEmpty:            "当前没有任何集合，可新建集合或导入已有集合。",
	ManageNoMatches:        "没有匹配的集合。",
	ManageBatchExport:      "批量导出", ManageBatchDuplicate: "批量复制", ManageBatchMerge: "合并集合",
	ManageBatchAuth: "批量认证", ManageBatchDelete: "批量删除",
	ManageExportDirTitle: "选择批量导出目录", ManageExported: "已导出 %d 个集合", ManageExportFailed: "导出集合失败（成功 %d，失败 %d）",
	ManageDuplicated: "已复制 %d 个集合", ManageDuplicateFailed: "复制集合失败（成功 %d，失败 %d）",
	ManageDeleteTitle: "确认批量删除", ManageDeletePrompt: "确定永久删除已选的 %d 个集合（共 %d 个请求）吗？此操作无法撤销。",
	ManageDeleteMore: "等其余 %d 个集合", ManageDeleted: "已删除 %d 个集合", ManageDeleteFailed: "删除集合失败（成功 %d，失败 %d）",
	ManageMergeTitle: "合并集合", ManageMergeSummary: "将合并 %d 个集合（共 %d 个请求）。",
	ManageMergeTarget: "合并目标", ManageMergeNew: "新建集合", ManageMergeExisting: "已有集合",
	ManageMergeName: "新集合名称", ManageMergeTargetCollection: "目标集合",
	ManageMergeWrapFolders: "每个源集合放入独立文件夹", ManageMergeDeleteSources: "合并后删除源集合",
	ManageMergeConfirm: "确认合并", ManageMerged: "已合并 %d 个集合", ManageMergeFailed: "合并集合失败，请重试。",
	ManageMergeNeedTarget: "请选择一个目标集合，或选择其他源集合。",
	ManageAuthTitle:       "批量设置认证", ManageAuthHelp: "将为已选的 %d 个集合统一设置集合级共享认证，覆盖其现有认证配置。",
	ManageAuthApply: "应用认证", ManageAuthApplied: "已为 %d 个集合更新认证", ManageAuthFailed: "更新认证失败（成功 %d，失败 %d）",
}

var collectionsEn = Collections{
	Environments: "Collection environments", LocalEnvironments: "Collection-only environments", SharedEnvironments: "Global environments (shared)", NewLocalEnvironment: "New collection environment",
	LocalEnvironmentsHelp: "Belong only to this collection and stay hidden from other collections.", SharedEnvironmentsHelp: "Choose which global environments appear in this collection's environment switcher.",
	NoLocalEnvironments: "No collection-only environments yet. Click “New collection environment” to create one.", NoSharedEnvironments: "No global environments yet. Create one in “Manage global environments”.",
	Settings: "Collection settings", FolderSettings: "Folder settings", ModuleSettings: "Module settings", SettingsTitle: "%s · Collection settings", FolderSettingsTitle: "%s · Folder settings", ModuleSettingsTitle: "%s · Module settings",
	General: "Overview", DiscardReload: "Discard", DiscardHelp: "Discard changes and reload", Unsaved: "Unsaved changes", SettingsSaved: "Settings saved", SettingsSaveFailed: "Could not save settings. Please try again.",
	SettingsFor: "Settings for %s", SettingsForTarget: "Settings for %s (%s)", RequestCount: "%d requests", SidebarCount: "(%d)",
	APISection: "API", OrganizeSection: "Organize", ExportSection: "Export", NativeJSON: "Reva JSON file", NativeJSONHelp: "Export the saved collection, including variables, shared authentication and requests.",
	DangerSection: "Danger zone", DeleteCollection: "Delete collection", DeleteCollectionHelp: "Delete this collection and all its contents. This cannot be undone.",
	ShareExport: "Export share template", ShareFormat: "Template format", ShareNative: "Reva share template", SharePostman: "Postman Collection v2.1", ShareHurl: "Hurl HTTP template", ShareK6: "k6 single-flow script", ShareJMX: "JMeter test plan (.jmx)",
	SharePrivacy:     "Uses the saved collection. Names and keys can contain private information. Review the full file before sharing.",
	ShareNativeHelp:  "Import into Reva and fill the generated variables. Provide scheme, host and path in the URL variable. Set query values separately.",
	SharePostmanHelp: "Import into a v2.1-compatible client and fill the generated variables. Auth precedence, encoding and defaults may differ by client.",
	ShareHurlHelp:    "Supply REVA_* variables in Hurl. Provide scheme, host and path for each URL. Add your own assertions and review Hurl defaults.",
	ShareK6Help:      "Supply REVA_* environment variables. Runs GET/HEAD steps in order with one VU and one iteration by default. Review k6 defaults.",
	ShareJMXHelp:     "Exports an Apache JMeter 5.x .jmx test plan with redacted ${REVA_*} variables. Open in JMeter or Reva Load Test.",
	ShareCounts:      "%d of %d requests included", ShareRequest: "Request %d: %s", ShareSkipped: "Skipped request %d: %s", ShareNotices: "Omissions and compatibility", ShareFilePreview: "File preview", ShareConfirm: "I reviewed the file and omissions", ShareSave: "Save template",
	ShareEmpty: "There are no compatible requests to export.", ShareLimit: "The collection exceeds the template size or structure limits.", ShareInvalid: "This collection structure cannot be exported as a template.", ShareSaveFailed: "Could not save the template. Check the destination and retry.",
	ShareVariables: "Saved variable values are omitted.", ShareEnvironments: "Environment values, the active selection and shared links are omitted. Only Reva retains local environment names and keys.", ShareCredentials: "Saved credentials are omitted. Supply the generated variables where needed.", ShareDescriptions: "Field descriptions are omitted.",
	ShareURL: "The URL is replaced with a variable. The original host, path, userinfo and fragment are omitted.", ShareQuerySyntax: "Bare, malformed or semicolon-delimited URL query fields are omitted.",
	ShareValues: "Nonempty header and query values are replaced with variables.", ShareBodyValues: "Body content is omitted. Supported bodies or fields use variables.", ShareContentType: "The custom body media type is omitted.", ShareFiles: "Local files and paths are never copied.", ShareScripts: "Pre-request scripts, tests and captures are omitted.", ShareOptions: "Timeout, redirect or TLS overrides are omitted.", ShareProtocol: "This format supports ordinary HTTP(S) requests and excludes WebSocket and GraphQL editor requests.",
	ShareBodyMode: "This format does not support this body mode.", ShareMethod: "This format does not support this HTTP method.", ShareRowName: "Blank, dynamic or incompatible field names and their values are omitted.", ShareDisabled: "Disabled rows are omitted.", ShareFolders: "Folders are flattened in depth-first request order.", ShareAuthOverride: "Auth and an explicit field use the same name. Check target client precedence. Text templates apply Reva precedence.",
	ShareUnsupportedAuth: "This auth configuration could not be converted.", ShareDuplicateHeader: "This k6 template cannot represent repeated headers.", ShareManagedHeader: "This template cannot safely convert a transport-managed header.",
	GuideSection: "Collection guide", GuideIntro: "Organize APIs and configure shared variables, authentication and scripts in one workspace. This guide explains their scope and how changes are saved.",
	GuideScopeTitle: "Collection overview", GuideScope: "The API counts include saved requests in this collection and all its folders. HTTP includes GraphQL requests; empty folders do not count as requests. Use the plus buttons to create requests in this collection.",
	GuideFolderScope:    "The API counts include saved requests in this folder and its descendants only. HTTP includes GraphQL requests; empty folders do not count. Use the plus buttons to create requests in this folder.",
	GuideModuleScope:    "The API counts include saved requests in this module and its descendants only. HTTP includes GraphQL requests; empty folders do not count. Use the plus buttons to create requests in this module.",
	GuideVariablesTitle: "Shared variables", GuideVariables: "Maintain key/value pairs in Collection variables. Requests can reference them with {{name}}; enabled environment variables override collection values with the same name. Folders use their collection's variables.",
	GuideAuthTitle: "Authentication and inheritance", GuideAuth: "Collections and folders can configure shared authentication. HTTP requests set to inherit use the nearest folder or collection configuration; None stops inheritance. WebSocket uses manual headers.",
	GuideEditingTitle: "Editing and saving", GuideEditing: "Name, script, variable and authentication edits stay in this tab's draft when you switch sections. Save applies them to requests; Discard reloads saved values. Export uses saved data and can include credentials.",
	SettingsMissing: "The collection or folder no longer exists. Close this tab; its changes cannot be saved.", SettingsHelp: "Manage names, shared authentication, scripts and collection variables here. Changes take effect only when saved.", SettingsNavigation: "Settings navigation", SettingsContent: "Configuration content",
	RunCollection: "Run collection", RunStart: "Start run", RunCancel: "Cancel run", RunClose: "Close",
	RunViewRequests: "View request tabs",
	RunSetup:        "Open request tabs and run the saved requests in collection order. View responses and test results in each tab.",
	RunEnvironment:  "Run environment", RunNoEnvironment: "No environment", RunStopOnFailure: "Stop on failure", RunUseCookieSession: "Use cookie session for this run",
	RunRunning: "Running collection…", RunCancelling: "Cancelling run…",
	RunMissingCollection: "This collection is no longer available.", RunMissingEnvironment: "The selected environment is no longer available. Choose another or select No environment.",
	RunPassed: "Passed", RunFailed: "Failed", RunCancelled: "Cancelled", RunSkipped: "Skipped",
	RunCounts: "%d requests · %d passed · %d failed · %d cancelled · %d skipped", RunAssertions: "Assertions: %d passed · %d failed",
	RunRows: "Request results in collection order", RunOrdinal: "Ordinal", RunStatus: "HTTP status", RunOutcome: "Outcome", RunAssertionColumn: "Assertions", RunNoStatus: "—", RunEmpty: "The collection has no saved requests.",

	Authentication: "Authentication", AuthSaved: "Authentication saved", AuthSaveFailed: "Could not save authentication. Please try again.", AuthTargetMissing: "The collection or folder no longer exists. Authentication could not be saved.",
	NewWebSocket: "New WebSocket",
	NewGraphQL:   "New GraphQL request",
	NewSSE:       "New SSE request",
	NewModule:    "New module", ConvertModule: "Convert to module", Module: "Module", DefaultModule: "Default module",
	BaseURL: "Base URL", ImportBase: "Import from baseUrl", InheritedModule: "Inherit · ", MissingURL: "Check the environment and module base URL",
	PrefixConflict: "Save or discard the pending base URL in collection settings first.", PrefixHelp: "Saving changes the base URL for all requests using this module in this environment.",
	PreviewURL: "URL preview", ModuleCollection: "Collection for module URLs", EditURLs: "Configure base URLs", MissingModule: "Missing module",

	Title: "My collections", NewCollection: "New collection", NewFolder: "New folder", NewRequest: "New request",
	Empty: "No collections yet. Create one to save requests.", Name: "Name", Collection: "Collection", Folder: "Folder", Root: "Collection root",
	SaveRequest: "Save request", Save: "Save", Saved: "Request saved", Cancel: "Cancel",
	Rename: "Rename", Delete: "Delete", DeleteTitle: "Confirm deletion", DeletePrompt: "Delete “%s” and all its contents?",
	Open: "Open", Duplicate: "Duplicate", CopyName: "%s copy", Create: "Create",
	DuplicateFolder: "Duplicate folder", NumberedCopyName: "%s (%d)",
	InlineCollection: "Create a new collection", CollectionName: "Collection name",
	NamePlaceholder: "Enter name", RequestNamePlaceholder: "Enter request name", CollectionNamePlaceholder: "Enter collection name", FolderNamePlaceholder: "Enter folder name",
	Add: "Create collection item", Filter: "Filter collections and requests", NoMatches: "No matching requests",
	AllRequests:          "All requests",
	WorkspaceDefaultName: "My collection", WorkspaceFilter: "Filter requests",
	WorkspaceStart: "Saved requests appear here", WorkspaceImport: "Import requests", ClearFilter: "Clear filter",
	WorkspaceEmpty: "No collections available. Create or import a collection to get started.", WorkspaceNoMatches: "No matching requests in this collection.",
	DropBefore: "Before %s", DropAfter: "After %s",
	MoveToRootEnd: "Move to end of collection",
	ExpandAll:     "Expand all", CollapseAll: "Collapse all",
	Variables: "Collection variables", Export: "Export collection",
	VariablesSaved: "Collection variables saved", Exported: "Collection exported",

	ManageTitle: "Collection management", ManageEntry: "Manage collections", ManageBack: "Workbench",
	ManageCount: "%d collections", ManageSelectedCount: "%d / %d selected",
	ManageSearchPlaceholder: "Filter collections by name…", ManageSelectAll: "Select all", ManageInvert: "Invert", ManageClear: "Clear",
	ManageSort: "Sort", ManageSortNameAsc: "Name A–Z", ManageSortNameDesc: "Name Z–A",
	ManageSortReqDesc: "Most requests", ManageSortReqAsc: "Fewest requests",
	ManageColName: "Collection", ManageColRequests: "Requests", ManageColFolders: "Folders",
	ManageColVariables: "Variables", ManageColAuth: "Auth", ManageColActions: "Actions",
	ManageActiveBadge: "Active", ManageSelectItem: "Select %s",
	ManageRowOpen: "Open %s in workbench", ManageRowSettings: "Open settings for %s",
	ManageRowRename: "Rename %s", ManageRowDuplicate: "Duplicate %s", ManageRowDelete: "Delete %s",
	ManageRequestBreakdown: "HTTP %d · WebSocket %d · gRPC %d",
	ManageEmpty:            "No collections yet. Create or import a collection to get started.",
	ManageNoMatches:        "No matching collections.",
	ManageBatchExport:      "Export", ManageBatchDuplicate: "Duplicate", ManageBatchMerge: "Merge",
	ManageBatchAuth: "Set auth", ManageBatchDelete: "Delete",
	ManageExportDirTitle: "Choose export directory", ManageExported: "Exported %d collections", ManageExportFailed: "Export failed (%d succeeded, %d failed)",
	ManageDuplicated: "Duplicated %d collections", ManageDuplicateFailed: "Duplicate failed (%d succeeded, %d failed)",
	ManageDeleteTitle: "Delete selected collections", ManageDeletePrompt: "Permanently delete %d selected collections (%d requests total)? This cannot be undone.",
	ManageDeleteMore: "and %d more", ManageDeleted: "Deleted %d collections", ManageDeleteFailed: "Delete failed (%d succeeded, %d failed)",
	ManageMergeTitle: "Merge collections", ManageMergeSummary: "Merging %d collections (%d requests total).",
	ManageMergeTarget: "Destination", ManageMergeNew: "New collection", ManageMergeExisting: "Existing collection",
	ManageMergeName: "New collection name", ManageMergeTargetCollection: "Target collection",
	ManageMergeWrapFolders: "Wrap each source collection in a folder", ManageMergeDeleteSources: "Delete source collections after merge",
	ManageMergeConfirm: "Confirm merge", ManageMerged: "Merged %d collections", ManageMergeFailed: "Could not merge collections. Please try again.",
	ManageMergeNeedTarget: "Choose a target collection or select additional source collections.",
	ManageAuthTitle:       "Batch set authentication", ManageAuthHelp: "Apply shared collection-level authentication to %d selected collections, overwriting their existing auth.",
	ManageAuthApply: "Apply auth", ManageAuthApplied: "Updated authentication for %d collections", ManageAuthFailed: "Auth update failed (%d succeeded, %d failed)",
}
