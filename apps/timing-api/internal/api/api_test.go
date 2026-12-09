package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ci-sharding-lab/timing-api/internal/store"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(store.NewMemory(), DefaultConfig, Discard))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url, contentType, body string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("response is not JSON: %s", raw)
	}
	return resp.StatusCode, out
}

const shardJUnit = `<testsuites>
  <testsuite name="src/slow.test.ts"><testcase classname="src/slow.test.ts" name="a" time="9"/></testsuite>
  <testsuite name="src/medium.test.ts"><testcase classname="src/medium.test.ts" name="b" time="5"/></testsuite>
  <testsuite name="src/fast-1.test.ts"><testcase classname="src/fast-1.test.ts" name="c" time="0.1"/></testsuite>
  <testsuite name="src/fast-2.test.ts"><testcase classname="src/fast-2.test.ts" name="d" time="0.1"/></testsuite>
</testsuites>`

func TestRecordJUnitThenPlan(t *testing.T) {
	srv := newServer(t)

	status, body := do(t, "POST", srv.URL+"/v1/projects/web/runs?run_key=1-1&strategy=naive", "application/xml", shardJUnit)
	if status != http.StatusCreated || body["files_recorded"].(float64) != 4 {
		t.Fatalf("record: %d %v", status, body)
	}

	status, body = do(t, "GET", srv.URL+"/v1/projects/web/timings", "", "")
	if status != http.StatusOK || len(body["files"].([]any)) != 4 {
		t.Fatalf("timings: %d %v", status, body)
	}

	files := `{"web":["src/fast-1.test.ts","src/fast-2.test.ts","src/medium.test.ts","src/slow.test.ts"]}`
	status, body = do(t, "POST", srv.URL+"/v1/plan", "application/json",
		`{"shards":2,"strategy":"timing","files":`+files+`}`)
	if status != http.StatusOK {
		t.Fatalf("plan: %d %v", status, body)
	}
	if got := body["estimated_critical_path_seconds"].(float64); got != 9 {
		t.Fatalf("timing critical path = %v, want 9", got)
	}

	status, body = do(t, "POST", srv.URL+"/v1/plan", "application/json",
		`{"shards":2,"strategy":"naive","files":`+files+`}`)
	if status != http.StatusOK {
		t.Fatalf("plan: %d %v", status, body)
	}
	// Sorted: fast-1, fast-2 | medium, slow. Naive puts both slow files together.
	if got := body["estimated_critical_path_seconds"].(float64); got != 14 {
		t.Fatalf("naive critical path = %v, want 14", got)
	}
}

func TestPlanSpansProjects(t *testing.T) {
	srv := newServer(t)
	do(t, "POST", srv.URL+"/v1/projects/web/runs?run_key=1-1", "application/xml", shardJUnit)
	do(t, "POST", srv.URL+"/v1/projects/rails/runs", "application/json",
		`{"run_key":"r1","timings":[{"file":"spec/slow_spec.rb","seconds":8,"tests":1}]}`)

	// web: slow 9, medium 5, fast 0.1 x2; rails: slow 8. Three shards put the
	// three slow files apart, whichever project they belong to.
	status, body := do(t, "POST", srv.URL+"/v1/plan", "application/json", `{"shards":3,"strategy":"timing","files":{
		"web":["src/fast-1.test.ts","src/fast-2.test.ts","src/medium.test.ts","src/slow.test.ts"],
		"rails":["spec/slow_spec.rb"]}}`)
	if status != http.StatusOK {
		t.Fatalf("plan: %d %v", status, body)
	}
	if got := body["estimated_critical_path_seconds"].(float64); got != 9 {
		t.Fatalf("critical path = %v, want 9", got)
	}
	shards := body["shards"].([]any)
	second := shards[1].(map[string]any)["files"].(map[string]any)
	if rails := second["rails"].([]any); len(rails) != 1 || rails[0] != "spec/slow_spec.rb" {
		t.Fatalf("shard 2 files = %v, want the rails slow spec", second)
	}
}

func TestSetupHistoryShapesTheSetupPlan(t *testing.T) {
	srv := newServer(t)
	do(t, "POST", srv.URL+"/v1/projects/rails/runs", "application/json",
		`{"run_key":"r1","timings":[{"file":"a","seconds":3},{"file":"b","seconds":3}]}`)
	do(t, "POST", srv.URL+"/v1/projects/web/runs", "application/json",
		`{"run_key":"r1","timings":[{"file":"c","seconds":4},{"file":"d","seconds":4},{"file":"e","seconds":1},{"file":"f","seconds":1}]}`)
	status, body := do(t, "POST", srv.URL+"/v1/projects/rails/setups", "application/json",
		`{"run_key":"r1","strategy":"timing","setups":[{"shard":"timing.shard-0","seconds":5}]}`)
	if status != http.StatusCreated || body["setups_recorded"].(float64) != 1 {
		t.Fatalf("record setups: %d %v", status, body)
	}
	// A project without setup history would be estimated at the median of
	// the others, so give web its own (none).
	do(t, "POST", srv.URL+"/v1/projects/web/setups", "application/json",
		`{"run_key":"r1","strategy":"timing","setups":[{"shard":"timing.shard-1","seconds":0}]}`)
	_, body = do(t, "GET", srv.URL+"/v1/projects/rails/timings", "", "")
	if got := body["setup"].(map[string]any)["seconds"].(float64); got != 5 {
		t.Fatalf("setup = %v, want 5", got)
	}

	files := `{"rails":["a","b"],"web":["c","d","e","f"]}`
	// rails setup (5s) is paid once: rails 3+3+5 = 11, web 4+4+1+1 = 10.
	_, body = do(t, "POST", srv.URL+"/v1/plan", "application/json", `{"shards":2,"strategy":"setup","files":`+files+`}`)
	if got := body["estimated_critical_path_seconds"].(float64); got != 11 {
		t.Fatalf("setup critical path = %v, want 11: %v", got, body)
	}
	// With setup overridden to zero (a prebuilt runner image), it balances
	// the files alone: 4+3+1 = 8 on each shard.
	_, body = do(t, "POST", srv.URL+"/v1/plan", "application/json", `{"shards":2,"strategy":"setup","files":`+files+`,"setup":{"rails":0}}`)
	if got := body["estimated_critical_path_seconds"].(float64); got != 8 {
		t.Fatalf("zero-setup critical path = %v, want 8: %v", got, body)
	}
}

func TestRecordJSONTimings(t *testing.T) {
	srv := newServer(t)
	status, body := do(t, "POST", srv.URL+"/v1/projects/rails/runs", "application/json",
		`{"run_key":"r1","strategy":"timing","timings":[{"file":"spec/a_spec.rb","seconds":2.5,"tests":3}]}`)
	if status != http.StatusCreated {
		t.Fatalf("%d %v", status, body)
	}
}

func TestHistoryRoundTrip(t *testing.T) {
	srv := newServer(t)
	do(t, "POST", srv.URL+"/v1/projects/web/runs?run_key=1-1", "application/xml", shardJUnit)

	resp, err := http.Get(srv.URL + "/v1/history")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	fresh := newServer(t)
	status, body := do(t, "PUT", fresh.URL+"/v1/history", "application/json", string(snapshot))
	if status != http.StatusOK || body["runs_imported"].(float64) != 1 {
		t.Fatalf("import: %d %v", status, body)
	}
	_, body = do(t, "GET", fresh.URL+"/v1/projects/web/timings", "", "")
	if len(body["files"].([]any)) != 4 {
		t.Fatalf("timings after import: %v", body)
	}
}

func TestRejectsBadRequests(t *testing.T) {
	srv := newServer(t)
	cases := []struct {
		name, method, path, contentType, body string
		want                                  int
	}{
		{"missing run key", "POST", "/v1/projects/web/runs", "application/xml", shardJUnit, 400},
		{"not junit", "POST", "/v1/projects/web/runs?run_key=x", "application/xml", "<html/>", 400},
		{"unsupported type", "POST", "/v1/projects/web/runs?run_key=x", "text/plain", "hi", 415},
		{"bad project", "GET", "/v1/projects/..bad/timings", "", "", 400},
		{"zero shards", "POST", "/v1/plan", "application/json", `{"shards":0,"strategy":"naive"}`, 400},
		{"unknown strategy", "POST", "/v1/plan", "application/json", `{"shards":2,"strategy":"random"}`, 400},
		{"setup without run key", "POST", "/v1/projects/rails/setups", "application/json", `{"setups":[{"shard":"s","seconds":1}]}`, 400},
		{"negative setup", "POST", "/v1/projects/rails/setups", "application/json", `{"run_key":"r","setups":[{"shard":"s","seconds":-1}]}`, 400},
		{"bad project in plan", "POST", "/v1/plan", "application/json", `{"shards":2,"strategy":"naive","files":{"..bad":["a"]}}`, 400},
		{"wrong history version", "PUT", "/v1/history", "application/json", `{"version":99,"runs":[]}`, 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if status, body := do(t, c.method, srv.URL+c.path, c.contentType, c.body); status != c.want {
				t.Fatalf("status %d, want %d: %v", status, c.want, body)
			}
		})
	}
}
