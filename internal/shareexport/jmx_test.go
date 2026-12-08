package shareexport

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/loadtest"
)

func TestShareExportJMXRedactsAndParses(t *testing.T) {
	col, _ := fixture(t)
	preview, err := Build(col, JMX)
	if err != nil {
		t.Fatalf("Build JMX: %v", err)
	}
	if preview.Included != 3 || len(preview.Data) == 0 {
		t.Fatalf("included=%d dataLen=%d", preview.Included, len(preview.Data))
	}
	text := string(preview.Data)
	for _, sentinel := range []string{"SECRET_", "example.invalid", "{{localToken}}", "{{host}}"} {
		if strings.Contains(text, sentinel) {
			t.Fatalf("private text leaked into JMX export: %s", sentinel)
		}
	}
	if !strings.Contains(text, "<jmeterTestPlan") || !strings.Contains(text, "${REVA_REQUEST_1_URL") {
		t.Fatalf("unexpected JMX content:\n%s", text)
	}
	// Verify exported JMX parses cleanly in both loadtest.ImportJMX and importer.Parse!
	plan, _, err := loadtest.ImportJMX(preview.Data)
	if err != nil {
		t.Fatalf("loadtest.ImportJMX on exported JMX: %v", err)
	}
	if len(plan.Steps) != preview.Included {
		t.Fatalf("parsed steps=%d, want %d", len(plan.Steps), preview.Included)
	}
	res, err := importer.Parse(text)
	if err != nil || res.Kind != importer.KindJMX || res.Collection == nil {
		t.Fatalf("importer.Parse on exported JMX: res=%+v err=%v", res, err)
	}
}
