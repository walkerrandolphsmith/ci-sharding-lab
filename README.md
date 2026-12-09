# CI sharding lab

This lab shows why a slow CI stage needs to run in parallel, and why the way
you split it matters as much as splitting it at all. An Nx monorepo holds a
Next.js app, a Rails app and a small Go API. Each has a unit test suite with
a few artificially slow tests. A GitHub Actions pipeline runs the suites of
the affected projects across several shards and compares two ways of
choosing which files go to which shard:

- **naive**: sort the files and give every shard the same number of them
- **timing-based**: look up how long each file took in earlier runs and
  pack the files so every shard has about the same amount of work

The Go project is the timing API. It stores historic test durations in
Postgres and returns shard plans. In CI it runs next to a Postgres service
container, and the history is carried from run to run in the Actions cache.

Everything in the evidence section was produced on one machine with
`make evidence`. The workflow is checked with actionlint, and its planning
job was run locally with [act](https://github.com/nektos/act). It has not run
on GitHub yet.

- [The concept](#the-concept)
- [How the lab is built](#how-the-lab-is-built)
- [Evidence: a run of the lab](#evidence-a-run-of-the-lab)
- [Run it yourself](#run-it-yourself)
- [Repository layout](#repository-layout)
- [Known limitations](#known-limitations)
- [Possible extensions](#possible-extensions)

## The concept

**A serial stage takes as long as all of its tests added up.** A test suite
that grows by a few seconds a week becomes the slowest step of every pull
request without anyone deciding it should. The fix is to split the suite
into shards that run on separate runners at the same time.

**A sharded stage takes as long as its slowest shard.** The pipeline can't
move on until every shard is done, so the longest shard is the stage's
critical path. Splitting only helps as much as it shortens that one shard.
Every shard also pays a fixed setup cost (checkout, installing dependencies,
booting the test runner), so more shards is not free.

**Equal file counts are not equal work.** Most tests are fast and a few are
slow. Splitting by count ignores that, and slow tests tend to sit together:
they share a directory like `spec/integration`, so a sorted list puts them
next to each other, and a count-based split hands them to the same shard.
That shard runs long while the others finish early and sit idle.

**Timing-based bin packing balances the work.** Given each file's typical
duration, the planner uses greedy longest-processing-time-first (LPT)
packing: take the files from slowest to fastest and give each one to the
shard with the least work so far. The slowest files end up on different
shards, and the many fast files fill the gaps. LPT is simple, deterministic
and provably close to the best possible split (within 4/3 of optimal). No
split can beat the larger of two numbers: the slowest single file, and the
total divided by the shard count. The lab prints that lower bound next to
both strategies.

**History has to persist between runs.** A CI job starts on a clean machine.
The Postgres service container is empty every time, so without help every
run would be the first run and timing-based planning would have nothing to
go on. With no history every file looks the same, and LPT falls back to
dealing files out in turn. Sometimes that happens to split the slow files,
often it doesn't. So the last job of every run exports the history and
saves it, and the first job of the next run restores it before planning.

**New and deleted files are handled from the current file list.** The
planner is always given the files that exist right now. A file with no
history is estimated at the median duration of the project's known files,
which assumes a new test is a typical test. A file that was deleted is
simply never asked about. Each file's typical duration is the median of its
last five recorded runs, so one noisy run doesn't swing the plan.

## How the lab is built

```mermaid
flowchart LR
  subgraph PLAN["plan job"]
    A["nx show projects --affected"] --> L["list test files<br/>(each project's list-tests target)"]
    R["restore history<br/>(actions/cache)"] --> I["import into timing API<br/>(Postgres service container)"]
    L --> P["POST /plan per project<br/>naive and timing"]
    I --> P
  end

  subgraph TEST["test jobs (matrix)"]
    S1["web naive 1/3"]
    S2["web timing 1/3"]
    S3["rails timing 2/3"]
    S4["..."]
  end

  subgraph RECORD["record job"]
    G["ingest every shard's JUnit<br/>(timing API + Postgres)"] --> C["compare strategies<br/>(job summary)"]
    G --> E["export history"] --> SV["save history<br/>(actions/cache)"]
  end

  P -- "shard plan artifact<br/>+ matrix" --> TEST
  TEST -- "JUnit + wall time<br/>artifacts" --> G
  SV -. "next run" .-> R
```

### Three projects

| Project | Stack | Test runner | Unit of sharding |
|---|---|---|---|
| `apps/web` | Next.js 16.5.1, TypeScript 6.0.3 | Vitest 5.1.2, JUnit reporter | test file |
| `apps/rails` | Rails 8.1.4.1 (API only), Ruby 4.0.9 | RSpec Rails 8.1.0, rspec_junit_formatter | spec file |
| `apps/timing-api` | Go 1.27.4, pgx, Postgres 18.7 | `go test` via gotestsum, JUnit | Go package |

Every project has the same two Nx targets, so the pipeline treats them the
same way:

- `list-tests` prints the project's test files, one per line, sorted.
- `test` runs the unit tests and writes JUnit XML. With `SHARD_FILES` set to
  a file listing paths, it runs only those. `JUNIT_FILE` sets where the
  report goes (default `dist/junit/<project>/all.xml`).

Inside a shard, files run one at a time (Vitest `fileParallelism: false`,
RSpec's default, `go test -p 1`), like a single-core runner. That keeps the
arithmetic visible: a shard takes as long as its files added up, plus a
second or so to start Nx and the test runner.

The slow tests are labeled as artificial in their names and in a shared
helper (`apps/web/src/test-support/artificial-delay.ts`,
`apps/rails/spec/support/artificial_delay.rb`, and
`TestArtificiallySlowLargeReport` in the Go JUnit parser tests). Each one
sleeps to stand in for slow work a real suite does.

| Project | Files | Serial total | Artificially slow files |
|---|---|---|---|
| web | 12 | 22.9s | `pdf-export` 9s, `checkout-flow` 7s, `search-index` 6s |
| rails | 12 | 20.0s | `integration/inventory_sync` 8s, `integration/report_export` 6s, `integration/csv_import` 5s |
| timing-api | 4 packages | 4.0s | `internal/junit` 4s |

The web slow files are spread through the alphabet. The rails slow files
share the `spec/integration` directory, which is a common real layout and
the worst case for a split by count.

### The timing API

A small HTTP service in Go (`apps/timing-api`). The schema is applied by
embedded SQL migrations when it starts.

| Method and path | Purpose |
|---|---|
| `POST /v1/projects/{project}/runs?run_key=…&strategy=…` | Record a shard's JUnit XML (or a JSON list of timings). Shards of the same run fill in the same run. |
| `GET /v1/projects/{project}/timings` | Typical duration per file: the median of its last 5 samples. |
| `POST /v1/projects/{project}/plan` | Body `{"shards": 3, "strategy": "naive" or "timing", "files": [...]}`. Returns the files and estimated duration of each shard. |
| `GET /v1/history`, `PUT /v1/history` | Export and import a JSON snapshot. This is what CI saves between runs. |
| `GET /healthz` | Liveness. |

The two strategies live in `internal/plan`. Naive sorts the files and cuts
the list into contiguous chunks whose sizes differ by at most one. Timing
is LPT as described above, with ties broken by file name and shard index so
the same input always gives the same plan. Both are covered by unit tests,
and the Postgres store passes the same contract tests as the in-memory one
(`make check`).

### The pipeline

`.github/workflows/sharded-tests.yml` runs on pull requests, on pushes to
`main`, and by hand.

1. **plan** checks out the full history (`fetch-depth: 0`) and runs
   `nx show projects --affected --base=<PR base SHA> --head=<PR head SHA>
   --withTarget=test`. Pushes to `main`, manual runs, and pull requests that
   change the workflow or `tools/shard/` test every project, because the
   pipeline belongs to no Nx project.
   It builds and starts the timing API against a Postgres service container,
   restores the newest `timing-history-*` cache, imports it, and asks the API
   for a plan per affected project and strategy. The plans go up as an
   artifact, and the job outputs a matrix with one entry per shard.
2. **test** runs once per matrix entry. It installs only the toolchain its
   project needs, downloads the plan, and runs `nx run <project>:test` with
   `SHARD_FILES` pointing at its list. It uploads the JUnit report and its
   measured wall time.
3. **record** starts a fresh API and Postgres, restores and imports the
   same history, ingests every shard's JUnit, and writes the comparison table
   to the job summary. Then it exports the history and saves it under a new
   cache key (caches can't be overwritten), and uploads it as an artifact too.

Pull requests run both strategies side by side so every run is a
comparison. A manual run can choose `naive`, `timing` or `both`. Runs on
`main` matter for the history: a pull request can only restore caches from
its own branch and from the default branch, so `main` is where every new
pull request gets its starting history.

The shard counts are in `tools/shard/config.json` (web 3, rails 3,
timing-api 2). The client that plans, runs, ingests and reports is
`tools/shard/cli.mjs`, plain Node with no dependencies, and the local
Makefile uses the same commands as the workflow.

## Evidence: a run of the lab

Produced by `make evidence` on an Apple Silicon laptop with the versions
listed under [Run it yourself](#run-it-yourself). It deletes the local
history, then runs the whole comparison twice and captures the terminal
output of each step. The text captures are in [docs/evidence](docs/evidence)
and the images in [docs/images](docs/images). Captures are scrubbed of the
checkout path and user name before they are written.

Each comparison plans both strategies from the same history, then runs all
naive shards in parallel, then all timing-based shards in parallel. "Wall"
is the whole `nx run <project>:test` process for one shard, including
starting Nx and the test runner. "Tests" is the sum of test case times in
the shard's JUnit report.

### 1. First run, with no history

![make compare with an empty history](docs/images/01-cold-start.png)

| Project | Shards | Naive longest shard | Timing longest shard | Saved |
|---|---|---|---|---|
| rails | 3 | 20.1s | 10.0s | 10.1s (50%) |
| web | 3 | 15.8s | 13.8s | 2.1s (13%) |
| timing-api | 2 | 5.1s | 5.0s | 0.0s (0%) |

![Run 1 wall time per shard](docs/images/01-cold-start-shards.svg)

With no history every file is estimated at the same 1.0s, so the timing
strategy can only deal files out in turn. For rails that happens to work:
the three slow integration specs are next to each other in the sorted list,
so dealing them out puts one on each shard. For web it doesn't:
`checkout-flow` and `search-index` land on the same shard and it runs 13.8s.
Naive puts all three rails integration specs on shard 1 (20.1s) while the
other two shards finish in about a second.

### 2. Second run, planned from the first run's history

![make compare with history](docs/images/02-with-history.png)

| Project | Shards | Naive longest shard | Timing longest shard | Saved |
|---|---|---|---|---|
| rails | 3 | 20.0s | 9.0s | 11.0s (55%) |
| web | 3 | 15.8s | 9.6s | 6.2s (39%) |
| timing-api | 2 | 5.0s | 4.7s | 0.3s (7%) |

![Run 2 wall time per shard](docs/images/02-with-history-shards.svg)

Per shard, wall time with test time in parentheses:

| Shard | rails naive | rails timing | web naive | web timing |
|---|---|---|---|---|
| 1 | 4 files, 20.0s (19.0s) | 1 file, 9.0s (8.0s) | 4 files, 8.1s (7.3s) | 1 file, 9.6s (9.0s) |
| 2 | 4 files, 1.0s (0.0s) | 2 files, 7.0s (6.0s) | 4 files, 1.2s (0.5s) | 1 file, 7.6s (7.0s) |
| 3 | 4 files, 2.0s (1.0s) | 9 files, 7.0s (6.0s) | 4 files, 15.8s (15.0s) | 10 files, 8.0s (6.9s) |

Now the planner knows the durations. Each slow file gets a shard of its own
and the fast files fill in around them. Naive still gives every shard four
files, so its longest shards don't change. The timing-based shards are within
about two seconds of each other, and the longest one is the slowest single
file plus startup. The rails stage drops from 20.0s to 9.0s with the same
three runners. The timing-api project has one slow package out of four, so
both strategies are bound by that package and the difference is noise.

The full per-shard tables and file lists are in
[docs/evidence/01-cold-start.md](docs/evidence/01-cold-start.md) and
[docs/evidence/02-with-history.md](docs/evidence/02-with-history.md).

### 3. Shard count versus the longest shard

![make simulate](docs/images/03-simulate.png)

`make simulate` asks the API for plans at 2 to 6 shards and prints the
estimated longest shard, without running anything. For rails, naive needs
six shards to get under 19s, because the integration specs stay together
until the chunks are smaller than three files. Timing-based reaches the lower
bound (8.0s, the slowest file) at three shards. Past that point extra shards
only add setup cost. Splitting the slowest file itself is the next lever.

### 4. Losing and restoring the history

![make history-demo](docs/images/04-history-demo.png)

This replays what CI does around the empty service container. Export the
history, wipe the database, plan web: every file is "without history", all
estimates are the same, and the two slow files `checkout-flow` and
`search-index` share shard 2. Import the snapshot and plan again: the three
slow files are each on their own shard. This is why the workflow saves the
history at the end of every run and restores it at the start of the next.

### Running the workflow with act

The workflow passes actionlint (with shellcheck). Under act, the whole
`plan` job ran: Postgres service container, timing API, cache restore,
affected projects, both plans and a 16-entry shard matrix. act's built-in
artifact server doesn't accept uploads from `actions/upload-artifact` v7, so
the `test` and `record` jobs didn't start there. They run the same
`run-shard`, `ingest`, `report` and `history` commands as the local runs
above. Details and a log excerpt are in
[docs/evidence/act-run.md](docs/evidence/act-run.md). GitHub-hosted results
will be added once the repository is published.

## Run it yourself

Tool versions used for the evidence above. The repository pins them where it
can: `.nvmrc`, `apps/rails/.ruby-version`, `apps/rails/Gemfile.lock`,
`apps/timing-api/go.mod`, `package-lock.json`, and image tags in
`compose.yaml` and the workflow.

| Tool | Version |
|---|---|
| Node.js | 26.13.1 |
| Nx | 24.1.1 |
| Ruby | 4.0.9 |
| Rails | 8.1.4.1 |
| Go | 1.27.4 |
| Postgres (image) | 18.7-alpine |
| Docker | 29 with Compose v2 |
| actionlint (optional) | 1.7.12 |
| freeze (only for `make evidence`) | any recent |

```sh
make install     # npm ci, bundle install, go mod download
make up          # Postgres and the timing API on localhost:8080
make compare     # plan both strategies, run every shard, record, report
make compare     # again: now the timing plan uses the first run's history
make simulate    # estimated longest shard for 2 to 6 shards
```

Other targets:

| Target | What it does |
|---|---|
| `make test` | Run every project's tests unsharded, JUnit in `dist/junit/` |
| `make seed` | `make test`, then record those results as history |
| `make plan` | Plan both strategies and print the estimates |
| `make history-demo` | Export, wipe, plan cold, import, plan warm |
| `make evidence` | Reset and regenerate everything under `docs/` |
| `make lint` | actionlint, gofmt and go vet, shellcheck |
| `make check` | `make lint`, then the Go store tests against the compose Postgres |
| `make down` / `make reset` | Stop the stack, keeping or deleting the history |

The client can also be used directly, for example
`node tools/shard/cli.mjs plan --projects rails --strategies timing --shards 4`.
Plans are written to `dist/shard-plan/` and results to `dist/shard-results/`.

To try the pipeline on GitHub, push the repository and open a pull request
that touches one project. Only that project's shards run. The first run on a
new repository has no history, so expect results like run 1 above, and run 2
onward like run 2. The job summary of the `record` job holds the comparison.

## Repository layout

```text
.github/workflows/sharded-tests.yml   plan, test (matrix) and record jobs
apps/web/                             Next.js app, Vitest unit tests
  src/lib/*.test.ts                   12 test files, 3 artificially slow
  scripts/{list-tests,test}.sh        the Nx targets' commands
apps/rails/                           Rails API app, RSpec
  spec/integration/                   the 3 artificially slow specs
  scripts/{list-tests,test}.sh
apps/timing-api/                      Go timing API
  cmd/timing-api/                     HTTP server
  internal/plan/                      naive and LPT strategies
  internal/junit/                     JUnit to per-file durations
  internal/store/                     Postgres and in-memory stores, migrations
  internal/api/                       HTTP handlers
tools/shard/cli.mjs                   client used by CI and the Makefile
tools/shard/config.json               shard count per project
tools/evidence/                       evidence script, history demo, chart
docs/evidence/                        captured output and reports
docs/images/                          rendered captures and charts
compose.yaml                          local Postgres and timing API
nx.json, project.json files           Nx workspace
```

## Known limitations

- **The cache is per repository and it expires.** GitHub evicts caches that
  haven't been used for 7 days and evicts the oldest when a repository goes
  over its cache quota. A pull request only sees caches from its own branch
  and the default branch. When the history is gone, the next run is a cold
  start. The `record` job also uploads the history as an artifact (kept 30
  days), but restoring from an artifact of an earlier run would need a token
  and is not wired in.
- **Concurrent runs can lose a run's samples.** Two runs that finish close
  together each save their own snapshot, and the next run restores only the
  newest one. The other run's samples are lost. A long-lived timing API
  with its own database would avoid this, at the cost of running a service.
- **Timing noise.** Shared CI runners vary in speed, and the first test of a
  file can include warm-up work. The median of the last five samples damps
  this, but a plan is only as good as the history behind it.
- **Only test case time is recorded.** File-level setup outside test cases
  (loading the file, `before(:all)` hooks, Vitest module transforms) is not
  in the JUnit test case times, and neither is the fixed cost of starting a
  shard. Both show up in the wall times the lab reports, not in the
  estimates.
- **The shards in the evidence ran on one laptop.** They ran at the same time
  as separate processes, which is close to separate runners for sleep-based
  tests, but not the same as CI machines with their own setup time.
- **The slow tests are artificial.** They sleep. Real slow tests are slow
  for reasons (I/O, CPU, browsers) that also make their durations noisier.
- **The Go project shards by package.** `go test` runs packages, not files,
  and with four packages and one slow one there is little to balance.
- **The rails layout is a worst case for naive.** All three slow specs share
  a directory. The web layout is closer to random, and naive still loses
  there, but by less.

## Possible extensions

Out of scope for this lab, listed as next steps:

- Give the slowest tests their own shards, or split the slowest file into
  test cases, which is the only way below the lower bound shown by
  `make simulate`.
- Pick the shard count per run from the history: the smallest count whose
  estimated longest shard meets a time target.
- Plan by test case instead of by file for runners that can select single
  tests.
- Keep the timing API running somewhere permanent, so history is shared by
  every branch and doesn't depend on the Actions cache.

## License

[Apache-2.0](LICENSE). Copyright 2026 Walker Smith.
