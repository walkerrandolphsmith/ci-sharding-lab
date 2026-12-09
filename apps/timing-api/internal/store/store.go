// Package store keeps historic test timings.
package store

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Timing is one file's duration in one run.
type Timing struct {
	File    string  `json:"file"`
	Seconds float64 `json:"seconds"`
	Tests   int     `json:"tests"`
}

// FileStat is a file's typical duration: the median of its most recent samples.
type FileStat struct {
	File    string  `json:"file"`
	Seconds float64 `json:"seconds"`
	Samples int     `json:"samples"`
}

// Run is one CI run of one project, as exported in a history snapshot.
type Run struct {
	Project   string    `json:"project"`
	RunKey    string    `json:"run_key"`
	Strategy  string    `json:"strategy"`
	CreatedAt time.Time `json:"created_at"`
	Timings   []Timing  `json:"timings"`
}

// History is a portable snapshot of the store. CI saves it between runs
// because the Postgres service container starts empty every time.
type History struct {
	Version int   `json:"version"`
	Runs    []Run `json:"runs"`
}

// HistoryVersion is the snapshot format version.
const HistoryVersion = 1

// Store is implemented by Postgres for real use and by Memory for tests.
type Store interface {
	// RecordTimings adds timings to a run, creating the run on first use.
	// Recording the same file for the same run again replaces it.
	RecordTimings(ctx context.Context, project, runKey, strategy string, timings []Timing) error
	// FileStats returns, for each file of the project, the median of its
	// last `window` recorded durations.
	FileStats(ctx context.Context, project string, window int) ([]FileStat, error)
	// Export returns the most recent `runsPerProject` runs of every project.
	Export(ctx context.Context, runsPerProject int) (History, error)
	// Import merges a snapshot. Runs already present are updated, not duplicated.
	Import(ctx context.Context, h History) error
}

func sortStats(stats []FileStat) {
	slices.SortFunc(stats, func(a, b FileStat) int { return strings.Compare(a.File, b.File) })
}

func medianOf(values []float64) float64 {
	s := slices.Clone(values)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
