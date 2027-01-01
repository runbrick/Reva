// Package execution runs one request without GUI or persistence dependencies.
package execution

import (
	"context"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/auth"
	"github.com/runbrick/reva/internal/cookies"
	"github.com/runbrick/reva/internal/jsonc"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/script"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/vars"
)

// Input is a single send's scope. Variables are already ordered by precedence
// (global followed by collection followed by environment, for example). Collection supplies
// inherited auth and collection-level scripts; Request.ID must identify an actual item in that tree.
type Input struct {
	EnvironmentID string
	// URLScope supplies workspace routing for unsaved requests without inheriting scripts or auth.
	URLScope *model.Collection
	// RunnerBaseSize marks the collection + environment prefix before row data and captures.
	RunnerBaseSize *int
	Request        model.Request
	Collection     model.Collection
	Variables      []model.KV
	IterationData  []model.KV
	Iteration      int
	IterationCount int
	CookieJar      *cookies.Store
	ModuleDir      string
	Settings       model.Settings
}

// Plan owns an immutable snapshot with resolved, unexpanded authentication and
// transport options. New must be called before the caller changes its input.
// A plan may be run more than once, including concurrently.
type Plan struct {
	prefix                string
	collectionVars        []model.KV
	runnerBase            int
	request               model.Request
	collectionPreScripts  []model.Script
	collectionTestScripts []model.Script
	values                []model.KV
	iterationData         []model.KV
	iteration             int
	iterationCount        int
	cookieJar             *cookies.Store
	moduleDir             string
	settings              model.Settings
	history               model.Request
}

// New clones the input, resolves inherited authentication by Request.ID, and
// resolves transport options. It never runs scripts, expands values, or sends.
// Missing inheritance context is the only construction failure.
func New(in Input) (*Plan, error) {
	req := in.Request.Clone()
	cfg, _, err := auth.Resolve(in.Collection, req.ID, req.Auth)
	if err != nil {
		return nil, err
	}
	history := req.Clone()
	history.Auth = cfg
	req.Auth = cfg
	req.Options = req.Options.Resolve(in.Settings)
	scope := in.Collection
	if in.URLScope != nil {
		scope = *in.URLScope
	}
	base := -1
	if in.RunnerBaseSize != nil {
		base = *in.RunnerBaseSize
	}
	return &Plan{
		collectionVars:        slices.Clone(scope.Variables),
		runnerBase:            base,
		prefix:                ModulePrefix(in.Settings, scope, req, in.EnvironmentID),
		request:               req,
		collectionPreScripts:  in.Collection.PreScriptList(),
		collectionTestScripts: in.Collection.TestScriptList(),
		values:                append([]model.KV(nil), in.Variables...),
		iterationData:         append([]model.KV(nil), in.IterationData...),
		iteration:             in.Iteration,
		iterationCount:        in.IterationCount,
		cookieJar:             in.CookieJar,
		moduleDir:             in.ModuleDir,
		settings:              in.Settings,
		history:               history,
	}, nil
}

// Each run owns fresh copies, including when a plan is reused concurrently.
func (p *Plan) scriptScopes() *script.Scopes {
	scopes := &script.Scopes{Collection: slices.Clone(p.collectionVars), Iteration: slices.Clone(p.iterationData)}
	values := p.values
	if n := p.runnerBase; n >= 0 && n <= len(values)-len(scopes.Iteration) {
		scopes.IterationOverrides = true
		scopes.Local = slices.Clone(values[n+len(scopes.Iteration):])
		values = values[:n]
	}
	// GUI, MCP and runner include the collection prefix in Variables.
	if n := len(scopes.Collection); n <= len(values) && slices.Equal(values[:n], scopes.Collection) {
		values = values[n:]
	}
	scopes.Environment = slices.Clone(values)

	return scopes
}

// Request returns a copy before scripting and expansion, with resolved options.
func (p *Plan) Request() model.Request { return p.request.Clone() }

// Variables returns a copy of the original variable snapshot.
func (p *Plan) Variables() []model.KV { return append([]model.KV(nil), p.values...) }

// HasPreScript reports whether the collection or request has a pre-request
// script that may repair authentication before validation.
func (p *Plan) HasPreScript() bool {
	return hasEnabledScripts(p.collectionPreScripts) || hasEnabledScripts(p.request.PreScriptList())
}

// ValidateAuth supports immediate GUI feedback for script-free sends. Run
// always validates again after pre-script execution with its runtime variables.
func (p *Plan) ValidateAuth() error {
	return auth.Validate(vars.Apply(p.request, p.scriptScopes().Values()).Auth)
}

type subRequestService interface {
	SendSubRequest(ctx context.Context, req model.Request) (model.Response, error)
}

// Stage is the last stage entered, including on failure or cancellation.
type Stage string

const (
	StagePre        Stage = "pre"
	StageValidation Stage = "validation"
	StageTransport  Stage = "transport"
	StageTests      Stage = "tests"
	StageComplete   Stage = "complete"
)

// ScriptResult keeps script exceptions/timeouts separate from assertions and
// operational errors. Logs and assertions before an exception are retained.
type ScriptResult struct {
	Visualization string `json:"-"`
	Logs          []string
	Assertions    []script.Result
	FailedScript  string
	Err           error
}

// Result contains runtime data, which can include secrets and must not be
// serialized into reports or history indiscriminately. HistoryRequest is the
// original unexpanded draft with resolved unexpanded auth, without script edits.
// Err is validation, cancellation, or transport failure; script errors live in
// Pre/Tests. HTTP error statuses remain responses with Err == nil.
type Result struct {
	Stage            Stage
	Response         *model.Response
	Err              error
	Pre, Tests       ScriptResult
	TransportStarted bool
	Prepared         model.Request
	Variables        []model.KV
	Captures         []model.KV           `json:"-"`
	EnvMutations     []script.VarMutation `json:"-"`
	// CollectionMutations records pm.collectionVariables set/unset calls.
	CollectionMutations []script.VarMutation `json:"-"`
	FailedRedirects     []model.RedirectHop  `json:"-"`
	FailedTrace         *model.RequestTrace  `json:"-"`
	HistoryRequest      model.Request
}

// Failed reports operational/script failures and failed assertions. HTTP status
// alone does not fail execution; use a response assertion to require a status.
func (r Result) Failed() bool {
	if r.Err != nil || r.Pre.Err != nil || r.Tests.Err != nil {
		return true
	}
	for _, assertion := range r.Tests.Assertions {
		if !assertion.Passed {
			return true
		}
	}
	return false
}

// Run executes pre-script, one variable expansion, auth validation, transport,
// then response tests. Pre-script failure aborts transport. Cancellation is
// checked between stages; running scripts remain bounded by DefaultTimeout.
// The service receives the expanded request and nil variables, preventing a
// second substitution of placeholders that occur inside variable values.
// Neither the engine nor scripts persist changes to inputs or variables.
func (p *Plan) Run(ctx context.Context, svc service.RequestService) Result {
	r := Result{Stage: StagePre, Prepared: p.Request(), Variables: p.Variables(), HistoryRequest: p.history.Clone()}
	if r.Err = ctx.Err(); r.Err != nil {
		return r
	}
	if IsModulePath(r.Prepared.URL) {
		raw, err := JoinModuleURL(p.prefix, r.Prepared.URL)
		if err != nil {
			r.Stage = StageValidation
			r.Err = err
			return r
		}
		r.Prepared.URL = raw
	}
	if p.settings.StripJSONComments && r.Prepared.Body.Mode == model.BodyJSON {
		r.Prepared.Body.Text = jsonc.StripLineComments(r.Prepared.Body.Text)
	}
	scopes := p.scriptScopes()
	var subSender script.SubRequestSender
	if svc != nil {
		subSender = func(subCtx context.Context, subReq model.Request) (model.Response, error) {
			subReq.Options = subReq.Options.Resolve(p.settings)
			if sub, ok := svc.(subRequestService); ok {
				return sub.SendSubRequest(subCtx, subReq)
			}
			return svc.Send(subCtx, subReq, nil)
		}
	}
	for _, item := range append(slices.Clone(p.collectionPreScripts), r.Prepared.PreScriptList()...) {
		if !item.Enabled || strings.TrimSpace(item.Source) == "" {
			continue
		}
		if r.Err = ctx.Err(); r.Err != nil {
			return r
		}
		preOut := script.RunPreWithOptions(item.Source, &r.Prepared, r.Variables, 0, script.RunOptions{
			Context:        ctx,
			EventName:      "prerequest",
			Scopes:         scopes,
			Iteration:      p.iteration,
			IterationCount: p.iterationCount,
			CookieJar:      p.cookieJar,
			ModuleDir:      p.moduleDir,
			SendRequest:    subSender,
		})
		r.Variables = preOut.Vars
		r.Tests.Visualization = scopes.Visualization
		r.Tests.Assertions = append(r.Tests.Assertions, preOut.Results...)
		r.Pre.Logs = append(r.Pre.Logs, preOut.Logs...)
		r.EnvMutations = append(r.EnvMutations, preOut.EnvMutations...)
		r.CollectionMutations = append(r.CollectionMutations, preOut.CollectionMutations...)
		r.Pre.Err = preOut.Err
		if preOut.Err != nil {
			r.Pre.FailedScript = scriptLabel(item)
			break
		}
	}
	if r.Err = ctx.Err(); r.Err != nil || r.Pre.Err != nil {
		return r
	}
	r.Stage = StageValidation
	expanded := vars.Apply(r.Prepared, scopes.Values())
	if IsModulePath(p.request.URL) && !ValidModuleURL(expanded.URL) {
		r.Err = ErrModuleURL
		return r
	}
	if r.Err = auth.Validate(expanded.Auth); r.Err != nil {
		return r
	}
	if r.Err = ctx.Err(); r.Err != nil {
		return r
	}
	r.Stage, r.TransportStarted = StageTransport, true
	resp, err := svc.Send(ctx, expanded, nil)
	r.Err = err
	if ctx.Err() != nil {
		r.Err = ctx.Err()
	}
	if r.Err != nil {
		r.FailedRedirects = resp.Redirects
		r.FailedTrace = resp.Trace
		return r
	}
	r.Response = &resp
	r.Stage = StageTests
	testVars := r.Variables
	for _, item := range append(slices.Clone(r.Prepared.TestScriptList()), p.collectionTestScripts...) {
		if !item.Enabled || strings.TrimSpace(item.Source) == "" {
			continue
		}
		if r.Err = ctx.Err(); r.Err != nil {
			return r
		}
		testOut := script.RunTestsWithOptions(item.Source, expanded, resp, testVars, 0, script.RunOptions{
			Context:        ctx,
			EventName:      "test",
			Scopes:         scopes,
			Iteration:      p.iteration,
			IterationCount: p.iterationCount,
			CookieJar:      p.cookieJar,
			ModuleDir:      p.moduleDir,
			SendRequest:    subSender,
		})
		testVars = testOut.Vars
		r.Tests.Visualization = scopes.Visualization
		r.Tests.Assertions = append(r.Tests.Assertions, testOut.Results...)
		r.Tests.Logs = append(r.Tests.Logs, testOut.Logs...)
		r.Captures = append(r.Captures, testOut.Captures...)
		r.EnvMutations = append(r.EnvMutations, testOut.EnvMutations...)
		r.CollectionMutations = append(r.CollectionMutations, testOut.CollectionMutations...)
		r.Tests.Err = testOut.Err
		if testOut.Err != nil {
			r.Tests.FailedScript = scriptLabel(item)
			break
		}
	}
	if r.Err = ctx.Err(); r.Err != nil || r.Tests.Err != nil {
		return r
	}
	r.Stage = StageComplete
	return r
}

func hasEnabledScripts(items []model.Script) bool {
	for _, item := range items {
		if item.Enabled && strings.TrimSpace(item.Source) != "" {
			return true
		}
	}
	return false
}

func scriptLabel(item model.Script) string {
	if strings.TrimSpace(item.Name) != "" {
		return item.Name
	}
	if strings.HasPrefix(item.ID, "legacy-") {
		return ""
	}
	return item.ID
}
