package importer

import (
	"reflect"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestApiPostNativeProjectImport(t *testing.T) {
	input := `{
		"project_id": "proj-demo-1",
		"name": "Demo ApiPost Project",
		"intro": "Synthetic ApiPost export",
		"global": {
			"envs": [
				{
					"env_id": "1",
					"name": "Default Empty",
					"server_list": [{"server_id": "1", "name": "prod", "uri": ""}],
					"env_var_list": {}
				},
				{
					"env_id": "2",
					"name": "Staging",
					"server_list": [{"server_id": "1", "name": "prod", "uri": "https://staging.example.test/api"}],
					"env_var_list": {
						"token": {"value": "abc$123", "current_value": null, "description": "staging token"},
						"region": {"value": "", "current_value": "cn-east", "description": ""}
					}
				}
			],
			"global_vars": {
				"appId": {"value": "app-01", "description": "app identifier"}
			},
			"global_param": {
				"auth": {
					"type": "bearer",
					"bearer": {"key": "{{token}}"},
					"basic": {"username": "", "password": ""},
					"kv": {"in": "header", "key": "", "value": ""}
				},
				"header": {"parameter": []},
				"query": {"parameter": []},
				"body": {"parameter": []},
				"cookie": {"parameter": []},
				"pre_tasks": [],
				"post_tasks": []
			}
		},
		"apis": [
			{
				"target_id": "folder-b",
				"parent_id": "0",
				"target_type": "folder",
				"name": "Second Folder",
				"sort": 2000,
				"request": {
					"auth": {
						"type": "kv",
						"kv": {"in": "query", "key": "api_key", "value": "k$1"}
					}
				}
			},
			{
				"target_id": "folder-a",
				"parent_id": "0",
				"target_type": "folder",
				"name": "First Folder",
				"sort": 1000,
				"request": {
					"auth": {"type": "inherit"}
				}
			},
			{
				"target_id": "api-json",
				"parent_id": "folder-a",
				"target_type": "api",
				"name": "Login With Dollar",
				"method": "POST",
				"url": "https://api.example.test/login?secret=Szzg$123@zzf&$filter=active",
				"protocol": "http/1.1",
				"sort": 2000,
				"request": {
					"auth": {"type": "inherit"},
					"header": {
						"parameter": [
							{"key": "X-Custom", "value": "val$1", "description": "custom", "is_checked": 1},
							{"key": "X-Disabled", "value": "off", "description": "", "is_checked": -1}
						]
					},
					"query": {
						"parameter": [
							{"key": "secret", "value": "Szzg$123@zzf", "description": "contains dollar", "is_checked": 1},
							{"key": "$filter", "value": "active", "description": "odata filter", "is_checked": 1}
						]
					},
					"restful": {"parameter": []},
					"cookie": {
						"parameter": [
							{"key": "sid", "value": "s$1", "is_checked": 1}
						]
					},
					"body": {
						"mode": "json",
						"raw": "{\"pwd\":\"Szzg$123@zzf\"}",
						"parameter": []
					},
					"pre_tasks": [{"type": "customScript", "enabled": 1, "data": "console.log('pre')"}],
					"post_tasks": []
				},
				"response": {
					"example": [
						{"example_id": "1", "raw": "{\"ok\":true}", "headers": [], "raw_parameter": []}
					]
				}
			},
			{
				"target_id": "api-get",
				"parent_id": "folder-a",
				"target_type": "api",
				"name": "Get Item",
				"method": "GET",
				"url": "/items/{itemId}",
				"protocol": "http/1.1",
				"sort": 1000,
				"request": {
					"auth": {"type": "noauth"},
					"header": {"parameter": []},
					"query": {"parameter": []},
					"restful": {
						"parameter": [
							{"key": "itemId", "value": "42", "is_checked": 1}
						]
					},
					"body": {
						"mode": "json",
						"raw": "",
						"parameter": []
					}
				},
				"response": {
					"example": [
						{"example_id": "1", "raw": "", "headers": [], "raw_parameter": []}
					]
				}
			},
			{
				"target_id": "api-form",
				"parent_id": "folder-b",
				"target_type": "api",
				"name": "Upload Data",
				"method": "POST",
				"url": "localhost:14001/upload",
				"protocol": "http/1.1",
				"sort": 1000,
				"request": {
					"auth": {
						"type": "basic",
						"basic": {"username": "demo", "password": "p$w"}
					},
					"body": {
						"mode": "form-data",
						"raw": "",
						"parameter": [
							{"key": "file", "value": "C:/not-read/sample.csv", "file_name": "sample.csv", "field_type": "file", "is_checked": 1},
							{"key": "batch", "value": "b$01", "field_type": "string", "description": "batch id", "is_checked": 1},
							{"key": "", "value": "", "field_type": "string", "is_checked": 1}
						]
					}
				}
			},
			{
				"target_id": "doc-1",
				"parent_id": "0",
				"target_type": "doc",
				"name": "README",
				"sort": 3000
			}
		]
	}`

	if got := Detect(input); got != KindApiPost {
		t.Fatalf("Detect = %q, want %q", got, KindApiPost)
	}
	res, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if res.Kind != KindApiPost || res.Collection == nil {
		t.Fatalf("unexpected result: %#v", res)
	}
	col := res.Collection
	if col.Name != "Demo ApiPost Project" {
		t.Fatalf("collection name = %q", col.Name)
	}
	if col.Auth != (model.Auth{Type: model.AuthBearer, Token: "{{token}}"}) {
		t.Fatalf("collection auth = %#v", col.Auth)
	}
	if !reflect.DeepEqual(col.Variables, []model.KV{{Key: "appId", Value: "app-01", Description: "app identifier"}}) {
		t.Fatalf("collection variables = %#v", col.Variables)
	}
	if col.EnvironmentScope == nil || len(col.EnvironmentScope.Local) != 1 || col.EnvironmentScope.ActiveID != "" {
		t.Fatalf("environment scope = %#v", col.EnvironmentScope)
	}
	env := col.EnvironmentScope.Local[0]
	wantEnvVars := []model.KV{
		{Key: "region", Value: "cn-east"},
		{Key: "token", Value: "abc$123", Description: "staging token"},
		{Key: "baseUrl", Value: "https://staging.example.test/api"},
	}
	if env.Name != "Staging" || !reflect.DeepEqual(env.Variables, wantEnvVars) {
		t.Fatalf("local env = %#v", env)
	}

	// Folders sorted by sort: First Folder (1000), Second Folder (2000); doc skipped.
	if len(col.Items) != 2 || col.Items[0].Name != "First Folder" || col.Items[1].Name != "Second Folder" {
		t.Fatalf("root items = %#v", col.Items)
	}
	firstFolder := col.Items[0]
	if len(firstFolder.Items) != 2 || firstFolder.Items[0].Name != "Get Item" || firstFolder.Items[1].Name != "Login With Dollar" {
		t.Fatalf("first folder children = %#v", firstFolder.Items)
	}

	getReq := firstFolder.Items[0].Request
	if getReq.Method != model.MethodGet || getReq.URL != "/items/{itemId}" || getReq.Body.Mode != model.BodyNone || getReq.Auth.Type != model.AuthNone {
		t.Fatalf("get request = %#v", getReq)
	}

	postReq := firstFolder.Items[1].Request
	if postReq.Method != model.MethodPost || postReq.URL != "https://api.example.test/login" {
		t.Fatalf("post request URL/method = %s %q", postReq.Method, postReq.URL)
	}
	wantParams := []model.KV{
		{Key: "secret", Value: "Szzg$123@zzf", Description: "contains dollar"},
		{Key: "$filter", Value: "active", Description: "odata filter"},
	}
	if !reflect.DeepEqual(postReq.Params, wantParams) {
		t.Fatalf("post params = %#v", postReq.Params)
	}
	wantHeaders := []model.KV{
		{Key: "X-Custom", Value: "val$1", Description: "custom"},
		{Key: "X-Disabled", Value: "off", Disabled: true},
		{Key: "Cookie", Value: "sid=s$1"},
	}
	if !reflect.DeepEqual(postReq.Headers, wantHeaders) {
		t.Fatalf("post headers = %#v", postReq.Headers)
	}
	if postReq.Body.Mode != model.BodyJSON || postReq.Body.Text != `{"pwd":"Szzg$123@zzf"}` {
		t.Fatalf("post body = %#v", postReq.Body)
	}

	secondFolder := col.Items[1]
	if secondFolder.Auth != (model.Auth{Type: model.AuthAPIKey, Key: "api_key", Value: "k$1", In: model.APIKeyInQuery}) {
		t.Fatalf("second folder auth = %#v", secondFolder.Auth)
	}
	uploadReq := secondFolder.Items[0].Request
	if uploadReq.Auth != (model.Auth{Type: model.AuthBasic, Username: "demo", Password: "p$w"}) {
		t.Fatalf("upload auth = %#v", uploadReq.Auth)
	}
	wantForm := []model.FormField{
		{Key: "file", Value: "C:/not-read/sample.csv", File: true},
		{Key: "batch", Value: "b$01"},
	}
	if uploadReq.Body.Mode != model.BodyFormData || !reflect.DeepEqual(uploadReq.Body.Form, wantForm) {
		t.Fatalf("upload body = %#v", uploadReq.Body)
	}

	warnCodes := map[string]int{}
	for _, w := range res.Warnings {
		warnCodes[w.Code]++
	}
	for _, code := range []string{"scripts_omitted", "examples_omitted", "path_variables_unresolved", "local_file_references", "form_metadata_omitted", "metadata_omitted"} {
		if warnCodes[code] == 0 {
			t.Fatalf("missing expected warning %q; got %v", code, warnCodes)
		}
	}
	// Empty default response placeholder on Get Item should not emit examples_omitted.
	if warnCodes["examples_omitted"] != 1 {
		t.Fatalf("examples_omitted count = %d, want 1", warnCodes["examples_omitted"])
	}
}

func TestApiPostBodyModesAndSpecialURLs(t *testing.T) {
	input := `{
		"project_id": "p2",
		"name": "Bodies",
		"apis": [
			{
				"target_id": "1",
				"parent_id": "0",
				"target_type": "api",
				"name": "URLEncoded",
				"method": "POST",
				"url": "?r=index/fetch&token=a$b",
				"request": {
					"body": {
						"mode": "urlencoded",
						"parameter": [
							{"key": "k$1", "value": "v$1", "is_checked": 1},
							{"key": "off", "value": "x", "is_checked": 0}
						]
					}
				}
			},
			{
				"target_id": "2",
				"parent_id": "0",
				"target_type": "api",
				"name": "XML",
				"method": "POST",
				"url": "",
				"request": {
					"body": {"mode": "xml", "raw": "<root>$1</root>"}
				}
			},
			{
				"target_id": "3",
				"parent_id": "0",
				"target_type": "api",
				"name": "Binary",
				"method": "PUT",
				"url": "/bin",
				"request": {
					"body": {"mode": "binary", "binary": {"value": "C:/data/payload.bin"}}
				}
			}
		]
	}`
	res := parseOK(t, input)
	if len(res.Collection.Items) != 3 {
		t.Fatalf("items = %d", len(res.Collection.Items))
	}
	r0 := res.Collection.Items[0].Request
	if r0.URL != "" || len(r0.Params) != 2 || r0.Params[1].Value != "a$b" {
		t.Fatalf("query-only URL failed: url=%q params=%#v", r0.URL, r0.Params)
	}
	wantEncoded := []model.KV{{Key: "k$1", Value: "v$1"}, {Key: "off", Value: "x", Disabled: true}}
	if r0.Body.Mode != model.BodyURLEncoded || !reflect.DeepEqual(r0.Body.URLEncoded, wantEncoded) {
		t.Fatalf("urlencoded body = %#v", r0.Body)
	}
	r1 := res.Collection.Items[1].Request
	if r1.URL != "" || r1.Body.Mode != model.BodyRaw || r1.Body.ContentType != "application/xml" || r1.Body.Text != "<root>$1</root>" {
		t.Fatalf("xml body = %#v", r1.Body)
	}
	r2 := res.Collection.Items[2].Request
	if r2.Body.Mode != model.BodyBinary || r2.Body.FilePath != "C:/data/payload.bin" {
		t.Fatalf("binary body = %#v", r2.Body)
	}
}

func TestApiPostValidationAndErrorBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, input, code string
	}{
		{"ambiguous with openapi", `{"openapi":"3.0.0","name":"Mix","apis":[]}`, "ambiguous_format"},
		{"ambiguous with postman", `{"info":{"name":"Mix"},"name":"Mix","apis":[]}`, "ambiguous_format"},
		{"unsupported auth", `{"name":"Auth","apis":[{"target_id":"1","target_type":"api","name":"R","request":{"auth":{"type":"digest","digest":{"username":"secret-val"}}}}]}`, "unsupported_auth"},
		{"invalid kv in", `{"name":"Auth","apis":[{"target_id":"1","target_type":"api","name":"R","request":{"auth":{"type":"kv","kv":{"in":"body","key":"k","value":"secret-val"}}}}]}`, "invalid_auth"},
		{"unsupported body", `{"name":"Body","apis":[{"target_id":"1","target_type":"api","name":"R","request":{"body":{"mode":"msgpack"}}}]}`, "unsupported_body"},
		{"missing target_type", `{"name":"Bad","apis":[{"target_id":"1","name":"R"}]}`, "invalid_structure"},
		{"invalid method", `{"name":"Bad","apis":[{"target_id":"1","target_type":"api","name":"R","method":"BAD\r\nsecret-val"}]}`, "invalid_structure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := parseFails(t, tc.input, tc.code)
			if strings.Contains(err.Error(), "secret-val") {
				t.Fatalf("diagnostic leaked source value: %v", err)
			}
		})
	}
}

func TestApiPostCycleDoesNotHang(t *testing.T) {
	input := `{
		"project_id": "cycle",
		"name": "Cycle",
		"apis": [
			{"target_id": "f1", "parent_id": "f2", "target_type": "folder", "name": "F1"},
			{"target_id": "f2", "parent_id": "f1", "target_type": "folder", "name": "F2"}
		]
	}`
	res := parseOK(t, input)
	if len(res.Collection.Items) != 2 {
		t.Fatalf("cyclic folders should fall back safely to root, got %d items", len(res.Collection.Items))
	}
}

func TestOpenAPIWithDollarSignsInParamsAndURL(t *testing.T) {
	input := `{
		"openapi": "3.0.0",
		"info": {"title": "ApiPost OpenAPI Dollar", "version": "1.0.0"},
		"servers": [{"url": ""}],
		"paths": {
			"/api/login/Szzg$123@zzf": {
				"post": {
					"summary": "Login",
					"parameters": [
						{"name": "$filter", "in": "query", "required": true, "example": "a$b", "schema": {"type": "string"}},
						{"name": "X-Token", "in": "header", "required": true, "example": "tok$1", "schema": {"type": "string"}}
					],
					"requestBody": {
						"content": {
							"application/json": {
								"example": "{\"pwd\":\"Szzg$123@zzf\"}",
								"schema": {"type": "object", "properties": {"pwd": {"type": "string"}}}
							}
						}
					}
				}
			}
		}
	}`
	res := parseOK(t, input)
	if res.Kind != KindOpenAPI {
		t.Fatalf("kind = %q, want %q", res.Kind, KindOpenAPI)
	}
	reqs := apiRequests(res.Collection.Items)
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	r := reqs[0]
	if r.URL != "/api/login/Szzg$123@zzf" {
		t.Fatalf("URL = %q", r.URL)
	}
	if len(r.Params) != 1 || r.Params[0].Key != "$filter" || r.Params[0].Value != "a$b" {
		t.Fatalf("params = %#v", r.Params)
	}
	if len(r.Headers) != 1 || r.Headers[0].Key != "X-Token" || r.Headers[0].Value != "tok$1" {
		t.Fatalf("headers = %#v", r.Headers)
	}
	if !strings.Contains(r.Body.Text, "Szzg$123@zzf") {
		t.Fatalf("body = %q", r.Body.Text)
	}
}
