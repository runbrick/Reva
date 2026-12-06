package i18n

// Env holds the environment selector, sidebar and editor strings.
type Env struct {
	Title, NoEnvironment, Edit, Manage, New, NewEnvironment     string
	Rename, Duplicate, CopyName, Delete, DeleteConfirm          string
	Name, Enabled, Key, Value, Description, DeleteRow, AddRow   string
	Save, Close, Discard, Cancel, Empty, SaveHint, NameRequired string
	SetActive, Actions, Unsaved, UnsavedMark                    string
	Unresolved, UnresolvedTip, Error                            string
	Filter, NoMatches, Variables, Details, Active               string
	SelectEnvironment                                           string
	PrecedenceTitle, PrecedenceGlobal, PrecedenceCollection     string
	PrecedenceEnv, PrecedenceScript                             string
	Scope, ScopeCollection, ScopeGlobal                         string
	ScopeCollectionShort, ScopeGlobalShort, ScopeGlobalsTag     string
	EnabledVariables, NoGlobalEnvironments                      string
}

var envZh = Env{
	SelectEnvironment: "切换环境",
	PrecedenceTitle:   "变量解析优先级：", PrecedenceGlobal: "全局变量", PrecedenceCollection: "集合变量",
	PrecedenceEnv: "活动环境", PrecedenceScript: "脚本 / 捕获",
	Scope: "作用域", ScopeCollection: "集合环境", ScopeGlobal: "全局环境",
	ScopeCollectionShort: "集合", ScopeGlobalShort: "全局", ScopeGlobalsTag: "全局变量",
	EnabledVariables: "已启用变量", NoGlobalEnvironments: "尚无全局环境",
	Filter: "搜索全局环境", NoMatches: "没有匹配的环境", Variables: "环境变量", Details: "环境信息", Active: "当前使用",
	Title: "环境", NoEnvironment: "无环境", Edit: "编辑环境", Manage: "管理全局环境", New: "新建环境", NewEnvironment: "新环境",
	Rename: "重命名", Duplicate: "复制环境", CopyName: "%s（副本）", Delete: "删除环境", DeleteConfirm: "确定删除环境「%s」及其所有变量？此操作无法撤销。",
	Name: "环境名称", Enabled: "启用", Key: "变量名", Value: "变量值", Description: "变量描述", DeleteRow: "删除变量", AddRow: "添加变量",
	Save: "保存", Close: "关闭", Discard: "放弃更改", Cancel: "取消", Empty: "新建或选择一个全局环境以编辑变量。",
	SaveHint: "保存会应用当前环境的更改；放弃更改会恢复上次保存的内容。", NameRequired: "请输入环境名称。",
	SetActive: "设为活动环境", Actions: "环境操作", Unsaved: "未保存的更改", UnsavedMark: "*",
	Unresolved: "%d 个未解析变量", UnresolvedTip: "未解析的变量：", Error: "环境操作失败",
}

var envEn = Env{
	SelectEnvironment: "Switch environment",
	PrecedenceTitle:   "Resolution order:", PrecedenceGlobal: "Globals", PrecedenceCollection: "Collection",
	PrecedenceEnv: "Active env", PrecedenceScript: "Script / Capture",
	Scope: "Scope", ScopeCollection: "Collection environments", ScopeGlobal: "Global environments",
	ScopeCollectionShort: "Col", ScopeGlobalShort: "Global", ScopeGlobalsTag: "Globals",
	EnabledVariables: "Enabled variables", NoGlobalEnvironments: "No global environments yet",
	Filter: "Find global environments", NoMatches: "No matching environments", Variables: "Environment variables", Details: "Environment details", Active: "Active",
	Title: "Environments", NoEnvironment: "No environment", Edit: "Edit environments", Manage: "Manage global environments", New: "New environment", NewEnvironment: "New environment",
	Rename: "Rename", Duplicate: "Duplicate environment", CopyName: "%s (copy)", Delete: "Delete environment", DeleteConfirm: "Delete environment “%s” and all its variables? This cannot be undone.",
	Name: "Environment name", Enabled: "Enabled", Key: "Variable key", Value: "Variable value", Description: "Variable descriptions", DeleteRow: "Delete row", AddRow: "Add variable",
	Save: "Save", Close: "Close", Discard: "Discard changes", Cancel: "Cancel", Empty: "Create or select a global environment to edit its variables.",
	SaveHint: "Save applies changes to this environment; Discard restores the last saved values.", NameRequired: "Enter an environment name.",
	SetActive: "Set active", Actions: "Environment actions", Unsaved: "Unsaved changes", UnsavedMark: "*",
	Unresolved: "%d unresolved variables", UnresolvedTip: "Unresolved variables: ", Error: "Environment operation failed",
}
