# CI sharding lab

This lab shows why a slow CI stage needs to run in parallel, and why the way
you split it matters as much as splitting it at all. An Nx monorepo holds a
Next.js app, a Rails app and a small Go API. Each has a `test:unit` target
that runs its unit tests and writes JUnit, and each suite has a few
artificially slow tests. A GitHub Actions pipeline runs `nx affected -t
test:unit` across several shards and compares three ways of choosing which
test files go to which shard:

- **naive**: sort the files and give every shard the same number of them
- **timing-based**: look up how long each file took in earlier runs and
  pack the files so every shard has about the same amount of work
- **setup-aware**: like timing-based, but also count what a shard pays
  before a project's first test can run (installing its toolchain,
  restoring its dependencies, booting its test runner), so a shard that
  runs a project pays that project's setup once

One plan covers every affected project: the files of all of them are packed
into the same shards, so one shard can run web, rails and Go tests in one
`nx affected` call. Each project's target reads its own part of the plan.

The Go project is the timing API. It stores historic test durations and
setup times in Postgres and returns shard plans. In CI it runs next to a
Postgres service container, and the history is carried from run to run in
the Actions cache.

Everything in the evidence section was produced on one machine with
`make evidence`, except the hosted-runner setup times, which come from a
real GitHub Actions run (see [section 4](#4-setup-on-hosted-runners-versus-a-prebuilt-image)).
The workflow is checked with actionlint, and its planning job was run locally
with [act](https://github.com/nektos/act).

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
and provably close to the best possible split (within 4/3 of optimal) when
setup doesn't matter.

**Mixing projects in a shard has a price when setup is slow.** A shard that
runs one Rails spec has to install Ruby, restore the gems and boot Rails
first. Spreading a project's files over every shard makes every shard pay
that. Whether it is worth it depends on the numbers: a project whose setup
is small next to its tests should spread out, one whose setup dominates
should stay together. The setup-aware strategy costs a shard as the setup
of each distinct project on it plus the durations of its files, and
minimizes the most expensive shard. Nothing about any project is hardcoded;
clustering or splitting falls out of the measured times. On runners whose
image already has every toolchain and warm caches, setup is close to zero
and the setup-aware plan becomes the timing-based plan.

**History has to persist between runs.** A CI job starts on a clean machine.
The Postgres service container is empty every time, so without help every
run would be the first run and timing-based planning would have nothing to
go on. With no history every file looks the same, and LPT falls back to
dealing files out in turn. Sometimes that happens to split the slow files,
often it doesn't. So the last job of every run exports the history and
saves it, and the first job of the next run restores it before planning.
With no setup history, the setup-aware strategy plans exactly like the
timing-based one.

**New and deleted files are handled from the current file list.** The
planner is always given the files that exist right now. A file with no
history is estimated at the median duration of its project's known files,
which assumes a new test is a typical test. A project with no setup history
is estimated at the median setup of the projects that have one. A file that
was deleted is simply never asked about. Each file's typical duration, and
each project's typical setup, is the median of its last five recorded
samples, so one noisy run doesn't swing the plan.

## How the lab is built

```mermaid
flowchart LR
  subgraph PLAN["plan job"]
    A["nx show projects --affected<br/>--withTarget=test:unit"] --> L["list test files<br/>(each project's list-tests target)"]
    R["restore history<br/>(actions/cache)"] --> I["import into timing API<br/>(Postgres service container)"]
    L --> P["POST /v1/plan, all projects at once<br/>naive, timing and setup"]
    I --> P
  end

  subgraph TEST["test jobs (strategy x shard)"]
    S1["naive 1/4"]
    S2["timing 2/4"]
    S3["setup 3/4"]
    S4["..."]
  end

  subgraph RECORD["record job"]
    G["ingest every shard's JUnit<br/>and setup times<br/>(timing API + Postgres)"] --> C["compare strategies<br/>(job summary)"]
    G --> E["export history"] --> SV["save history<br/>(actions/cache)"]
  end

  P -- "shard plan artifact<br/>+ matrix" --> TEST
  TEST -- "JUnit, wall time and<br/>setup artifacts" --> G
  SV -. "next run" .-> R
```

Inside a test job:

```mermaid
flowchart LR
  T0["start the setup clock"] --> B["checkout, Node, npm ci,<br/>download plan<br/>(shared setup)"]
  B --> TC["Ruby and/or Go,<br/>only if the plan gives<br/>the shard rails or Go files"]
  TC --> N["nx affected -t test:unit<br/>SHARD_PLAN, SHARD_INDEX"]
  N --> W["web:test:unit<br/>runs its files"]
  N --> RR["rails:test:unit<br/>runs its files"]
  N --> GO["timing-api:test:unit<br/>no files here: no-op"]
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
- `test:unit` runs the unit tests and writes JUnit XML to
  `$JUNIT_DIR/<project>.xml` (default `dist/junit/`). With `SHARD_PLAN` set
  to a plan file and `SHARD_INDEX` to a shard, it asks the shard client for
  its own files on that shard (`node tools/shard/cli.mjs slice <project>`)
  and runs only those, or prints that it has none and exits 0. It also
  writes the start and end time of its run next to the report, which is how
  the client tells boot time from test time.

Inside a shard, files run one at a time (Vitest `fileParallelism: false`,
RSpec's default, `go test -p 1`) and projects run one after another (`nx
--parallel=1`), like a single-core runner. That keeps the arithmetic
visible: a shard takes as long as its files added up, plus setup.

The slow tests are labeled as artificial in their names and in a shared
helper (`apps/web/src/test-support/artificial-delay.ts`,
`apps/rails/spec/support/artificial_delay.rb`, and
`TestArtificiallySlowLargeReport` in the Go JUnit parser tests). Each one
sleeps to stand in for slow work a real suite does.

| Project | Files | Serial test total | Artificially slow files |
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
| `POST /v1/projects/{project}/setups` | Body `{"run_key": …, "strategy": …, "setups": [{"shard": …, "seconds": …}]}`. Record how long each shard took to get the project ready for its first test. |
| `GET /v1/projects/{project}/timings` | Typical duration per file and typical setup: the median of the last 5 samples. |
| `POST /v1/plan` | Body `{"shards": 4, "strategy": "naive", "timing" or "setup", "files": {"web": [...], "rails": [...]}}`. Packs the files of every project given into one set of shards and returns each shard's files per project, its setup and its estimated duration. An optional `"setup": {"rails": 0}` replaces the setup history for a what-if plan. |
| `GET /v1/history`, `PUT /v1/history` | Export and import a JSON snapshot of timings and setups. This is what CI saves between runs. |
| `GET /healthz` | Liveness. |

The three strategies live in `internal/plan`. Naive sorts the files by
project and path and cuts the list into contiguous chunks whose sizes differ
by at most one. Timing is LPT as described above, with ties broken by
project, file name and shard index so the same input always gives the same
plan. Setup-aware tries, for every subset of projects, packing those
projects' files as one block each and the rest file by file (greedy, largest
first, onto the shard whose cost grows least), improves each try by moving
single files or a project's files off the most expensive shard while that
lowers it, and keeps the cheapest result. All three report the same
estimate, setup included, so they compare on equal terms. They are covered
by unit tests, and the Postgres store passes the same contract tests as the
in-memory one (`make check`).

### The pipeline

`.github/workflows/sharded-tests.yml` runs on pull requests, on pushes to
`main`, and by hand.

1. **plan** checks out the full history (`fetch-depth: 0`) and runs
   `nx show projects --affected --base=<PR base SHA> --head=<PR head SHA>
   --withTarget=test:unit`. Pushes to `main`, manual runs, and pull
   requests that change the workflow or `tools/shard/` test every project
   with the target, because the pipeline belongs to no Nx project.
   It builds and starts the timing API against a Postgres service container,
   restores the newest `timing-history-*` cache, imports it, and asks the API
   for one plan per strategy covering all those projects. The plans go up as
   an artifact, and the job outputs a matrix with one entry per strategy and
   shard: 3 strategies x 4 shards = 12 jobs, named like `timing 2/4`.
2. **test** runs once per matrix entry. It installs Node and runs `npm ci`
   (every shard needs Nx), then Ruby only if its plan gives it rails files
   and Go only if it gives it Go packages. Postgres is not needed: the unit
   tests use the in-memory store. It then runs `nx affected -t test:unit
   --base=… --head=…` (or `nx run-many -t test:unit` when the plan job
   tested every project) with `SHARD_PLAN` and `SHARD_INDEX` set, so each
   affected project runs its own files on this shard or no-ops. Each setup
   step leaves a timestamp, so the job records per-project setup: its
   toolchain step plus its boot time. It uploads JUnit, wall time and setup.
3. **record** starts a fresh API and Postgres, restores and imports the
   same history, ingests every shard's JUnit and setup times, and writes the
   comparison table to the job summary. Then it exports the history and
   saves it under a new cache key (caches can't be overwritten), and uploads
   it as an artifact too.

Pull requests run all three strategies side by side so every run is a
comparison. A manual run can choose `naive`, `timing`, `setup` or `all`.
Runs on `main` matter for the history: a pull request can only restore
caches from its own branch and from the default branch, so `main` is where
every new pull request gets its starting history.

The shard count is in `tools/shard/config.json` (4). With 28 test files and
three strategies, 4 shards gives 12 test jobs: enough for the slow files to
need placing, few enough to read the run at a glance. The client that plans,
runs, ingests and reports is `tools/shard/cli.mjs`, plain Node with no
dependencies, and the local Makefile uses the same commands as the workflow.

## Evidence: a run of the lab

Produced by `make evidence` on an Apple Silicon laptop with the versions
listed under [Run it yourself](#run-it-yourself). It deletes the local
history, then runs the whole comparison twice and captures the terminal
output of each step. The text captures are in [docs/evidence](docs/evidence)
and the images in [docs/images](docs/images). Captures are scrubbed of the
checkout path and user name before they are written.

Each comparison plans all three strategies from the same history, then runs
all naive shards in parallel, then all timing-based shards, then all
setup-aware shards. Each shard is one `nx run-many -t test:unit` process
over the plan's projects (CI runs `nx affected` instead; locally there is no
pull request to compare against). "Wall" is that whole process, including
starting Nx and the test runners. "Tests" is the sum of test case times in
the shard's JUnit reports. "Setup" is the measured boot time of each project
on the shard. The laptop has every toolchain installed and warm caches, so
there is no toolchain step: locally, setup is what a self-hosted runner with
a prebuilt image would pay.

### 1. First run, with no history

![make compare with an empty history](docs/images/01-cold-start.png)

| Strategy | Longest shard (wall) | Longest shard (tests) |
|---|---|---|
| naive | 20.0s | 19.0s |
| timing | 20.6s | 19.0s |
| setup | 20.6s | 19.0s |

![Run 1 wall time per shard](docs/images/01-cold-start-shards.svg)

With no history every file is estimated at the same 1.0s, so the timing
strategy can only deal files out in turn, and with no setup history the
setup-aware strategy makes the same plan. Dealing out the sorted list put
`inventory_sync` (8s), `internal/junit` (4s) and `checkout-flow` (7s) on
shard 2, which ran 20.6s, while shard 4 got no slow file and finished in
2.0s. Naive put all three rails integration specs on shard 1 (20.0s). With
nothing to go on, neither does better than the other.

### 2. Second run, planned from the first run's history

![make compare with history](docs/images/02-with-history.png)

| Strategy | Longest shard (wall) | Longest shard (tests) | Saved against naive |
|---|---|---|---|
| naive | 20.0s | 19.1s | |
| timing | 13.3s | 12.0s | 6.7s (33%) |
| setup | 13.9s | 12.0s | 6.1s (30%) |

![Run 2 wall time per shard](docs/images/02-with-history-shards.svg)

Per shard, wall time with test time and measured setup in parentheses:

| Shard | naive | timing | setup |
|---|---|---|---|
| 1 | rails 7: 20.0s (19.1s, 0.6s) | rails 9, timing-api 3, web 10: 13.3s (10.9s, 2.0s) | rails 9, web 10: 12.5s (10.9s, 1.2s) |
| 2 | rails 5, timing-api 2: 6.6s (5.0s, 1.2s) | rails 1, timing-api 1: 13.2s (12.0s, 0.8s) | rails 1, timing-api 4: 13.9s (12.0s, 1.5s) |
| 3 | timing-api 2, web 5: 8.8s (7.3s, 1.1s) | rails 1, web 1: 13.1s (12.0s, 0.7s) | rails 1, web 1: 13.1s (12.0s, 0.7s) |
| 4 | web 7: 16.5s (15.6s, 0.6s) | rails 1, web 1: 13.1s (12.0s, 0.7s) | rails 1, web 1: 13.1s (12.0s, 0.7s) |

Now the planner knows the durations. Timing-based pairs six of the slow
files into three 12s shards and puts the slowest file (`pdf-export`, 9s) on
the fourth with the 21 fast files: all four shards are within 0.2s of each
other, and the stage
drops from 20.0s to 13.3s on the same four runners. Naive still gives every
shard seven files, so its longest shard doesn't change.

Local setup is small (rails 0.4s, timing-api 0.5s, web 0.3s from run 1), so
the setup-aware plan is almost the timing-based one. It moved the three
fast Go packages from shard 1 to shard 2, which already ran Go, to save one
Go startup on shard 1. That worked for shard 1 (12.5s) but shard 2 then
compiled four packages instead of one and ran 13.9s, 0.6s longer than the
timing-based worst shard. The planner models setup as one cost per project,
and compiling Go test binaries grows with the number of packages, so at
this scale the setup-aware plan was slightly worse. With near-zero setup,
mixing projects in a shard costs almost nothing and timing-based is already
the right plan.

The full per-shard tables and file lists are in
[docs/evidence/01-cold-start.md](docs/evidence/01-cold-start.md) and
[docs/evidence/02-with-history.md](docs/evidence/02-with-history.md).

### 3. Shard count versus the longest shard

![make simulate](docs/images/03-simulate.png)

`make simulate` asks the API for plans at 2 to 6 shards and prints the
estimated longest shard, setup included, without running anything. With
local setup, timing-based and setup-aware track each other. Naive stays at
19.5s from three to six shards, because the three rails integration specs
stay together until the chunks are smaller than three files. Timing-based
reaches 10.1s at six shards, just above the slowest single file (9.0s).

### 4. Setup on hosted runners versus a prebuilt image

![make setup-what-if](docs/images/04-setup-what-if.png)

The setup on a GitHub hosted runner is much larger than on the laptop. It
was measured from a real run of this repository's workflow on
`ubuntu-24.04` hosted runners
([run 48336622045](https://github.com/walkerrandolphsmith/ci-sharding-lab/actions/runs/48336622045)):
the project's toolchain step plus its boot time (test command wall time
minus JUnit test time), median over that run's shard jobs. That run predates
this change and ran one project per job, so each job shows one project's
setup on its own. The derivation and every job's numbers are in
[docs/evidence/hosted-setup.md](docs/evidence/hosted-setup.md).

| Project | Toolchain step | Boot | Setup |
|---|---|---|---|
| rails | 4s (`ruby/setup-ruby`, gems from cache) | 1.8s | 6.1s |
| timing-api | 3s (`actions/setup-go`) | 14.0s (compiling test binaries) | 17.8s |
| web | none (Node is shared) | 1.4s | 1.4s |

Every shard also pays about 19.5s of shared setup (job setup, checkout,
Node.js, `npm ci`) whatever it runs. That doesn't change which files go
where, so it is left out of these estimates.

`make setup-what-if` plans the same files with those setup times, and with
setup at zero, which models a self-hosted pool whose image already has
every toolchain and warm caches. Estimated longest shard at 4 shards, setup
included:

| Setup | naive | timing | setup-aware |
|---|---|---|---|
| hosted (measured) | 28.9s | 36.2s | 21.8s |
| prebuilt image (zero) | 19.0s | 12.0s | 12.0s |

With hosted setup, the timing-based plan is the worst of the three: it
spreads the Go packages over two shards and rails over all four, so two
shards pay the 17.8s Go setup and every shard pays the rails one. The
setup-aware plan:

| Shard | Files | Estimate |
|---|---|---|
| 1 | rails 11 | 21.1s (6.1s setup) |
| 2 | timing-api 4 | 21.8s (17.8s setup) |
| 3 | rails 1, web 9 | 21.8s (7.5s setup) |
| 4 | web 3 | 14.9s (1.4s setup) |

It keeps all four Go packages together, paying the Go setup once, and puts
11 of the 12 rails specs on one shard. It did not put all of rails there:
the 5s `csv_import` spec joins nine web files on shard 3, where paying rails
setup a second time still balances better than making shard 1 longer.
The Go shard is the floor here (17.8s setup plus 4s of tests), so more
shards don't help: the simulation in the same capture stays at 21.8s from 4
to 6 shards.

With setup at zero the setup-aware plan is the timing-based plan, file for
file. On a self-hosted pool with a prebuilt image, mixing projects in one
shard is close to free, and the cross-project timing-based plan is what you
want.

### 5. Losing and restoring the history

![make history-demo](docs/images/05-history-demo.png)

This replays what CI does around the empty service container. Export the
history, wipe the database, plan: every file is "without history", every
shard gets three rails specs, one Go package and three web files, and the
setup-aware plan says it has no setup history and plans like timing. Import
the snapshot and plan again: the slow files are spread over the shards
again, and the setup-aware plan uses the recorded setup. This is why the workflow saves
the history at the end of every run and restores it at the start of the
next.

### Running the workflow with act

The workflow passes actionlint (with shellcheck). Under act, the whole
`plan` job ran: Postgres service container, timing API, cache restore,
affected projects, three plans covering all three projects and a 12-entry
matrix (3 strategies x 4 shards). act's built-in artifact server doesn't
accept uploads from `actions/upload-artifact` v7, so the `test` and `record`
jobs didn't start there. The test job's `run-shard -- npx nx affected -t
test:unit …` command was run on the host instead, and the `record` job runs
the same `ingest`, `report` and `history` commands as the local runs above.
Details and a log excerpt are in
[docs/evidence/act-run.md](docs/evidence/act-run.md).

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
make compare     # plan all three strategies, run every shard, record, report
make compare     # again: now the plans use the first run's history
make simulate    # estimated longest shard for 2 to 6 shards
make setup-what-if  # plans with hosted-runner setup and with zero setup
```

Other targets:

| Target | What it does |
|---|---|
| `make test` | `nx run-many -t test:unit`: every project's tests unsharded, JUnit in `dist/junit/` |
| `make seed` | `make test`, then record those results as history |
| `make plan` | Plan all three strategies and print the estimates. `SETUP=<json or file>` replaces the setup history for a what-if plan, as does `make simulate SETUP=…` |
| `make history-demo` | Export, wipe, plan cold, import, plan warm |
| `make evidence` | Reset and regenerate everything under `docs/` |
| `make lint` | actionlint, gofmt and go vet, shellcheck |
| `make check` | `make lint`, then the Go store tests against the compose Postgres |
| `make down` / `make reset` | Stop the stack, keeping or deleting the history |

The client can also be used directly, for example
`node tools/shard/cli.mjs plan --projects rails,web --strategies setup --shards 3`.
Plans are written to `dist/shard-plan/<strategy>.json` and results to
`dist/shard-results/`. To run one project's part of a shard by hand:
`SHARD_PLAN=dist/shard-plan/timing.json SHARD_INDEX=0 npx nx run web:test:unit`.

To try the pipeline on GitHub, push the repository and open a pull request
that touches one project. Only that project's files are planned, and in the
shard jobs `nx affected` runs only that project's target. The first run on a
new repository has no history, so expect results like run 1 above, and run 2
onward like run 2, with setup at hosted-runner size. The job summary of the
`record` job holds the comparison.

## Repository layout

```text
.github/workflows/sharded-tests.yml   plan, test (strategy x shard matrix) and record jobs
apps/web/                             Next.js app, Vitest unit tests
  src/lib/*.test.ts                   12 test files, 3 artificially slow
  scripts/{list-tests,test}.sh        the list-tests and test:unit commands
apps/rails/                           Rails API app, RSpec
  spec/integration/                   the 3 artificially slow specs
  scripts/{list-tests,test}.sh
apps/timing-api/                      Go timing API
  cmd/timing-api/                     HTTP server
  internal/plan/                      naive, LPT and setup-aware strategies
  internal/junit/                     JUnit to per-file durations
  internal/store/                     Postgres and in-memory stores, migrations
  internal/api/                       HTTP handlers
tools/shard/cli.mjs                   client used by CI and the Makefile
tools/shard/config.json               shard count per strategy
tools/evidence/                       evidence script, history demo, setup what-if, chart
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
- **Setup is one number per project.** The planner charges a project's
  setup once per shard that runs it, whatever the shard runs. Some setup
  grows with the files instead: Go compiles one test binary per package, so
  a shard with four packages pays more than one with one. Run 2 shows the
  cost: the setup-aware plan moved Go packages together, and that shard ran
  13.9s against an estimate of 12.9s. File-level setup outside test cases (loading
  the file, `before(:all)` hooks, Vitest module transforms) counts as boot,
  so it lands in the project's setup rather than in the file's duration.
- **Setup is measured from the first step, not the job's start.** The
  runner's own "Set up job" (about 3s on hosted runners) happens before any
  step can take a timestamp. The shared setup every shard pays (checkout,
  Node, `npm ci`) is recorded in each shard's results but not used for
  planning, since it doesn't depend on what the shard runs.
- **The hosted setup numbers come from the previous workflow shape.** The
  setup times in evidence section 4 were measured on GitHub hosted runners
  in a run of the workflow from before this change, which ran one project
  per job. The current workflow measures setup itself inside every shard;
  its first GitHub runs will record setup in the history and show it in the
  `record` job summary.
  Their boot is the whole test command's wall time minus JUnit time, so it
  includes Nx startup once per project, whereas the current workflow
  measures boot inside each project's `scripts/test.sh`. The hosted what-if
  therefore slightly overstates per-project setup, mostly for web.
- **Every shard installs Node and runs `npm ci`.** Nx needs them to run any
  target, so a shard that only runs Go or Rails files still pays for them.
  Ruby and Go are installed only on shards whose plan includes rails or Go
  files.
- **The shards in the evidence ran on one laptop.** They ran at the same time
  as separate processes, which is close to separate runners for sleep-based
  tests, but not the same as CI machines with their own setup time. The
  laptop has every toolchain installed, so its setup models a self-hosted
  runner with a prebuilt image, not a hosted runner.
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
