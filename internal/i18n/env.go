package i18n

// Env holds the environment selector, sidebar and editor strings.
type Env struct {
	Title, NoEnvironment, EditCurrent, Manage, New, NewEnvironment string
	Rename, Duplicate, CopyName, Delete, DeleteConfirm             string
	Name, Key, Value, Description, AddRow                          string
	Save, Close, Discard, Cancel, Empty, NameRequired              string
	Actions, Unsaved, UnsavedMark                                  string
	Unresolved, UnresolvedTip, Error                               string
	Filter, NoMatches, NoEnvironments, Variables, Active           string
	SelectEnvironment, Collection, NoCollections, GoToCollections  string
	Precedence, PrecedenceTip                                      string
}

var envZh = Env{
	SelectEnvironment: "切换环境", Collection: "环境所属集合",
	Precedence: "变量优先级", PrecedenceTip: "同名变量的优先级：全局变量 < 集合变量 < 环境 < 脚本 / 捕获",
	Filter: "搜索环境", NoMatches: "没有匹配的环境", NoEnvironments: "此集合还没有环境。", Variables: "环境变量", Active: "当前使用",
	NoCollections: "环境属于集合，请先创建集合。", GoToCollections: "前往集合",
	Title: "环境", NoEnvironment: "无环境", EditCurrent: "编辑当前环境", Manage: "管理环境", New: "新建环境", NewEnvironment: "新环境",
	Rename: "重命名", Duplicate: "复制环境", CopyName: "%s（副本）", Delete: "删除环境", DeleteConfirm: "确定删除环境「%s」及其所有变量？此操作无法撤销。",
	Name: "环境名称", Key: "变量名", Value: "变量值", Description: "变量描述", AddRow: "添加变量",
	Save: "保存", Close: "关闭", Discard: "放弃更改", Cancel: "取消", Empty: "新建一个环境，为此集合配置不同的地址和变量。",
	NameRequired: "请输入环境名称。", Actions: "环境操作", Unsaved: "未保存的更改", UnsavedMark: "*",
	Unresolved: "%d 个未解析变量", UnresolvedTip: "未解析的变量：", Error: "环境操作失败",
}

var envEn = Env{
	SelectEnvironment: "Switch environment", Collection: "Environment collection",
	Precedence: "Variable precedence", PrecedenceTip: "Same-named variables: Globals < Collection < Environment < Script / Capture",
	Filter: "Find environments", NoMatches: "No matching environments", NoEnvironments: "This collection has no environments yet.", Variables: "Environment variables", Active: "Active",
	NoCollections: "Environments belong to a collection. Create a collection first.", GoToCollections: "Go to collections",
	Title: "Environments", NoEnvironment: "No environment", EditCurrent: "Edit current environment", Manage: "Manage environments", New: "New environment", NewEnvironment: "New environment",
	Rename: "Rename", Duplicate: "Duplicate environment", CopyName: "%s (copy)", Delete: "Delete environment", DeleteConfirm: "Delete environment “%s” and all its variables? This cannot be undone.",
	Name: "Environment name", Key: "Variable key", Value: "Variable value", Description: "Variable descriptions", AddRow: "Add variable",
	Save: "Save", Close: "Close", Discard: "Discard changes", Cancel: "Cancel", Empty: "Create an environment to give this collection its own URLs and variables.",
	NameRequired: "Enter an environment name.", Actions: "Environment actions", Unsaved: "Unsaved changes", UnsavedMark: "*",
	Unresolved: "%d unresolved variables", UnresolvedTip: "Unresolved variables: ", Error: "Environment operation failed",
}
