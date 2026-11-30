package toolbox

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronResult holds parsed cron metadata and upcoming trigger times.
type CronResult struct {
	Expression  string
	HasSeconds  bool
	Description string
	NextRuns    []time.Time
}

// ParseCron parses a standard 5-field (min hour dom month dow) or 6-field
// (sec min hour dom month dow) cron expression and computes the next count runs after from.
func ParseCron(expr string, from time.Time, count int) (CronResult, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return CronResult{}, errors.New("empty cron expression")
	}
	if count <= 0 {
		count = 10
	}
	if count > 50 {
		count = 50
	}
	fields := strings.Fields(expr)
	var hasSec bool
	var secF, minF, hourF, domF, monF, dowF string
	switch len(fields) {
	case 5:
		secF, minF, hourF, domF, monF, dowF = "0", fields[0], fields[1], fields[2], fields[3], fields[4]
	case 6:
		hasSec = true
		secF, minF, hourF, domF, monF, dowF = fields[0], fields[1], fields[2], fields[3], fields[4], fields[5]
	default:
		return CronResult{}, fmt.Errorf("expected 5 or 6 cron fields, got %d", len(fields))
	}

	secs, err := parseCronField(secF, 0, 59, nil)
	if err != nil {
		return CronResult{}, fmt.Errorf("second field: %w", err)
	}
	mins, err := parseCronField(minF, 0, 59, nil)
	if err != nil {
		return CronResult{}, fmt.Errorf("minute field: %w", err)
	}
	hours, err := parseCronField(hourF, 0, 23, nil)
	if err != nil {
		return CronResult{}, fmt.Errorf("hour field: %w", err)
	}
	doms, err := parseCronField(domF, 1, 31, nil)
	if err != nil {
		return CronResult{}, fmt.Errorf("day-of-month field: %w", err)
	}
	mons, err := parseCronField(monF, 1, 12, cronMonths)
	if err != nil {
		return CronResult{}, fmt.Errorf("month field: %w", err)
	}
	dows, err := parseCronField(dowF, 0, 7, cronDays)
	if err != nil {
		return CronResult{}, fmt.Errorf("day-of-week field: %w", err)
	}
	if dows[7] {
		dows[0] = true
		delete(dows, 7)
	}

	domWild := domF == "*" || domF == "?"
	dowWild := dowF == "*" || dowF == "?"

	cur := from.Truncate(time.Second).Add(time.Second)
	if !hasSec {
		cur = from.Truncate(time.Minute).Add(time.Minute)
	}
	limit := cur.AddDate(4, 0, 0)
	var runs []time.Time

	for len(runs) < count && cur.Before(limit) {
		if !mons[int(cur.Month())] {
			cur = time.Date(cur.Year(), cur.Month()+1, 1, 0, 0, 0, 0, cur.Location())
			continue
		}
		domMatch := doms[cur.Day()]
		dowMatch := dows[int(cur.Weekday())]
		var dayOK bool
		switch {
		case domWild && dowWild:
			dayOK = true
		case domWild:
			dayOK = dowMatch
		case dowWild:
			dayOK = domMatch
		default:
			dayOK = domMatch || dowMatch
		}
		if !dayOK {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day()+1, 0, 0, 0, 0, cur.Location())
			continue
		}
		if !hours[cur.Hour()] {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour()+1, 0, 0, 0, cur.Location())
			continue
		}
		if !mins[cur.Minute()] {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), cur.Minute()+1, 0, 0, cur.Location())
			continue
		}
		if !secs[cur.Second()] {
			cur = cur.Add(time.Second)
			continue
		}
		runs = append(runs, cur)
		if hasSec {
			cur = cur.Add(time.Second)
		} else {
			cur = cur.Add(time.Minute)
		}
	}

	desc := fmt.Sprintf("min=%s hour=%s dom=%s month=%s dow=%s", minF, hourF, domF, monF, dowF)
	if hasSec {
		desc = "sec=" + secF + " " + desc
	}
	return CronResult{
		Expression:  expr,
		HasSeconds:  hasSec,
		Description: desc,
		NextRuns:    runs,
	}, nil
}

var cronMonths = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var cronDays = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

func parseCronField(field string, minVal, maxVal int, names map[string]int) (map[int]bool, error) {
	out := make(map[int]bool)
	if field == "*" || field == "?" {
		for i := minVal; i <= maxVal; i++ {
			out[i] = true
		}
		return out, nil
	}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, errors.New("empty list element")
		}
		step := 1
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("invalid step %q", stepStr)
			}
			step = n
			part = base
		}
		start, end := minVal, maxVal
		if part != "*" && part != "?" {
			if aStr, bStr, isRange := strings.Cut(part, "-"); isRange {
				a, err := parseCronAtom(aStr, minVal, maxVal, names)
				if err != nil {
					return nil, err
				}
				b, err := parseCronAtom(bStr, minVal, maxVal, names)
				if err != nil {
					return nil, err
				}
				if a > b {
					return nil, fmt.Errorf("range %d-%d is inverted", a, b)
				}
				start, end = a, b
			} else {
				v, err := parseCronAtom(part, minVal, maxVal, names)
				if err != nil {
					return nil, err
				}
				start = v
				if step == 1 {
					end = v
				}
			}
		}
		for i := start; i <= end; i += step {
			out[i] = true
		}
	}
	if len(out) == 0 {
		return nil, errors.New("matches no values")
	}
	return out, nil
}

func parseCronAtom(s string, minVal, maxVal int, names map[string]int) (int, error) {
	u := strings.ToUpper(strings.TrimSpace(s))
	if names != nil {
		if v, ok := names[u]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(u)
	if err != nil || v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %q out of range [%d..%d]", s, minVal, maxVal)
	}
	return v, nil
}

// DiffOp classifies a line in a text diff.
type DiffOp uint8

const (
	DiffEqual DiffOp = iota
	DiffAdded
	DiffRemoved
)

// DiffLine is one line in a line-by-line diff output.
type DiffLine struct {
	Op      DiffOp
	LeftNo  int
	RightNo int
	Text    string
}

// DiffResult summarizes a line-by-line diff between two texts.
type DiffResult struct {
	Lines     []DiffLine
	Added     int
	Removed   int
	Unchanged int
	Unified   string
}

// DiffText computes a line-by-line LCS diff between left and right.
func DiffText(left, right string) DiffResult {
	a := splitLines(left)
	b := splitLines(right)
	m, n := len(a), len(b)

	// DP table for LCS length.
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var res DiffResult
	var out strings.Builder
	i, j := 0, 0
	for i < m || j < n {
		switch {
		case i < m && j < n && a[i] == b[j]:
			res.Lines = append(res.Lines, DiffLine{Op: DiffEqual, LeftNo: i + 1, RightNo: j + 1, Text: a[i]})
			res.Unchanged++
			out.WriteString("  " + a[i] + "\n")
			i++
			j++
		case j < n && (i == m || dp[i][j+1] >= dp[i+1][j]):
			res.Lines = append(res.Lines, DiffLine{Op: DiffAdded, RightNo: j + 1, Text: b[j]})
			res.Added++
			out.WriteString("+ " + b[j] + "\n")
			j++
		default:
			res.Lines = append(res.Lines, DiffLine{Op: DiffRemoved, LeftNo: i + 1, Text: a[i]})
			res.Removed++
			out.WriteString("- " + a[i] + "\n")
			i++
		}
	}
	res.Unified = strings.TrimSuffix(out.String(), "\n")
	return res
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// FormatSQL formats a SQL query with uppercase keywords, clause newlines, and indentation.
func FormatSQL(input string) string {
	tokens := lexSQL(input)
	if len(tokens) == 0 {
		return ""
	}
	var out strings.Builder
	indent := 0
	needSpace := false

	writeNewline := func() {
		out.WriteByte('\n')
		for k := 0; k < indent; k++ {
			out.WriteString("  ")
		}
		needSpace = false
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.kind == sqlTokenLiteral || tok.kind == sqlTokenComment {
			if needSpace {
				out.WriteByte(' ')
			}
			out.WriteString(tok.raw)
			needSpace = true
			continue
		}
		if tok.kind == sqlTokenPunct {
			switch tok.raw {
			case "(":
				if needSpace {
					out.WriteByte(' ')
				}
				out.WriteByte('(')
				indent++
				needSpace = false
			case ")":
				if indent > 0 {
					indent--
				}
				out.WriteByte(')')
				needSpace = true
			case ",":
				out.WriteByte(',')
				writeNewline()
				out.WriteString("  ")
			case ";":
				out.WriteByte(';')
				if i+1 < len(tokens) {
					out.WriteString("\n\n")
				}
				indent = 0
				needSpace = false
			default:
				if needSpace && tok.raw != "." {
					out.WriteByte(' ')
				}
				out.WriteString(tok.raw)
				needSpace = tok.raw != "."
			}
			continue
		}

		upper := strings.ToUpper(tok.raw)
		// Check two-word clauses like GROUP BY, ORDER BY, LEFT JOIN, INSERT INTO, DELETE FROM.
		twoWord := ""
		if i+1 < len(tokens) && tokens[i+1].kind == sqlTokenWord {
			pair := upper + " " + strings.ToUpper(tokens[i+1].raw)
			if sqlTwoWordClauses[pair] {
				twoWord = pair
			}
		}
		if twoWord != "" {
			if out.Len() > 0 {
				writeNewline()
			}
			out.WriteString(twoWord)
			needSpace = true
			i++
			continue
		}
		if sqlClauseKeywords[upper] {
			if out.Len() > 0 {
				writeNewline()
			}
			out.WriteString(upper)
			needSpace = true
			continue
		}
		if sqlSubClauseKeywords[upper] {
			if out.Len() > 0 {
				writeNewline()
				out.WriteString("  ")
			}
			out.WriteString(upper)
			needSpace = true
			continue
		}
		word := tok.raw
		if sqlKeywords[upper] {
			word = upper
		}
		if needSpace {
			out.WriteByte(' ')
		}
		out.WriteString(word)
		needSpace = true
	}
	return strings.TrimSpace(out.String())
}

type sqlTokenKind uint8

const (
	sqlTokenWord sqlTokenKind = iota
	sqlTokenLiteral
	sqlTokenComment
	sqlTokenPunct
)

type sqlToken struct {
	kind sqlTokenKind
	raw  string
}

func lexSQL(s string) []sqlToken {
	var out []sqlToken
	n := len(s)
	i := 0
	for i < n {
		ch := s[i]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			i++
			continue
		}
		// Single-line comment --
		if ch == '-' && i+1 < n && s[i+1] == '-' {
			start := i
			for i < n && s[i] != '\n' {
				i++
			}
			out = append(out, sqlToken{kind: sqlTokenComment, raw: s[start:i]})
			continue
		}
		// String literal '...' or "..."
		if ch == '\'' || ch == '"' {
			quote := ch
			start := i
			i++
			for i < n {
				if s[i] == quote {
					if i+1 < n && s[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			out = append(out, sqlToken{kind: sqlTokenLiteral, raw: s[start:i]})
			continue
		}
		if isSQLWordChar(ch) {
			start := i
			for i < n && isSQLWordChar(s[i]) {
				i++
			}
			out = append(out, sqlToken{kind: sqlTokenWord, raw: s[start:i]})
			continue
		}
		// Two-char operators
		if i+1 < n {
			two := s[i : i+2]
			if two == "<=" || two == ">=" || two == "<>" || two == "!=" || two == "||" {
				out = append(out, sqlToken{kind: sqlTokenPunct, raw: two})
				i += 2
				continue
			}
		}
		out = append(out, sqlToken{kind: sqlTokenPunct, raw: s[i : i+1]})
		i++
	}
	return out
}

func isSQLWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$'
}

var sqlTwoWordClauses = map[string]bool{
	"GROUP BY": true, "ORDER BY": true, "LEFT JOIN": true, "RIGHT JOIN": true,
	"INNER JOIN": true, "OUTER JOIN": true, "FULL JOIN": true, "CROSS JOIN": true,
	"INSERT INTO": true, "DELETE FROM": true, "UNION ALL": true,
}

var sqlClauseKeywords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "HAVING": true, "LIMIT": true,
	"OFFSET": true, "JOIN": true, "VALUES": true, "UPDATE": true, "SET": true,
	"UNION": true, "RETURNING": true,
}

var sqlSubClauseKeywords = map[string]bool{
	"AND": true, "OR": true, "ON": true,
}

var sqlKeywords = map[string]bool{
	"AS": true, "IN": true, "IS": true, "NOT": true, "NULL": true, "LIKE": true,
	"BETWEEN": true, "DISTINCT": true, "ASC": true, "DESC": true, "CASE": true,
	"WHEN": true, "THEN": true, "ELSE": true, "END": true, "COUNT": true,
	"SUM": true, "AVG": true, "MIN": true, "MAX": true, "EXISTS": true,
	"CREATE": true, "TABLE": true, "DROP": true, "ALTER": true, "PRIMARY": true,
	"KEY": true, "TRUE": true, "FALSE": true,
}

// MarkdownKind classifies a parsed Markdown block.
type MarkdownKind uint8

const (
	MDParagraph MarkdownKind = iota
	MDHeading
	MDCodeBlock
	MDListItem
	MDQuote
	MDRule
)

// MarkdownBlock is a structured block parsed from Markdown text for Viva UI rendering.
type MarkdownBlock struct {
	Kind  MarkdownKind
	Level int    // heading level 1..6
	Lang  string // code block language
	Text  string
}

// ParseMarkdown parses Markdown into structured blocks for Viva rendering.
func ParseMarkdown(src string) []MarkdownBlock {
	lines := splitLines(src)
	var blocks []MarkdownBlock
	var para []string
	flushPara := func() {
		if len(para) > 0 {
			blocks = append(blocks, MarkdownBlock{Kind: MDParagraph, Text: strings.Join(para, " ")})
			para = nil
		}
	}

	inCode := false
	codeLang := ""
	var codeLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inCode {
				flushPara()
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				codeLines = nil
			} else {
				blocks = append(blocks, MarkdownBlock{Kind: MDCodeBlock, Lang: codeLang, Text: strings.Join(codeLines, "\n")})
				inCode = false
				codeLang = ""
				codeLines = nil
			}
			continue
		}
		if inCode {
			codeLines = append(codeLines, line)
			continue
		}
		if trimmed == "" {
			flushPara()
			continue
		}
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			flushPara()
			blocks = append(blocks, MarkdownBlock{Kind: MDRule})
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			level := 0
			for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
				level++
			}
			if level > 0 && (level == len(trimmed) || trimmed[level] == ' ') {
				flushPara()
				blocks = append(blocks, MarkdownBlock{Kind: MDHeading, Level: level, Text: strings.TrimSpace(trimmed[level:])})
				continue
			}
		}
		if strings.HasPrefix(trimmed, ">") {
			flushPara()
			blocks = append(blocks, MarkdownBlock{Kind: MDQuote, Text: strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))})
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
			flushPara()
			blocks = append(blocks, MarkdownBlock{Kind: MDListItem, Text: strings.TrimSpace(trimmed[2:])})
			continue
		}
		if dot := strings.Index(trimmed, ". "); dot > 0 && dot <= 3 {
			if _, err := strconv.Atoi(trimmed[:dot]); err == nil {
				flushPara()
				blocks = append(blocks, MarkdownBlock{Kind: MDListItem, Text: trimmed})
				continue
			}
		}
		para = append(para, trimmed)
	}
	if inCode {
		blocks = append(blocks, MarkdownBlock{Kind: MDCodeBlock, Lang: codeLang, Text: strings.Join(codeLines, "\n")})
	}
	flushPara()
	return blocks
}
