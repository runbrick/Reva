// Package i18n holds every user-visible string in Reva, in Chinese (the
// default) and English, as typed struct fields so a missing translation is a
// compile error rather than a blank label.
//
// Each feature owns one section struct in its own file (request.go,
// response.go, ...). To add a string: add a field to the section struct and
// set it in both zh and en values in that same file. Do not edit other
// features' section files.
package i18n

// Lang is a language code as stored in settings.
type Lang string

const (
	Zh Lang = "zh"
	En Lang = "en"
)

// Langs lists the supported languages in display order.
var Langs = []Lang{Zh, En}

// Strings is the complete string table for one language.
type Strings struct {
	Lang        Lang
	Common      Common
	Request     Request
	Response    Response
	History     History
	Collections Collections
	Env         Env
	Import      Import
	Settings    Settings
	Shortcuts   Shortcuts
	Tabs        Tabs
	Breadcrumb  Breadcrumb
	Scripts     Scripts
	Shell       Shell
	Titlebar    Titlebar
	Tray        Tray
	Search      Search
	WebSocket   WebSocket
	GRPC        GRPC
	Toolbox     Toolbox
	SOAP        SOAP
	P1          P1Features
	MockServer  MockServer
	MCP         MCP
	P3          P3Features
}

// For returns the string table for lang, falling back to Chinese.
func For(lang Lang) *Strings {
	if lang == En {
		return &en
	}
	return &zh
}

var zh = Strings{
	Lang:        Zh,
	Common:      commonZh,
	Request:     requestZh,
	Response:    responseZh,
	History:     historyZh,
	Collections: collectionsZh,
	Env:         envZh,
	Import:      importZh,
	Settings:    settingsZh,
	Shortcuts:   shortcutsZh,
	Tabs:        tabsZh,
	Breadcrumb:  breadcrumbZh,
	Scripts:     scriptsZh,
	Shell:       shellZh,
	Titlebar:    titlebarZh,
	Tray:        trayZh,
	Search:      searchZh,
	WebSocket:   websocketZh,
	GRPC:        grpcZh,
	Toolbox:     toolboxZh,
	SOAP:        soapZh,
	P1:          p1Zh,
	MockServer:  mockServerZh,
	MCP:         mcpZh,
	P3:          p3Zh,
}

var en = Strings{
	Lang:        En,
	Common:      commonEn,
	Request:     requestEn,
	Response:    responseEn,
	History:     historyEn,
	Collections: collectionsEn,
	Env:         envEn,
	Import:      importEn,
	Settings:    settingsEn,
	Shortcuts:   shortcutsEn,
	Tabs:        tabsEn,
	Breadcrumb:  breadcrumbEn,
	Scripts:     scriptsEn,
	Shell:       shellEn,
	Titlebar:    titlebarEn,
	Tray:        trayEn,
	Search:      searchEn,
	WebSocket:   websocketEn,
	GRPC:        grpcEn,
	Toolbox:     toolboxEn,
	SOAP:        soapEn,
	P1:          p1En,
	MockServer:  mockServerEn,
	MCP:         mcpEn,
	P3:          p3En,
}
