package loadtest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

const (
	maxJMXBytes = 32 << 20
	maxJMXDepth = 64
	maxJMXNodes = 10000
)

type jmxNode struct {
	Tag      string
	Attrs    map[string]string
	Text     string
	Children []*jmxNode
}

func parseJMXTree(data []byte) (*jmxNode, error) {
	if len(data) > maxJMXBytes {
		return nil, errors.New("JMX input exceeds 32 MiB limit")
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*jmxNode
	var root *jmxNode
	nodes := 0

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse JMX XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nodes++
			if nodes > maxJMXNodes {
				return nil, errors.New("JMX exceeds node limit")
			}
			if len(stack) >= maxJMXDepth {
				return nil, errors.New("JMX exceeds maximum nesting depth")
			}
			attrs := make(map[string]string, len(t.Attr))
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
			}
			n := &jmxNode{Tag: t.Name.Local, Attrs: attrs}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil || root.Tag != "jmeterTestPlan" {
		return nil, errors.New("not a valid JMeter .jmx file (missing <jmeterTestPlan>)")
	}
	return root, nil
}

func (n *jmxNode) prop(name string) string {
	for _, ch := range n.Children {
		if ch.Attrs["name"] == name {
			return strings.TrimSpace(ch.Text)
		}
	}
	return ""
}

func (n *jmxNode) propRaw(name string) string {
	for _, ch := range n.Children {
		if ch.Attrs["name"] == name {
			return ch.Text
		}
	}
	return ""
}

func (n *jmxNode) childNamed(name string) *jmxNode {
	for _, ch := range n.Children {
		if ch.Attrs["name"] == name {
			return ch
		}
	}
	return nil
}

func (n *jmxNode) enabled() bool {
	if v, ok := n.Attrs["enabled"]; ok {
		return !strings.EqualFold(strings.TrimSpace(v), "false")
	}
	return true
}

func (n *jmxNode) testName(fallback string) string {
	if v := strings.TrimSpace(n.Attrs["testname"]); v != "" {
		return v
	}
	return fallback
}

func (n *jmxNode) isKind(tag, testClass string) bool {
	if n.Tag == tag {
		return true
	}
	return testClass != "" && n.Attrs["testclass"] == testClass
}

var jmeterVarRe = regexp.MustCompile(`\$\{([^{}]+)\}`)
var revaVarRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

// JMeterVarsToReva translates JMeter ${var} / ${__func} syntax to Reva {{var}}.
func JMeterVarsToReva(s string) string {
	if !strings.Contains(s, "${") {
		return s
	}
	return jmeterVarRe.ReplaceAllStringFunc(s, func(match string) string {
		inner := strings.TrimSpace(match[2 : len(match)-1])
		switch {
		case inner == "__UUID" || inner == "__UUID()":
			return "{{$uuid}}"
		case strings.HasPrefix(inner, "__time(") || inner == "__time":
			return "{{$timestampMs}}"
		case inner == "__threadNum" || inner == "__threadNum()":
			return "{{__threadNum}}"
		case strings.HasPrefix(inner, "__Random("):
			return "{{$randomInt}}"
		case strings.HasPrefix(inner, "__RandomString("):
			return "{{$randomString}}"
		default:
			return "{{" + inner + "}}"
		}
	})
}

// RevaVarsToJMeter translates Reva {{var}} syntax to JMeter ${var}.
func RevaVarsToJMeter(s string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return revaVarRe.ReplaceAllStringFunc(s, func(match string) string {
		inner := strings.TrimSpace(match[2 : len(match)-2])
		switch inner {
		case "$uuid", "$guid":
			return "${__UUID}"
		case "$timestampMs":
			return "${__time()}"
		case "__threadNum":
			return "${__threadNum}"
		default:
			return "${" + inner + "}"
		}
	})
}

// ImportJMX parses an Apache JMeter .jmx test plan XML into a Reva loadtest.Plan.
// It returns non-fatal compatibility notices alongside the parsed plan.
func ImportJMX(data []byte) (Plan, []string, error) {
	root, err := parseJMXTree(data)
	if err != nil {
		return Plan{}, nil, err
	}

	plan := DefaultPlan("JMeter Plan")
	plan.Steps = nil
	plan.ThreadGroup.DurationMs = 0
	plan.ThreadGroup.Iterations = 1

	var notices []string
	var defaults struct {
		protocol string
		domain   string
		port     string
		path     string
	}
	var walkHashTree func(ht *jmxNode, flow FlowControl, currentStep *Step)

	walkHashTree = func(ht *jmxNode, flow FlowControl, currentStep *Step) {
		if ht == nil {
			return
		}
		for i := 0; i < len(ht.Children); i++ {
			elem := ht.Children[i]
			if elem.Tag == "hashTree" {
				walkHashTree(elem, flow, currentStep)
				continue
			}
			var subTree *jmxNode
			if i+1 < len(ht.Children) && ht.Children[i+1].Tag == "hashTree" {
				subTree = ht.Children[i+1]
				i++
			}
			disabled := !elem.enabled()

			switch {
			case elem.isKind("TestPlan", "TestPlan"):
				if name := elem.testName(""); name != "" {
					plan.Name = name
				}
				if args := elem.childNamed("TestPlan.user_defined_variables"); args != nil {
					plan.Variables = append(plan.Variables, parseJMXArguments(args)...)
				}
				walkHashTree(subTree, flow, nil)

			case elem.isKind("Arguments", "Arguments"):
				if !disabled {
					plan.Variables = append(plan.Variables, parseJMXArguments(elem)...)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("ThreadGroup", "ThreadGroup") || elem.Tag == "SetupThreadGroup" || elem.Tag == "PostThreadGroup":
				if disabled {
					continue
				}
				applyJMXThreadGroup(elem, &plan.ThreadGroup)
				walkHashTree(subTree, flow, nil)

			case elem.isKind("ConfigTestElement", "ConfigTestElement") && elem.Attrs["guiclass"] == "HttpDefaultsGui":
				if !disabled {
					if v := elem.prop("HTTPSampler.protocol"); v != "" {
						defaults.protocol = JMeterVarsToReva(v)
					}
					if v := elem.prop("HTTPSampler.domain"); v != "" {
						defaults.domain = JMeterVarsToReva(v)
					}
					if v := elem.prop("HTTPSampler.port"); v != "" {
						defaults.port = JMeterVarsToReva(v)
					}
					if v := elem.prop("HTTPSampler.path"); v != "" {
						defaults.path = JMeterVarsToReva(v)
					}
					if base := buildJMXBaseURL(defaults.protocol, defaults.domain, defaults.port, ""); base != "" {
						plan.HTTPDefaults.BaseURL = base
					}
					if v := elem.prop("HTTPSampler.response_timeout"); v != "" {
						if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
							plan.HTTPDefaults.TimeoutMs = ms
						}
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("HeaderManager", "HeaderManager"):
				if !disabled {
					hdrs := parseJMXHeaders(elem)
					if currentStep != nil {
						currentStep.Request.Headers = append(currentStep.Request.Headers, hdrs...)
					} else {
						plan.DefaultHeaders = append(plan.DefaultHeaders, hdrs...)
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("CookieManager", "CookieManager"):
				if !disabled {
					plan.CookieManager.Enabled = true
					plan.CookieManager.ClearEachIteration = strings.EqualFold(elem.prop("CookieManager.clearEachIteration"), "true")
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("CSVDataSet", "CSVDataSet"):
				if !disabled {
					plan.CSVData = parseJMXCSVDataSet(elem)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("OnceOnlyController", "OnceOnlyController"):
				next := flow
				next.OnceOnly = true
				if disabled {
					next.Disabled = true
				}
				walkHashTree(subTree, next, nil)

			case elem.isKind("LoopController", "LoopController"):
				next := flow
				if disabled {
					next.Disabled = true
				}
				if n, err := strconv.Atoi(elem.prop("LoopController.loops")); err == nil && n > 1 {
					next.LoopCount = n
				}
				walkHashTree(subTree, next, nil)

			case elem.isKind("ThroughputController", "ThroughputController"):
				next := flow
				if disabled {
					next.Disabled = true
				}
				if p, err := strconv.ParseFloat(elem.prop("ThroughputController.percentThroughput"), 64); err == nil && p > 0 {
					next.Weight = p
				}
				walkHashTree(subTree, next, nil)

			case elem.isKind("IfController", "IfController"):
				next := flow
				if disabled {
					next.Disabled = true
				}
				if cond := elem.prop("IfController.condition"); cond != "" {
					next.Condition = JMeterVarsToReva(cond)
				}
				walkHashTree(subTree, next, nil)

			case elem.isKind("HTTPSamplerProxy", "HTTPSamplerProxy"):
				step := parseJMXHTTPSampler(elem, defaults.protocol, defaults.domain, defaults.port, defaults.path)
				step.Flow = flow
				if disabled {
					step.Flow.Disabled = true
				}
				plan.Steps = append(plan.Steps, step)
				stepPtr := &plan.Steps[len(plan.Steps)-1]
				walkHashTree(subTree, flow, stepPtr)

			case elem.isKind("ResponseAssertion", "ResponseAssertion"):
				if !disabled && currentStep != nil {
					currentStep.Assertions = append(currentStep.Assertions, parseJMXResponseAssertion(elem)...)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("DurationAssertion", "DurationAssertion"):
				if !disabled && currentStep != nil {
					if dur := elem.prop("DurationAssertion.duration"); dur != "" {
						currentStep.Assertions = append(currentStep.Assertions, Assertion{
							Name:     elem.testName("Duration"),
							Kind:     AssertDuration,
							Operator: OpLTE,
							Expected: dur,
						})
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("SizeAssertion", "SizeAssertion"):
				if !disabled && currentStep != nil {
					if sz := elem.prop("SizeAssertion.size"); sz != "" {
						currentStep.Assertions = append(currentStep.Assertions, Assertion{
							Name:     elem.testName("Size"),
							Kind:     AssertSize,
							Operator: parseJMXSizeOp(elem.prop("SizeAssertion.operator")),
							Expected: sz,
						})
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("JSONPathAssertion", "JSONPathAssertion"):
				if !disabled && currentStep != nil {
					currentStep.Assertions = append(currentStep.Assertions, parseJMXJSONPathAssertion(elem))
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("RegexExtractor", "RegexExtractor"):
				if !disabled && currentStep != nil {
					if ext, ok := parseJMXRegexExtractor(elem); ok {
						currentStep.Extractors = append(currentStep.Extractors, ext)
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("JSONPostProcessor", "JSONPostProcessor"):
				if !disabled && currentStep != nil {
					currentStep.Extractors = append(currentStep.Extractors, parseJMXJSONExtractors(elem)...)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("BoundaryExtractor", "BoundaryExtractor"):
				if !disabled && currentStep != nil {
					if ext, ok := parseJMXBoundaryExtractor(elem); ok {
						currentStep.Extractors = append(currentStep.Extractors, ext)
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("ConstantTimer", "ConstantTimer"):
				if !disabled {
					applyJMXTimer(elem, TimerConstant, &plan, currentStep)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("UniformRandomTimer", "UniformRandomTimer"):
				if !disabled {
					applyJMXTimer(elem, TimerUniform, &plan, currentStep)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("GaussianRandomTimer", "GaussianRandomTimer"):
				if !disabled {
					applyJMXTimer(elem, TimerGaussian, &plan, currentStep)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("PoissonRandomTimer", "PoissonRandomTimer"):
				if !disabled {
					applyJMXTimer(elem, TimerPoisson, &plan, currentStep)
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("ConstantThroughputTimer", "ConstantThroughputTimer"):
				if !disabled {
					if rpm, err := strconv.ParseFloat(elem.prop("throughput"), 64); err == nil && rpm > 0 {
						plan.ThreadGroup.TargetTPS = rpm / 60.0
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("SyncTimer", "SyncTimer"):
				if !disabled {
					gs, _ := strconv.Atoi(elem.prop("groupSize"))
					to, _ := strconv.Atoi(elem.prop("timeoutInMs"))
					target := currentStep
					if target == nil && len(plan.Steps) > 0 {
						target = &plan.Steps[len(plan.Steps)-1]
					}
					if target != nil && gs > 1 {
						target.Timer.RendezvousUsers = gs
						target.Timer.RendezvousTimeoutMs = to
					}
				}
				walkHashTree(subTree, flow, currentStep)

			case elem.isKind("TestAction", "TestAction") || elem.Tag == "GenericController" || elem.Tag == "TransactionController" || elem.Tag == "RecordingController":
				// Traverse children (e.g. ThinkTime timers or grouped samplers)
				walkHashTree(subTree, flow, currentStep)

			default:
				// Record notice for unsupported samplers (JDBC, FTP, Java, etc.)
				if strings.HasSuffix(elem.Tag, "Sampler") {
					notices = append(notices, fmt.Sprintf("skipped unsupported JMeter sampler: %s (%s)", elem.Tag, elem.testName("")))
				}
				walkHashTree(subTree, flow, currentStep)
			}
		}
	}

	for _, ch := range root.Children {
		if ch.Tag == "hashTree" {
			walkHashTree(ch, FlowControl{}, nil)
		}
	}

	if len(plan.Steps) == 0 {
		return Plan{}, notices, errors.New("JMX plan contains no HTTP samplers")
	}
	plan.UpdatedAt = time.Now().UTC()
	return plan, notices, nil
}

func applyJMXThreadGroup(elem *jmxNode, tg *ThreadGroup) {
	if n, err := strconv.Atoi(elem.prop("ThreadGroup.num_threads")); err == nil && n > 0 {
		tg.Concurrency = n
	}
	if rampSec, err := strconv.Atoi(elem.prop("ThreadGroup.ramp_time")); err == nil && rampSec > 0 {
		tg.RampUpMs = rampSec * 1000
		if tg.Concurrency > 1 {
			tg.Mode = ModeRampUp
		}
	}
	if delaySec, err := strconv.Atoi(elem.prop("ThreadGroup.delay")); err == nil && delaySec > 0 {
		tg.StartupDelayMs = delaySec * 1000
	}
	if strings.EqualFold(elem.prop("ThreadGroup.scheduler"), "true") {
		if durSec, err := strconv.Atoi(elem.prop("ThreadGroup.duration")); err == nil && durSec > 0 {
			tg.DurationMs = durSec * 1000
		}
	}
	if mc := elem.childNamed("ThreadGroup.main_controller"); mc != nil {
		if loops, err := strconv.Atoi(mc.prop("LoopController.loops")); err == nil {
			if loops > 0 {
				tg.Iterations = loops
			} else if loops == -1 && tg.DurationMs <= 0 {
				// Infinite loop without duration -> default to 10s safe duration
				tg.DurationMs = 10000
			}
		}
	}
	switch strings.ToLower(elem.prop("ThreadGroup.on_sample_error")) {
	case "startnextloop":
		tg.OnSampleError = OnErrorStartNextLoop
	case "stopthread":
		tg.OnSampleError = OnErrorStopThread
	case "stoptest", "stoptestnow":
		tg.OnSampleError = OnErrorStopTest
	default:
		tg.OnSampleError = OnErrorContinue
	}
}

func parseJMXArguments(node *jmxNode) []model.KV {
	var out []model.KV
	coll := node.childNamed("Arguments.arguments")
	if coll == nil {
		return nil
	}
	for _, ep := range coll.Children {
		name := JMeterVarsToReva(ep.prop("Argument.name"))
		val := JMeterVarsToReva(ep.propRaw("Argument.value"))
		if name != "" || val != "" {
			out = append(out, model.KV{Key: name, Value: val})
		}
	}
	return out
}

func parseJMXHeaders(node *jmxNode) []model.KV {
	var out []model.KV
	coll := node.childNamed("HeaderManager.headers")
	if coll == nil {
		return nil
	}
	for _, ep := range coll.Children {
		k := strings.TrimSpace(JMeterVarsToReva(ep.prop("Header.name")))
		v := strings.TrimSpace(JMeterVarsToReva(ep.prop("Header.value")))
		if k != "" {
			out = append(out, model.KV{Key: k, Value: v})
		}
	}
	return out
}

func parseJMXCSVDataSet(elem *jmxNode) CSVDataSet {
	cfg := CSVDataSet{
		Enabled:         true,
		Path:            elem.prop("filename"),
		Variables:       elem.prop("variableNames"),
		Delimiter:       elem.prop("delimiter"),
		IgnoreFirstLine: strings.EqualFold(elem.prop("ignoreFirstLine"), "true"),
		RecycleOnEOF:    !strings.EqualFold(elem.prop("recycle"), "false"),
		StopThreadOnEOF: strings.EqualFold(elem.prop("stopThread"), "true"),
		ShareMode:       CSVShareAll,
	}
	if cfg.Delimiter == "" {
		cfg.Delimiter = ","
	}
	if strings.Contains(strings.ToLower(elem.prop("shareMode")), "thread") {
		cfg.ShareMode = CSVShareThread
	}
	return cfg
}

func buildJMXBaseURL(protocol, domain, port, path string) string {
	if strings.Contains(path, "://") {
		return path
	}
	if domain == "" {
		return path
	}
	if protocol == "" {
		protocol = "http"
	}
	host := domain
	if port != "" && port != "80" && port != "443" {
		host += ":" + port
	}
	if path == "" {
		return protocol + "://" + host
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return protocol + "://" + host + path
}

func parseJMXHTTPSampler(elem *jmxNode, defProto, defDomain, defPort, defPath string) Step {
	proto := JMeterVarsToReva(elem.prop("HTTPSampler.protocol"))
	domain := JMeterVarsToReva(elem.prop("HTTPSampler.domain"))
	port := JMeterVarsToReva(elem.prop("HTTPSampler.port"))
	path := JMeterVarsToReva(elem.prop("HTTPSampler.path"))
	if proto == "" {
		proto = defProto
	}
	if domain == "" {
		domain = defDomain
	}
	if port == "" {
		port = defPort
	}
	if path == "" {
		path = defPath
	}

	methodStr := strings.ToUpper(strings.TrimSpace(elem.prop("HTTPSampler.method")))
	if methodStr == "" {
		methodStr = http.MethodGet
	}

	req := model.NewRequest(storage.NewID())
	req.Name = elem.testName(methodStr + " " + path)
	req.Method = model.Method(methodStr)
	req.URL = buildJMXBaseURL(proto, domain, port, path)

	if strings.EqualFold(elem.prop("HTTPSampler.follow_redirects"), "false") {
		req.Options.FollowRedirects = model.ToggleOff
	}
	if rt, err := strconv.Atoi(elem.prop("HTTPSampler.response_timeout")); err == nil && rt > 0 {
		req.Options.TimeoutMs = rt
	}

	postBodyRaw := strings.EqualFold(elem.prop("HTTPSampler.postBodyRaw"), "true")
	if argsNode := elem.childNamed("HTTPsampler.Arguments"); argsNode != nil {
		kvs := parseJMXArguments(argsNode)
		if postBodyRaw && len(kvs) > 0 {
			raw := kvs[0].Value
			trimmed := strings.TrimSpace(raw)
			if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
				req.Body.Mode = model.BodyJSON
				req.Body.ContentType = "application/json"
			} else {
				req.Body.Mode = model.BodyRaw
				req.Body.ContentType = "text/plain"
			}
			req.Body.Text = raw
		} else if len(kvs) > 0 {
			if methodStr == http.MethodGet || methodStr == http.MethodHead || methodStr == http.MethodDelete {
				req.Params = append(req.Params, kvs...)
			} else {
				req.Body.Mode = model.BodyURLEncoded
				req.Body.URLEncoded = append(req.Body.URLEncoded, kvs...)
			}
		}
	}

	return Step{
		ID:      storage.NewID(),
		Name:    req.Name,
		Request: req,
	}
}

func parseJMXResponseAssertion(elem *jmxNode) []Assertion {
	field := elem.prop("Assertion.test_field")
	kind := AssertBody
	switch field {
	case "Assertion.response_code":
		kind = AssertStatus
	case "Assertion.response_headers":
		kind = AssertHeader
	}
	testType, _ := strconv.Atoi(elem.prop("Assertion.test_type"))
	negate := (testType & 4) != 0
	baseType := testType &^ (4 | 32)
	op := OpContains
	switch baseType {
	case 8:
		op = OpEquals
	case 16:
		op = OpContains
	case 1, 2:
		op = OpRegex
	}
	assume := strings.EqualFold(elem.prop("Assertion.assume_success"), "true")

	// JMeter XML historically uses "Asserion.test_strings" (sic).
	stringsColl := elem.childNamed("Asserion.test_strings")
	if stringsColl == nil {
		stringsColl = elem.childNamed("Assertion.test_strings")
	}
	if stringsColl == nil {
		return nil
	}
	var out []Assertion
	for _, sp := range stringsColl.Children {
		expected := JMeterVarsToReva(sp.Text)
		if expected == "" {
			continue
		}
		out = append(out, Assertion{
			Name:          elem.testName("Response Assertion"),
			Kind:          kind,
			Operator:      op,
			Expected:      expected,
			Negate:        negate,
			AssumeSuccess: assume,
		})
	}
	return out
}

func parseJMXSizeOp(raw string) AssertionOp {
	switch strings.TrimSpace(raw) {
	case "1":
		return OpEquals
	case "3":
		return OpGT
	case "4":
		return OpLT
	case "5":
		return OpGTE
	case "6":
		return OpLTE
	default:
		return OpGTE
	}
}

func parseJMXJSONPathAssertion(elem *jmxNode) Assertion {
	path := JMeterVarsToReva(elem.prop("JSON_PATH"))
	expected := JMeterVarsToReva(elem.prop("EXPECTED_VALUE"))
	validate := strings.EqualFold(elem.prop("JSONVALIDATION"), "true")
	isRegex := strings.EqualFold(elem.prop("ISREGEX"), "true")
	invert := strings.EqualFold(elem.prop("INVERT"), "true")

	op := OpExists
	if validate {
		if isRegex {
			op = OpRegex
		} else {
			op = OpEquals
		}
	}
	return Assertion{
		Name:     elem.testName("JSONPath"),
		Kind:     AssertJSONPath,
		Field:    path,
		Operator: op,
		Expected: expected,
		Negate:   invert,
	}
}

func parseJMXRegexExtractor(elem *jmxNode) (Extractor, bool) {
	ref := strings.TrimSpace(elem.prop("RegexExtractor.refname"))
	re := elem.propRaw("RegexExtractor.regex")
	if ref == "" || re == "" {
		return Extractor{}, false
	}
	matchNo, _ := strconv.Atoi(elem.prop("RegexExtractor.match_number"))
	return Extractor{
		Name:         ref,
		Kind:         ExtractRegex,
		Source:       re,
		Template:     elem.prop("RegexExtractor.template"),
		MatchNo:      matchNo,
		DefaultValue: elem.prop("RegexExtractor.default"),
	}, true
}

func parseJMXJSONExtractors(elem *jmxNode) []Extractor {
	refs := strings.Split(elem.prop("JSONPostProcessor.referenceNames"), ";")
	exprs := strings.Split(elem.prop("JSONPostProcessor.jsonPathExprs"), ";")
	defs := strings.Split(elem.prop("JSONPostProcessor.defaultValues"), ";")
	var out []Extractor
	for i := 0; i < len(refs) && i < len(exprs); i++ {
		ref := strings.TrimSpace(refs[i])
		expr := strings.TrimSpace(exprs[i])
		if ref == "" || expr == "" {
			continue
		}
		defVal := ""
		if i < len(defs) {
			defVal = strings.TrimSpace(defs[i])
		}
		out = append(out, Extractor{
			Name:         ref,
			Kind:         ExtractJSON,
			Source:       expr,
			DefaultValue: defVal,
		})
	}
	return out
}

func parseJMXBoundaryExtractor(elem *jmxNode) (Extractor, bool) {
	ref := strings.TrimSpace(elem.prop("BoundaryExtractor.refname"))
	left := elem.propRaw("BoundaryExtractor.lboundary")
	if ref == "" || left == "" {
		return Extractor{}, false
	}
	matchNo, _ := strconv.Atoi(elem.prop("BoundaryExtractor.match_number"))
	return Extractor{
		Name:          ref,
		Kind:          ExtractBoundary,
		Source:        left,
		RightBoundary: elem.propRaw("BoundaryExtractor.rboundary"),
		MatchNo:       matchNo,
		DefaultValue:  elem.prop("BoundaryExtractor.default"),
	}, true
}

func applyJMXTimer(elem *jmxNode, kind TimerKind, plan *Plan, currentStep *Step) {
	delayF, _ := strconv.ParseFloat(elem.prop("ConstantTimer.delay"), 64)
	rangeF, _ := strconv.ParseFloat(elem.prop("RandomTimer.range"), 64)
	if delayF <= 0 && rangeF <= 0 {
		return
	}
	target := currentStep
	if target == nil && len(plan.Steps) > 0 {
		target = &plan.Steps[len(plan.Steps)-1]
	}
	if target != nil {
		target.Timer.Kind = kind
		target.Timer.DelayMs = int(delayF)
		target.Timer.RangeMs = int(rangeF)
	}
}

// ExportJMX writes plan as a valid Apache JMeter 5.x .jmx XML test plan.
func ExportJMX(w io.Writer, plan Plan) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<jmeterTestPlan version="1.2" properties="5.0" jmeter="5.6.3">` + "\n")
	b.WriteString("  <hashTree>\n")

	// TestPlan
	fmt.Fprintf(&b, `    <TestPlan guiclass="TestPlanGui" testclass="TestPlan" testname="%s" enabled="true">`+"\n", xmlEscape(plan.Name))
	b.WriteString(`      <boolProp name="TestPlan.functional_mode">false</boolProp>` + "\n")
	b.WriteString(`      <boolProp name="TestPlan.serialize_threadgroups">false</boolProp>` + "\n")
	b.WriteString(`      <elementProp name="TestPlan.user_defined_variables" elementType="Arguments" guiclass="ArgumentsPanel" testclass="Arguments" testname="User Defined Variables" enabled="true">` + "\n")
	b.WriteString(`        <collectionProp name="Arguments.arguments">` + "\n")
	for _, kv := range plan.Variables {
		if kv.Disabled || kv.Key == "" {
			continue
		}
		fmt.Fprintf(&b, `          <elementProp name="%s" elementType="Argument">`+"\n", xmlEscape(kv.Key))
		fmt.Fprintf(&b, `            <stringProp name="Argument.name">%s</stringProp>`+"\n", xmlEscape(kv.Key))
		fmt.Fprintf(&b, `            <stringProp name="Argument.value">%s</stringProp>`+"\n", xmlEscape(RevaVarsToJMeter(kv.Value)))
		b.WriteString(`            <stringProp name="Argument.metadata">=</stringProp>` + "\n")
		b.WriteString("          </elementProp>\n")
	}
	b.WriteString("        </collectionProp>\n")
	b.WriteString("      </elementProp>\n")
	b.WriteString("    </TestPlan>\n")
	b.WriteString("    <hashTree>\n")

	// ThreadGroup
	tg := plan.ThreadGroup
	onErr := "continue"
	switch tg.OnSampleError {
	case OnErrorStartNextLoop:
		onErr = "startnextloop"
	case OnErrorStopThread:
		onErr = "stopthread"
	case OnErrorStopTest:
		onErr = "stoptest"
	}
	loops := tg.Iterations
	useSched := tg.DurationMs > 0
	if useSched && loops <= 0 {
		loops = -1
	} else if loops <= 0 {
		loops = 1
	}
	rampSec := (tg.RampUpMs + 999) / 1000
	durSec := (tg.DurationMs + 999) / 1000
	delaySec := (tg.StartupDelayMs + 999) / 1000

	b.WriteString(`      <ThreadGroup guiclass="ThreadGroupGui" testclass="ThreadGroup" testname="Thread Group" enabled="true">` + "\n")
	fmt.Fprintf(&b, `        <stringProp name="ThreadGroup.on_sample_error">%s</stringProp>`+"\n", onErr)
	b.WriteString(`        <elementProp name="ThreadGroup.main_controller" elementType="LoopController" guiclass="LoopControlPanel" testclass="LoopController" testname="Loop Controller" enabled="true">` + "\n")
	b.WriteString(`          <boolProp name="LoopController.continue_forever">false</boolProp>` + "\n")
	fmt.Fprintf(&b, `          <intProp name="LoopController.loops">%d</intProp>`+"\n", loops)
	b.WriteString("        </elementProp>\n")
	fmt.Fprintf(&b, `        <stringProp name="ThreadGroup.num_threads">%d</stringProp>`+"\n", max(1, tg.Concurrency))
	fmt.Fprintf(&b, `        <stringProp name="ThreadGroup.ramp_time">%d</stringProp>`+"\n", rampSec)
	fmt.Fprintf(&b, `        <boolProp name="ThreadGroup.scheduler">%t</boolProp>`+"\n", useSched)
	fmt.Fprintf(&b, `        <stringProp name="ThreadGroup.duration">%d</stringProp>`+"\n", durSec)
	fmt.Fprintf(&b, `        <stringProp name="ThreadGroup.delay">%d</stringProp>`+"\n", delaySec)
	b.WriteString("      </ThreadGroup>\n")
	b.WriteString("      <hashTree>\n")

	// HTTP Request Defaults
	if plan.HTTPDefaults.BaseURL != "" || plan.HTTPDefaults.TimeoutMs > 0 {
		proto, domain, port, path := splitURLForJMX(RevaVarsToJMeter(plan.HTTPDefaults.BaseURL))
		b.WriteString(`        <ConfigTestElement guiclass="HttpDefaultsGui" testclass="ConfigTestElement" testname="HTTP Request Defaults" enabled="true">` + "\n")
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.protocol">%s</stringProp>`+"\n", xmlEscape(proto))
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.domain">%s</stringProp>`+"\n", xmlEscape(domain))
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.port">%s</stringProp>`+"\n", xmlEscape(port))
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.path">%s</stringProp>`+"\n", xmlEscape(path))
		if plan.HTTPDefaults.TimeoutMs > 0 {
			fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.response_timeout">%d</stringProp>`+"\n", plan.HTTPDefaults.TimeoutMs)
		}
		b.WriteString("        </ConfigTestElement>\n        <hashTree/>\n")
	}

	// Global Header Manager
	if len(plan.DefaultHeaders) > 0 {
		writeJMXHeaderManager(&b, "        ", plan.DefaultHeaders)
	}

	// Cookie Manager
	if plan.CookieManager.Enabled {
		b.WriteString(`        <CookieManager guiclass="CookiePanel" testclass="CookieManager" testname="HTTP Cookie Manager" enabled="true">` + "\n")
		b.WriteString(`          <collectionProp name="CookieManager.cookies"/>` + "\n")
		fmt.Fprintf(&b, `          <boolProp name="CookieManager.clearEachIteration">%t</boolProp>`+"\n", plan.CookieManager.ClearEachIteration)
		b.WriteString("        </CookieManager>\n        <hashTree/>\n")
	}

	// CSV Data Set Config
	if plan.CSVData.Enabled {
		share := "shareMode.all"
		if plan.CSVData.ShareMode == CSVShareThread {
			share = "shareMode.thread"
		}
		delim := plan.CSVData.Delimiter
		if delim == "" {
			delim = ","
		}
		b.WriteString(`        <CSVDataSet guiclass="TestBeanGUI" testclass="CSVDataSet" testname="CSV Data Set Config" enabled="true">` + "\n")
		fmt.Fprintf(&b, `          <stringProp name="filename">%s</stringProp>`+"\n", xmlEscape(plan.CSVData.Path))
		fmt.Fprintf(&b, `          <stringProp name="variableNames">%s</stringProp>`+"\n", xmlEscape(plan.CSVData.Variables))
		fmt.Fprintf(&b, `          <stringProp name="delimiter">%s</stringProp>`+"\n", xmlEscape(delim))
		fmt.Fprintf(&b, `          <boolProp name="ignoreFirstLine">%t</boolProp>`+"\n", plan.CSVData.IgnoreFirstLine)
		fmt.Fprintf(&b, `          <boolProp name="recycle">%t</boolProp>`+"\n", plan.CSVData.RecycleOnEOF)
		fmt.Fprintf(&b, `          <boolProp name="stopThread">%t</boolProp>`+"\n", plan.CSVData.StopThreadOnEOF)
		fmt.Fprintf(&b, `          <stringProp name="shareMode">%s</stringProp>`+"\n", share)
		b.WriteString("        </CSVDataSet>\n        <hashTree/>\n")
	}

	// Constant Throughput Timer
	if tg.TargetTPS > 0 {
		b.WriteString(`        <ConstantThroughputTimer guiclass="TestBeanGUI" testclass="ConstantThroughputTimer" testname="Constant Throughput Timer" enabled="true">` + "\n")
		fmt.Fprintf(&b, `          <doubleProp><name>throughput</name><value>%.2f</value></doubleProp>`+"\n", tg.TargetTPS*60.0)
		fmt.Fprintf(&b, `          <stringProp name="throughput">%.2f</stringProp>`+"\n", tg.TargetTPS*60.0)
		b.WriteString("        </ConstantThroughputTimer>\n        <hashTree/>\n")
	}

	// Steps -> HTTPSamplerProxy (+ optional controller wrappers)
	for _, step := range plan.Steps {
		writeJMXStep(&b, "        ", step)
	}

	b.WriteString("      </hashTree>\n")
	b.WriteString("    </hashTree>\n")
	b.WriteString("  </hashTree>\n")
	b.WriteString("</jmeterTestPlan>\n")

	_, err := io.WriteString(w, b.String())
	return err
}

func writeJMXStep(b *strings.Builder, indent string, step Step) {
	enabled := !step.Flow.Disabled
	if step.Flow.OnceOnly {
		fmt.Fprintf(b, `%s<OnceOnlyController guiclass="OnceOnlyControllerGui" testclass="OnceOnlyController" testname="Once Only: %s" enabled="%t"/>`+"\n", indent, xmlEscape(step.Name), enabled)
		fmt.Fprintf(b, "%s<hashTree>\n", indent)
		indent += "  "
	}
	if step.Flow.LoopCount > 1 {
		fmt.Fprintf(b, `%s<LoopController guiclass="LoopControlPanel" testclass="LoopController" testname="Loop: %s" enabled="%t">`+"\n", indent, xmlEscape(step.Name), enabled)
		fmt.Fprintf(b, `%s  <intProp name="LoopController.loops">%d</intProp>`+"\n", indent, step.Flow.LoopCount)
		fmt.Fprintf(b, "%s</LoopController>\n%s<hashTree>\n", indent, indent)
		indent += "  "
	}
	if step.Flow.Condition != "" {
		fmt.Fprintf(b, `%s<IfController guiclass="IfControllerPanel" testclass="IfController" testname="If: %s" enabled="%t">`+"\n", indent, xmlEscape(step.Name), enabled)
		fmt.Fprintf(b, `%s  <stringProp name="IfController.condition">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(step.Flow.Condition)))
		fmt.Fprintf(b, "%s</IfController>\n%s<hashTree>\n", indent, indent)
		indent += "  "
	}

	proto, domain, port, path := splitURLForJMX(RevaVarsToJMeter(step.Request.URL))
	method := string(step.Request.Method)
	if method == "" {
		method = http.MethodGet
	}
	follow := step.Request.Options.FollowRedirects != model.ToggleOff
	postBodyRaw := step.Request.Body.Mode == model.BodyJSON || step.Request.Body.Mode == model.BodyRaw

	fmt.Fprintf(b, `%s<HTTPSamplerProxy guiclass="HttpTestSampleGui" testclass="HTTPSamplerProxy" testname="%s" enabled="%t">`+"\n", indent, xmlEscape(step.Name), enabled)
	if postBodyRaw {
		fmt.Fprintf(b, `%s  <boolProp name="HTTPSampler.postBodyRaw">true</boolProp>`+"\n", indent)
	}
	fmt.Fprintf(b, `%s  <elementProp name="HTTPsampler.Arguments" elementType="Arguments" guiclass="HTTPArgumentsPanel" testclass="Arguments" enabled="true">`+"\n", indent)
	fmt.Fprintf(b, `%s    <collectionProp name="Arguments.arguments">`+"\n", indent)
	if postBodyRaw && step.Request.Body.Text != "" {
		fmt.Fprintf(b, `%s      <elementProp name="" elementType="HTTPArgument">`+"\n", indent)
		fmt.Fprintf(b, `%s        <boolProp name="HTTPArgument.always_encode">false</boolProp>`+"\n", indent)
		fmt.Fprintf(b, `%s        <stringProp name="Argument.value">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(step.Request.Body.Text)))
		fmt.Fprintf(b, `%s        <stringProp name="Argument.metadata">=</stringProp>`+"\n", indent)
		fmt.Fprintf(b, "%s      </elementProp>\n", indent)
	} else {
		rows := step.Request.Params
		if step.Request.Body.Mode == model.BodyURLEncoded {
			rows = step.Request.Body.URLEncoded
		}
		for _, kv := range rows {
			if kv.Disabled || kv.Key == "" {
				continue
			}
			fmt.Fprintf(b, `%s      <elementProp name="%s" elementType="HTTPArgument">`+"\n", indent, xmlEscape(kv.Key))
			fmt.Fprintf(b, `%s        <stringProp name="Argument.name">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(kv.Key)))
			fmt.Fprintf(b, `%s        <stringProp name="Argument.value">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(kv.Value)))
			fmt.Fprintf(b, `%s        <stringProp name="Argument.metadata">=</stringProp>`+"\n", indent)
			fmt.Fprintf(b, "%s      </elementProp>\n", indent)
		}
	}
	fmt.Fprintf(b, "%s    </collectionProp>\n%s  </elementProp>\n", indent, indent)
	fmt.Fprintf(b, `%s  <stringProp name="HTTPSampler.protocol">%s</stringProp>`+"\n", indent, xmlEscape(proto))
	fmt.Fprintf(b, `%s  <stringProp name="HTTPSampler.domain">%s</stringProp>`+"\n", indent, xmlEscape(domain))
	fmt.Fprintf(b, `%s  <stringProp name="HTTPSampler.port">%s</stringProp>`+"\n", indent, xmlEscape(port))
	fmt.Fprintf(b, `%s  <stringProp name="HTTPSampler.path">%s</stringProp>`+"\n", indent, xmlEscape(path))
	fmt.Fprintf(b, `%s  <stringProp name="HTTPSampler.method">%s</stringProp>`+"\n", indent, xmlEscape(method))
	fmt.Fprintf(b, `%s  <boolProp name="HTTPSampler.follow_redirects">%t</boolProp>`+"\n", indent, follow)
	fmt.Fprintf(b, `%s  <boolProp name="HTTPSampler.use_keepalive">true</boolProp>`+"\n", indent)
	fmt.Fprintf(b, "%s</HTTPSamplerProxy>\n", indent)

	// Sampler children hashTree (Headers, Assertions, Extractors, Timers)
	fmt.Fprintf(b, "%s<hashTree>\n", indent)
	childIndent := indent + "  "
	if len(step.Request.Headers) > 0 {
		writeJMXHeaderManager(b, childIndent, step.Request.Headers)
	}
	for _, a := range step.Assertions {
		writeJMXAssertion(b, childIndent, a)
	}
	for _, ext := range step.Extractors {
		writeJMXExtractor(b, childIndent, ext)
	}
	writeJMXTimer(b, childIndent, step)
	fmt.Fprintf(b, "%s</hashTree>\n", indent)

	// Close controller wrappers in reverse order
	if step.Flow.Condition != "" {
		indent = indent[:len(indent)-2]
		fmt.Fprintf(b, "%s</hashTree>\n", indent)
	}
	if step.Flow.LoopCount > 1 {
		indent = indent[:len(indent)-2]
		fmt.Fprintf(b, "%s</hashTree>\n", indent)
	}
	if step.Flow.OnceOnly {
		indent = indent[:len(indent)-2]
		fmt.Fprintf(b, "%s</hashTree>\n", indent)
	}
}

func writeJMXHeaderManager(b *strings.Builder, indent string, headers []model.KV) {
	fmt.Fprintf(b, `%s<HeaderManager guiclass="HeaderPanel" testclass="HeaderManager" testname="HTTP Header Manager" enabled="true">`+"\n", indent)
	fmt.Fprintf(b, `%s  <collectionProp name="HeaderManager.headers">`+"\n", indent)
	for _, h := range headers {
		if h.Disabled || h.Key == "" {
			continue
		}
		fmt.Fprintf(b, `%s    <elementProp name="%s" elementType="Header">`+"\n", indent, xmlEscape(h.Key))
		fmt.Fprintf(b, `%s      <stringProp name="Header.name">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(h.Key)))
		fmt.Fprintf(b, `%s      <stringProp name="Header.value">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(h.Value)))
		fmt.Fprintf(b, "%s    </elementProp>\n", indent)
	}
	fmt.Fprintf(b, "%s  </collectionProp>\n%s</HeaderManager>\n%s<hashTree/>\n", indent, indent, indent)
}

func writeJMXAssertion(b *strings.Builder, indent string, a Assertion) {
	name := a.Name
	if name == "" {
		name = string(a.Kind)
	}
	switch a.Kind {
	case AssertDuration:
		fmt.Fprintf(b, `%s<DurationAssertion guiclass="DurationAssertionGui" testclass="DurationAssertion" testname="%s" enabled="true">`+"\n", indent, xmlEscape(name))
		fmt.Fprintf(b, `%s  <stringProp name="DurationAssertion.duration">%s</stringProp>`+"\n", indent, xmlEscape(a.Expected))
		fmt.Fprintf(b, "%s</DurationAssertion>\n%s<hashTree/>\n", indent, indent)
	case AssertSize:
		opCode := "5"
		switch a.Operator {
		case OpEquals:
			opCode = "1"
		case OpGT:
			opCode = "3"
		case OpLT:
			opCode = "4"
		case OpGTE:
			opCode = "5"
		case OpLTE:
			opCode = "6"
		}
		fmt.Fprintf(b, `%s<SizeAssertion guiclass="SizeAssertionGui" testclass="SizeAssertion" testname="%s" enabled="true">`+"\n", indent, xmlEscape(name))
		fmt.Fprintf(b, `%s  <stringProp name="SizeAssertion.size">%s</stringProp>`+"\n", indent, xmlEscape(a.Expected))
		fmt.Fprintf(b, `%s  <intProp name="SizeAssertion.operator">%s</intProp>`+"\n", indent, opCode)
		fmt.Fprintf(b, "%s</SizeAssertion>\n%s<hashTree/>\n", indent, indent)
	case AssertJSONPath:
		validate := a.Operator != OpExists
		isRegex := a.Operator == OpRegex
		fmt.Fprintf(b, `%s<JSONPathAssertion guiclass="JSONPathAssertionGui" testclass="JSONPathAssertion" testname="%s" enabled="true">`+"\n", indent, xmlEscape(name))
		fmt.Fprintf(b, `%s  <stringProp name="JSON_PATH">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(a.Field)))
		fmt.Fprintf(b, `%s  <stringProp name="EXPECTED_VALUE">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(a.Expected)))
		fmt.Fprintf(b, `%s  <boolProp name="JSONVALIDATION">%t</boolProp>`+"\n", indent, validate)
		fmt.Fprintf(b, `%s  <boolProp name="ISREGEX">%t</boolProp>`+"\n", indent, isRegex)
		fmt.Fprintf(b, `%s  <boolProp name="INVERT">%t</boolProp>`+"\n", indent, a.Negate)
		fmt.Fprintf(b, "%s</JSONPathAssertion>\n%s<hashTree/>\n", indent, indent)
	default:
		field := "Assertion.response_data"
		if a.Kind == AssertStatus {
			field = "Assertion.response_code"
		} else if a.Kind == AssertHeader {
			field = "Assertion.response_headers"
		}
		testType := 16
		switch a.Operator {
		case OpEquals:
			testType = 8
		case OpRegex:
			testType = 2
		}
		if a.Negate {
			testType |= 4
		}
		fmt.Fprintf(b, `%s<ResponseAssertion guiclass="AssertionGui" testclass="ResponseAssertion" testname="%s" enabled="true">`+"\n", indent, xmlEscape(name))
		fmt.Fprintf(b, `%s  <collectionProp name="Asserion.test_strings">`+"\n", indent)
		fmt.Fprintf(b, `%s    <stringProp name="0">%s</stringProp>`+"\n", indent, xmlEscape(RevaVarsToJMeter(a.Expected)))
		fmt.Fprintf(b, "%s  </collectionProp>\n", indent)
		fmt.Fprintf(b, `%s  <stringProp name="Assertion.test_field">%s</stringProp>`+"\n", indent, field)
		fmt.Fprintf(b, `%s  <boolProp name="Assertion.assume_success">%t</boolProp>`+"\n", indent, a.AssumeSuccess)
		fmt.Fprintf(b, `%s  <intProp name="Assertion.test_type">%d</intProp>`+"\n", indent, testType)
		fmt.Fprintf(b, "%s</ResponseAssertion>\n%s<hashTree/>\n", indent, indent)
	}
}

func writeJMXExtractor(b *strings.Builder, indent string, ext Extractor) {
	switch ext.Kind {
	case ExtractJSON:
		fmt.Fprintf(b, `%s<JSONPostProcessor guiclass="JSONPostProcessorGui" testclass="JSONPostProcessor" testname="JSON Extractor: %s" enabled="true">`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="JSONPostProcessor.referenceNames">%s</stringProp>`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="JSONPostProcessor.jsonPathExprs">%s</stringProp>`+"\n", indent, xmlEscape(ext.Source))
		fmt.Fprintf(b, `%s  <stringProp name="JSONPostProcessor.match_numbers">%d</stringProp>`+"\n", indent, max(1, ext.MatchNo))
		fmt.Fprintf(b, `%s  <stringProp name="JSONPostProcessor.defaultValues">%s</stringProp>`+"\n", indent, xmlEscape(ext.DefaultValue))
		fmt.Fprintf(b, "%s</JSONPostProcessor>\n%s<hashTree/>\n", indent, indent)
	case ExtractRegex:
		tmpl := ext.Template
		if tmpl == "" {
			tmpl = "$1$"
		}
		fmt.Fprintf(b, `%s<RegexExtractor guiclass="RegexExtractorGui" testclass="RegexExtractor" testname="Regex Extractor: %s" enabled="true">`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="RegexExtractor.refname">%s</stringProp>`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="RegexExtractor.regex">%s</stringProp>`+"\n", indent, xmlEscape(ext.Source))
		fmt.Fprintf(b, `%s  <stringProp name="RegexExtractor.template">%s</stringProp>`+"\n", indent, xmlEscape(tmpl))
		fmt.Fprintf(b, `%s  <stringProp name="RegexExtractor.match_number">%d</stringProp>`+"\n", indent, max(1, ext.MatchNo))
		fmt.Fprintf(b, `%s  <stringProp name="RegexExtractor.default">%s</stringProp>`+"\n", indent, xmlEscape(ext.DefaultValue))
		fmt.Fprintf(b, "%s</RegexExtractor>\n%s<hashTree/>\n", indent, indent)
	case ExtractBoundary:
		fmt.Fprintf(b, `%s<BoundaryExtractor guiclass="BoundaryExtractorGui" testclass="BoundaryExtractor" testname="Boundary Extractor: %s" enabled="true">`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="BoundaryExtractor.refname">%s</stringProp>`+"\n", indent, xmlEscape(ext.Name))
		fmt.Fprintf(b, `%s  <stringProp name="BoundaryExtractor.lboundary">%s</stringProp>`+"\n", indent, xmlEscape(ext.Source))
		fmt.Fprintf(b, `%s  <stringProp name="BoundaryExtractor.rboundary">%s</stringProp>`+"\n", indent, xmlEscape(ext.RightBoundary))
		fmt.Fprintf(b, `%s  <stringProp name="BoundaryExtractor.match_number">%d</stringProp>`+"\n", indent, max(1, ext.MatchNo))
		fmt.Fprintf(b, `%s  <stringProp name="BoundaryExtractor.default">%s</stringProp>`+"\n", indent, xmlEscape(ext.DefaultValue))
		fmt.Fprintf(b, "%s</BoundaryExtractor>\n%s<hashTree/>\n", indent, indent)
	}
}

func writeJMXTimer(b *strings.Builder, indent string, step Step) {
	if step.Timer.RendezvousUsers > 1 {
		fmt.Fprintf(b, `%s<SyncTimer guiclass="TestBeanGUI" testclass="SyncTimer" testname="Synchronizing Timer" enabled="true">`+"\n", indent)
		fmt.Fprintf(b, `%s  <intProp name="groupSize">%d</intProp>`+"\n", indent, step.Timer.RendezvousUsers)
		fmt.Fprintf(b, `%s  <longProp name="timeoutInMs">%d</longProp>`+"\n", indent, step.Timer.RendezvousTimeoutMs)
		fmt.Fprintf(b, "%s</SyncTimer>\n%s<hashTree/>\n", indent, indent)
	}
	delay := step.Timer.DelayMs
	if delay <= 0 {
		delay = step.ThinkTimeMs
	}
	if delay <= 0 && step.Timer.RangeMs <= 0 {
		return
	}
	switch step.Timer.Kind {
	case TimerUniform:
		fmt.Fprintf(b, `%s<UniformRandomTimer guiclass="UniformRandomTimerGui" testclass="UniformRandomTimer" testname="Uniform Random Timer" enabled="true">`+"\n", indent)
		fmt.Fprintf(b, `%s  <stringProp name="ConstantTimer.delay">%d</stringProp>`+"\n", indent, delay)
		fmt.Fprintf(b, `%s  <stringProp name="RandomTimer.range">%d</stringProp>`+"\n", indent, step.Timer.RangeMs)
		fmt.Fprintf(b, "%s</UniformRandomTimer>\n%s<hashTree/>\n", indent, indent)
	case TimerGaussian:
		fmt.Fprintf(b, `%s<GaussianRandomTimer guiclass="GaussianRandomTimerGui" testclass="GaussianRandomTimer" testname="Gaussian Random Timer" enabled="true">`+"\n", indent)
		fmt.Fprintf(b, `%s  <stringProp name="ConstantTimer.delay">%d</stringProp>`+"\n", indent, delay)
		fmt.Fprintf(b, `%s  <stringProp name="RandomTimer.range">%d</stringProp>`+"\n", indent, step.Timer.RangeMs)
		fmt.Fprintf(b, "%s</GaussianRandomTimer>\n%s<hashTree/>\n", indent, indent)
	case TimerPoisson:
		fmt.Fprintf(b, `%s<PoissonRandomTimer guiclass="PoissonRandomTimerGui" testclass="PoissonRandomTimer" testname="Poisson Random Timer" enabled="true">`+"\n", indent)
		fmt.Fprintf(b, `%s  <stringProp name="ConstantTimer.delay">%d</stringProp>`+"\n", indent, delay)
		fmt.Fprintf(b, `%s  <stringProp name="RandomTimer.range">%d</stringProp>`+"\n", indent, step.Timer.RangeMs)
		fmt.Fprintf(b, "%s</PoissonRandomTimer>\n%s<hashTree/>\n", indent, indent)
	default:
		fmt.Fprintf(b, `%s<ConstantTimer guiclass="ConstantTimerGui" testclass="ConstantTimer" testname="Constant Timer" enabled="true">`+"\n", indent)
		fmt.Fprintf(b, `%s  <stringProp name="ConstantTimer.delay">%d</stringProp>`+"\n", indent, delay)
		fmt.Fprintf(b, "%s</ConstantTimer>\n%s<hashTree/>\n", indent, indent)
	}
}

func splitURLForJMX(raw string) (proto, domain, port, path string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "", ""
	}
	if !strings.Contains(raw, "://") {
		return "", "", "", raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", "", raw
	}
	path = u.RequestURI()
	if path == "" {
		path = "/"
	}
	return u.Scheme, u.Hostname(), u.Port(), path
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
