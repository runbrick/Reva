package gui

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/runbrick/reva/internal/auth"
	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
)

type requestPreviewLine struct {
	text, variable string
}

type requestPreviewSection struct {
	label string
	lines []requestPreviewLine
}

func previewSection(label string, values ...string) requestPreviewSection {
	s := requestPreviewSection{label: label}
	for _, value := range values {
		s.lines = append(s.lines, requestPreviewLine{text: value})
	}
	return s
}

func (a *App) requestPreviewSummary(t *Tab, labels i18n.RequestPreview) []requestPreviewSection {
	req := &t.Request
	col, _ := a.tabCollection(t)
	env, active := a.activeScopedEnvironment(col)
	envName := a.S.Env.NoEnvironment
	if active {
		envName = a.varEnvironmentLabel(env)
	}
	globals := a.globalVariables()
	resolver := vars.NewPreviewResolver(a.VarsFor(t))
	raw := req.URL
	module, joined := labels.Direct, true
	if execution.IsModulePath(raw) {
		module = a.moduleName(col, col.RequestModule(*req))
		prefix := execution.ModulePrefix(a.Svc.Settings.Get(), col, *req, env.env.ID)
		full, err := execution.JoinModuleURL(prefix, raw)
		if err == nil {
			raw = full
		} else {
			joined = false
		}
	}
	expanded := resolver.Expand(raw)
	target, host := labels.UnknownTarget, (*url.URL)(nil)
	var query []string
	if joined && expanded.Ready {
		host, target, query = previewTarget(expanded)
		if host == nil {
			target = labels.UnknownTarget
		}
	}
	if !expanded.Ready {
		// Draft parameter names can still be shown when the target is
		// unresolved. Hide token contents before looking for URL delimiters.
		var template strings.Builder
		start := 0
		for _, token := range parseVarTokens(raw, nil) {
			template.WriteString(raw[start:token.Start])
			template.WriteString("{}")
			start = token.End
		}
		template.WriteString(raw[start:])
		_, draftQuery, _ := requestURLParts(template.String())
		query = previewQueryNames(draftQuery, 0, nil)
	}

	cfg, source, authErr := a.effectiveAuth(t)
	for _, row := range req.Params {
		if !row.Disabled {
			resolver.Inspect(row.Key)
			resolver.Inspect(row.Value)
			if previewName(row.Key) {
				query = appendUniquePreviewName(query, row.Key)
			}
		}
	}
	if cfg.Type == model.AuthAPIKey && cfg.In == model.APIKeyInQuery && previewName(cfg.Key) {
		query = appendUniquePreviewName(query, cfg.Key)
	}
	authText := a.requestPreviewAuth(req, cfg, source, authErr, host, resolver, labels)
	inspectPreviewBody(req.Body, resolver)

	missing := previewSection(labels.Missing)
	sources := previewSection(labels.Variables)
	status := previewSection(labels.Status)
	var sendTime bool
	if strings.TrimSpace(req.PreScript) != "" {
		status.lines = append(status.lines, requestPreviewLine{text: labels.Script})
	} else if saved, ok := a.Svc.Collections.Get(t.CollectionID); ok && strings.TrimSpace(saved.PreScript) != "" {
		status.lines = append(status.lines, requestPreviewLine{text: labels.Script})
	}
	for _, ref := range resolver.References {
		name := labels.Hidden
		if previewName(ref.Name) {
			name = "{{" + ref.Name + "}}"
		}
		switch ref.Kind {
		case vars.PreviewMissing:
			missing.lines = append(missing.lines, requestPreviewLine{text: name, variable: ref.Name})
		case vars.PreviewStatic:
			if info, ok := a.staticVarInfo(col, env, globals, ref.Name); ok {
				sources.lines = append(sources.lines, requestPreviewLine{text: name + " · " + info.Scope})
			}
		case vars.PreviewDynamic:
			sendTime = true
			sources.lines = append(sources.lines, requestPreviewLine{text: name + " · " + labels.Dynamic})
		case vars.PreviewCycle:
			status.lines = append(status.lines, requestPreviewLine{text: name + " · " + labels.Cycle})
		case vars.PreviewLimit:
			status.lines = append(status.lines, requestPreviewLine{text: name + " · " + labels.Limit})
		}
	}
	if sendTime {
		status.lines = append(status.lines, requestPreviewLine{text: labels.Dynamic})
	}
	if len(status.lines) == 0 && len(missing.lines) == 0 && host != nil {
		status.lines = append(status.lines, requestPreviewLine{text: labels.Static})
	}
	if len(missing.lines) == 0 {
		missing = previewSection(labels.Missing, labels.None)
	}
	out := []requestPreviewSection{
		previewSection(labels.Environment, envName),
		previewSection(labels.Module, module),
		previewSection(labels.Target, target),
	}
	if len(query) > 0 {
		out = append(out, previewSection(labels.Query, strings.Join(query, ", ")))
	}
	out = append(out, previewSection(labels.Authentication, authText), missing)
	if len(sources.lines) > 0 {
		out = append(out, sources)
	}
	if len(status.lines) > 0 {
		out = append(out, status)
	}
	return out
}

func previewName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, ch := range s {
		if !(unicode.IsLetter(ch) || unicode.IsDigit(ch) || strings.ContainsRune("_.-$", ch)) {
			return false
		}
	}
	return true
}

func appendUniquePreviewName(names []string, name string) []string {
	for _, old := range names {
		if name == old {
			return names
		}
	}
	return append(names, name)
}

// Only the parsed authority and literal route components are displayable.
// Substitutions can introduce URL delimiters, so check provenance against the
// final URL's byte positions even when a variable provided the entire URL.
func previewTarget(expanded vars.PreviewExpansion) (*url.URL, string, []string) {
	raw := expanded.Text
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
		for i := range expanded.Spans {
			expanded.Spans[i].Start += len("http://")
			expanded.Spans[i].End += len("http://")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.ContainsAny(u.Host, "{}") {
		return nil, "", nil
	}
	var target strings.Builder
	target.WriteString(u.Scheme + "://" + u.Host)
	pos := strings.Index(raw, "://") + 3
	if end := strings.IndexAny(raw[pos:], "/?#"); end >= 0 {
		pos += end
	} else {
		pos = len(raw)
	}
	path, query, _ := requestURLParts(raw[pos:])
	tainted := func(start, end int) bool {
		for _, span := range expanded.Spans {
			if span.Start < end && start < span.End {
				return true
			}
		}
		return false
	}
	for i, segment := range strings.Split(path, "/") {
		if i > 0 {
			target.WriteByte('/')
		}
		if segment != "" && (!previewName(segment) || tainted(pos, pos+len(segment))) {
			target.WriteString("…")
		} else {
			target.WriteString(segment)
		}
		pos += len(segment) + 1
	}
	return u, target.String(), previewQueryNames(query, pos, tainted)
}

func previewQueryNames(query string, pos int, tainted func(int, int) bool) []string {
	var names []string
	for pair := range strings.SplitSeq(query, "&") {
		key, _, assignment := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(key)
		if assignment && err == nil && previewName(name) && (tainted == nil || !tainted(pos, pos+len(key))) {
			names = appendUniquePreviewName(names, name)
		}
		pos += len(pair) + 1
	}
	return names
}

func (a *App) requestPreviewAuth(req *model.Request, cfg model.Auth, source auth.Source, authErr error, target *url.URL, resolver *vars.PreviewResolver, labels i18n.RequestPreview) string {
	header := ""
	switch cfg.Type {
	case model.AuthBearer:
		header = "Authorization"
		resolver.Inspect(cfg.Token)
	case model.AuthBasic:
		header = "Authorization"
		resolver.Inspect(cfg.Username)
		resolver.Inspect(cfg.Password)
	case model.AuthAPIKey:
		key := resolver.Expand(cfg.Key)
		if cfg.In != model.APIKeyInQuery && key.Ready {
			header = key.Text
		}
		resolver.Inspect(cfg.Value)
	}
	manual, pending := "", false
	for _, row := range req.Headers {
		if row.Disabled {
			continue
		}
		key := resolver.Expand(row.Key)
		resolver.Inspect(row.Value)
		switch {
		case !key.Ready:
			pending = true
		case strings.EqualFold(key.Text, "Authorization"):
			manual = "Authorization"
		case manual == "" && header != "" && strings.EqualFold(key.Text, header):
			// API key names may themselves be variable values.
			manual = a.requestAuthTypeLabel(model.AuthAPIKey)
		}
	}
	switch {
	case authErr != nil:
		return labels.MissingAuth
	case manual != "":
		return fmt.Sprintf(labels.ManualAuth, manual)
	case pending:
		return labels.Dynamic
	case target != nil && target.User != nil && !strings.EqualFold(header, "Authorization") && cfg.Type == model.AuthNone:
		return labels.URLAuth
	}
	scheme := a.requestAuthTypeLabel(cfg.Type)
	switch source.Kind {
	case auth.SourceFolder:
		return fmt.Sprintf(a.S.Request.AuthFromFolder, scheme, source.Name)
	case auth.SourceCollection:
		return fmt.Sprintf(a.S.Request.AuthFromCollection, scheme, source.Name)
	default:
		return fmt.Sprintf(labels.OwnAuth, scheme)
	}
}

func inspectPreviewBody(body model.Body, resolver *vars.PreviewResolver) {
	switch body.Mode {
	case model.BodyRaw:
		resolver.Inspect(body.ContentType)
		resolver.Inspect(body.Text)
	case model.BodyJSON:
		resolver.Inspect(body.Text)
	case model.BodyBinary:
		resolver.Inspect(body.FilePath)
	case model.BodyFormData:
		for _, row := range body.Form {
			if !row.Disabled {
				resolver.Inspect(row.Key)
				resolver.Inspect(row.Value)
			}
		}
	case model.BodyURLEncoded:
		for _, row := range body.URLEncoded {
			if !row.Disabled {
				resolver.Inspect(row.Key)
				resolver.Inspect(row.Value)
			}
		}
	}
}
