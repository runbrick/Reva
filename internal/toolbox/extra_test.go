package toolbox

import (
	"strings"
	"testing"
	"time"
)

func TestParseCron5And6Fields(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	r5, err := ParseCron("*/15 9-17 * * MON-FRI", base, 3)
	if err != nil {
		t.Fatalf("ParseCron 5-field: %v", err)
	}
	if r5.HasSeconds || len(r5.NextRuns) != 3 {
		t.Fatalf("r5 = %+v", r5)
	}
	if r5.NextRuns[0].Hour() != 9 || r5.NextRuns[0].Minute() != 0 {
		t.Fatalf("first run = %v, want 09:00", r5.NextRuns[0])
	}
	if r5.NextRuns[1].Minute() != 15 {
		t.Fatalf("second run = %v, want 09:15", r5.NextRuns[1])
	}

	r6, err := ParseCron("*/10 * * * * *", base, 3)
	if err != nil {
		t.Fatalf("ParseCron 6-field: %v", err)
	}
	if !r6.HasSeconds || len(r6.NextRuns) != 3 {
		t.Fatalf("r6 = %+v", r6)
	}
	if r6.NextRuns[0].Second() != 10 || r6.NextRuns[1].Second() != 20 {
		t.Fatalf("6-field runs = %v", r6.NextRuns)
	}

	if _, err := ParseCron("bad expr", base, 3); err == nil {
		t.Fatalf("expected error for invalid cron")
	}
}

func TestDiffText(t *testing.T) {
	left := "alpha\nbeta\ngamma"
	right := "alpha\nBETA\ngamma\ndelta"
	res := DiffText(left, right)
	if res.Added != 2 || res.Removed != 1 || res.Unchanged != 2 {
		t.Fatalf("counts = +%d -%d =%d", res.Added, res.Removed, res.Unchanged)
	}
	if !strings.Contains(res.Unified, "- beta") || !strings.Contains(res.Unified, "+ BETA") || !strings.Contains(res.Unified, "+ delta") {
		t.Fatalf("unexpected diff:\n%s", res.Unified)
	}
}

func TestFormatSQL(t *testing.T) {
	raw := "select id, name from users left join orders on users.id = orders.user_id where status = 'active' and age >= 18 order by id desc;"
	got := FormatSQL(raw)
	for _, want := range []string{"SELECT", "FROM users", "LEFT JOIN orders", "WHERE status = 'active'", "ORDER BY id DESC;"} {
		if !strings.Contains(got, want) {
			t.Fatalf("FormatSQL missing %q in:\n%s", want, got)
		}
	}
}

func TestParseMarkdown(t *testing.T) {
	src := "# Title\n\nHello world\n\n> Quoted\n\n- Item A\n- Item B\n\n```go\nfmt.Println(1)\n```\n\n---"
	blocks := ParseMarkdown(src)
	if len(blocks) != 7 {
		t.Fatalf("blocks = %d, want 7: %+v", len(blocks), blocks)
	}
	if blocks[0].Kind != MDHeading || blocks[0].Level != 1 || blocks[0].Text != "Title" {
		t.Fatalf("block[0] = %+v", blocks[0])
	}
	if blocks[5].Kind != MDCodeBlock || blocks[5].Lang != "go" {
		t.Fatalf("block[5] = %+v", blocks[5])
	}
	if blocks[6].Kind != MDRule {
		t.Fatalf("block[6] = %+v", blocks[6])
	}
}
