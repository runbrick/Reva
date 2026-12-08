package loadtest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
)

// EvaluateAssertions checks all JMeter-style assertions on a completed response.
// It returns failure descriptions and whether any assertion set AssumeSuccess
// (JMeter's "Ignore Status" flag, allowing non-2xx/3xx status codes to pass
// when assertions succeed).
func EvaluateAssertions(assertions []Assertion, resp model.Response, latencyMs float64, vuVars []model.KV) (failures []string, assumeSuccess bool) {
	for _, a := range assertions {
		if a.AssumeSuccess {
			assumeSuccess = true
		}
		if errMsg := evaluateOneAssertion(a, resp, latencyMs, vuVars); errMsg != "" {
			failures = append(failures, errMsg)
		}
	}
	return failures, assumeSuccess
}

func evaluateOneAssertion(a Assertion, resp model.Response, latencyMs float64, vuVars []model.KV) string {
	expected := vars.Expand(a.Expected, vuVars)
	field := vars.Expand(a.Field, vuVars)
	label := a.Name
	if label == "" {
		label = string(a.Kind)
	}
	op := a.Operator
	var passed bool
	var detail string

	switch a.Kind {
	case AssertStatus:
		if op == "" {
			op = OpEquals
		}
		actual := strconv.Itoa(resp.StatusCode)
		passed, detail = evalStringOp(actual, op, expected)
		if !passed {
			detail = fmt.Sprintf("status %s (%s)", actual, detail)
		}

	case AssertBody:
		if op == "" {
			op = OpContains
		}
		passed, detail = evalStringOp(string(resp.Body), op, expected)
		if !passed {
			detail = fmt.Sprintf("body (%s)", detail)
		}

	case AssertHeader:
		if op == "" {
			op = OpContains
		}
		actual, found := findHeader(resp.Headers, field)
		if op == OpExists {
			passed = found
			if !passed {
				detail = fmt.Sprintf("header %q missing", field)
			}
		} else if !found {
			passed = false
			detail = fmt.Sprintf("header %q missing", field)
		} else {
			passed, detail = evalStringOp(actual, op, expected)
			if !passed {
				detail = fmt.Sprintf("header %q=%q (%s)", field, actual, detail)
			}
		}

	case AssertJSONPath:
		if op == "" {
			if expected == "" {
				op = OpExists
			} else {
				op = OpEquals
			}
		}
		actual, found := extractJSONPath(resp.Body, field)
		if op == OpExists {
			passed = found
			if !passed {
				detail = fmt.Sprintf("jsonpath %q not found", field)
			}
		} else if !found {
			passed = false
			detail = fmt.Sprintf("jsonpath %q not found", field)
		} else {
			passed, detail = evalStringOp(actual, op, expected)
			if !passed {
				detail = fmt.Sprintf("jsonpath %q=%q (%s)", field, actual, detail)
			}
		}

	case AssertDuration:
		if op == "" {
			op = OpLTE
		}
		limit, err := strconv.ParseFloat(strings.TrimSpace(expected), 64)
		if err != nil {
			return fmt.Sprintf("%s: invalid duration threshold %q", label, expected)
		}
		passed = evalNumericOp(latencyMs, op, limit)
		if !passed {
			detail = fmt.Sprintf("duration %.1fms not %s %.1fms", latencyMs, op, limit)
		}

	case AssertSize:
		if op == "" {
			op = OpGTE
		}
		limit, err := strconv.ParseFloat(strings.TrimSpace(expected), 64)
		if err != nil {
			return fmt.Sprintf("%s: invalid size threshold %q", label, expected)
		}
		actual := float64(len(resp.Body))
		passed = evalNumericOp(actual, op, limit)
		if !passed {
			detail = fmt.Sprintf("size %.0fB not %s %.0fB", actual, op, limit)
		}

	default:
		return fmt.Sprintf("%s: unsupported assertion kind %q", label, a.Kind)
	}

	if a.Negate {
		passed = !passed
		if !passed {
			detail = fmt.Sprintf("negated assertion matched (%s %q)", op, expected)
		}
	}
	if passed {
		return ""
	}
	return fmt.Sprintf("assert[%s]: %s", label, detail)
}

func evalStringOp(actual string, op AssertionOp, expected string) (bool, string) {
	switch op {
	case OpEquals:
		if actual == expected {
			return true, ""
		}
		return false, fmt.Sprintf("expected == %q", expected)
	case OpContains:
		if strings.Contains(actual, expected) {
			return true, ""
		}
		return false, fmt.Sprintf("expected to contain %q", expected)
	case OpRegex:
		re, err := regexp.Compile(expected)
		if err != nil {
			return false, fmt.Sprintf("invalid regex %q: %v", expected, err)
		}
		if re.MatchString(actual) {
			return true, ""
		}
		return false, fmt.Sprintf("did not match regex %q", expected)
	case OpExists:
		if actual != "" {
			return true, ""
		}
		return false, "expected non-empty value"
	case OpLT, OpLTE, OpGT, OpGTE:
		av, errA := strconv.ParseFloat(strings.TrimSpace(actual), 64)
		ev, errE := strconv.ParseFloat(strings.TrimSpace(expected), 64)
		if errA != nil || errE != nil {
			return false, fmt.Sprintf("non-numeric comparison %q %s %q", actual, op, expected)
		}
		if evalNumericOp(av, op, ev) {
			return true, ""
		}
		return false, fmt.Sprintf("expected %s %s", op, expected)
	default:
		if strings.Contains(actual, expected) {
			return true, ""
		}
		return false, fmt.Sprintf("expected to contain %q", expected)
	}
}

func evalNumericOp(actual float64, op AssertionOp, limit float64) bool {
	switch op {
	case OpEquals:
		return actual == limit
	case OpLT:
		return actual < limit
	case OpLTE:
		return actual <= limit
	case OpGT:
		return actual > limit
	case OpGTE:
		return actual >= limit
	default:
		return actual <= limit
	}
}

func findHeader(headers []model.KV, name string) (string, bool) {
	for _, h := range headers {
		if strings.EqualFold(h.Key, name) {
			return h.Value, true
		}
	}
	return "", false
}

// EvaluateCondition evaluates a JMeter IfController-style condition expression
// after expanding {{var}} placeholders. Supported forms:
//   - empty string => true
//   - "lhs == rhs", "lhs != rhs"
//   - "lhs contains rhs", "lhs !contains rhs"
//   - single value => false if empty, "false", "0", or unresolved "{{...}}"; else true
func EvaluateCondition(expr string, vuVars []model.KV) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	expanded := strings.TrimSpace(vars.Expand(expr, vuVars))
	if lhs, rhs, ok := strings.Cut(expanded, "=="); ok {
		return unquoteCond(lhs) == unquoteCond(rhs)
	}
	if lhs, rhs, ok := strings.Cut(expanded, "!="); ok {
		return unquoteCond(lhs) != unquoteCond(rhs)
	}
	if lhs, rhs, ok := strings.Cut(expanded, " !contains "); ok {
		return !strings.Contains(unquoteCond(lhs), unquoteCond(rhs))
	}
	if lhs, rhs, ok := strings.Cut(expanded, " contains "); ok {
		return strings.Contains(unquoteCond(lhs), unquoteCond(rhs))
	}
	val := unquoteCond(expanded)
	if val == "" || strings.EqualFold(val, "false") || val == "0" {
		return false
	}
	if strings.HasPrefix(val, "{{") && strings.HasSuffix(val, "}}") {
		return false
	}
	return true
}

func unquoteCond(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
