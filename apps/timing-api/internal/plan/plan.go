// Package plan splits the test files of one or more projects into shards.
//
// One plan covers every project it is given: files of different projects
// share the same shards, so a shard can hold web, rails and Go tests at once.
//
// Three strategies are implemented so they can be compared on the same
// input:
//
//   - Naive sorts the files (by project, then path) and splits the list into
//     contiguous chunks with the same number of files each. It ignores how
//     long anything takes.
//   - Timing uses historic durations and greedy longest-processing-time-first
//     (LPT) bin packing: take files from slowest to fastest and give each one
//     to the shard with the least work so far.
//   - Setup also counts what a shard pays before a project's first test can
//     run (installing its toolchain, restoring dependencies, booting the
//     runner). A shard costs the setup of each distinct project on it plus
//     the durations of its files, so a file from a project the shard does
//     not run yet also brings that project's setup. It packs greedily by
//     that cost, then moves files or whole project groups off the most
//     expensive shard while that lowers it. With no setup history it falls
//     back to the Timing plan.
//
// Every plan reports the same estimate, setup included, so the strategies
// can be compared on equal terms.
package plan

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
)

// Strategy names accepted by Make.
const (
	Naive  = "naive"
	Timing = "timing"
	Setup  = "setup"
)

// FallbackSeconds is the estimate for a file when its project has no
// history at all. Any positive constant works: with no information every
// file looks the same, and LPT degrades to an even split by count.
const FallbackSeconds = 1.0

// Shard is one slice of the work.
type Shard struct {
	Index int `json:"index"`
	// Files maps a project to the files of that project on this shard.
	// Projects with no files on the shard are left out.
	Files     map[string][]string `json:"files"`
	FileCount int                 `json:"file_count"`
	// SetupSeconds is the setup of every project on the shard.
	SetupSeconds float64 `json:"setup_seconds"`
	// EstimatedSeconds is the shard's setup plus the durations of its files.
	EstimatedSeconds float64 `json:"estimated_seconds"`
}

// Plan is the result of splitting files into shards.
type Plan struct {
	Strategy string  `json:"strategy"`
	Shards   []Shard `json:"shards"`
	// DefaultSeconds is, per project, the estimate used for a file that has
	// no history.
	DefaultSeconds map[string]float64 `json:"default_seconds"`
	// FilesWithoutHistory lists, per project, the files that were estimated
	// at DefaultSeconds. Projects where every file has history are left out.
	FilesWithoutHistory map[string][]string `json:"files_without_history"`
	// ProjectSetupSeconds is the setup estimate used for each project.
	ProjectSetupSeconds map[string]float64 `json:"project_setup_seconds"`
	// ProjectsWithoutSetup lists the projects with no setup history. They
	// are estimated at the median of the projects that have it, or 0 when
	// none has.
	ProjectsWithoutSetup []string `json:"projects_without_setup"`
	// EstimatedCriticalPathSeconds is the estimate for the longest shard. The
	// pipeline waits for that shard, so this is what sharding tries to shrink.
	EstimatedCriticalPathSeconds float64 `json:"estimated_critical_path_seconds"`
}

// test is one file of one project, the unit the planner moves around.
type test struct {
	project, file string
}

func compareTests(a, b test) int {
	return cmp.Or(cmp.Compare(a.project, b.project), cmp.Compare(a.file, b.file))
}

// Make splits the files of every project into the given number of shards
// with the named strategy. files maps a project to its current test files.
// history maps a project to its files' typical durations in seconds, and
// setup maps a project to its typical setup in seconds. Files that are not
// in files are ignored, so deleted tests drop out of the plan on their own.
func Make(strategy string, files map[string][]string, shards int, history map[string]map[string]float64, setup map[string]float64) (Plan, error) {
	if shards < 1 {
		return Plan{}, fmt.Errorf("shards must be at least 1, got %d", shards)
	}
	if strategy != Naive && strategy != Timing && strategy != Setup {
		return Plan{}, fmt.Errorf("unknown strategy %q (want %q, %q or %q)", strategy, Naive, Timing, Setup)
	}

	p := Plan{
		Strategy:             strategy,
		DefaultSeconds:       map[string]float64{},
		FilesWithoutHistory:  map[string][]string{},
		ProjectSetupSeconds:  map[string]float64{},
		ProjectsWithoutSetup: []string{},
	}
	estimates := map[string]func(string) float64{}
	var tests []test
	for project, list := range files {
		list = dedupeSorted(list)
		estimate, def, missing := Estimator(list, history[project])
		estimates[project] = estimate
		p.DefaultSeconds[project] = def
		if len(missing) > 0 {
			p.FilesWithoutHistory[project] = missing
		}
		for _, f := range list {
			tests = append(tests, test{project, f})
		}
	}
	slices.SortFunc(tests, compareTests)
	estimate := func(t test) float64 { return estimates[t.project](t.file) }
	setupOf := setupEstimator(files, setup, &p)

	var groups [][]test
	switch strategy {
	case Naive:
		groups = splitByCount(tests, shards)
	case Timing:
		groups = binPack(tests, shards, estimate)
	case Setup:
		if len(p.ProjectsWithoutSetup) == len(files) {
			// No setup history: nothing to weigh, so plan as Timing does.
			groups = binPack(tests, shards, estimate)
		} else {
			groups = setupPack(tests, shards, estimate, setupOf)
		}
	}

	for i, g := range groups {
		s := Shard{Index: i, Files: map[string][]string{}, FileCount: len(g)}
		total := 0.0
		for _, t := range g {
			if _, seen := s.Files[t.project]; !seen {
				s.SetupSeconds += setupOf(t.project)
			}
			s.Files[t.project] = append(s.Files[t.project], t.file)
			total += estimate(t)
		}
		s.SetupSeconds = round(s.SetupSeconds)
		s.EstimatedSeconds = round(total + s.SetupSeconds)
		p.Shards = append(p.Shards, s)
		p.EstimatedCriticalPathSeconds = max(p.EstimatedCriticalPathSeconds, s.EstimatedSeconds)
	}
	return p, nil
}

// setupEstimator fills in the plan's setup fields and returns the setup
// estimate per project. A project without setup history is estimated at
// the median of the projects that have it, or 0 when none has.
func setupEstimator(files map[string][]string, setup map[string]float64, p *Plan) func(string) float64 {
	var known []float64
	for project := range files {
		if s, ok := setup[project]; ok {
			known = append(known, s)
		}
	}
	def := 0.0
	if len(known) > 0 {
		def = median(known)
	}
	for project := range files {
		if s, ok := setup[project]; ok {
			p.ProjectSetupSeconds[project] = s
		} else {
			p.ProjectSetupSeconds[project] = def
			p.ProjectsWithoutSetup = append(p.ProjectsWithoutSetup, project)
		}
	}
	slices.Sort(p.ProjectsWithoutSetup)
	return func(project string) float64 { return p.ProjectSetupSeconds[project] }
}

// Estimator returns a duration estimate for each file of one project. Files
// without history get the median of the project's known durations, which
// assumes a new file is a typical file. With no history at all they get
// FallbackSeconds.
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
func splitByCount(tests []test, shards int) [][]test {
	groups := make([][]test, shards)
	base, extra := len(tests)/shards, len(tests)%shards
	start := 0
	for i := range groups {
		size := base
		if i < extra {
			size++
		}
		groups[i] = slices.Clone(tests[start : start+size])
		start += size
	}
	return groups
}

// binPack is greedy LPT: slowest file first, always onto the lightest shard.
// Ties break by project and file name and by shard index, so the same input
// gives the same plan.
func binPack(tests []test, shards int, estimate func(test) float64) [][]test {
	ordered := slices.Clone(tests)
	sort.SliceStable(ordered, func(i, j int) bool {
		di, dj := estimate(ordered[i]), estimate(ordered[j])
		if di != dj {
			return di > dj
		}
		return compareTests(ordered[i], ordered[j]) < 0
	})

	groups := make([][]test, shards)
	totals := make([]float64, shards)
	for _, t := range ordered {
		lightest := 0
		for i := 1; i < shards; i++ {
			if totals[i] < totals[lightest] {
				lightest = i
			}
		}
		groups[lightest] = append(groups[lightest], t)
		totals[lightest] += estimate(t)
	}
	for _, g := range groups {
		slices.SortFunc(g, compareTests)
	}
	return groups
}

// load tracks what a shard costs while setupPack fills it.
type load struct {
	tests    []test
	work     float64        // file durations
	projects map[string]int // files per project
}

func (l *load) cost(setupOf func(string) float64) float64 {
	c := l.work
	for p := range l.projects {
		c += setupOf(p)
	}
	return c
}

func (l *load) add(t test, d float64) {
	l.tests = append(l.tests, t)
	l.work += d
	l.projects[t.project]++
}

func (l *load) remove(t test, d float64) {
	i := slices.Index(l.tests, t)
	l.tests = slices.Delete(l.tests, i, i+1)
	l.work -= d
	if l.projects[t.project]--; l.projects[t.project] == 0 {
		delete(l.projects, t.project)
	}
}

// maxBlockedProjects caps how many projects setupPack tries keeping
// together, since it tries every subset of them.
const maxBlockedProjects = 8

// setupPack minimizes the most expensive shard, where a shard costs the
// setup of each distinct project on it plus its file durations.
//
// Whether a project's files should share one shard (paying its setup once)
// or spread out (paying it on several shards) depends on the numbers, so it
// tries both for every project: for each subset of projects, those
// projects' files are packed as one block each and the rest file by file.
// Each try is packed greedily (largest first, onto the shard whose cost
// grows least) and then improved by local moves. The cheapest result wins;
// ties go to the plan that pays less setup in total, then to the first try.
func setupPack(tests []test, shards int, estimate func(test) float64, setupOf func(string) float64) [][]test {
	var projects []string
	for _, t := range tests {
		if len(projects) == 0 || projects[len(projects)-1] != t.project {
			projects = append(projects, t.project)
		}
	}
	tries := 1 << len(projects)
	if len(projects) > maxBlockedProjects {
		tries = 1
	}

	var best []*load
	bestMax, bestTotal := 0.0, 0.0
	for mask := range tries {
		blocked := map[string]bool{}
		for i, p := range projects {
			blocked[p] = mask&(1<<i) != 0
		}
		loads := greedySetup(tests, shards, estimate, setupOf, blocked)
		improve(loads, estimate, setupOf)
		worst, total := 0.0, 0.0
		for _, l := range loads {
			c := l.cost(setupOf)
			worst = max(worst, c)
			total += c
		}
		if best == nil || worst < bestMax-1e-9 || (worst < bestMax+1e-9 && total < bestTotal-1e-9) {
			best, bestMax, bestTotal = loads, worst, total
		}
	}

	groups := make([][]test, shards)
	for i, l := range best {
		groups[i] = slices.SortedFunc(slices.Values(l.tests), compareTests)
	}
	return groups
}

// greedySetup packs items largest first, each onto the shard whose cost
// grows the least. An item is one file, or all files of a blocked project.
// Joining a shard that does not run the item's project yet also pays that
// project's setup. Ties go to the lowest shard index.
func greedySetup(tests []test, shards int, estimate func(test) float64, setupOf func(string) float64, blocked map[string]bool) []*load {
	type item struct {
		tests []test
		work  float64
	}
	var items []item
	blocks := map[string]int{}
	for _, t := range tests {
		if !blocked[t.project] {
			items = append(items, item{[]test{t}, estimate(t)})
			continue
		}
		i, ok := blocks[t.project]
		if !ok {
			i = len(items)
			blocks[t.project] = i
			items = append(items, item{})
		}
		items[i].tests = append(items[i].tests, t)
		items[i].work += estimate(t)
	}
	// Largest first, setup included; ties keep the sorted input order.
	size := func(it item) float64 { return it.work + setupOf(it.tests[0].project) }
	sort.SliceStable(items, func(i, j int) bool { return size(items[i]) > size(items[j]) })

	loads := make([]*load, shards)
	for i := range loads {
		loads[i] = &load{projects: map[string]int{}}
	}
	for _, it := range items {
		p := it.tests[0].project
		best, bestCost := 0, 0.0
		for i, l := range loads {
			c := l.cost(setupOf) + it.work
			if l.projects[p] == 0 {
				c += setupOf(p)
			}
			if i == 0 || c < bestCost-1e-9 {
				best, bestCost = i, c
			}
		}
		for _, t := range it.tests {
			loads[best].add(t, estimate(t))
		}
	}
	return loads
}

// improve moves work off the most expensive shard while that helps: it
// tries moving each single file, and all files of each project, to every
// other shard, and makes the move that leaves the higher of the two shards
// lowest, as long as both end up cheaper than the expensive shard was. Every
// move lowers the sorted list of shard costs, so the loop ends. The cap is a
// safety net.
func improve(loads []*load, estimate func(test) float64, setupOf func(string) float64) {
	move := func(g []test, from, to *load) {
		for _, t := range g {
			from.remove(t, estimate(t))
			to.add(t, estimate(t))
		}
	}
	for range 10_000 {
		top := 0
		for i, l := range loads {
			if l.cost(setupOf) > loads[top].cost(setupOf)+1e-9 {
				top = i
			}
		}
		from := loads[top]
		limit := from.cost(setupOf)

		var groups [][]test
		byProject := map[string][]test{}
		for _, t := range slices.SortedFunc(slices.Values(from.tests), compareTests) {
			groups = append(groups, []test{t})
			byProject[t.project] = append(byProject[t.project], t)
		}
		for _, p := range slices.Sorted(maps.Keys(byProject)) {
			if g := byProject[p]; len(g) > 1 {
				groups = append(groups, g)
			}
		}

		bestTo, bestGroup, bestMax := -1, []test(nil), limit-1e-9
		for _, g := range groups {
			for i, to := range loads {
				if i == top {
					continue
				}
				move(g, from, to)
				worst := max(from.cost(setupOf), to.cost(setupOf))
				move(g, to, from)
				if worst < bestMax-1e-9 {
					bestTo, bestGroup, bestMax = i, g, worst
				}
			}
		}
		if bestTo < 0 {
			return
		}
		move(bestGroup, from, loads[bestTo])
	}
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
