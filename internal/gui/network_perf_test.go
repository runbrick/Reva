package gui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/netlog"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
)

func BenchmarkNetworkPaint(b *testing.B) {
	b.Run("Log", func(b *testing.B) {
		b.Setenv("REVA_HOME", b.TempDir())
		a := NewDesktop(fake.New())
		a.Main = PageHistory
		a.ensureP1().historyTab = historyTabNetLog
		for i := range 500 {
			id := fmt.Sprint(i)
			url := "https://example.test/orders/" + id
			a.p1.netlog.Add(netlog.Event{ID: id, Method: model.MethodGet, URL: url, StatusCode: 200, Duration: time.Millisecond})
		}
		d, err := app.NewDriver(a.Config(), nil)
		if err != nil {
			b.Fatal(err)
		}
		defer d.Close()
		for range 4 {
			if err := d.Resize(1440, 900); err != nil {
				b.Fatal(err)
			}
		}
		found := false
		for _, label := range d.Snapshot().Labels {
			if strings.Contains(label.Value, "orders/499") {
				found = true
			}
		}
		if !found {
			b.Fatal("missing newest event")
		}
		for b.Loop() {
			if err := d.Resize(1440, 900); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkResponseFirstPretty(b *testing.B) {
	r := model.Response{Body: []byte("[" + strings.Repeat(`{"id":1,"name":"item"},`, 4999) + `{"id":2,"name":"final"}]`)}
	for b.Loop() {
		var v responseView
		v.prepare(&r)
		body, limited := v.syncCodeView()
		if limited || len(body) < len(r.Body) {
			b.Fatal("incomplete response")
		}
	}
}
