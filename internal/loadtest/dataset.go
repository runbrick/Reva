package loadtest

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/runbrick/reva/internal/model"
)

const maxCSVBytes = 16 << 20

// CSVFeed provides thread-safe row iteration modeled after JMeter's CSVDataSet.
type CSVFeed struct {
	headers         []string
	rows            [][]string
	recycle         bool
	stopThreadOnEOF bool
	shareMode       CSVShareMode

	mu            sync.Mutex
	sharedCursor  int
	threadCursors map[int]int
}

// NewCSVFeed loads and parses a CSVDataSet from file path or inline CSV text.
// Returns (nil, nil) if cfg is not enabled or has no source.
func NewCSVFeed(cfg CSVDataSet) (*CSVFeed, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	var src io.Reader
	if strings.TrimSpace(cfg.Path) != "" {
		f, err := os.Open(cfg.Path)
		if err != nil {
			return nil, fmt.Errorf("open CSV data set: %w", err)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxCSVBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read CSV data set: %w", err)
		}
		if len(data) > maxCSVBytes {
			return nil, errors.New("CSV data set exceeds 16 MiB limit")
		}
		src = strings.NewReader(strings.TrimPrefix(string(data), "\xef\xbb\xbf"))
	} else if strings.TrimSpace(cfg.Inline) != "" {
		src = strings.NewReader(strings.TrimPrefix(cfg.Inline, "\xef\xbb\xbf"))
	} else {
		return nil, nil
	}

	r := csv.NewReader(src)
	r.FieldsPerRecord = -1
	if cfg.Delimiter != "" {
		delim := cfg.Delimiter
		if delim == `\t` {
			delim = "\t"
		}
		if ru, _ := utf8.DecodeRuneInString(delim); ru != utf8.RuneError {
			r.Comma = ru
		}
	}
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse CSV data set: %w", err)
	}
	if len(records) == 0 {
		return nil, errors.New("CSV data set is empty")
	}

	var headers []string
	startIdx := 0
	if strings.TrimSpace(cfg.Variables) != "" {
		for _, part := range strings.Split(cfg.Variables, ",") {
			headers = append(headers, strings.TrimSpace(part))
		}
		if cfg.IgnoreFirstLine {
			startIdx = 1
		}
	} else {
		for _, h := range records[0] {
			headers = append(headers, strings.TrimSpace(h))
		}
		startIdx = 1
	}
	if startIdx >= len(records) {
		return nil, errors.New("CSV data set has no data rows")
	}
	rows := records[startIdx:]
	share := cfg.ShareMode
	if share == "" {
		share = CSVShareAll
	}
	return &CSVFeed{
		headers:         headers,
		rows:            rows,
		recycle:         cfg.RecycleOnEOF,
		stopThreadOnEOF: cfg.StopThreadOnEOF,
		shareMode:       share,
		threadCursors:   make(map[int]int),
	}, nil
}

// Next returns the next row's variables for vuID.
// When EOF is reached and RecycleOnEOF is false:
//   - if StopThreadOnEOF is true, returns (nil, false) telling the VU to stop;
//   - otherwise returns "<EOF>" for each variable (JMeter's EOFVALUE semantics) and true.
func (f *CSVFeed) Next(vuID int) ([]model.KV, bool) {
	if f == nil || len(f.rows) == 0 {
		return nil, true
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	var idx int
	if f.shareMode == CSVShareThread {
		idx = f.threadCursors[vuID]
		if idx >= len(f.rows) {
			if f.recycle {
				idx = 0
			} else if f.stopThreadOnEOF {
				return nil, false
			} else {
				return f.eofRow(), true
			}
		}
		f.threadCursors[vuID] = idx + 1
	} else {
		idx = f.sharedCursor
		if idx >= len(f.rows) {
			if f.recycle {
				idx = 0
			} else if f.stopThreadOnEOF {
				return nil, false
			} else {
				return f.eofRow(), true
			}
		}
		f.sharedCursor = idx + 1
	}

	row := f.rows[idx]
	out := make([]model.KV, 0, len(f.headers))
	for i, name := range f.headers {
		if name == "" {
			continue
		}
		val := ""
		if i < len(row) {
			val = row[i]
		}
		out = append(out, model.KV{Key: name, Value: val})
	}
	return out, true
}

func (f *CSVFeed) eofRow() []model.KV {
	out := make([]model.KV, 0, len(f.headers))
	for _, name := range f.headers {
		if name != "" {
			out = append(out, model.KV{Key: name, Value: "<EOF>"})
		}
	}
	return out
}
