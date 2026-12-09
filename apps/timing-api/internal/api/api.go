// Package api is the HTTP interface of the timing service.
//
//	GET  /healthz                          liveness
//	POST /v1/projects/{project}/runs       record a run's results (JUnit XML or JSON)
//	POST /v1/projects/{project}/setups     record a run's setup time per shard
//	GET  /v1/projects/{project}/timings    typical duration per file, and typical setup
//	POST /v1/plan                          split the files of several projects into shards
//	GET  /v1/history                       export a snapshot (for CI to save)
//	PUT  /v1/history                       import a snapshot (for CI to restore)
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ci-sharding-lab/timing-api/internal/junit"
	"ci-sharding-lab/timing-api/internal/plan"
	"ci-sharding-lab/timing-api/internal/store"
)

// Config tunes how history is read.
type Config struct {
	// Window is how many recent samples per file feed the median.
	Window int
	// ExportRuns is how many recent runs per project a snapshot keeps.
	ExportRuns int
}

// DefaultConfig is used by the server unless overridden by the environment.
var DefaultConfig = Config{Window: 5, ExportRuns: 30}

const maxBody = 16 << 20

var projectName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// New returns the HTTP handler.
func New(s store.Store, cfg Config, log *slog.Logger) http.Handler {
	h := &handler{store: s, cfg: cfg, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/projects/{project}/runs", h.recordRun)
	mux.HandleFunc("POST /v1/projects/{project}/setups", h.recordSetups)
	mux.HandleFunc("GET /v1/projects/{project}/timings", h.timings)
	mux.HandleFunc("POST /v1/plan", h.plan)
	mux.HandleFunc("GET /v1/history", h.exportHistory)
	mux.HandleFunc("PUT /v1/history", h.importHistory)
	return h.logRequests(mux)
}

type handler struct {
	store store.Store
	cfg   Config
	log   *slog.Logger
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (h *handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		h.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start).String())
	})
}

func (h *handler) project(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := r.PathValue("project")
	if !projectName.MatchString(p) {
		writeError(w, http.StatusBadRequest, "invalid project name %q", p)
		return "", false
	}
	return p, true
}

type recordRequest struct {
	RunKey   string         `json:"run_key"`
	Strategy string         `json:"strategy"`
	Timings  []store.Timing `json:"timings"`
}

// recordRun accepts either a JUnit XML body (run key and strategy in the
// query string) or a JSON body with explicit timings.
func (h *handler) recordRun(w http.ResponseWriter, r *http.Request) {
	project, ok := h.project(w, r)
	if !ok {
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxBody)
	req := recordRequest{RunKey: r.URL.Query().Get("run_key"), Strategy: r.URL.Query().Get("strategy")}

	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mediaType {
	case "application/json":
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: %v", err)
			return
		}
	case "application/xml", "text/xml":
		files, err := junit.Parse(body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "%v", err)
			return
		}
		for _, f := range files {
			req.Timings = append(req.Timings, store.Timing{File: f.File, Seconds: f.Seconds, Tests: f.Tests})
		}
	default:
		writeError(w, http.StatusUnsupportedMediaType, "send application/xml (JUnit) or application/json")
		return
	}

	if strings.TrimSpace(req.RunKey) == "" {
		writeError(w, http.StatusBadRequest, "run_key is required")
		return
	}
	for _, t := range req.Timings {
		if t.File == "" || t.Seconds < 0 {
			writeError(w, http.StatusBadRequest, "every timing needs a file and a non-negative duration")
			return
		}
	}
	if err := h.store.RecordTimings(r.Context(), project, req.RunKey, req.Strategy, req.Timings); err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"project": project, "run_key": req.RunKey, "files_recorded": len(req.Timings),
	})
}

type setupsRequest struct {
	RunKey   string        `json:"run_key"`
	Strategy string        `json:"strategy"`
	Setups   []store.Setup `json:"setups"`
}

// recordSetups stores how long each shard of a run took to get the project
// ready for its first test.
func (h *handler) recordSetups(w http.ResponseWriter, r *http.Request) {
	project, ok := h.project(w, r)
	if !ok {
		return
	}
	var req setupsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: %v", err)
		return
	}
	if strings.TrimSpace(req.RunKey) == "" {
		writeError(w, http.StatusBadRequest, "run_key is required")
		return
	}
	for _, s := range req.Setups {
		if s.Shard == "" || s.Seconds < 0 {
			writeError(w, http.StatusBadRequest, "every setup needs a shard and a non-negative duration")
			return
		}
	}
	if err := h.store.RecordSetups(r.Context(), project, req.RunKey, req.Strategy, req.Setups); err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"project": project, "run_key": req.RunKey, "setups_recorded": len(req.Setups),
	})
}

func (h *handler) history(r *http.Request, project string) (map[string]float64, []store.FileStat, error) {
	stats, err := h.store.FileStats(r.Context(), project, h.cfg.Window)
	if err != nil {
		return nil, nil, err
	}
	m := make(map[string]float64, len(stats))
	for _, s := range stats {
		m[s.File] = s.Seconds
	}
	return m, stats, nil
}

func (h *handler) timings(w http.ResponseWriter, r *http.Request) {
	project, ok := h.project(w, r)
	if !ok {
		return
	}
	_, stats, err := h.history(r, project)
	if err != nil {
		h.serverError(w, err)
		return
	}
	setup, err := h.store.SetupStat(r.Context(), project, h.cfg.Window)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "window": h.cfg.Window, "files": stats, "setup": setup})
}

type planRequest struct {
	Shards   int    `json:"shards"`
	Strategy string `json:"strategy"`
	// Files maps each project to its current test files. One plan packs all
	// of them into the same shards.
	Files map[string][]string `json:"files"`
	// Setup optionally replaces the setup history of the listed projects,
	// in seconds. It answers "what if setup cost this much", for example
	// near zero on runners whose image already has every toolchain.
	Setup map[string]float64 `json:"setup"`
}

func (h *handler) plan(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: %v", err)
		return
	}
	if req.Shards < 1 || req.Shards > 256 {
		writeError(w, http.StatusBadRequest, "shards must be between 1 and 256")
		return
	}
	history := make(map[string]map[string]float64, len(req.Files))
	setup := map[string]float64{}
	for project := range req.Files {
		if !projectName.MatchString(project) {
			writeError(w, http.StatusBadRequest, "invalid project name %q", project)
			return
		}
		m, _, err := h.history(r, project)
		if err != nil {
			h.serverError(w, err)
			return
		}
		history[project] = m
		if s, ok := req.Setup[project]; ok {
			if s < 0 {
				writeError(w, http.StatusBadRequest, "setup for %q must not be negative", project)
				return
			}
			setup[project] = s
			continue
		}
		stat, err := h.store.SetupStat(r.Context(), project, h.cfg.Window)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if stat.Samples > 0 {
			setup[project] = stat.Seconds
		}
	}
	p, err := plan.Make(req.Strategy, req.Files, req.Shards, history, setup)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *handler) exportHistory(w http.ResponseWriter, r *http.Request) {
	runs := h.cfg.ExportRuns
	if v := r.URL.Query().Get("runs_per_project"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "runs_per_project must be a positive integer")
			return
		}
		runs = n
	}
	hist, err := h.store.Export(r.Context(), runs)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, hist)
}

func (h *handler) importHistory(w http.ResponseWriter, r *http.Request) {
	var hist store.History
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&hist); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: %v", err)
		return
	}
	if hist.Version != store.HistoryVersion {
		writeError(w, http.StatusBadRequest, "unsupported history version %d", hist.Version)
		return
	}
	for _, run := range hist.Runs {
		if !projectName.MatchString(run.Project) || run.RunKey == "" {
			writeError(w, http.StatusBadRequest, "every run needs a valid project and run_key")
			return
		}
	}
	if err := h.store.Import(r.Context(), hist); err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"runs_imported": len(hist.Runs)})
}

func (h *handler) serverError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	h.log.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
}

// Discard is a logger for tests.
var Discard = slog.New(slog.NewTextHandler(io.Discard, nil))
