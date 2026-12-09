package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Postgres is the production Store.
type Postgres struct {
	pool *pgxpool.Pool
}

// OpenPostgres connects, waits for the database to accept connections, and
// applies pending migrations.
func OpenPostgres(ctx context.Context, url string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err = pool.Ping(ctx); err == nil {
			break
		}
		if time.Now().After(deadline) {
			pool.Close()
			return nil, fmt.Errorf("database not reachable: %w", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	p := &Postgres{pool: pool}
	if err := p.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return p, nil
}

// Close releases the connection pool.
func (p *Postgres) Close() { p.pool.Close() }

// migrate applies every embedded migration that has not run yet, in file
// name order, each in its own transaction. An advisory lock keeps two API
// processes from migrating at once.
func (p *Postgres) migrate(ctx context.Context) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(727274)`); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(727274)`)

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	slices.Sort(names)
	for _, name := range names {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sql, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name)
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func (p *Postgres) RecordTimings(ctx context.Context, project, runKey, strategy string, timings []Timing) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		return recordRun(ctx, tx, project, runKey, strategy, nil, timings, nil)
	})
}

func (p *Postgres) RecordSetups(ctx context.Context, project, runKey, strategy string, setups []Setup) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		return recordRun(ctx, tx, project, runKey, strategy, nil, nil, setups)
	})
}

func recordRun(ctx context.Context, tx pgx.Tx, project, runKey, strategy string, createdAt *time.Time, timings []Timing, setups []Setup) error {
	var runID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO runs (project, run_key, strategy, created_at)
		VALUES ($1, $2, $3, COALESCE($4, now()))
		ON CONFLICT (project, run_key) DO UPDATE
		   SET strategy = EXCLUDED.strategy,
		       created_at = COALESCE($4, runs.created_at)
		RETURNING id`, project, runKey, strategy, createdAt).Scan(&runID)
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, t := range timings {
		batch.Queue(`
			INSERT INTO test_timings (run_id, file, seconds, tests) VALUES ($1, $2, $3, $4)
			ON CONFLICT (run_id, file) DO UPDATE SET seconds = EXCLUDED.seconds, tests = EXCLUDED.tests`,
			runID, t.File, t.Seconds, t.Tests)
	}
	for _, s := range setups {
		batch.Queue(`
			INSERT INTO setup_samples (run_id, shard, seconds) VALUES ($1, $2, $3)
			ON CONFLICT (run_id, shard) DO UPDATE SET seconds = EXCLUDED.seconds`,
			runID, s.Shard, s.Seconds)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func (p *Postgres) SetupStat(ctx context.Context, project string, window int) (SetupStat, error) {
	stat := SetupStat{Project: project}
	var median *float64
	err := p.pool.QueryRow(ctx, `
		SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds), count(*)
		  FROM (SELECT s.seconds
		          FROM setup_samples s
		          JOIN runs r ON r.id = s.run_id
		         WHERE r.project = $1
		         ORDER BY r.created_at DESC, r.id DESC, s.shard
		         LIMIT $2) recent`, project, window).Scan(&median, &stat.Samples)
	if err != nil {
		return SetupStat{}, err
	}
	if median != nil {
		stat.Seconds = *median
	}
	return stat, nil
}

func (p *Postgres) FileStats(ctx context.Context, project string, window int) ([]FileStat, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT file,
		       percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) AS median,
		       count(*) AS samples
		  FROM (SELECT t.file, t.seconds,
		               row_number() OVER (PARTITION BY t.file ORDER BY r.created_at DESC, r.id DESC) AS rn
		          FROM test_timings t
		          JOIN runs r ON r.id = t.run_id
		         WHERE r.project = $1) recent
		 WHERE rn <= $2
		 GROUP BY file
		 ORDER BY file`, project, window)
	if err != nil {
		return nil, err
	}
	stats, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (FileStat, error) {
		var s FileStat
		err := row.Scan(&s.File, &s.Seconds, &s.Samples)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	sortStats(stats)
	return stats, nil
}

func (p *Postgres) Export(ctx context.Context, runsPerProject int) (History, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT r.project, r.run_key, r.strategy, r.created_at,
		       COALESCE((SELECT json_agg(json_build_object('file', t.file, 'seconds', t.seconds, 'tests', t.tests)
		                                 ORDER BY t.file)
		                   FROM test_timings t WHERE t.run_id = r.id), '[]'),
		       COALESCE((SELECT json_agg(json_build_object('shard', s.shard, 'seconds', s.seconds) ORDER BY s.shard)
		                   FROM setup_samples s WHERE s.run_id = r.id), '[]')
		  FROM (SELECT *, row_number() OVER (PARTITION BY project ORDER BY created_at DESC, id DESC) AS rn
		          FROM runs) r
		 WHERE r.rn <= $1
		 ORDER BY r.created_at, r.id`, runsPerProject)
	if err != nil {
		return History{}, err
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) {
		var r Run
		err := row.Scan(&r.Project, &r.RunKey, &r.Strategy, &r.CreatedAt, &r.Timings, &r.Setups)
		if len(r.Setups) == 0 {
			r.Setups = nil
		}
		return r, err
	})
	if err != nil {
		return History{}, err
	}
	if runs == nil {
		runs = []Run{}
	}
	return History{Version: HistoryVersion, Runs: runs}, nil
}

func (p *Postgres) Import(ctx context.Context, h History) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		for _, r := range h.Runs {
			var created *time.Time
			if !r.CreatedAt.IsZero() {
				created = &r.CreatedAt
			}
			if err := recordRun(ctx, tx, r.Project, r.RunKey, r.Strategy, created, r.Timings, r.Setups); err != nil {
				return err
			}
		}
		return nil
	})
}
