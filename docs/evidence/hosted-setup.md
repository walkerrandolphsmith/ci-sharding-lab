# Setup measured on GitHub hosted runners

This file gives the per-shard numbers behind the hosted-runner evidence in
the README. They come from two runs of the current workflow on `main`, on
GitHub hosted `ubuntu-24.04` runners, at commit `a0a131f` (the merge of
pull request #1):

- **Run 1**: [run 48398462230](https://github.com/walkerrandolphsmith/ci-sharding-lab/actions/runs/48398462230)
  (push to `main`, 2026-12-09). It restored the test history of an earlier
  run, which had no setup history. All three strategies planned without
  setup.
- **Run 2**: [run 48399259034](https://github.com/walkerrandolphsmith/ci-sharding-lab/actions/runs/48399259034)
  (manual run on `main`, 2026-12-09). It restored the history that run 1
  saved, so it planned with run 1's test times and setup times.

Every number below is from the run's `shard-results-*` artifacts, the
`report.md` in its `timing-history` artifact (the same table as the
`record` job summary), and the jobs API. The `run-shard` line in each test
job's log gives the same values.

## What each column measures

- **tests**: the sum of the JUnit test case times of the shard.
- **setup**: for each project on the shard, its toolchain step plus its
  boot. The setup of the shard is the sum over its projects.
  - **toolchain**: the time of the project's own setup step in the job
    (`ruby/setup-ruby` with `bundler-cache` for rails, `actions/setup-go`
    for timing-api). Web has no toolchain step, because it only needs the
    Node.js that every shard installs.
  - **boot**: the project's `test:unit` run, from the start and end times
    that `scripts/test.sh` writes, minus its JUnit test time. It is the time
    to start the test runner and load the app. For Go, it includes
    compiling the test binaries.
- **wall**: the wall time of the shard's `nx run-many -t test:unit`
  command. It includes boot and Nx startup, but not the toolchain steps,
  which run before it. So wall is not tests plus setup.
- **shared setup**: job setup, checkout, Node.js, `npm ci` and the plan
  download. Every shard pays it, whatever it runs, so the planner does not
  use it. It is measured from the first step of the job.
- **job**: the job's start to end time from the jobs API, in whole
  seconds. It includes everything above and the upload of the results.

## Run 2, planned from run 1

Setup that the plan used, the median of the last five setup samples of each
project, all from run 1: rails 5.1s, timing-api 17.7s, web 0.9s.

| Shard | Files | Tests | Setup | Wall | Shared setup | Job |
|---|---|---|---|---|---|---|
| naive 1/4 | rails 7 | 19.0s | 3.5s | 21.0s | 15.8s | 46s |
| naive 2/4 | rails 5, timing-api 2 | 5.0s | 25.0s | 23.9s | 16.4s | 55s |
| naive 3/4 | timing-api 2, web 5 | 7.6s | 17.6s | 21.1s | 22.0s | 60s |
| naive 4/4 | web 7 | 16.1s | 1.0s | 17.9s | 15.3s | 40s |
| timing 1/4 | rails 9, timing-api 3, web 10 | 11.1s | 25.7s | 31.1s | 18.1s | 66s |
| timing 2/4 | rails 1, timing-api 1 | 12.0s | 25.0s | 22.8s | 19.0s | 66s |
| timing 3/4 | rails 1, web 1 | 12.0s | 6.4s | 15.4s | 16.1s | 45s |
| timing 4/4 | rails 1, web 1 | 12.0s | 5.8s | 15.5s | 13.1s | 39s |
| setup 1/4 | timing-api 4 | 4.0s | 15.7s | 18.4s | 13.0s | 44s |
| setup 2/4 | rails 1, web 1 | 14.0s | 5.6s | 17.4s | 13.4s | 42s |
| setup 3/4 | rails 11 | 12.0s | 6.1s | 14.9s | 14.9s | 42s |
| setup 4/4 | web 11 | 16.9s | 1.3s | 18.9s | 17.0s | 44s |

Setup per project, toolchain plus boot:

| Shard | rails | timing-api | web |
|---|---|---|---|
| naive 1/4 | 2.3s + 1.2s | | |
| naive 2/4 | 3.8s + 1.5s | 3.4s + 16.3s | |
| naive 3/4 | | 4.9s + 11.9s | 0s + 0.8s |
| naive 4/4 | | | 0s + 1.0s |
| timing 1/4 | 3.8s + 1.5s | 3.1s + 15.9s | 0s + 1.4s |
| timing 2/4 | 10.7s + 1.2s | 4.3s + 8.8s | |
| timing 3/4 | 4.2s + 1.6s | | 0s + 0.5s |
| timing 4/4 | 3.5s + 1.7s | | 0s + 0.6s |
| setup 1/4 | | 2.3s + 13.4s | |
| setup 2/4 | 3.4s + 1.8s | | 0s + 0.4s |
| setup 3/4 | 4.4s + 1.7s | | |
| setup 4/4 | | | 0s + 1.3s |

## Run 1, without setup history

The timing and setup plans are the same, because there was no setup
history.

| Shard | Files | Tests | Setup | Wall | Shared setup | Job |
|---|---|---|---|---|---|---|
| naive 1/4 | rails 7 | 19.0s | 4.0s | 21.1s | 18.5s | 49s |
| naive 2/4 | rails 5, timing-api 2 | 5.0s | 26.9s | 26.6s | 15.8s | 56s |
| naive 3/4 | timing-api 2, web 5 | 7.3s | 20.3s | 25.6s | 16.8s | 54s |
| naive 4/4 | web 7 | 15.8s | 1.2s | 17.9s | 14.4s | 38s |
| timing 1/4 | rails 9, timing-api 3, web 10 | 11.4s | 22.7s | 29.4s | 18.4s | 61s |
| timing 2/4 | rails 1, timing-api 1 | 12.0s | 17.7s | 24.2s | 12.3s | 52s |
| timing 3/4 | rails 1, web 1 | 12.0s | 6.0s | 15.5s | 16.2s | 42s |
| timing 4/4 | rails 1, web 1 | 12.0s | 7.0s | 14.9s | 21.7s | 52s |
| setup 1/4 | rails 9, timing-api 3, web 10 | 11.1s | 24.7s | 31.4s | 12.9s | 57s |
| setup 2/4 | rails 1, timing-api 1 | 12.0s | 22.1s | 24.9s | 23.0s | 69s |
| setup 3/4 | rails 1, web 1 | 12.0s | 5.3s | 15.5s | 15.6s | 39s |
| setup 4/4 | rails 1, web 1 | 12.0s | 5.3s | 15.7s | 15.5s | 39s |

Setup per project, toolchain plus boot:

| Shard | rails | timing-api | web |
|---|---|---|---|
| naive 1/4 | 2.7s + 1.3s | | |
| naive 2/4 | 3.5s + 1.8s | 3.1s + 18.5s | |
| naive 3/4 | | 3.3s + 16.1s | 0s + 1.0s |
| naive 4/4 | | | 0s + 1.2s |
| timing 1/4 | 2.5s + 1.3s | 3.1s + 14.6s | 0s + 1.2s |
| timing 2/4 | 3.9s + 1.3s | 2.6s + 10.0s | |
| timing 3/4 | 3.7s + 1.7s | | 0s + 0.5s |
| timing 4/4 | 4.9s + 1.2s | | 0s + 0.9s |
| setup 1/4 | 3.4s + 1.4s | 2.2s + 16.2s | 0s + 1.6s |
| setup 2/4 | 4.7s + 1.3s | 5.3s + 10.8s | |
| setup 3/4 | 3.0s + 1.7s | | 0s + 0.6s |
| setup 4/4 | 2.9s + 1.6s | | 0s + 0.9s |

## What the numbers show

Go's boot is the largest setup cost. `go test` compiles the test binaries
of each package on a fresh runner, which took 8.8s to 18.5s here even with the
module cache that `actions/setup-go` restores. A runner image with a warm
Go build cache would remove most of it.

Setup is noisy. The rails toolchain step took 2.3s to 4.9s on most shards,
but 10.7s on run 2's timing 2/4. Shared setup took 12.3s to 23.0s across
the 24 test jobs. The planner uses the median of the last five samples of
each project to damp this.

## Retired: setup from the old workflow shape

`hosted-setup.json` is the setup that
[`make setup-what-if`](../../tools/evidence/setup-what-if.sh) reads for its
"hosted" plans: rails 6.06s, timing-api 17.84s, web 1.39s. These numbers
come from [run 48336622045](https://github.com/walkerrandolphsmith/ci-sharding-lab/actions/runs/48336622045),
which used the workflow from before pull request #1. That workflow ran one
project per job, and it measured boot as the whole test command minus
JUnit time, so its boot includes Nx startup. The README does not use these
numbers as evidence any more. The file stays because the script reads it,
and the hosted part of the `04-setup-what-if` capture was made with it.
The current workflow measures setup in every shard (see above). Run 2
planned with rails 5.1s, timing-api 17.7s and web 0.9s, which is close for
Go and lower for rails and web.
