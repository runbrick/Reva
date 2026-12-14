package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
)

const reqableNativeFixture = `{
	"version": "3.0",
	"info": "Reqable Collection APIs",
	"type": "collection",
	"id": "b412a405-e9cb-449a-b106-67773a8bb113",
	"items": [
		{
			"id": "f300644a-39c0-4542-a7de-d385bf973bcb",
			"type": "api",
			"name": "red_web&F3_org",
			"method": "GET",
			"url": {
				"base": "http://<<baseUrl>>",
				"query": [
					{"key": "r", "value": "index/get-data-pack-info"},
					{"key": "platform", "value": "red_web"}
				]
			},
			"headers": [
				{"key": "Reqable-Id", "value": "", "internal": true},
				{"key": "Host", "value": "", "internal": true},
				{"key": "X-Access-Key", "value": "<<accessKey>>"},
				{"key": "X-Sign", "value": "<<sign>>"}
			],
			"body": {"mode": "none"},
			"script": {"script": "from reqable import *", "isEnabled": false},
			"authorization": {"mode": "inherit"},
			"documentation": {"content": ""}
		}
	],
	"properties": {
		"name": "协议化打包",
		"query": [],
		"headers": [],
		"script": {"script": "from reqable import *\ndef onRequest(c, r): return r", "isEnabled": true},
		"authorization": {"mode": "none"},
		"documentation": {"content": ""}
	},
	"revision": -1
}`

const reqablePostmanFixture = `{
	"info": {
		"name": "协议化打包",
		"schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"
	},
	"name": "协议化打包",
	"item": [
		{
			"name": "red_web&F3_org",
			"request": {
				"method": "GET",
				"url": {
					"raw": "http://<<baseUrl>>?r=index/get-data-pack-info",
					"host": ["<<baseUrl>>"],
					"protocol": "http",
					"path": "",
					"query": [{"key": "r", "value": "index/get-data-pack-info"}]
				},
				"header": [{"key": "X-Access-Key", "value": "<<accessKey>>", "disabled": false}],
				"body": null,
				"auth": null
			}
		}
	]
}`

func TestImportReqableNativeAndPostmanUnderReqableSource(t *testing.T) {
	t.Run("native reqable collection json", func(t *testing.T) {
		svc, dir := importRegressionServices(t)
		h := newHarness(t, svc)
		openImportForTest(h)
		text := h.App.S.Import
		h.click(text.ReqableSource)
		if !h.shows(text.ReqableHelp) {
			t.Fatal("Reqable help text is missing")
		}
		importTypeInto(h, reqableNativeFixture)
		reviewImportForTest(h)
		if h.App.importer.preview == nil {
			t.Fatalf("Reqable native review failed: %s", h.App.importer.err)
		}
		if h.App.importer.preview.Kind != importer.KindReqable {
			t.Fatalf("kind = %q, want %q", h.App.importer.preview.Kind, importer.KindReqable)
		}
		if !h.shows(text.ReqableCollection) {
			t.Fatal("review did not show Reqable collection format label")
		}
		if len(h.App.importer.preview.Warnings) != 1 {
			t.Fatalf("warnings = %#v, want 1 scripts_omitted warning", h.App.importer.preview.Warnings)
		}
		h.click(text.Acknowledge)
		h.click(text.Submit)
		if h.App.importer.open {
			t.Fatalf("import did not close after commit: %s", h.App.importer.err)
		}
		reloaded, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		cols := reloaded.Collections().List()
		if len(cols) != 1 || cols[0].Name != "协议化打包" {
			t.Fatalf("saved collections = %#v", cols)
		}
		req := cols[0].Items[0].Request
		if req.URL != "http://{{baseUrl}}" || len(req.Params) != 2 || len(req.Headers) != 2 || req.Headers[0].Value != "{{accessKey}}" {
			t.Fatalf("saved Reqable request = %#v", req)
		}
	})

	t.Run("reqable postman 2.1 export under Reqable source", func(t *testing.T) {
		svc := fake.New()
		h := newHarness(t, svc)
		openImportForTest(h)
		text := h.App.S.Import
		h.click(text.ReqableSource)
		importTypeInto(h, reqablePostmanFixture)
		reviewImportForTest(h)
		if h.App.importer.preview == nil {
			t.Fatalf("Reqable Postman review failed: %s", h.App.importer.err)
		}
		if h.App.importer.preview.Kind != importer.KindPostman {
			t.Fatalf("kind = %q, want %q", h.App.importer.preview.Kind, importer.KindPostman)
		}
		if len(h.App.importer.preview.Warnings) > 0 {
			h.click(text.Acknowledge)
		}
		h.click(text.Submit)
		cols := svc.Collections.List()
		if len(cols) != 1 || cols[0].Name != "协议化打包" {
			t.Fatalf("saved collections = %#v", cols)
		}
	})
}
