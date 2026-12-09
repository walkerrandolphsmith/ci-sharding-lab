package store

import (
	"context"
	"os"
	"testing"
)

// Every Store implementation must pass the same contract. The Postgres run
// needs a database and only happens when TEST_DATABASE_URL is set (the
// `integration-test` target sets it). The unit test target runs Memory only.
func stores(t *testing.T) map[string]func(t *testing.T) Store {
	return map[string]func(t *testing.T) Store{
		"memory": func(t *testing.T) Store { return NewMemory() },
		"postgres": func(t *testing.T) Store {
			url := os.Getenv("TEST_DATABASE_URL")
			if url == "" {
				t.Skip("TEST_DATABASE_URL not set")
			}
			ctx := context.Background()
			p, err := OpenPostgres(ctx, url)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.pool.Exec(ctx, `TRUNCATE runs CASCADE`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			return p
		},
	}
}

func TestStoreContract(t *testing.T) {
	for name, open := range stores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()

			t.Run("median of the most recent samples", func(t *testing.T) {
				s := open(t)
				for i, secs := range []float64{100, 1, 2, 3} {
					run := string(rune('a' + i))
					if err := s.RecordTimings(ctx, "web", run, "timing", []Timing{{File: "f", Seconds: secs}}); err != nil {
						t.Fatal(err)
					}
				}
				stats, err := s.FileStats(ctx, "web", 3)
				if err != nil {
					t.Fatal(err)
				}
				// The window of 3 drops the oldest sample (100).
				if len(stats) != 1 || stats[0].Seconds != 2 || stats[0].Samples != 3 {
					t.Fatalf("stats = %+v", stats)
				}
			})

			t.Run("shards of one run fill in the same run", func(t *testing.T) {
				s := open(t)
				_ = s.RecordTimings(ctx, "web", "run-1", "naive", []Timing{{File: "a", Seconds: 1}})
				_ = s.RecordTimings(ctx, "web", "run-1", "naive", []Timing{{File: "b", Seconds: 2}})
				_ = s.RecordTimings(ctx, "web", "run-1", "naive", []Timing{{File: "a", Seconds: 3}})
				h, err := s.Export(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}
				if len(h.Runs) != 1 || len(h.Runs[0].Timings) != 2 {
					t.Fatalf("history = %+v", h)
				}
				stats, _ := s.FileStats(ctx, "web", 5)
				if stats[0].File != "a" || stats[0].Seconds != 3 {
					t.Fatalf("re-recorded file should be replaced: %+v", stats)
				}
			})

			t.Run("projects are separate", func(t *testing.T) {
				s := open(t)
				_ = s.RecordTimings(ctx, "web", "r", "", []Timing{{File: "a", Seconds: 1}})
				_ = s.RecordTimings(ctx, "rails", "r", "", []Timing{{File: "b", Seconds: 1}})
				stats, _ := s.FileStats(ctx, "rails", 5)
				if len(stats) != 1 || stats[0].File != "b" {
					t.Fatalf("stats = %+v", stats)
				}
			})

			t.Run("export then import round trips", func(t *testing.T) {
				src := open(t)
				_ = src.RecordTimings(ctx, "web", "r1", "naive", []Timing{{File: "a", Seconds: 1, Tests: 2}})
				_ = src.RecordTimings(ctx, "web", "r2", "timing", []Timing{{File: "a", Seconds: 3, Tests: 2}})
				h, err := src.Export(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}
				dst := NewMemory()
				if err := dst.Import(ctx, h); err != nil {
					t.Fatal(err)
				}
				if err := dst.Import(ctx, h); err != nil { // importing twice must not duplicate
					t.Fatal(err)
				}
				again, _ := dst.Export(ctx, 10)
				if len(again.Runs) != 2 || again.Runs[0].RunKey != "r1" || again.Runs[1].RunKey != "r2" {
					t.Fatalf("round trip = %+v", again)
				}
				stats, _ := dst.FileStats(ctx, "web", 5)
				if stats[0].Seconds != 2 || stats[0].Samples != 2 {
					t.Fatalf("stats after import = %+v", stats)
				}
			})

			t.Run("setup is the median of the most recent samples", func(t *testing.T) {
				s := open(t)
				if stat, err := s.SetupStat(ctx, "rails", 5); err != nil || stat.Samples != 0 {
					t.Fatalf("empty setup stat = %+v, %v", stat, err)
				}
				_ = s.RecordSetups(ctx, "rails", "r1", "timing", []Setup{{Shard: "timing.shard-0", Seconds: 100}})
				_ = s.RecordSetups(ctx, "rails", "r2", "timing", []Setup{{Shard: "timing.shard-0", Seconds: 4}, {Shard: "timing.shard-1", Seconds: 6}})
				_ = s.RecordSetups(ctx, "rails", "r3", "naive", []Setup{{Shard: "naive.shard-2", Seconds: 5}})
				_ = s.RecordSetups(ctx, "rails", "r3", "naive", []Setup{{Shard: "naive.shard-2", Seconds: 3}}) // replaces
				_ = s.RecordSetups(ctx, "web", "r3", "naive", []Setup{{Shard: "naive.shard-0", Seconds: 50}})
				stat, err := s.SetupStat(ctx, "rails", 3)
				if err != nil {
					t.Fatal(err)
				}
				// The window of 3 keeps 3 (r3), 4 and 6 (r2) and drops 100 (r1).
				if stat.Seconds != 4 || stat.Samples != 3 {
					t.Fatalf("stat = %+v", stat)
				}
			})

			t.Run("setups round trip through export and import", func(t *testing.T) {
				src := open(t)
				_ = src.RecordTimings(ctx, "rails", "r1", "timing", []Timing{{File: "a", Seconds: 1}})
				_ = src.RecordSetups(ctx, "rails", "r1", "timing", []Setup{{Shard: "timing.shard-1", Seconds: 7}})
				h, err := src.Export(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}
				if len(h.Runs) != 1 || len(h.Runs[0].Setups) != 1 {
					t.Fatalf("export = %+v", h)
				}
				dst := NewMemory()
				if err := dst.Import(ctx, h); err != nil {
					t.Fatal(err)
				}
				if stat, _ := dst.SetupStat(ctx, "rails", 5); stat.Seconds != 7 || stat.Samples != 1 {
					t.Fatalf("stat after import = %+v", stat)
				}
			})

			t.Run("export keeps only the most recent runs", func(t *testing.T) {
				s := open(t)
				for _, run := range []string{"r1", "r2", "r3"} {
					_ = s.RecordTimings(ctx, "web", run, "", []Timing{{File: "a", Seconds: 1}})
				}
				h, _ := s.Export(ctx, 2)
				if len(h.Runs) != 2 || h.Runs[0].RunKey != "r2" || h.Runs[1].RunKey != "r3" {
					t.Fatalf("history = %+v", h.Runs)
				}
			})
		})
	}
}
