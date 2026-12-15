package gui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestExtractCodeLinksFormats(t *testing.T) {
	t.Run("json strings and escapes", func(t *testing.T) {
		body := "{\n" +
			"  \"file_url_list\": [\n" +
			"    \"http://119.3.193.162:7688/data/shop/red_web/F3_org/2026_12_07/2026_12_07_11.csv\",\n" +
			"    \"https:\\/\\/api.example.test\\/v1\\/export?r=index\\/info\\u0026page=2\"\n" +
			"  ],\n" +
			"  \"invalid\": \"http://\",\n" +
			"  \"other\": \"ftp://example.test/file\"\n" +
			"}"
		links := extractCodeLinks(body, true, false)
		want := []string{
			"http://119.3.193.162:7688/data/shop/red_web/F3_org/2026_12_07/2026_12_07_11.csv",
			"https://api.example.test/v1/export?r=index/info&page=2",
		}
		if len(links) != len(want) {
			t.Fatalf("links = %+v, want %v", links, want)
		}
		for i, w := range want {
			if links[i].url != w {
				t.Errorf("link[%d].url = %q, want %q", i, links[i].url, w)
			}
		}
	})

	t.Run("xml entities", func(t *testing.T) {
		body := `<root><link href="https://example.test/items?a=1&amp;b=2">http://example.test/x?k=1&amp;v=2</link></root>`
		links := extractCodeLinks(body, false, true)
		want := []string{
			"https://example.test/items?a=1&b=2",
			"http://example.test/x?k=1&v=2",
		}
		if len(links) != len(want) {
			t.Fatalf("links = %+v, want %v", links, want)
		}
		for i, w := range want {
			if links[i].url != w {
				t.Errorf("link[%d].url = %q, want %q", i, links[i].url, w)
			}
		}
	})

	t.Run("plain text punctuation and word boundaries", func(t *testing.T) {
		body := "See (https://example.test/docs/page_(1)), and http://127.0.0.1:8080/ok. Ignore myhttp://bad.test."
		links := extractCodeLinks(body, false, false)
		want := []string{
			"https://example.test/docs/page_(1)",
			"http://127.0.0.1:8080/ok",
		}
		if len(links) != len(want) {
			t.Fatalf("links = %+v, want %v", links, want)
		}
		for i, w := range want {
			if links[i].url != w {
				t.Errorf("link[%d].url = %q, want %q", i, links[i].url, w)
			}
		}
	})
}

func findLinkHit(h *harness, targetURL string) (gfx.Hit, bool) {
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Role == gfx.RoleLink && strings.Contains(hit.Label, targetURL) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

func TestResponseBodyClickLinkOpensNewRequestTab(t *testing.T) {
	const (
		csvURL1  = "http://119.3.193.162:7688/data/shop/red_web/F3_org/2026_12_07/2026_12_07_11.csv"
		csvURL2  = "http://119.3.193.162:7688/data/shop/red_web/F3_org/2026_12_07/2026_12_07_12.csv"
		queryURL = "http://119.3.193.162:7688/api_check/web/index.php?r=index/get-data-pack-info&biz_date=2026_12_06"
	)
	body := fmt.Sprintf(`{"code":0,"file_url_list":[%q,%q],"next":%q}`, csvURL1, csvURL2, queryURL)
	h := responseHarness(t, model.Response{
		StatusCode: 200,
		Status:     "200 OK",
		Body:       []byte(body),
		Headers:    []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)
	originTab := h.App.Active()

	hit1, ok := findLinkHit(h, csvURL1)
	if !ok {
		t.Fatalf("missing clickable link hit for %s; hits=%v", csvURL1, h.hitLabels())
	}
	if _, ok := findLinkHit(h, csvURL2); !ok {
		t.Fatalf("missing clickable link hit for %s", csvURL2)
	}

	// Click first link: opens a new GET request tab without overwriting origin tab.
	if err := h.D.Click(hit1.Bounds.X+hit1.Bounds.Width/2, hit1.Bounds.Y+hit1.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if len(h.App.Tabs()) != 2 {
		t.Fatalf("tabs = %d, want 2", len(h.App.Tabs()))
	}
	newTab := h.App.Active()
	if newTab == originTab {
		t.Fatal("clicking link did not activate a new request tab")
	}
	if newTab.Request.Method != model.MethodGet || newTab.Request.URL != csvURL1 {
		t.Fatalf("new tab request = %s %q, want GET %q", newTab.Request.Method, newTab.Request.URL, csvURL1)
	}
	if originTab.Response == nil {
		t.Fatal("origin tab response was lost")
	}

	// Switch back to origin tab and click link with query parameters.
	h.App.active = 0
	responsePaint(h)
	hitQuery, ok := findLinkHit(h, queryURL)
	if !ok {
		t.Fatalf("missing clickable link hit for %s", queryURL)
	}
	if err := h.D.Click(hitQuery.Bounds.X+hitQuery.Bounds.Width/2, hitQuery.Bounds.Y+hitQuery.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if len(h.App.Tabs()) != 3 {
		t.Fatalf("tabs = %d, want 3", len(h.App.Tabs()))
	}
	queryTab := h.App.Active()
	if queryTab.Request.URL != queryURL {
		t.Fatalf("query tab URL = %q, want %q", queryTab.Request.URL, queryURL)
	}
	wantParams := []model.KV{
		{Key: "r", Value: "index/get-data-pack-info"},
		{Key: "biz_date", Value: "2026_12_06"},
	}
	if !reflect.DeepEqual(queryTab.Request.Params, wantParams) {
		t.Fatalf("query tab Params = %#v, want %#v", queryTab.Request.Params, wantParams)
	}

	// Switch back to origin tab, collapse file_url_list, and confirm folded links disappear.
	h.App.active = 0
	responsePaint(h)
	h.click("Collapse line 3")
	if _, ok := findLinkHit(h, csvURL1); ok {
		t.Fatal("link inside collapsed JSON array should not remain clickable")
	}
	h.click("Expand line 3")

	// Verify Raw mode also exposes clickable links.
	h.click(h.App.S.Response.Raw)
	if _, ok := findLinkHit(h, csvURL1); !ok {
		t.Fatal("Raw mode missing clickable link hit")
	}

	// Verify Word Wrap + light/dark + zh/en layout stays clean and links stay clickable.
	h.click(h.App.S.Response.Pretty)
	h.click(h.App.S.Response.Wrap)
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			h.App.ApplySettings(model.Settings{Language: lang, Theme: theme})
			responsePaint(h)
			if _, ok := findLinkHit(h, csvURL1); !ok {
				t.Fatalf("%s/%s wrapped mode missing clickable link hit", lang, theme)
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("%s/%s wrapped links layout problems: %+v", lang, theme, problems)
			}
		}
	}
}

func TestResponseBodyDragSelectOverLinkDoesNotOpenNewTab(t *testing.T) {
	const linkURL = "http://119.3.193.162:7688/data/shop/red_web/F3_org/2026_12_07/2026_12_07_11.csv"
	body := fmt.Sprintf(`{"url":%q}`, linkURL)
	h := responseHarness(t, model.Response{
		StatusCode: 200,
		Status:     "200 OK",
		Body:       []byte(body),
		Headers:    []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)

	hit, ok := findLinkHit(h, linkURL)
	if !ok {
		t.Fatalf("missing link hit for %s", linkURL)
	}
	y := hit.Bounds.Y + hit.Bounds.Height/2
	startX := hit.Bounds.X + 4
	endX := min(hit.Bounds.X+hit.Bounds.Width-4, startX+80)
	if err := h.D.Press(startX, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Move(endX, y); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Release(endX, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if len(h.App.Tabs()) != 1 {
		t.Fatalf("dragging across link opened a new tab: tabs=%d", len(h.App.Tabs()))
	}
	v := h.App.response.views[h.App.Active().ID]
	if v.code.selectedText() == "" {
		t.Fatal("dragging across link did not select text")
	}
}
