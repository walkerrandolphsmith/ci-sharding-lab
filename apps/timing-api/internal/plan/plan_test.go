package plan

import (
	"reflect"
	"testing"
)

func files(names ...string) []string { return names }

func shardFiles(p Plan) [][]string {
	out := make([][]string, len(p.Shards))
	for i, s := range p.Shards {
		out[i] = s.Files
	}
	return out
}

func TestNaiveSplitsSortedFilesIntoContiguousEqualChunks(t *testing.T) {
	p, err := Make(Naive, files("e", "a", "d", "c", "b", "g", "f"), 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a", "b", "c"}, {"d", "e"}, {"f", "g"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNaiveIgnoresHistory(t *testing.T) {
	history := map[string]float64{"a": 10, "b": 9, "c": 0.1, "d": 0.1}
	p, _ := Make(Naive, files("a", "b", "c", "d"), 2, history)
	want := [][]string{{"a", "b"}, {"c", "d"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if p.EstimatedCriticalPathSeconds != 19 {
		t.Fatalf("critical path = %v, want 19", p.EstimatedCriticalPathSeconds)
	}
}

func TestTimingSeparatesTheSlowestFiles(t *testing.T) {
	history := map[string]float64{"a": 10, "b": 9, "c": 0.1, "d": 0.1}
	p, _ := Make(Timing, files("a", "b", "c", "d"), 2, history)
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
	history := map[string]float64{"a": 7, "b": 5, "c": 4, "d": 3, "e": 1}
	p, _ := Make(Timing, files("a", "b", "c", "d", "e"), 2, history)
	want := [][]string{{"a", "d"}, {"b", "c", "e"}}
	if got := shardFiles(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if p.Shards[0].EstimatedSeconds != 10 || p.Shards[1].EstimatedSeconds != 10 {
		t.Fatalf("estimates = %v, %v", p.Shards[0].EstimatedSeconds, p.Shards[1].EstimatedSeconds)
	}
}

func TestTimingWithoutHistoryFallsBackToAnEvenSplit(t *testing.T) {
	p, _ := Make(Timing, files("a", "b", "c", "d", "e", "f"), 3, nil)
	for _, s := range p.Shards {
		if len(s.Files) != 2 {
			t.Fatalf("shard %d has %d files, want 2: %v", s.Index, len(s.Files), shardFiles(p))
		}
	}
	if p.DefaultSeconds != FallbackSeconds {
		t.Fatalf("default = %v, want %v", p.DefaultSeconds, FallbackSeconds)
	}
	if len(p.FilesWithoutHistory) != 6 {
		t.Fatalf("files without history = %v", p.FilesWithoutHistory)
	}
}

func TestNewFilesAreEstimatedAtTheProjectMedian(t *testing.T) {
	history := map[string]float64{"a": 1, "b": 2, "c": 9}
	p, _ := Make(Timing, files("a", "b", "c", "new"), 2, history)
	if p.DefaultSeconds != 2 {
		t.Fatalf("default = %v, want median 2", p.DefaultSeconds)
	}
	if !reflect.DeepEqual(p.FilesWithoutHistory, []string{"new"}) {
		t.Fatalf("files without history = %v", p.FilesWithoutHistory)
	}
}

func TestDeletedFilesInHistoryAreIgnored(t *testing.T) {
	history := map[string]float64{"a": 1, "gone": 100}
	p, _ := Make(Timing, files("a"), 2, history)
	if p.EstimatedCriticalPathSeconds != 1 {
		t.Fatalf("critical path = %v, want 1", p.EstimatedCriticalPathSeconds)
	}
}

func TestMoreShardsThanFilesLeavesEmptyShards(t *testing.T) {
	for _, strategy := range []string{Naive, Timing} {
		p, _ := Make(strategy, files("a", "b"), 4, nil)
		if len(p.Shards) != 4 {
			t.Fatalf("%s: %d shards, want 4", strategy, len(p.Shards))
		}
		empty := 0
		for _, s := range p.Shards {
			if s.Files == nil {
				t.Fatalf("%s: shard %d files is nil, want empty slice", strategy, s.Index)
			}
			if len(s.Files) == 0 {
				empty++
			}
		}
		if empty != 2 {
			t.Fatalf("%s: %d empty shards, want 2", strategy, empty)
		}
	}
}

func TestPlansAreDeterministic(t *testing.T) {
	history := map[string]float64{"a": 1, "b": 1, "c": 1, "d": 1}
	first, _ := Make(Timing, files("d", "c", "b", "a"), 2, history)
	for range 20 {
		again, _ := Make(Timing, files("a", "b", "c", "d"), 2, history)
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("plans differ: %v vs %v", first, again)
		}
	}
}

func TestRejectsBadInput(t *testing.T) {
	if _, err := Make(Naive, files("a"), 0, nil); err == nil {
		t.Fatal("want error for zero shards")
	}
	if _, err := Make("alphabet", files("a"), 1, nil); err == nil {
		t.Fatal("want error for unknown strategy")
	}
}
