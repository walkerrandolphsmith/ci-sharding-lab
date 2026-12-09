package plan

import (
	"reflect"
	"testing"
)

// files is the input for one project, "p". Most tests need only one.
func files(names ...string) map[string][]string { return map[string][]string{"p": names} }

func hist(durations map[string]float64) map[string]map[string]float64 {
	return map[string]map[string]float64{"p": durations}
}

// shardFiles returns each shard's files of project "p".
func shardFiles(p Plan) [][]string {
	out := make([][]string, len(p.Shards))
	for i, s := range p.Shards {
		out[i] = s.Files["p"]
	}
	return out
}

func TestNaiveSplitsSortedFilesIntoContiguousEqualChunks(t *testing.T) {
	p, err := Make(Naive, files("e", "a", "d", "c", "b", "g", "f"), 3, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a", "b", "c"}, {"d", "e"}, {"f", "g"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNaiveIgnoresHistory(t *testing.T) {
	history := hist(map[string]float64{"a": 10, "b": 9, "c": 0.1, "d": 0.1})
	p, _ := Make(Naive, files("a", "b", "c", "d"), 2, history, nil)
	want := [][]string{{"a", "b"}, {"c", "d"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if p.EstimatedCriticalPathSeconds != 19 {
		t.Fatalf("critical path = %v, want 19", p.EstimatedCriticalPathSeconds)
	}
}

func TestTimingSeparatesTheSlowestFiles(t *testing.T) {
	history := hist(map[string]float64{"a": 10, "b": 9, "c": 0.1, "d": 0.1})
	p, _ := Make(Timing, files("a", "b", "c", "d"), 2, history, nil)
	// a (10s) and b (9s) land on different shards. Both small files then go
	// to b's shard, which stays lighter than a's.
	want := [][]string{{"a"}, {"b", "c", "d"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if p.EstimatedCriticalPathSeconds != 10 {
		t.Fatalf("critical path = %v, want 10", p.EstimatedCriticalPathSeconds)
	}
}

func TestTimingIsLongestProcessingTimeFirst(t *testing.T) {
	// 7,5,4,3,1 over two shards: 7 | 5, 4 -> 5+4, 3 -> 7+3, 1 -> 5+4+1.
	history := hist(map[string]float64{"a": 7, "b": 5, "c": 4, "d": 3, "e": 1})
	p, _ := Make(Timing, files("a", "b", "c", "d", "e"), 2, history, nil)
	want := [][]string{{"a", "d"}, {"b", "c", "e"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if p.Shards[0].EstimatedSeconds != 10 || p.Shards[1].EstimatedSeconds != 10 {
		t.Fatalf("estimates = %v, %v", p.Shards[0].EstimatedSeconds, p.Shards[1].EstimatedSeconds)
	}
}

func TestTimingWithoutHistoryFallsBackToAnEvenSplit(t *testing.T) {
	p, _ := Make(Timing, files("a", "b", "c", "d", "e", "f"), 3, nil, nil)
	for _, s := range p.Shards {
		if len(s.Files["p"]) != 2 {
			t.Fatalf("shard %d has %d files, want 2: %v", s.Index, len(s.Files), shardFiles(p))
		}
	}
	if p.DefaultSeconds["p"] != FallbackSeconds {
		t.Fatalf("default = %v, want %v", p.DefaultSeconds, FallbackSeconds)
	}
	if len(p.FilesWithoutHistory["p"]) != 6 {
		t.Fatalf("files without history = %v", p.FilesWithoutHistory)
	}
}

func TestNewFilesAreEstimatedAtTheProjectMedian(t *testing.T) {
	history := hist(map[string]float64{"a": 1, "b": 2, "c": 9})
	p, _ := Make(Timing, files("a", "b", "c", "new"), 2, history, nil)
	if p.DefaultSeconds["p"] != 2 {
		t.Fatalf("default = %v, want median 2", p.DefaultSeconds)
	}
	if !reflect.DeepEqual(p.FilesWithoutHistory, map[string][]string{"p": {"new"}}) {
		t.Fatalf("files without history = %v", p.FilesWithoutHistory)
	}
}

func TestDeletedFilesInHistoryAreIgnored(t *testing.T) {
	history := hist(map[string]float64{"a": 1, "gone": 100})
	p, _ := Make(Timing, files("a"), 2, history, nil)
	if p.EstimatedCriticalPathSeconds != 1 {
		t.Fatalf("critical path = %v, want 1", p.EstimatedCriticalPathSeconds)
	}
}

func TestMoreShardsThanFilesLeavesEmptyShards(t *testing.T) {
	for _, strategy := range []string{Naive, Timing, Setup} {
		p, _ := Make(strategy, files("a", "b"), 4, nil, nil)
		if len(p.Shards) != 4 {
			t.Fatalf("%s: %d shards, want 4", strategy, len(p.Shards))
		}
		empty := 0
		for _, s := range p.Shards {
			if s.Files == nil {
				t.Fatalf("%s: shard %d files is nil, want empty map", strategy, s.Index)
			}
			if s.FileCount == 0 {
				empty++
			}
		}
		if empty != 2 {
			t.Fatalf("%s: %d empty shards, want 2", strategy, empty)
		}
	}
}

func TestPlansAreDeterministic(t *testing.T) {
	history := hist(map[string]float64{"a": 1, "b": 1, "c": 1, "d": 1})
	first, _ := Make(Timing, files("d", "c", "b", "a"), 2, history, nil)
	for range 20 {
		again, _ := Make(Timing, files("a", "b", "c", "d"), 2, history, nil)
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("plans differ: %v vs %v", first, again)
		}
	}
}

func TestProjectsShareOneSetOfShards(t *testing.T) {
	in := map[string][]string{
		"rails": {"spec/slow_spec.rb", "spec/fast_spec.rb"},
		"web":   {"src/slow.test.ts", "src/fast.test.ts"},
	}
	history := map[string]map[string]float64{
		"rails": {"spec/slow_spec.rb": 8, "spec/fast_spec.rb": 1},
		"web":   {"src/slow.test.ts": 9, "src/fast.test.ts": 1},
	}

	// Sorted by project then file, naive cuts rails | web, so each shard
	// holds one project and both slow files share nothing.
	naive, _ := Make(Naive, in, 2, history, nil)
	wantNaive := []map[string][]string{
		{"rails": {"spec/fast_spec.rb", "spec/slow_spec.rb"}},
		{"web": {"src/fast.test.ts", "src/slow.test.ts"}},
	}
	for i, s := range naive.Shards {
		if !reflect.DeepEqual(s.Files, wantNaive[i]) {
			t.Fatalf("naive shard %d = %v, want %v", i, s.Files, wantNaive[i])
		}
	}
	if naive.EstimatedCriticalPathSeconds != 10 {
		t.Fatalf("naive critical path = %v, want 10", naive.EstimatedCriticalPathSeconds)
	}

	// LPT: web slow (9) | rails slow (8), rails fast to the lighter shard
	// (8 -> 9), then web fast breaks the 9-9 tie toward shard 1.
	timing, _ := Make(Timing, in, 2, history, nil)
	wantTiming := []map[string][]string{
		{"web": {"src/fast.test.ts", "src/slow.test.ts"}},
		{"rails": {"spec/fast_spec.rb", "spec/slow_spec.rb"}},
	}
	for i, s := range timing.Shards {
		if !reflect.DeepEqual(s.Files, wantTiming[i]) {
			t.Fatalf("timing shard %d = %v, want %v", i, s.Files, wantTiming[i])
		}
	}
	if timing.EstimatedCriticalPathSeconds != 10 || timing.Shards[1].EstimatedSeconds != 9 {
		t.Fatalf("timing plan = %+v", timing)
	}
}

func TestNewFilesUseTheirOwnProjectsMedian(t *testing.T) {
	in := map[string][]string{"go": {"a", "new"}, "web": {"b", "c", "d"}}
	history := map[string]map[string]float64{"go": {"a": 4}, "web": {"b": 1, "c": 1, "d": 1}}
	p, _ := Make(Timing, in, 1, history, nil)
	if p.DefaultSeconds["go"] != 4 || p.DefaultSeconds["web"] != 1 {
		t.Fatalf("defaults = %v", p.DefaultSeconds)
	}
	if !reflect.DeepEqual(p.FilesWithoutHistory, map[string][]string{"go": {"new"}}) {
		t.Fatalf("files without history = %v", p.FilesWithoutHistory)
	}
	if p.EstimatedCriticalPathSeconds != 11 {
		t.Fatalf("critical path = %v, want 11", p.EstimatedCriticalPathSeconds)
	}
}

// rails: two 3s specs and 5s of setup. web: 4, 4, 1, 1 and no setup.
var clusterIn = map[string][]string{
	"rails": {"spec/a_spec.rb", "spec/b_spec.rb"},
	"web":   {"big-1", "big-2", "small-1", "small-2"},
}
var clusterHistory = map[string]map[string]float64{
	"rails": {"spec/a_spec.rb": 3, "spec/b_spec.rb": 3},
	"web":   {"big-1": 4, "big-2": 4, "small-1": 1, "small-2": 1},
}

func TestSetupKeepsAProjectTogetherWhenItsSetupDominates(t *testing.T) {
	setup := map[string]float64{"rails": 5, "web": 0}

	// Timing ignores setup and gives each shard one rails spec, so both
	// shards pay the rails setup: 4 + 3 + 1 + 5 = 13 each.
	timing, _ := Make(Timing, clusterIn, 2, clusterHistory, setup)
	for _, s := range timing.Shards {
		if len(s.Files["rails"]) != 1 || s.SetupSeconds != 5 {
			t.Fatalf("timing shard %d = %+v", s.Index, s)
		}
	}
	if timing.EstimatedCriticalPathSeconds != 13 {
		t.Fatalf("timing critical path = %v, want 13", timing.EstimatedCriticalPathSeconds)
	}

	// Setup-aware pays the rails setup once: rails 3 + 3 + 5 = 11 against
	// web 4 + 4 + 1 + 1 = 10.
	p, _ := Make(Setup, clusterIn, 2, clusterHistory, setup)
	want := []map[string][]string{
		{"rails": {"spec/a_spec.rb", "spec/b_spec.rb"}},
		{"web": {"big-1", "big-2", "small-1", "small-2"}},
	}
	for i, s := range p.Shards {
		if !reflect.DeepEqual(s.Files, want[i]) {
			t.Fatalf("setup shard %d = %v, want %v", i, s.Files, want[i])
		}
	}
	if p.EstimatedCriticalPathSeconds != 11 || p.Shards[0].SetupSeconds != 5 {
		t.Fatalf("setup plan = %+v", p)
	}
}

func TestSetupSplitsAProjectWhenItsTestsDominate(t *testing.T) {
	// Same files, but rails setup is cheap next to its tests: splitting the
	// two 8s specs beats paying 1s of setup once.
	in := map[string][]string{"rails": {"a", "b"}, "web": {"c", "d"}}
	history := map[string]map[string]float64{"rails": {"a": 8, "b": 8}, "web": {"c": 1, "d": 1}}
	p, _ := Make(Setup, in, 2, history, map[string]float64{"rails": 1, "web": 0})
	for _, s := range p.Shards {
		if len(s.Files["rails"]) != 1 {
			t.Fatalf("shard %d = %v, want one rails spec on each shard", s.Index, s.Files)
		}
	}
	if p.EstimatedCriticalPathSeconds != 10 {
		t.Fatalf("critical path = %v, want 10", p.EstimatedCriticalPathSeconds)
	}
}

func TestSetupWithoutSetupHistoryMatchesTiming(t *testing.T) {
	timing, _ := Make(Timing, clusterIn, 2, clusterHistory, nil)
	setup, _ := Make(Setup, clusterIn, 2, clusterHistory, nil)
	for i := range timing.Shards {
		if !reflect.DeepEqual(timing.Shards[i].Files, setup.Shards[i].Files) {
			t.Fatalf("shard %d: timing %v, setup %v", i, timing.Shards[i].Files, setup.Shards[i].Files)
		}
	}
	if !reflect.DeepEqual(setup.ProjectsWithoutSetup, []string{"rails", "web"}) {
		t.Fatalf("projects without setup = %v", setup.ProjectsWithoutSetup)
	}
}

func TestProjectsWithoutSetupUseTheMedianOfTheOthers(t *testing.T) {
	in := map[string][]string{"a": {"x"}, "b": {"y"}, "c": {"z"}, "new": {"w"}}
	p, _ := Make(Naive, in, 1, nil, map[string]float64{"a": 1, "b": 3, "c": 8})
	if p.ProjectSetupSeconds["new"] != 3 || !reflect.DeepEqual(p.ProjectsWithoutSetup, []string{"new"}) {
		t.Fatalf("setup = %v, without = %v", p.ProjectSetupSeconds, p.ProjectsWithoutSetup)
	}
	// One shard: 4 files at the 1s fallback, plus 1 + 3 + 8 + 3 of setup.
	if p.Shards[0].SetupSeconds != 15 || p.EstimatedCriticalPathSeconds != 19 {
		t.Fatalf("shard = %+v", p.Shards[0])
	}
}

func TestRejectsBadInput(t *testing.T) {
	if _, err := Make(Naive, files("a"), 0, nil, nil); err == nil {
		t.Fatal("want error for zero shards")
	}
	if _, err := Make("alphabet", files("a"), 1, nil, nil); err == nil {
		t.Fatal("want error for unknown strategy")
	}
}
