package i18n

// Breadcrumb holds the strings for the workbench breadcrumb bar.
type Breadcrumb struct {
	CopyRequestURL string

	GenerateCode, CopyCode, CodeCopied, CodeSensitive, CurlOnly string
	Region                                                      string
	Unsaved                                                     string
	UnsavedTooltip                                              string
	SaveTo                                                      string
	SaveToNew                                                   string
	DraftImport                                                 string
	MissingTarget                                               string
	DuplicateName                                               string
	SaveFailed                                                  string
	MoreSegments                                                string
	Save                                                        string
	SaveSettings                                                string
	More                                                        string
	Rename                                                      string
	RenameTooltip                                               string
	ConfirmRename                                               string
	CancelRename                                                string
	Locate                                                      string
	CopyPath                                                    string
	PathCopied                                                  string
	OpenCollection                                              string
	OpenFolder                                                  string
	OpenModule                                                  string
}

var breadcrumbZh = Breadcrumb{
	CopyRequestURL: "复制请求 URL",
	GenerateCode:   "生成代码", CopyCode: "复制代码", CodeCopied: "代码已复制",
	CodeSensitive: "代码可能包含密钥，分享前请检查。", CurlOnly: "此请求仅支持生成 cURL。",
	Region:         "面包屑导航",
	Unsaved:        "未保存",
	UnsavedTooltip: "点击保存到集合",
	SaveTo:         "%s · 保存到%s…",
	SaveToNew:      "新集合",
	DraftImport:    "确认后打开独立草稿。保存时再选择集合和文件夹。",
	MissingTarget:  "保存目的地已移除，请重新选择集合或文件夹。",
	DuplicateName:  "目标文件夹已有同名请求，请输入新名称。",
	SaveFailed:     "保存失败，请重试。",
	MoreSegments:   "展开折叠路径",
	Save:           "保存",
	SaveSettings:   "保存设置",
	More:           "更多操作",
	Rename:         "重命名",
	RenameTooltip:  "点击重命名请求",
	ConfirmRename:  "确认重命名",
	CancelRename:   "取消重命名",
	Locate:         "在侧边栏中定位",
	CopyPath:       "复制路径",
	PathCopied:     "已复制路径",
	OpenCollection: "打开集合概览",
	OpenFolder:     "打开文件夹概览",
	OpenModule:     "打开模块概览",
}

var breadcrumbEn = Breadcrumb{
	CopyRequestURL: "Copy request URL",
	GenerateCode:   "Generate code", CopyCode: "Copy code", CodeCopied: "Code copied",
	CodeSensitive: "Check for secrets before sharing.", CurlOnly: "Only cURL is available for this request.",
	Region:         "Breadcrumb navigation",
	Unsaved:        "Unsaved",
	UnsavedTooltip: "Click to save to a collection",
	SaveTo:         "%s · Save to %s…",
	SaveToNew:      "new collection",
	DraftImport:    "Confirm to open a separate draft. Choose its collection and folder when you save.",
	MissingTarget:  "The destination was removed. Choose a collection or folder again.",
	DuplicateName:  "A request with this name already exists here. Enter a new name.",
	SaveFailed:     "Save failed. Try again.",
	MoreSegments:   "Show hidden path segments",
	Save:           "Save",
	SaveSettings:   "Save settings",
	More:           "More actions",
	Rename:         "Rename",
	RenameTooltip:  "Click to rename request",
	ConfirmRename:  "Confirm rename",
	CancelRename:   "Cancel rename",
	Locate:         "Locate in sidebar",
	CopyPath:       "Copy path",
	PathCopied:     "Path copied",
	OpenCollection: "Open collection overview",
	OpenFolder:     "Open folder overview",
	OpenModule:     "Open module overview",
}
