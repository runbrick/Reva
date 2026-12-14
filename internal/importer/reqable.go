package importer

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

func isReqableCollection(m object) bool {
	if infoStr, ok := m["info"].(string); ok && strings.Contains(strings.ToLower(infoStr), "reqable") {
		if _, hasItems := m["items"]; hasItems {
			return true
		}
		if typ, _ := m["type"].(string); strings.EqualFold(typ, "collection") {
			return true
		}
	}
	if typ, ok := m["type"].(string); ok && strings.EqualFold(typ, "collection") {
		if _, hasProps := m["properties"].(map[string]any); hasProps {
			if _, hasItems := m["items"]; hasItems {
				return true
			}
		}
	}
	return false
}

// convertReqableVars converts Reqable's <<variable>> placeholders to Reva's
// {{variable}} syntax while leaving XML tags and bit-shift expressions intact.
func convertReqableVars(s string) string {
	if !strings.Contains(s, "<<") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		rel := strings.Index(s[i:], "<<")
		if rel < 0 {
			b.WriteString(s[i:])
			break
		}
		start := i + rel
		endRel := strings.Index(s[start+2:], ">>")
		if endRel < 0 {
			b.WriteString(s[i:])
			break
		}
		end := start + 2 + endRel
		if inner := strings.LastIndex(s[start+2:end], "<<"); inner >= 0 {
			start += 2 + inner
		}
		name := s[start+2 : end]
		if isReqableVarName(name) {
			b.WriteString(s[i:start])
			b.WriteString("{{")
			b.WriteString(name)
			b.WriteString("}}")
			i = end + 2
		} else {
			b.WriteString(s[i : start+1])
			i = start + 1
		}
	}
	return b.String()
}

func isReqableVarName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '$' || r == ':' {
			continue
		}
		return false
	}
	return true
}

func (c *conversion) reqable(m object) *model.Collection {
	if typ := strings.TrimSpace(str(m, "type", "$")); typ != "" && !strings.EqualFold(typ, "collection") {
		fail("unsupported_format", "$.type")
	}

	col := &model.Collection{
		Version: model.SchemaVersion,
		ID:      storage.NewID(),
		Auth:    model.Auth{Type: model.AuthNone},
	}

	var colName string
	if propsVal, ok := m["properties"]; ok && propsVal != nil {
		props := obj(propsVal, "$.properties")
		colName = strings.TrimSpace(str(props, "name", "$.properties"))
		c.reqableApplyContainerProps(props, &col.Auth, model.AuthNone, "$.properties")
	}
	if colName == "" {
		colName = strings.TrimSpace(str(m, "name", "$"))
	}
	if colName == "" {
		fail("invalid_structure", "$.properties.name")
	}
	col.Name = colName

	if authVal, ok := m["authorization"]; ok && authVal != nil && col.Auth.Type == model.AuthNone {
		col.Auth = c.reqableAuth(authVal, model.AuthNone, "$.authorization")
	}
	c.reqableCheckScript(m["script"], "$.script")
	c.reqableCheckDocumentation(m["documentation"], "$.documentation")

	rawItems, ok := m["items"]
	if !ok || rawItems == nil {
		fail("invalid_structure", "$.items")
	}
	col.Items = c.reqableItems(arr(rawItems, "$.items"), 0, "$.items")
	return col
}

func (c *conversion) reqableApplyContainerProps(props object, authDest *model.Auth, inherited model.AuthType, path string) {
	if authVal, ok := props["authorization"]; ok && authVal != nil {
		*authDest = c.reqableAuth(authVal, inherited, path+".authorization")
	}
	if qVal, ok := props["query"]; ok && qVal != nil {
		if rows := c.reqableKVRows(arr(qVal, path+".query"), path+".query", false); len(rows) > 0 {
			c.warn("metadata_omitted", path+".query")
		}
	}
	if hVal, ok := props["headers"]; ok && hVal != nil {
		if rows := c.reqableKVRows(arr(hVal, path+".headers"), path+".headers", true); len(rows) > 0 {
			c.warn("metadata_omitted", path+".headers")
		}
	}
	c.reqableCheckScript(props["script"], path+".script")
	c.reqableCheckDocumentation(props["documentation"], path+".documentation")
}

func (c *conversion) reqableItems(list []any, depth int, path string) []model.Item {
	items := make([]model.Item, 0, len(list))
	for i, raw := range list {
		p := index(path, i)
		c.node(depth, p)
		m := obj(raw, p)
		itemType := strings.ToLower(strings.TrimSpace(str(m, "type", p)))
		if itemType == "" {
			if _, hasItems := m["items"]; hasItems {
				itemType = "folder"
			} else if _, hasURL := m["url"]; hasURL {
				itemType = "api"
			} else if _, hasMethod := m["method"]; hasMethod {
				itemType = "api"
			} else {
				fail("invalid_structure", p+".type")
			}
		}
		switch itemType {
		case "folder", "directory", "group":
			folder := model.Item{
				ID:   storage.NewID(),
				Type: model.ItemFolder,
				Auth: model.Auth{Type: model.AuthInherit},
			}
			folderName := strings.TrimSpace(str(m, "name", p))
			if propsVal, ok := m["properties"]; ok && propsVal != nil {
				props := obj(propsVal, p+".properties")
				if folderName == "" {
					folderName = strings.TrimSpace(str(props, "name", p+".properties"))
				}
				c.reqableApplyContainerProps(props, &folder.Auth, model.AuthInherit, p+".properties")
			}
			if folderName == "" {
				folderName = "Folder"
			}
			folder.Name = folderName
			if authVal, ok := m["authorization"]; ok && authVal != nil {
				folder.Auth = c.reqableAuth(authVal, model.AuthInherit, p+".authorization")
			}
			if qVal, ok := m["query"]; ok && qVal != nil {
				if rows := c.reqableKVRows(arr(qVal, p+".query"), p+".query", false); len(rows) > 0 {
					c.warn("metadata_omitted", p+".query")
				}
			}
			if hVal, ok := m["headers"]; ok && hVal != nil {
				if rows := c.reqableKVRows(arr(hVal, p+".headers"), p+".headers", true); len(rows) > 0 {
					c.warn("metadata_omitted", p+".headers")
				}
			}
			c.reqableCheckScript(m["script"], p+".script")
			c.reqableCheckDocumentation(m["documentation"], p+".documentation")
			if nested, ok := m["items"]; ok && nested != nil {
				folder.Items = c.reqableItems(arr(nested, p+".items"), depth+1, p+".items")
			}
			items = append(items, folder)
		case "api", "http", "request":
			req := c.reqableRequest(m, p)
			items = append(items, model.Item{
				ID:      req.ID,
				Type:    model.ItemRequest,
				Name:    req.Name,
				Request: &req,
			})
		default:
			c.warn("metadata_omitted", p)
		}
	}
	return items
}

func (c *conversion) reqableRequest(m object, path string) model.Request {
	r := model.NewRequest(storage.NewID())
	r.Auth.Type = model.AuthInherit

	method := strings.ToUpper(strings.TrimSpace(str(m, "method", path)))
	if method != "" {
		if !validMethod(method) {
			fail("invalid_structure", path+".method")
		}
		r.Method = model.Method(method)
	}

	if urlVal, ok := m["url"]; ok && urlVal != nil {
		r.URL, r.Params = c.reqableURL(urlVal, path+".url")
	}

	reqName := strings.TrimSpace(str(m, "name", path))
	if reqName == "" {
		if r.URL != "" {
			reqName = string(r.Method) + " " + r.URL
		} else {
			reqName = string(r.Method)
		}
	}
	r.Name = reqName

	if hVal, ok := m["headers"]; ok && hVal != nil {
		r.Headers = c.reqableKVRows(arr(hVal, path+".headers"), path+".headers", true)
	}
	if bodyVal, ok := m["body"]; ok && bodyVal != nil {
		r.Body = c.reqableBody(obj(bodyVal, path+".body"), path+".body")
	}
	if authVal, ok := m["authorization"]; ok && authVal != nil {
		r.Auth = c.reqableAuth(authVal, model.AuthInherit, path+".authorization")
	}
	if setVal, ok := m["settings"]; ok && setVal != nil {
		c.reqableSettings(obj(setVal, path+".settings"), path+".settings", &r.Options)
	}
	c.reqableCheckScript(m["script"], path+".script")
	c.reqableCheckDocumentation(m["documentation"], path+".documentation")

	c.checkRequest(&r, path)
	return r
}

func (c *conversion) reqableURL(v any, path string) (string, []model.KV) {
	if s, ok := v.(string); ok {
		converted := convertReqableVars(s)
		c.dynamic(converted, path)
		base, params := splitURL(converted)
		c.row(len(params), path)
		return base, params
	}
	u := obj(v, path)
	rawBase := str(u, "base", path)
	if rawBase == "" {
		rawBase = str(u, "raw", path)
	}
	convertedBase := convertReqableVars(rawBase)
	c.dynamic(convertedBase, path+".base")
	base, urlParams := splitURL(convertedBase)

	var params []model.KV
	if qVal, ok := u["query"]; ok && qVal != nil {
		params = c.reqableKVRows(arr(qVal, path+".query"), path+".query", false)
	} else {
		params = urlParams
		c.row(len(params), path+".query")
	}

	for _, pk := range []string{"path", "paths", "variables"} {
		if pv, ok := u[pk]; ok && pv != nil {
			if list, ok := pv.([]any); ok && len(list) > 0 {
				c.warn("path_variables_unresolved", path+"."+pk)
			}
		}
	}
	return base, params
}

func (c *conversion) reqableKVRows(list []any, path string, skipInternal bool) []model.KV {
	c.row(len(list), path)
	rows := make([]model.KV, 0, len(list))
	for i, raw := range list {
		p := index(path, i)
		rm := obj(raw, p)
		if skipInternal && boolean(rm, "internal", p) {
			continue
		}
		key := convertReqableVars(str(rm, "key", p))
		val := convertReqableVars(lexical(rm["value"]))
		desc := str(rm, "description", p)
		if desc == "" {
			desc = str(rm, "comment", p)
		}
		if key == "" && val == "" && desc == "" {
			continue
		}
		row := model.KV{
			Key:         key,
			Value:       val,
			Description: desc,
			Disabled:    reqableDisabled(rm, p),
		}
		c.dynamic(row.Key, p+".key")
		c.dynamic(row.Value, p+".value")
		rows = append(rows, row)
	}
	return rows
}

func reqableDisabled(m object, path string) bool {
	hasDisabled := false
	disabled := false
	if v, ok := m["disabled"]; ok && v != nil {
		b, ok := v.(bool)
		if !ok {
			fail("invalid_structure", path+".disabled")
		}
		hasDisabled, disabled = true, b
	}
	for _, key := range []string{"isEnabled", "enabled"} {
		if v, ok := m[key]; ok && v != nil {
			b, ok := v.(bool)
			if !ok {
				fail("invalid_structure", path+"."+key)
			}
			if hasDisabled && disabled == b {
				fail("invalid_structure", path)
			}
			disabled = !b
			hasDisabled = true
		}
	}
	return disabled
}

func (c *conversion) reqableBody(m object, path string) model.Body {
	mode := strings.ToLower(strings.TrimSpace(str(m, "mode", path)))
	switch mode {
	case "", "none":
		return model.Body{Mode: model.BodyNone}
	case "text", "raw", "plain", "json", "xml", "html", "javascript":
		content := reqableBodyText(m, path)
		if strings.TrimSpace(content) == "" {
			return model.Body{Mode: model.BodyNone}
		}
		content = convertReqableVars(content)
		c.dynamic(content, path)
		ct := strings.ToLower(strings.TrimSpace(reqableBodyContentType(m, path)))
		switch {
		case mode == "json" || ct == "json" || ct == "application/json":
			return model.Body{Mode: model.BodyJSON, Text: content}
		case mode == "xml" || ct == "xml" || ct == "application/xml" || ct == "text/xml":
			return model.Body{Mode: model.BodyRaw, Text: content, ContentType: "application/xml"}
		case mode == "html" || ct == "html" || ct == "text/html":
			return model.Body{Mode: model.BodyRaw, Text: content, ContentType: "text/html"}
		case mode == "javascript" || ct == "javascript" || ct == "application/javascript":
			return model.Body{Mode: model.BodyRaw, Text: content, ContentType: "application/javascript"}
		default:
			rawCT := strings.TrimSpace(reqableBodyContentType(m, path))
			if rawCT == "" || strings.EqualFold(rawCT, "plain") || strings.EqualFold(rawCT, "text") {
				rawCT = "text/plain"
			}
			return model.Body{Mode: model.BodyRaw, Text: content, ContentType: rawCT}
		}
	case "form", "urlencoded", "x-www-form-urlencoded":
		list, listPath := reqableBodyArray(m, path, "payload", "urlencoded", "form", "params", "items")
		if len(list) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		rows := c.reqableKVRows(list, listPath, false)
		if len(rows) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		return model.Body{Mode: model.BodyURLEncoded, URLEncoded: rows}
	case "multipart", "form-data", "formdata":
		list, listPath := reqableBodyArray(m, path, "payload", "multipart", "formdata", "form", "params", "items")
		if len(list) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		c.row(len(list), listPath)
		fields := make([]model.FormField, 0, len(list))
		for i, item := range list {
			p := index(listPath, i)
			fm := obj(item, p)
			key := convertReqableVars(str(fm, "key", p))
			isFile := strings.EqualFold(str(fm, "type", p), "file") || boolean(fm, "isFile", p)
			val := lexical(fm["value"])
			if isFile && val == "" {
				for _, fk := range []string{"path", "src", "filePath", "fileName"} {
					if candidate := str(fm, fk, p); candidate != "" {
						val = candidate
						break
					}
				}
			}
			val = convertReqableVars(val)
			desc := str(fm, "description", p)
			if desc == "" {
				desc = str(fm, "comment", p)
			}
			contentType := str(fm, "contentType", p)
			if contentType == "" {
				contentType = str(fm, "content_type", p)
			}
			if !isFile && key == "" && val == "" && desc == "" {
				continue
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
				Disabled: reqableDisabled(fm, p),
			})
		}
		if len(fields) == 0 {
			return model.Body{Mode: model.BodyNone}
		}
		return model.Body{Mode: model.BodyFormData, Form: fields}
	case "binary", "file":
		filePath := reqableBodyFilePath(m, path)
		if filePath == "" {
			return model.Body{Mode: model.BodyNone}
		}
		filePath = convertReqableVars(filePath)
		c.dynamic(filePath, path)
		return model.Body{Mode: model.BodyBinary, FilePath: filePath}
	default:
		fail("unsupported_body", path)
		return model.Body{}
	}
}

func reqableBodyText(m object, path string) string {
	for _, k := range []string{"payload", "text", "raw", "content"} {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		if s, ok := v.(string); ok {
			return s
		}
		if sub, ok := v.(map[string]any); ok {
			for _, sk := range []string{"text", "raw", "content", "value"} {
				if sv, ok := sub[sk]; ok && sv != nil {
					return text(sv, path+"."+k+"."+sk)
				}
			}
		}
		fail("invalid_structure", path+"."+k)
	}
	return ""
}

func reqableBodyContentType(m object, path string) string {
	for _, k := range []string{"contentType", "type", "language"} {
		if v, ok := m[k]; ok && v != nil {
			return text(v, path+"."+k)
		}
	}
	if sub, ok := m["payload"].(map[string]any); ok {
		for _, k := range []string{"contentType", "type", "language"} {
			if v, ok := sub[k]; ok && v != nil {
				return text(v, path+".payload."+k)
			}
		}
	}
	return ""
}

func reqableBodyArray(m object, path string, keys ...string) ([]any, string) {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		return arr(v, path+"."+k), path + "." + k
	}
	return nil, path
}

func reqableBodyFilePath(m object, path string) string {
	for _, k := range []string{"payload", "file", "filePath", "path", "src"} {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x)
		case map[string]any:
			for _, sk := range []string{"path", "src", "filePath", "value", "fileName"} {
				if sv, ok := x[sk]; ok && sv != nil {
					return strings.TrimSpace(text(sv, path+"."+k+"."+sk))
				}
			}
			return ""
		default:
			fail("invalid_structure", path+"."+k)
		}
	}
	return ""
}

func (c *conversion) reqableAuth(v any, inherited model.AuthType, path string) model.Auth {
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
	mode := strings.ToLower(strings.TrimSpace(str(m, "mode", path)))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(str(m, "type", path)))
	}
	switch mode {
	case "", "inherit":
		return model.Auth{Type: inherited}
	case "none", "noauth":
		return model.Auth{Type: model.AuthNone}
	case "bearer", "bearer_token", "bearertoken":
		sub, subPath := reqableAuthSection(m, path, "bearer", "payload")
		token := str(sub, "token", subPath)
		if token == "" {
			token = str(sub, "value", subPath)
		}
		if token == "" {
			token = str(sub, "key", subPath)
		}
		token = convertReqableVars(token)
		c.dynamic(token, subPath)
		return model.Auth{Type: model.AuthBearer, Token: token}
	case "basic", "basic_auth", "basicauth":
		sub, subPath := reqableAuthSection(m, path, "basic", "payload")
		username := convertReqableVars(str(sub, "username", subPath))
		password := convertReqableVars(str(sub, "password", subPath))
		c.dynamic(username, subPath)
		c.dynamic(password, subPath)
		return model.Auth{Type: model.AuthBasic, Username: username, Password: password}
	case "apikey", "api_key", "api-key":
		sub, subPath := reqableAuthSection(m, path, "apikey", "apiKey", "payload")
		key := convertReqableVars(str(sub, "key", subPath))
		val := convertReqableVars(str(sub, "value", subPath))
		inRaw := strings.ToLower(strings.TrimSpace(str(sub, "in", subPath)))
		if inRaw == "" {
			inRaw = strings.ToLower(strings.TrimSpace(str(sub, "addTo", subPath)))
		}
		if inRaw == "" {
			inRaw = strings.ToLower(strings.TrimSpace(str(sub, "location", subPath)))
		}
		var in model.APIKeyIn
		switch inRaw {
		case "", "header", "headers":
			in = model.APIKeyInHeader
		case "query", "params", "queryparams", "query_params":
			in = model.APIKeyInQuery
		default:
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

func reqableAuthSection(m object, path string, nestedKeys ...string) (object, string) {
	for _, k := range nestedKeys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		sub, ok := v.(map[string]any)
		if !ok {
			fail("invalid_auth", path+"."+k)
		}
		return sub, path + "." + k
	}
	return m, path
}

func (c *conversion) reqableSettings(m object, path string, opts *model.RequestOptions) {
	if v, ok := m["sslVerify"]; ok && v != nil {
		b, ok := v.(bool)
		if !ok {
			fail("invalid_structure", path+".sslVerify")
		}
		if !b {
			opts.VerifyTLS = model.ToggleOff
		}
	}
	if v, ok := m["maxRedirect"]; ok && v != nil {
		n, ok := v.(json.Number)
		if !ok {
			fail("invalid_structure", path+".maxRedirect")
		}
		maxRedir, err := n.Int64()
		if err != nil {
			fail("invalid_structure", path+".maxRedirect")
		}
		if maxRedir == 0 {
			opts.FollowRedirects = model.ToggleOff
		}
	}
	if v, ok := m["proxy"]; ok && v != nil {
		pm := obj(v, path+".proxy")
		ptype := strings.ToLower(strings.TrimSpace(str(pm, "type", path+".proxy")))
		pval := strings.TrimSpace(str(pm, "value", path+".proxy"))
		switch ptype {
		case "", "unset", "system":
		case "direct", "none":
			opts.ProxyURL = "direct"
		default:
			if pval != "" {
				opts.ProxyURL = pval
			}
		}
	}
}

func (c *conversion) reqableCheckScript(v any, path string) {
	if v == nil {
		return
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			c.warn("scripts_omitted", path)
		}
	case map[string]any:
		enabled := true
		if ev, ok := x["isEnabled"]; ok && ev != nil {
			b, ok := ev.(bool)
			if !ok {
				fail("invalid_structure", path+".isEnabled")
			}
			enabled = b
		} else if ev, ok := x["enabled"]; ok && ev != nil {
			b, ok := ev.(bool)
			if !ok {
				fail("invalid_structure", path+".enabled")
			}
			enabled = b
		}
		if !enabled {
			return
		}
		code := strings.TrimSpace(str(x, "script", path))
		if code == "" {
			code = strings.TrimSpace(str(x, "code", path))
		}
		if code != "" {
			c.warn("scripts_omitted", path)
		}
	default:
		fail("invalid_structure", path)
	}
}

func (c *conversion) reqableCheckDocumentation(v any, path string) {
	if v == nil {
		return
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			c.warn("metadata_omitted", path)
		}
	case map[string]any:
		if strings.TrimSpace(str(x, "content", path)) != "" {
			c.warn("metadata_omitted", path)
		}
	default:
		fail("invalid_structure", path)
	}
}
