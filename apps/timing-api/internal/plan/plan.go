// Package plan splits a project's test files into shards.
//
// Two strategies are implemented so they can be compared on the same input:
//
//   - Naive splits the sorted file list into contiguous chunks with the same
//     number of files each. It ignores how long anything takes.
//   - Timing uses historic durations and greedy longest-processing-time-first
//     (LPT) bin packing: take files from slowest to fastest and give each one
//     to the shard with the least work so far.
package plan

import (
	"fmt"
	"slices"
	"sort"
)

// Strategy names accepted by Make.
const (
	Naive  = "naive"
	Timing = "timing"
)

// FallbackSeconds is the estimate for a file when the project has no history
// at all. Any positive constant works: with no information every file looks
// the same, and LPT degrades to an even split by count.
const FallbackSeconds = 1.0

// Shard is one slice of the work.
type Shard struct {
	Index            int      `json:"index"`
	Files            []string `json:"files"`
	EstimatedSeconds float64  `json:"estimated_seconds"`
}

// Plan is the result of splitting files into shards.
type Plan struct {
	Strategy            string   `json:"strategy"`
	Shards              []Shard  `json:"shards"`
	DefaultSeconds      float64  `json:"default_seconds"`
	FilesWithoutHistory []string `json:"files_without_history"`
	// EstimatedCriticalPathSeconds is the estimate for the longest shard. The
	// pipeline waits for that shard, so this is what sharding tries to shrink.
	EstimatedCriticalPathSeconds float64 `json:"estimated_critical_path_seconds"`
}

// Make splits files into the given number of shards with the named strategy.
// history maps a file to its typical duration in seconds. Files that are not
// in the list are ignored, so deleted tests drop out of the plan on their own.
func Make(strategy string, files []string, shards int, history map[string]float64) (Plan, error) {
	if shards < 1 {
		return Plan{}, fmt.Errorf("shards must be at least 1, got %d", shards)
	}
	files = dedupeSorted(files)
	estimate, def, missing := Estimator(files, history)

	var groups [][]string
	switch strategy {
	case Naive:
		groups = splitByCount(files, shards)
	case Timing:
		groups = binPack(files, shards, estimate)
	default:
		return Plan{}, fmt.Errorf("unknown strategy %q (want %q or %q)", strategy, Naive, Timing)
	}

	p := Plan{Strategy: strategy, DefaultSeconds: def, FilesWithoutHistory: missing}
	for i, g := range groups {
		total := 0.0
		for _, f := range g {
			total += estimate(f)
		}
		p.Shards = append(p.Shards, Shard{Index: i, Files: g, EstimatedSeconds: round(total)})
		p.EstimatedCriticalPathSeconds = max(p.EstimatedCriticalPathSeconds, round(total))
	}
	return p, nil
}

// Estimator returns a duration estimate for each file. Files without history
// get the median of the project's known durations, which assumes a new file
// is a typical file. With no history at all they get FallbackSeconds.
func Estimator(files []string, history map[string]float64) (estimate func(string) float64, defaultSeconds float64, missing []string) {
	known := make([]float64, 0, len(history))
	for _, s := range history {
		known = append(known, s)
	}
	defaultSeconds = FallbackSeconds
	if len(known) > 0 {
		defaultSeconds = median(known)
	}
	missing = []string{}
	for _, f := range files {
		if _, ok := history[f]; !ok {
			missing = append(missing, f)
		}
	}
	estimate = func(f string) float64 {
		if s, ok := history[f]; ok {
			return s
		}
		return defaultSeconds
	}
	return estimate, defaultSeconds, missing
}

// splitByCount gives each shard a contiguous run of the sorted list. Shard
// sizes differ by at most one file.
func splitByCount(files []string, shards int) [][]string {
	groups := make([][]string, shards)
	base, extra := len(files)/shards, len(files)%shards
	start := 0
	for i := range groups {
		size := base
		if i < extra {
			size++
		}
		groups[i] = append([]string{}, files[start:start+size]...)
		start += size
	}
	return groups
}

// binPack is greedy LPT: slowest file first, always onto the lightest shard.
// Ties break by name and by shard index, so the same input gives the same plan.
func binPack(files []string, shards int, estimate func(string) float64) [][]string {
	ordered := slices.Clone(files)
	sort.SliceStable(ordered, func(i, j int) bool {
		di, dj := estimate(ordered[i]), estimate(ordered[j])
		if di != dj {
			return di > dj
		}
		return ordered[i] < ordered[j]
	})

	groups := make([][]string, shards)
	totals := make([]float64, shards)
	for i := range groups {
		groups[i] = []string{}
	}
	for _, f := range ordered {
		lightest := 0
		for i := 1; i < shards; i++ {
			if totals[i] < totals[lightest] {
				lightest = i
			}
		}
		groups[lightest] = append(groups[lightest], f)
		totals[lightest] += estimate(f)
	}
	for _, g := range groups {
		slices.Sort(g)
	}
	return groups
}

func dedupeSorted(files []string) []string {
	out := slices.Clone(files)
	slices.Sort(out)
	return slices.Compact(out)
}

func median(values []float64) float64 {
	s := slices.Clone(values)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func round(v float64) float64 {
	return float64(int64(v*1000+0.5)) / 1000
}
