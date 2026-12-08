package importer

import (
	"strings"

	"github.com/runbrick/reva/internal/loadtest"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

func jmxCandidate(input string) bool {
	trimmed := strings.TrimSpace(input)
	if !strings.HasPrefix(trimmed, "<") {
		return false
	}
	return strings.Contains(trimmed, "<jmeterTestPlan")
}

func (c *conversion) jmx(input string) *model.Collection {
	plan, notices, err := loadtest.ImportJMX([]byte(input))
	if err != nil {
		fail("invalid_structure", "$")
	}

	col := &model.Collection{
		Version: model.SchemaVersion,
		ID:      storage.NewID(),
		Name:    strings.TrimSpace(plan.Name),
	}
	if col.Name == "" {
		col.Name = "JMeter Test Plan"
	}
	for _, v := range plan.Variables {
		if v.Key == "" {
			continue
		}
		col.Variables = append(col.Variables, v)
	}

	hasMetadataOmitted := len(notices) > 0 || plan.CSVData.Enabled
	for _, step := range plan.Steps {
		req := step.Request.Clone()
		if req.ID == "" {
			req.ID = storage.NewID()
		}
		if req.Name == "" {
			req.Name = step.Name
		}
		if req.Name == "" {
			req.Name = string(req.Method) + " " + req.URL
		}
		// Apply plan-level default headers when step doesn't specify them.
		if len(plan.DefaultHeaders) > 0 {
			seen := make(map[string]bool, len(req.Headers))
			for _, h := range req.Headers {
				seen[strings.ToLower(h.Key)] = true
			}
			for _, dh := range plan.DefaultHeaders {
				if dh.Key != "" && !seen[strings.ToLower(dh.Key)] {
					req.Headers = append(req.Headers, dh)
				}
			}
		}
		// Split inline query strings into Params for clean editor display.
		if base, q := splitURL(req.URL); len(q) > 0 {
			req.URL = base
			req.Params = append(req.Params, q...)
		}
		if len(step.Assertions) > 0 || len(step.Extractors) > 0 || step.Timer.DelayMs > 0 || step.Flow.OnceOnly || step.Flow.LoopCount > 1 || step.Flow.Condition != "" {
			hasMetadataOmitted = true
		}
		col.Items = append(col.Items, model.Item{
			Type:    model.ItemRequest,
			ID:      storage.NewID(),
			Name:    req.Name,
			Request: &req,
		})
	}
	if hasMetadataOmitted {
		c.warn("metadata_omitted", "$")
	}
	if plan.CSVData.Enabled && plan.CSVData.Path != "" {
		c.warn("local_file_references", "$.csvData")
	}
	return col
}
