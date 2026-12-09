package store

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// Memory is an in-process Store used by unit tests.
type Memory struct {
	mu   sync.Mutex
	runs []*Run
	now  func() time.Time
}

// NewMemory returns an empty Memory store.
func NewMemory() *Memory {
	return &Memory{now: time.Now}
}

func (m *Memory) find(project, runKey string) *Run {
	for _, r := range m.runs {
		if r.Project == project && r.RunKey == runKey {
			return r
		}
	}
	return nil
}

// run returns the run, creating it on first use. Callers hold m.mu.
func (m *Memory) run(project, runKey, strategy string) *Run {
	run := m.find(project, runKey)
	if run == nil {
		// Strictly increasing timestamps keep "most recent" well defined.
		created := m.now()
		if n := len(m.runs); n > 0 && !created.After(m.runs[n-1].CreatedAt) {
			created = m.runs[n-1].CreatedAt.Add(time.Microsecond)
		}
		run = &Run{Project: project, RunKey: runKey, Strategy: strategy, CreatedAt: created}
		m.runs = append(m.runs, run)
	}
	return run
}

func (m *Memory) RecordTimings(_ context.Context, project, runKey, strategy string, timings []Timing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	run := m.run(project, runKey, strategy)
	for _, t := range timings {
		i := slices.IndexFunc(run.Timings, func(x Timing) bool { return x.File == t.File })
		if i >= 0 {
			run.Timings[i] = t
		} else {
			run.Timings = append(run.Timings, t)
		}
	}
	return nil
}

func (m *Memory) RecordSetups(_ context.Context, project, runKey, strategy string, setups []Setup) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	run := m.run(project, runKey, strategy)
	for _, s := range setups {
		i := slices.IndexFunc(run.Setups, func(x Setup) bool { return x.Shard == s.Shard })
		if i >= 0 {
			run.Setups[i] = s
		} else {
			run.Setups = append(run.Setups, s)
		}
	}
	return nil
}

func (m *Memory) SetupStat(_ context.Context, project string, window int) (SetupStat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var samples []float64
	// Newest run first; within a run, in shard order.
	for i := len(m.runs) - 1; i >= 0 && len(samples) < window; i-- {
		r := m.runs[i]
		if r.Project != project {
			continue
		}
		setups := slices.Clone(r.Setups)
		slices.SortFunc(setups, func(a, b Setup) int { return strings.Compare(a.Shard, b.Shard) })
		for _, s := range setups {
			if len(samples) < window {
				samples = append(samples, s.Seconds)
			}
		}
	}
	stat := SetupStat{Project: project, Samples: len(samples)}
	if len(samples) > 0 {
		stat.Seconds = medianOf(samples)
	}
	return stat, nil
}

func (m *Memory) FileStats(_ context.Context, project string, window int) ([]FileStat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	samples := map[string][]float64{}
	// Newest first, so the window keeps the most recent samples.
	for i := len(m.runs) - 1; i >= 0; i-- {
		r := m.runs[i]
		if r.Project != project {
			continue
		}
		for _, t := range r.Timings {
			if len(samples[t.File]) < window {
				samples[t.File] = append(samples[t.File], t.Seconds)
			}
		}
	}
	stats := make([]FileStat, 0, len(samples))
	for f, s := range samples {
		stats = append(stats, FileStat{File: f, Seconds: medianOf(s), Samples: len(s)})
	}
	sortStats(stats)
	return stats, nil
}

func (m *Memory) Export(_ context.Context, runsPerProject int) (History, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := map[string]int{}
	var out []Run
	for i := len(m.runs) - 1; i >= 0; i-- {
		r := m.runs[i]
		if kept[r.Project] >= runsPerProject {
			continue
		}
		kept[r.Project]++
		cp := *r
		cp.Timings = slices.Clone(r.Timings)
		cp.Setups = slices.Clone(r.Setups)
		out = append(out, cp)
	}
	slices.Reverse(out)
	if out == nil {
		out = []Run{}
	}
	return History{Version: HistoryVersion, Runs: out}, nil
}

func (m *Memory) Import(ctx context.Context, h History) error {
	for _, r := range h.Runs {
		if err := m.RecordTimings(ctx, r.Project, r.RunKey, r.Strategy, r.Timings); err != nil {
			return err
		}
		if err := m.RecordSetups(ctx, r.Project, r.RunKey, r.Strategy, r.Setups); err != nil {
			return err
		}
		m.mu.Lock()
		if !r.CreatedAt.IsZero() {
			m.find(r.Project, r.RunKey).CreatedAt = r.CreatedAt
		}
		slices.SortStableFunc(m.runs, func(a, b *Run) int { return a.CreatedAt.Compare(b.CreatedAt) })
		m.mu.Unlock()
	}
	return nil
}
