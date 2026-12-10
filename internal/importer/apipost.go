package importer

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

func (c *conversion) apipost(m object) *model.Collection {
	n := name(m, "$")
	col := &model.Collection{
		Version: model.SchemaVersion,
		ID:      storage.NewID(),
		Name:    n,
		Auth:    model.Auth{Type: model.AuthNone},
	}

	if v, ok := m["global"]; ok && v != nil {
		c.apipostGlobal(col, obj(v, "$.global"), "$.global")
	}

	rawAPIs, ok := m["apis"]
	if !ok || rawAPIs == nil {
		fail("invalid_structure", "$.apis")
	}
	col.Items = c.apipostTree(arr(rawAPIs, "$.apis"), "$.apis")
	return col
}

func (c *conversion) apipostGlobal(col *model.Collection, g object, path string) {
	if v, ok := g["global_param"]; ok && v != nil {
		gp := obj(v, path+".global_param")
		if auth, ok := gp["auth"]; ok && auth != nil {
			col.Auth = c.apipostAuth(auth, model.AuthNone, path+".global_param.auth")
		}
		if hasNonEmptyTasks(gp["pre_tasks"], path+".global_param.pre_tasks") {
			c.warn("scripts_omitted", path+".global_param.pre_tasks")
		}
		if hasNonEmptyTasks(gp["post_tasks"], path+".global_param.post_tasks") {
			c.warn("scripts_omitted", path+".global_param.post_tasks")
		}
		for _, sec := range []string{"header", "query", "body", "cookie"} {
			if sectionHasParams(gp[sec], path+".global_param."+sec) {
				c.warn("metadata_omitted", path+".global_param."+sec)
			}
		}
	}

	if v, ok := g["global_vars"]; ok && v != nil {
		col.Variables = append(col.Variables, c.apipostVarCollection(v, path+".global_vars")...)
	}

	if v, ok := g["envs"]; ok && v != nil {
		envs := arr(v, path+".envs")
		c.row(len(envs), path+".envs")
		var local []model.Environment
		for i, raw := range envs {
			ep := index(path+".envs", i)
			em := obj(raw, ep)
			envName := strings.TrimSpace(str(em, "name", ep))
			var vars []model.KV
			hasBaseURL := false
			if vl, ok := em["env_var_list"]; ok && vl != nil {
				vars = c.apipostVarCollection(vl, ep+".env_var_list")
				for _, kv := range vars {
					if kv.Key == "baseUrl" {
						hasBaseURL = true
						break
					}
				}
			}
			var serverURI string
			if sl, ok := em["server_list"]; ok && sl != nil {
				for j, rawSrv := range arr(sl, ep+".server_list") {
					sp := index(ep+".server_list", j)
					sm := obj(rawSrv, sp)
					if uri := strings.TrimSpace(str(sm, "uri", sp)); uri != "" {
						serverURI = uri
						break
					}
				}
			}
			if serverURI != "" && !hasBaseURL {
				c.row(1, ep+".server_list")
				c.dynamic(serverURI, ep+".server_list")
				vars = append(vars, model.KV{Key: "baseUrl", Value: serverURI})
			}
			if len(vars) == 0 {
				continue
			}
			if envName == "" {
				envName = "Environment"
			}
			local = append(local, model.Environment{
				Version:   model.SchemaVersion,
				ID:        storage.NewID(),
				Name:      envName,
				Variables: vars,
			})
		}
		if len(local) > 0 {
			col.EnvironmentScope = &model.CollectionEnvironmentScope{
				Local: local,
			}
		}
	}
}

func (c *conversion) apipostVarCollection(v any, path string) []model.KV {
	var rows []model.KV
	switch x := v.(type) {
	case map[string]any:
		keys := sortedKeys(x)
		c.row(len(keys), path)
		for _, k := range keys {
			if k == "" {
				continue
			}
			val := x[k]
			var kv model.KV
			kv.Key = k
			switch entry := val.(type) {
			case map[string]any:
				kv.Value = lexical(entry["value"])
				if kv.Value == "" {
					kv.Value = lexical(entry["current_value"])
				}
				kv.Description = str(entry, "description", path)
				kv.Disabled = apipostDisabled(entry, path)
			default:
				kv.Value = lexical(val)
			}
			c.dynamic(kv.Key, path)
			c.dynamic(kv.Value, path)
			rows = append(rows, kv)
		}
	case []any:
		rows = c.apipostKVRows(x, path)
	default:
		fail("invalid_structure", path)
	}
	return rows
}

type apipostNode struct {
	raw        object
	path       string
	id         string
	parentID   string
	targetType string
	sortOrder  float64
	order      int
}

func (c *conversion) apipostTree(list []any, path string) []model.Item {
	return c.apipostTreeDepth(list, path, 0)
}

func (c *conversion) apipostTreeDepth(list []any, path string, startDepth int) []model.Item {
	nodes := make([]*apipostNode, 0, len(list))
	byID := make(map[string]*apipostNode, len(list))
	for i, raw := range list {
		p := index(path, i)
		m := obj(raw, p)
		tt := str(m, "target_type", p)
		if tt == "" {
			fail("invalid_structure", p+".target_type")
		}
		node := &apipostNode{
			raw:        m,
			path:       p,
			id:         str(m, "target_id", p),
			parentID:   str(m, "parent_id", p),
			targetType: tt,
			sortOrder:  apipostNumber(m["sort"], p+".sort"),
			order:      i,
		}
		nodes = append(nodes, node)
		if node.id != "" {
			byID[node.id] = node
		}
	}

	children := make(map[string][]*apipostNode)
	var roots []*apipostNode
	for _, node := range nodes {
		parent, ok := byID[node.parentID]
		if node.parentID != "" && node.parentID != "0" && ok && parent.targetType == "folder" && !apipostCreatesCycle(node, byID) {
			children[node.parentID] = append(children[node.parentID], node)
		} else {
			roots = append(roots, node)
		}
	}

	sortNodes := func(group []*apipostNode) {
		sort.SliceStable(group, func(i, j int) bool {
			if group[i].sortOrder != group[j].sortOrder {
				return group[i].sortOrder < group[j].sortOrder
			}
			return group[i].order < group[j].order
		})
	}

	var build func([]*apipostNode, int) []model.Item
	build = func(group []*apipostNode, depth int) []model.Item {
		sortNodes(group)
		items := make([]model.Item, 0, len(group))
		for _, node := range group {
			c.node(depth, node.path)
			switch node.targetType {
			case "folder":
				folderName := strings.TrimSpace(str(node.raw, "name", node.path))
				if folderName == "" {
					folderName = "Folder"
				}
				folder := model.Item{
					ID:   storage.NewID(),
					Type: model.ItemFolder,
					Name: folderName,
					Auth: model.Auth{Type: model.AuthInherit},
				}
				if reqVal, ok := node.raw["request"]; ok && reqVal != nil {
					reqObj := obj(reqVal, node.path+".request")
					if authVal, ok := reqObj["auth"]; ok && authVal != nil {
						folder.Auth = c.apipostAuth(authVal, model.AuthInherit, node.path+".request.auth")
					}
					if hasNonEmptyTasks(reqObj["pre_tasks"], node.path+".request.pre_tasks") {
						c.warn("scripts_omitted", node.path+".request.pre_tasks")
					}
					if hasNonEmptyTasks(reqObj["post_tasks"], node.path+".request.post_tasks") {
						c.warn("scripts_omitted", node.path+".request.post_tasks")
					}
					for _, sec := range []string{"header", "query", "body", "cookie"} {
						if sectionHasParams(reqObj[sec], node.path+".request."+sec) {
							c.warn("metadata_omitted", node.path+".request."+sec)
						}
					}
				}
				if nested, ok := node.raw["children"]; ok && nested != nil {
					folder.Items = append(folder.Items, c.apipostTreeDepth(arr(nested, node.path+".children"), node.path+".children", depth+1)...)
				}
				if kids := children[node.id]; len(kids) > 0 {
					folder.Items = append(folder.Items, build(kids, depth+1)...)
				}
				items = append(items, folder)
			case "api":
				req := c.apipostRequest(node.raw, node.path)
				items = append(items, model.Item{
					ID:      req.ID,
					Type:    model.ItemRequest,
					Name:    req.Name,
					Request: &req,
				})
			default:
				// Non-HTTP targets (docs, websocket, grpc, sql, etc.) are omitted with notice.
				c.warn("metadata_omitted", node.path)
			}
		}
		return items
	}

	return build(roots, startDepth)
}

func apipostCreatesCycle(node *apipostNode, byID map[string]*apipostNode) bool {
	seen := map[string]bool{node.id: true}
	cur := node.parentID
	for cur != "" && cur != "0" {
		if seen[cur] {
			return true
		}
		seen[cur] = true
		parent, ok := byID[cur]
		if !ok {
			return false
		}
		cur = parent.parentID
	}
	return false
}

func (c *conversion) apipostRequest(m object, path string) model.Request {
	r := model.NewRequest(storage.NewID())
	r.Auth.Type = model.AuthInherit

	method := strings.ToUpper(strings.TrimSpace(str(m, "method", path)))
	if method != "" {
		if !validMethod(method) {
			fail("invalid_structure", path+".method")
		}
		r.Method = model.Method(method)
	}

	rawURL := str(m, "url", path)
	c.dynamic(rawURL, path+".url")
	base, urlParams := splitURL(rawURL)
	r.URL = base

	reqName := strings.TrimSpace(str(m, "name", path))
	if reqName == "" {
		if r.URL != "" {
			reqName = string(r.Method) + " " + r.URL
		} else {
			reqName = string(r.Method)
		}
	}
	r.Name = reqName

	var queryFromSection []model.KV
	if reqVal, ok := m["request"]; ok && reqVal != nil {
		reqObj := obj(reqVal, path+".request")
		reqPath := path + ".request"

		if authVal, ok := reqObj["auth"]; ok && authVal != nil {
			r.Auth = c.apipostAuth(authVal, model.AuthInherit, reqPath+".auth")
		}
		if hVal, ok := reqObj["header"]; ok && hVal != nil {
			r.Headers = c.apipostParamSection(hVal, reqPath+".header")
		}
		if qVal, ok := reqObj["query"]; ok && qVal != nil {
			queryFromSection = c.apipostParamSection(qVal, reqPath+".query")
		}
		if restVal, ok := reqObj["restful"]; ok && restVal != nil {
			if rows := c.apipostParamSection(restVal, reqPath+".restful"); len(rows) > 0 {
				c.warn("path_variables_unresolved", reqPath+".restful")
			}
		}
		if ckVal, ok := reqObj["cookie"]; ok && ckVal != nil {
			if cookies := c.apipostParamSection(ckVal, reqPath+".cookie"); len(cookies) > 0 {
				var parts []string
				hasDisabled := false
				for _, ck := range cookies {
					if ck.Disabled {
						hasDisabled = true
						continue
					}
					if ck.Key != "" {
						parts = append(parts, ck.Key+"="+ck.Value)
					}
				}
				if len(parts) > 0 {
					hasCookieHeader := false
					for _, h := range r.Headers {
						if strings.EqualFold(h.Key, "Cookie") {
							hasCookieHeader = true
							break
						}
					}
					if !hasCookieHeader {
						r.Headers = append(r.Headers, model.KV{Key: "Cookie", Value: strings.Join(parts, "; ")})
					} else {
						c.warn("metadata_omitted", reqPath+".cookie")
					}
				}
				if hasDisabled {
					c.warn("metadata_omitted", reqPath+".cookie")
				}
			}
		}
		if bodyVal, ok := reqObj["body"]; ok && bodyVal != nil {
			r.Body = c.apipostBody(obj(bodyVal, reqPath+".body"), reqPath+".body")
		}
		if hasNonEmptyTasks(reqObj["pre_tasks"], reqPath+".pre_tasks") {
			c.warn("scripts_omitted", reqPath+".pre_tasks")
		}
		if hasNonEmptyTasks(reqObj["post_tasks"], reqPath+".post_tasks") {
			c.warn("scripts_omitted", reqPath+".post_tasks")
		}
	}

	if len(queryFromSection) > 0 {
		r.Params = queryFromSection
	} else {
		r.Params = urlParams
		c.row(len(r.Params), path+".url")
	}

	if respVal, ok := m["response"]; ok && respVal != nil {
		if apipostHasResponseExamples(respVal) {
			c.warn("examples_omitted", path+".response")
		}
	}

	c.checkRequest(&r, path)
	return r
}

func (c *conversion) apipostParamSection(v any, path string) []model.KV {
	m := obj(v, path)
	rawParams, ok := m["parameter"]
	if !ok || rawParams == nil {
		return nil
	}
	return c.apipostKVRows(arr(rawParams, path+".parameter"), path+".parameter")
}

func (c *conversion) apipostKVRows(list []any, path string) []model.KV {
	c.row(len(list), path)
	rows := make([]model.KV, 0, len(list))
	for i, raw := range list {
		p := index(path, i)
		pm := obj(raw, p)
		key := str(pm, "key", p)
		val := lexical(pm["value"])
		desc := str(pm, "description", p)
		if key == "" && val == "" && desc == "" {
			continue
		}
		row := model.KV{
			Key:         key,
			Value:       val,
			Description: desc,
			Disabled:    apipostDisabled(pm, p),
		}
		c.dynamic(row.Key, p+".key")
		c.dynamic(row.Value, p+".value")
		rows = append(rows, row)
	}
	return rows
}

func (c *conversion) apipostBody(m object, path string) model.Body {
	mode := strings.ToLower(strings.TrimSpace(str(m, "mode", path)))
	raw := str(m, "raw", path)

	switch mode {
	case "", "none":
		return model.Body{Mode: model.BodyNone}
	case "json":
		if strings.TrimSpace(raw) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(raw, path+".raw")
		return model.Body{Mode: model.BodyJSON, Text: raw}
	case "xml":
		if strings.TrimSpace(raw) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(raw, path+".raw")
		return model.Body{Mode: model.BodyRaw, Text: raw, ContentType: "application/xml"}
	case "html":
		if strings.TrimSpace(raw) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(raw, path+".raw")
		return model.Body{Mode: model.BodyRaw, Text: raw, ContentType: "text/html"}
	case "javascript":
		if strings.TrimSpace(raw) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(raw, path+".raw")
		return model.Body{Mode: model.BodyRaw, Text: raw, ContentType: "application/javascript"}
	case "plain", "text", "raw":
		if strings.TrimSpace(raw) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(raw, path+".raw")
		return model.Body{Mode: model.BodyRaw, Text: raw, ContentType: "text/plain"}
	case "urlencoded":
		var rows []model.KV
		if rawParams, ok := m["parameter"]; ok && rawParams != nil {
			rows = c.apipostKVRows(arr(rawParams, path+".parameter"), path+".parameter")
		}
		if len(rows) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		return model.Body{Mode: model.BodyURLEncoded, URLEncoded: rows}
	case "form-data":
		var fields []model.FormField
		if rawParams, ok := m["parameter"]; ok && rawParams != nil {
			list := arr(rawParams, path+".parameter")
			c.row(len(list), path+".parameter")
			for i, item := range list {
				p := index(path+".parameter", i)
				pm := obj(item, p)
				key := str(pm, "key", p)
				val := lexical(pm["value"])
				fileName := str(pm, "file_name", p)
				desc := str(pm, "description", p)
				contentType := str(pm, "content_type", p)
				isFile := strings.EqualFold(str(pm, "field_type", p), "file")
				if !isFile && key == "" && val == "" && desc == "" {
					continue
				}
				if isFile && val == "" {
					val = fileName
				}
				if desc != "" || contentType != "" {
					c.warn("form_metadata_omitted", p)
				}
				c.dynamic(key, p+".key")
				c.dynamic(val, p+".value")
				fields = append(fields, model.FormField{
					Key:      key,
					Value:    val,
					File:     isFile,
					Disabled: apipostDisabled(pm, p),
				})
			}
		}
		if len(fields) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		return model.Body{Mode: model.BodyFormData, Form: fields}
	case "binary":
		var filePath string
		if b, ok := m["binary"]; ok && b != nil {
			switch bv := b.(type) {
			case string:
				filePath = strings.TrimSpace(bv)
			case map[string]any:
				filePath = strings.TrimSpace(str(bv, "value", path+".binary"))
				if filePath == "" {
					filePath = strings.TrimSpace(str(bv, "file_name", path+".binary"))
				}
			default:
				fail("invalid_structure", path+".binary")
			}
		}
		if filePath == "" {
			return model.Body{Mode: model.BodyNone}
		}
		c.dynamic(filePath, path+".binary")
		return model.Body{Mode: model.BodyBinary, FilePath: filePath}
	default:
		fail("unsupported_body", path)
		return model.Body{}
	}
}

func (c *conversion) apipostAuth(v any, inherited model.AuthType, path string) model.Auth {
	if v == nil {
		return model.Auth{Type: inherited}
	}
	m, ok := v.(map[string]any)
	if !ok {
		fail("invalid_auth", path)
	}
	if len(m) == 0 {
		return model.Auth{Type: inherited}
	}
	t := strings.ToLower(strings.TrimSpace(str(m, "type", path)))
	switch t {
	case "", "inherit":
		return model.Auth{Type: inherited}
	case "noauth":
		return model.Auth{Type: model.AuthNone}
	case "bearer":
		sub := obj(m["bearer"], path+".bearer")
		token := str(sub, "key", path+".bearer")
		if token == "" {
			token = str(sub, "token", path+".bearer")
		}
		c.dynamic(token, path+".bearer")
		return model.Auth{Type: model.AuthBearer, Token: token}
	case "basic":
		sub := obj(m["basic"], path+".basic")
		username := str(sub, "username", path+".basic")
		password := str(sub, "password", path+".basic")
		c.dynamic(username, path+".basic")
		c.dynamic(password, path+".basic")
		return model.Auth{Type: model.AuthBasic, Username: username, Password: password}
	case "kv", "apikey":
		rawSub := m["kv"]
		subPath := path + ".kv"
		if rawSub == nil && m["apikey"] != nil {
			rawSub = m["apikey"]
			subPath = path + ".apikey"
		}
		sub := obj(rawSub, subPath)
		key := str(sub, "key", subPath)
		val := str(sub, "value", subPath)
		in := model.APIKeyIn(strings.ToLower(strings.TrimSpace(str(sub, "in", subPath))))
		if in == "" {
			in = model.APIKeyInHeader
		}
		if in != model.APIKeyInHeader && in != model.APIKeyInQuery {
			fail("invalid_auth", subPath)
		}
		c.dynamic(key, subPath)
		c.dynamic(val, subPath)
		return model.Auth{Type: model.AuthAPIKey, Key: key, Value: val, In: in}
	default:
		fail("unsupported_auth", path)
		return model.Auth{}
	}
}

func apipostDisabled(m object, path string) bool {
	v, ok := m["is_checked"]
	if !ok || v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return !x
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			fail("invalid_structure", path+".is_checked")
		}
		return n <= 0
	default:
		fail("invalid_structure", path+".is_checked")
		return false
	}
}

func apipostNumber(v any, path string) float64 {
	if v == nil {
		return 0
	}
	n, ok := v.(json.Number)
	if !ok {
		fail("invalid_structure", path)
	}
	f, err := n.Float64()
	if err != nil {
		fail("invalid_structure", path)
	}
	return f
}

func hasNonEmptyTasks(v any, path string) bool {
	if v == nil {
		return false
	}
	list := arr(v, path)
	for _, raw := range list {
		if m, ok := raw.(map[string]any); ok {
			if data, ok := m["data"].(string); ok && strings.TrimSpace(data) != "" {
				return true
			}
			if t, ok := m["type"].(string); ok && t != "" && t != "customScript" {
				return true
			}
		} else if nonempty(raw) {
			return true
		}
	}
	return false
}

func apipostHasResponseExamples(v any) bool {
	respObj, ok := v.(map[string]any)
	if !ok {
		return false
	}
	examples, ok := respObj["example"].([]any)
	if !ok {
		return false
	}
	for _, raw := range examples {
		em, ok := raw.(map[string]any)
		if !ok {
			if nonempty(raw) {
				return true
			}
			continue
		}
		if s, ok := em["raw"].(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
		if nonempty(em["raw_parameter"]) || nonempty(em["headers"]) {
			return true
		}
	}
	return false
}

func sectionHasParams(v any, path string) bool {
	if v == nil {
		return false
	}
	m := obj(v, path)
	rawParams, ok := m["parameter"]
	if !ok || rawParams == nil {
		return false
	}
	for _, raw := range arr(rawParams, path+".parameter") {
		if pm, ok := raw.(map[string]any); ok {
			if str(pm, "key", path) != "" || lexical(pm["value"]) != "" {
				return true
			}
		}
	}
	return false
}
