package importer

import (
	"reflect"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestReqableNativeCollectionImport(t *testing.T) {
	input := `{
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
						{"key": "platform", "value": "red_web"},
						{"key": "project_name", "value": "F3_org"},
						{"key": "biz_date", "value": "2026"}
					]
				},
				"headers": [
					{"key": "Reqable-Id", "value": "", "internal": true},
					{"key": "Host", "value": "", "internal": true},
					{"key": "User-Agent", "value": "", "internal": true},
					{"key": "Connection", "value": "keep-alive", "internal": true},
					{"key": "Accept", "value": "*/*", "internal": true},
					{"key": "Accept-Encoding", "value": "gzip, deflate, br", "internal": true},
					{"key": "X-Access-Key", "value": "<<accessKey>>"},
					{"key": "X-Timestamp", "value": "<<timestamp>>"},
					{"key": "X-Sign", "value": "<<sign>>"}
				],
				"showInternalHeaders": false,
				"body": {"mode": "none"},
				"script": {
					"script": "# API Docs: https://reqable.com/docs/capture/addons\n\nfrom reqable import *\n",
					"wordWrap": true,
					"isEnabled": false
				},
				"authorization": {"mode": "inherit"},
				"documentation": {"content": "", "updatedAt": 1789030983263},
				"settings": {
					"protocol": 0,
					"proxy": {"type": "unset", "value": ""},
					"maxRedirect": 10,
					"autoSave": true,
					"autoCookie": true,
					"autoId": true,
					"sslVerify": true,
					"omitEqualSign": true,
					"urlAutocomplete": true
				}
			}
		],
		"properties": {
			"name": "协议化打包",
			"query": [],
			"headers": [],
			"script": {
				"script": "from reqable import *\ndef onRequest(context, request):\n    return request",
				"wordWrap": true,
				"isEnabled": true
			},
			"authorization": {"mode": "none"},
			"documentation": {"content": "", "updatedAt": 1789030983263}
		},
		"revision": -1
	}`

	if got := Detect(input); got != KindReqable {
		t.Fatalf("Detect = %q, want %q", got, KindReqable)
	}
	res := parseOK(t, input)
	if res.Kind != KindReqable || res.Collection == nil {
		t.Fatalf("unexpected result: %#v", res)
	}
	col := res.Collection
	if col.Name != "协议化打包" {
		t.Fatalf("collection name = %q, want 协议化打包", col.Name)
	}
	if col.ID == "" || col.ID == "b412a405-e9cb-449a-b106-67773a8bb113" {
		t.Fatalf("collection did not receive a fresh ID: %q", col.ID)
	}
	if col.Auth.Type != model.AuthNone {
		t.Fatalf("collection auth = %#v", col.Auth)
	}
	if len(col.Items) != 1 || col.Items[0].Type != model.ItemRequest || col.Items[0].Request == nil {
		t.Fatalf("items = %#v", col.Items)
	}
	req := col.Items[0].Request
	if req.ID == "" || req.ID == "f300644a-39c0-4542-a7de-d385bf973bcb" || req.ID != col.Items[0].ID {
		t.Fatalf("request ID mismatch: item=%q req=%q", col.Items[0].ID, req.ID)
	}
	if req.Name != "red_web&F3_org" || req.Method != model.MethodGet || req.URL != "http://{{baseUrl}}" {
		t.Fatalf("request basics = %#v", req)
	}
	wantParams := []model.KV{
		{Key: "r", Value: "index/get-data-pack-info"},
		{Key: "platform", Value: "red_web"},
		{Key: "project_name", Value: "F3_org"},
		{Key: "biz_date", Value: "2026"},
	}
	if !reflect.DeepEqual(req.Params, wantParams) {
		t.Fatalf("params = %#v, want %#v", req.Params, wantParams)
	}
	wantHeaders := []model.KV{
		{Key: "X-Access-Key", Value: "{{accessKey}}"},
		{Key: "X-Timestamp", Value: "{{timestamp}}"},
		{Key: "X-Sign", Value: "{{sign}}"},
	}
	if !reflect.DeepEqual(req.Headers, wantHeaders) {
		t.Fatalf("headers = %#v, want %#v", req.Headers, wantHeaders)
	}
	if req.Auth.Type != model.AuthInherit || req.Body.Mode != model.BodyNone {
		t.Fatalf("auth/body = %#v / %#v", req.Auth, req.Body)
	}
	if req.Options != (model.RequestOptions{}) {
		t.Fatalf("default settings should inherit options, got %#v", req.Options)
	}

	// Collection-level enabled script must emit one warning; disabled item boilerplate script must not.
	wantWarnings := []Diagnostic{{Code: "scripts_omitted", Path: "$.properties.script"}}
	if !reflect.DeepEqual(res.Warnings, wantWarnings) {
		t.Fatalf("warnings = %#v, want %#v", res.Warnings, wantWarnings)
	}
}

func TestReqableFoldersAuthBodiesAndSettings(t *testing.T) {
	input := `{
		"version": "3.0",
		"info": "Reqable Collection APIs",
		"type": "collection",
		"properties": {
			"name": "Full Reqable",
			"authorization": {"mode": "bearer", "token": "<<rootToken>>"},
			"documentation": {"content": "Root notes"}
		},
		"items": [
			{
				"type": "folder",
				"name": "Auth Folder",
				"authorization": {"mode": "apikey", "key": "X-Key", "value": "<<apiKey>>", "in": "query"},
				"items": [
					{
						"type": "api",
						"name": "Create User",
						"method": "POST",
						"url": {
							"base": "https://<<host>>/users",
							"query": [
								{"key": "dryRun", "value": "true", "disabled": true, "description": "skip write"}
							]
						},
						"headers": [
							{"key": "Host", "value": "", "internal": true},
							{"key": "X-Trace", "value": "<<$uuid>>", "isEnabled": true},
							{"key": "X-Off", "value": "no", "isEnabled": false}
						],
						"body": {
							"mode": "text",
							"contentType": "application/json",
							"payload": "{\"name\":\"<<userName>>\"}"
						},
						"authorization": {"mode": "basic", "username": "u", "password": "<<pwd>>"},
						"script": {"script": "def onRequest(ctx, req): return req", "isEnabled": true},
						"settings": {
							"sslVerify": false,
							"maxRedirect": 0,
							"proxy": {"type": "http", "value": "http://127.0.0.1:9000"}
						}
					},
					{
						"type": "api",
						"name": "Form Upload",
						"method": "PUT",
						"url": "https://<<host>>/upload?k=<<v>>",
						"body": {
							"mode": "multipart",
							"payload": [
								{"key": "file", "type": "file", "path": "C:/private/a.bin", "description": "bin"},
								{"key": "tag", "type": "text", "value": "<<tag>>", "enabled": false}
							]
						}
					},
					{
						"type": "api",
						"name": "URLEncoded",
						"method": "POST",
						"url": {"base": "https://example.test/form"},
						"body": {
							"mode": "form",
							"payload": [
								{"key": "a", "value": "1"},
								{"key": "b", "value": "<<two>>", "disabled": true}
							]
						}
					},
					{
						"type": "api",
						"name": "XML Raw",
						"method": "POST",
						"url": {"base": "https://example.test/xml"},
						"body": {
							"mode": "xml",
							"payload": "<root><a>1</a><expr>x << 2 >> 1</expr></root>"
						}
					},
					{
						"type": "api",
						"name": "Binary",
						"method": "POST",
						"url": {"base": "https://example.test/bin"},
						"body": {
							"mode": "binary",
							"payload": {"path": "/tmp/blob.bin"}
						},
						"settings": {
							"proxy": {"type": "direct", "value": ""}
						}
					}
				]
			},
			{
				"type": "websocket",
				"name": "WS Stream"
			}
		]
	}`

	res := parseOK(t, input)
	col := res.Collection
	if col.Auth != (model.Auth{Type: model.AuthBearer, Token: "{{rootToken}}"}) {
		t.Fatalf("root auth = %#v", col.Auth)
	}
	if len(col.Items) != 1 || col.Items[0].Type != model.ItemFolder || col.Items[0].Name != "Auth Folder" {
		t.Fatalf("folders = %#v", col.Items)
	}
	folder := col.Items[0]
	if folder.Auth != (model.Auth{Type: model.AuthAPIKey, Key: "X-Key", Value: "{{apiKey}}", In: model.APIKeyInQuery}) {
		t.Fatalf("folder auth = %#v", folder.Auth)
	}
	if len(folder.Items) != 5 {
		t.Fatalf("folder child count = %d, want 5", len(folder.Items))
	}

	r0 := folder.Items[0].Request
	if r0.Method != model.MethodPost || r0.URL != "https://{{host}}/users" {
		t.Fatalf("r0 basics = %#v", r0)
	}
	if !reflect.DeepEqual(r0.Params, []model.KV{{Key: "dryRun", Value: "true", Disabled: true, Description: "skip write"}}) {
		t.Fatalf("r0 params = %#v", r0.Params)
	}
	if !reflect.DeepEqual(r0.Headers, []model.KV{{Key: "X-Trace", Value: "{{$uuid}}"}, {Key: "X-Off", Value: "no", Disabled: true}}) {
		t.Fatalf("r0 headers = %#v", r0.Headers)
	}
	if r0.Body.Mode != model.BodyJSON || r0.Body.Text != `{"name":"{{userName}}"}` {
		t.Fatalf("r0 body = %#v", r0.Body)
	}
	if r0.Auth != (model.Auth{Type: model.AuthBasic, Username: "u", Password: "{{pwd}}"}) {
		t.Fatalf("r0 auth = %#v", r0.Auth)
	}
	if r0.Options != (model.RequestOptions{VerifyTLS: model.ToggleOff, FollowRedirects: model.ToggleOff, ProxyURL: "http://127.0.0.1:9000"}) {
		t.Fatalf("r0 options = %#v", r0.Options)
	}

	r1 := folder.Items[1].Request
	if r1.URL != "https://{{host}}/upload" || !reflect.DeepEqual(r1.Params, []model.KV{{Key: "k", Value: "{{v}}"}}) {
		t.Fatalf("r1 url/params = %q %#v", r1.URL, r1.Params)
	}
	wantForm := []model.FormField{
		{Key: "file", Value: "C:/private/a.bin", File: true},
		{Key: "tag", Value: "{{tag}}", Disabled: true},
	}
	if r1.Body.Mode != model.BodyFormData || !reflect.DeepEqual(r1.Body.Form, wantForm) {
		t.Fatalf("r1 body = %#v", r1.Body)
	}

	r2 := folder.Items[2].Request
	wantEncoded := []model.KV{{Key: "a", Value: "1"}, {Key: "b", Value: "{{two}}", Disabled: true}}
	if r2.Body.Mode != model.BodyURLEncoded || !reflect.DeepEqual(r2.Body.URLEncoded, wantEncoded) {
		t.Fatalf("r2 body = %#v", r2.Body)
	}

	r3 := folder.Items[3].Request
	if r3.Body.Mode != model.BodyRaw || r3.Body.ContentType != "application/xml" || r3.Body.Text != "<root><a>1</a><expr>x << 2 >> 1</expr></root>" {
		t.Fatalf("r3 xml body = %#v", r3.Body)
	}

	r4 := folder.Items[4].Request
	if r4.Body.Mode != model.BodyBinary || r4.Body.FilePath != "/tmp/blob.bin" || r4.Options.ProxyURL != "direct" {
		t.Fatalf("r4 binary/options = %#v / %#v", r4.Body, r4.Options)
	}

	for _, code := range []string{"scripts_omitted", "metadata_omitted", "dynamic_variables_unsupported", "local_file_references", "form_metadata_omitted"} {
		if !hasWarning(res, code) {
			t.Errorf("missing expected warning %q in %#v", code, res.Warnings)
		}
	}
}

func TestReqablePostmanExportCompatibility(t *testing.T) {
	input := `{
		"info": {"name": "协议化打包", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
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
	res := parseOK(t, input)
	if res.Kind != KindPostman || res.Collection == nil || res.Collection.Name != "协议化打包" {
		t.Fatalf("unexpected postman export parse result: %#v", res)
	}
	if len(res.Collection.Items) != 1 || res.Collection.Items[0].Request.Headers[0].Key != "X-Access-Key" {
		t.Fatalf("items = %#v", res.Collection.Items)
	}
}

func TestConvertReqableVars(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"http://<<baseUrl>>/v1", "http://{{baseUrl}}/v1"},
		{"<<a_1>>-<<b.2>>-<<$uuid>>", "{{a_1}}-{{b.2}}-{{$uuid}}"},
		{"<<中文变量>>", "{{中文变量}}"},
		{"<root><item>1</item></root>", "<root><item>1</item></root>"},
		{"a << b >> c", "a << b >> c"},
		{"<<>>", "<<>>"},
		{"<<<host>>>", "<{{host}}>"},
		{"{{alreadyReva}}", "{{alreadyReva}}"},
	}
	for _, tc := range cases {
		if got := convertReqableVars(tc.in); got != tc.want {
			t.Errorf("convertReqableVars(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReqableValidationAndErrorBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, input, code string
	}{
		{"ambiguous with postman", `{"info":"Reqable Collection APIs","type":"collection","items":[],"item":[]}`, "ambiguous_format"},
		{"ambiguous with openapi", `{"openapi":"3.0.0","info":"Reqable Collection APIs","type":"collection","items":[]}`, "ambiguous_format"},
		{"missing collection name", `{"info":"Reqable Collection APIs","type":"collection","properties":{},"items":[]}`, "invalid_structure"},
		{"non-array items", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Bad"},"items":42}`, "invalid_structure"},
		{"invalid method", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Bad"},"items":[{"type":"api","name":"R","method":"BAD\r\nsecret-val"}]}`, "invalid_structure"},
		{"unsupported auth", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Auth"},"items":[{"type":"api","name":"R","authorization":{"mode":"digest","username":"secret-val"}}]}`, "unsupported_auth"},
		{"invalid apikey location", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Auth"},"items":[{"type":"api","name":"R","authorization":{"mode":"apikey","key":"k","value":"secret-val","in":"cookie"}}]}`, "invalid_auth"},
		{"unsupported body mode", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Body"},"items":[{"type":"api","name":"R","body":{"mode":"protobuf","payload":"secret-val"}}]}`, "unsupported_body"},
		{"conflicting disabled and enabled", `{"info":"Reqable Collection APIs","type":"collection","properties":{"name":"Bad"},"items":[{"type":"api","name":"R","headers":[{"key":"X","value":"secret-val","disabled":true,"isEnabled":true}]}]}`, "invalid_structure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := parseFails(t, tc.input, tc.code)
			if strings.Contains(err.Error(), "secret-val") {
				t.Fatalf("diagnostic leaked source value: %v", err)
			}
		})
	}
}
