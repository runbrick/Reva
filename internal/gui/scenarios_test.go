package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/shareexport"
)

func TestOrderScenariosAfterRestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		code := 201
		switch {
		case r.Method != "POST" || r.URL.Path != "/v2/orders" || r.Header.Get("X-Case") != r.URL.Query().Get("case"):
			code = 400
		case r.Header.Get("Authorization") == "":
			code = 401
		case r.Header.Get("Authorization") != "Bearer test":
			code = 403
		case string(data) == "0":
			code = 409
		}
		w.WriteHeader(code)
		io.WriteString(w, `{"id":1234,"token":"secret"}`)
	}))
	defer server.Close()
	open := func() *harness {
		st, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		svc := fake.New()
		svc.Collections, svc.History, svc.Requests = st.Collections(), st.History(), request.New()
		return newHarness(t, svc)
	}
	h := open()
	col, err := h.Svc.Collections.Create("Orders")
	if err != nil {
		t.Fatal(err)
	}
	col.Auth = model.Auth{Type: model.AuthBearer, Token: "test"}
	if err = h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	base := model.NewRequest("orders")
	base.Name, base.Method, base.URL, base.Auth.Type = "Orders", model.MethodPost, server.URL+"/orders", model.AuthInherit
	if _, err = h.Svc.Collections.SaveRequest(col.ID, "", base); err != nil {
		t.Fatal(err)
	}
	h.App.OpenRequest(base, col.ID)
	tab := h.App.Active()
	collectionsPaint(h)
	cases := []struct{ name, status, body string }{{"正常下单", "201", "1"}, {"库存不足", "409", "0"}, {"未登录", "401", "1"}}
	for _, c := range cases {
		h.App.switchScenario(tab, "", true, false)
		tab.scenario.name, tab.scenario.expected = c.name, c.status
		tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: c.body}
		tab.Request.Params = []model.KV{{Key: "case", Value: c.status}}
		tab.Request.Headers = []model.KV{{Key: "X-Case", Value: c.status}}
		if c.status == "401" {
			tab.Request.Auth = model.Auth{Type: model.AuthNone, Token: "unused-secret"}
		}
		h.App.RequestSave(tab)
		if tab.Dirty {
			t.Fatal("case not saved")
		}
	}
	h.App.switchScenario(tab, "", false, false)
	if tab.Request.Body.Text != "" || tab.Request.Auth.Type != model.AuthInherit {
		t.Fatal("base changed")
	}
	tab.Request.URL = server.URL + "/v2/orders"
	tab.Dirty = true
	h.App.RequestSave(tab)
	if err = h.Svc.History.Clear(); err != nil {
		t.Fatal(err)
	}
	h = open()
	saved, _ := h.Svc.Collections.Get(col.ID)
	item := model.FindItem(saved.Items, base.ID)
	h.App.OpenRequest(*item.Request, col.ID)
	collectionsPaint(h)
	tab = h.App.Active()
	l := h.App.S.Scenarios()
	for _, c := range cases {
		h.click(l.Title)
		h.click(c.name)
		h.click(h.App.S.Request.SendAccessible)
		h.waitFor(c.name, func() bool { return !tab.Sending && tab.Response != nil })
		collectionsPaint(h)

		if !h.shows(l.Pass) || tab.scenario.expected != c.status {
			t.Fatalf("%s got %d %s", c.name, tab.Response.StatusCode, tab.Err)
		}
	}
	h.click(l.Title)
	h.click(l.Preview)
	h.typeInto(l.ExampleName, "example-secret")
	if strings.Contains(tab.scenario.preview.Body, "1234") {
		t.Fatal("preview leaked")
	}
	h.click(l.Confirm)
	h.click(l.Close)
	// A failed retry must change neither the example nor the expected status.
	tab.Response = &model.Response{StatusCode: 500, Body: []byte("private error")}
	collectionsPaint(h)
	if !h.shows(l.Fail) {
		t.Fatal("missing mismatch")
	}
	h.click(l.Title)
	h.click(l.Preview)
	h.typeInto(l.ExampleName, "example-secret")
	if !h.shows(l.Replace) {
		t.Fatal("replacement not indicated")
	}
	h.click(l.Back)
	h.click(l.Close)
	if tab.scenario.expected != "401" {
		t.Fatal("baseline changed")
	}
	if err = h.Svc.History.Clear(); err != nil {
		t.Fatal(err)
	}
	h = open()
	saved, _ = h.Svc.Collections.Get(col.ID)
	item = model.FindItem(saved.Items, base.ID)
	if len(item.Examples) != 1 || item.Examples[0].Status != 401 || strings.Contains(item.Examples[0].Body, "secret") {
		t.Fatalf("examples %+v", item.Examples)
	}
	// Reads must be detached from both the store and later sends.
	(*item.Scenarios[0].Headers)[0].Value = "mutated"
	second, _ := h.Svc.Collections.Get(col.ID)
	if (*second.Items[0].Scenarios[0].Headers)[0].Value != "201" {
		t.Fatal("store leaked scenario slice")
	}
	h.App.OpenRequest(*item.Request, col.ID)
	collectionsPaint(h)
	h.click(l.Title)
	h.click(cases[0].name)
	h.click(h.App.S.Request.SendAccessible)
	h.waitFor("rerun after clearing history", func() bool { return h.App.Active().Response != nil })
	if h.App.Active().Response.StatusCode != 201 {
		t.Fatal("rerun failed")
	}
	item.Scenarios[0].Headers = &[]model.KV{{Key: "X-Test", Value: "private-value"}}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "unused-secret") {
		t.Fatal("disabled credentials retained")
	}
	parsed, err := importer.Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := parsed.Collection.Items[0]
	if len(got.Scenarios) != 3 || got.Scenarios[2].Auth.Type != model.AuthNone || len(got.Examples) != 1 {
		t.Fatal("lost native cases")
	}
	for _, f := range []shareexport.Format{shareexport.Native, shareexport.Postman, shareexport.Hurl, shareexport.K6, shareexport.JMX} {
		p, err := shareexport.Build(saved, f)
		if err != nil || strings.Contains(string(p.Data), "private-value") || strings.Contains(string(p.Data), "example-secret") {
			t.Fatalf("share %v: %v", f, err)
		}
	}
}

func TestScenarioDraftAndDelete(t *testing.T) {
	h := newHarness(t)
	col, _ := h.Svc.Collections.Create("Test")
	r := model.NewRequest("r")
	r.Name, r.URL = "Orders", "http://example.test/orders"
	_, _ = h.Svc.Collections.SaveRequest(col.ID, "", r)
	h.App.refreshCollections()
	h.App.OpenRequest(r, col.ID)
	collectionsPaint(h)
	tab := h.App.Active()
	l := h.App.S.Scenarios()
	h.click(l.Title)
	h.click(l.New)
	h.typeInto(l.Name, "one")
	h.typeInto(l.Expected, "201")
	h.click(l.Save)
	if tab.Dirty || tab.scenario.original != "one" {
		t.Fatalf("save %+v", tab.scenario)
	}
	tab.Request.Body = model.Body{Mode: model.BodyRaw, Text: "changed"}
	tab.Dirty = true
	collectionsPaint(h)
	h.click(l.Title)
	h.click(l.Base)
	if !tab.Dirty || !tab.scenario.active {
		t.Fatal("lost draft")
	}
	h.click(l.Save)
	h.click(l.Title)
	h.click(l.Base)
	if tab.Request.Body.Text != "" {
		t.Fatal("overwrote base")
	}
	h.click(l.Title)
	h.click("one")
	if tab.Request.Body.Text != "changed" {
		t.Fatal("lost update")
	}
	h.click(l.Title)
	h.click(l.Close)
	h.App.discardRequestTab(tab.ID)
	h.App.reopenRequestTab()
	tab = h.App.Active()
	collectionsPaint(h)
	if !tab.scenario.active || tab.scenario.original != "one" {
		t.Fatal("reopened case became base")
	}
	h.click(l.Title)
	h.click(l.Delete)
	h.click(l.ConfirmDelete)
	saved, _ := h.Svc.Collections.Get(col.ID)
	if tab.scenario.active || len(saved.Items[0].Scenarios) != 0 {
		t.Fatal("not deleted")
	}
}
