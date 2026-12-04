package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/request"
)

func TestRunDataReportPassesIterationDataAndInfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(r.Header.Get("X-Iter")))
	}))
	defer srv.Close()

	req := model.NewRequest("r1")
	req.URL = srv.URL
	req.PreScript = `
		pm.request.headers.upsert({
			key: "X-Iter",
			value: pm.iterationData.get("user") + ":" + pm.info.iteration + "/" + pm.info.iterationCount
		});
	`
	req.TestScript = `
		pm.test("iteration info matches", function() {
			var expected = pm.iterationData.get("user") + ":" + pm.info.iteration + "/" + pm.info.iterationCount;
			pm.expect(pm.response.text()).to.equal(expected);
			pm.expect(pm.info.iterationCount).to.equal(2);
		});
	`
	col := model.Collection{
		ID:   "col1",
		Name: "Data Col",
		Items: []model.Item{{
			ID:      req.ID,
			Type:    model.ItemRequest,
			Name:    "req",
			Request: &req,
		}},
	}
	data, err := ReadDataFile(iterationFixture(t, "users.csv", "user\nalice\nbob\n"))
	if err != nil {
		t.Fatal(err)
	}
	snap := NewSnapshot(col, model.DefaultSettings(), nil)
	rep, err := snap.RunDataReport(context.Background(), request.New(), Options{}, data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Outcome != Passed || len(rep.Requests) != 2 || rep.Counts.Passed != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
