# Setup measured on GitHub hosted runners

`hosted-setup.json` holds the per-project setup that
[`make setup-what-if`](../../tools/evidence/setup-what-if.sh) plans with. The
numbers come from a real run of this repository's workflow on GitHub hosted
`ubuntu-24.04` runners:
[run 48336622045](https://github.com/walkerrandolphsmith/ci-sharding-lab/actions/runs/48336622045)
(manual run on `main`, 2026-12-09).

That run used the workflow from before this change, which had one job per
project, strategy and shard. A job ran only one project, so each job shows
one project's setup on its own. The workflow in this change measures the
same thing inside every shard and records it in the timing API (see the
README), but it had not run on GitHub when these numbers were taken.

## How each number is derived

For each shard job of the run:

- **toolchain**: the duration of the project's own setup step, from the
  GitHub jobs API (`ruby/setup-ruby` with `bundler-cache` for rails,
  `actions/setup-go` for timing-api, nothing for web, which only needs the
  Node.js that every shard installs anyway). The API reports whole seconds.
- **boot**: the shard's measured wall time for the test command minus the
  sum of its JUnit test case times, both from the run's `shard-results-*`
  artifacts. It is the time to start Nx and the test runner, load the app
  and, for Go, compile the test binaries.
  This differs from the current workflow, which measures boot inside each
  project's `scripts/test.sh` and so leaves out Nx startup (paid once per
  shard, not once per project). The what-if built on these numbers therefore
  slightly overstates each project's setup, mostly for web, whose boot is
  largely Nx startup.
- **setup** = toolchain + boot.

The project's setup is the median over its jobs. The shared part (job setup,
checkout, Node.js, `npm ci`, downloading the plan) is the same on every
shard whatever it runs, so it does not change which files go where and is
not part of a project's setup. Its median was **19.5**s per job.

## Per job

| Job | Toolchain step | Boot | Setup | Wall of the test command | JUnit test time |
|---|---|---|---|---|---|
| rails naive 1/3 | 4s | 2.42s | 6.42s | 21.435s | 19.01s |
| rails naive 2/3 | 3s | 1.87s | 4.87s | 1.867s | 0s |
| rails naive 3/3 | 5s | 1.59s | 6.59s | 2.595s | 1s |
| rails timing 1/3 | 4s | 1.71s | 5.71s | 9.718s | 8s |
| rails timing 2/3 | 5s | 1.6s | 6.6s | 7.609s | 6.01s |
| rails timing 3/3 | 3s | 1.97s | 4.97s | 7.977s | 6s |
| timing-api naive 1/2 | 2s | 21.91s | 23.91s | 25.914s | 4s |
| timing-api naive 2/2 | 3s | 12.63s | 15.63s | 12.629s | 0s |
| timing-api timing 1/2 | 3s | 15.36s | 18.36s | 19.362s | 4s |
| timing-api timing 2/2 | 5s | 12.33s | 17.33s | 12.33s | 0s |
| web naive 1/3 | 0s | 1.57s | 1.57s | 9.086s | 7.52s |
| web naive 2/3 | 0s | 2.18s | 2.18s | 2.688s | 0.51s |
| web naive 3/3 | 0s | 1.2s | 1.2s | 16.546s | 15.35s |
| web timing 1/3 | 0s | 1.19s | 1.19s | 10.209s | 9.02s |
| web timing 2/3 | 0s | 1.97s | 1.97s | 9.009s | 7.04s |
| web timing 3/3 | 0s | 1.18s | 1.18s | 8.347s | 7.16s |

## Median per project

| Project | Toolchain step | Boot | Setup (`hosted-setup.json`) | Jobs |
|---|---|---|---|---|
| rails | 4s | 1.79s | 6.06s | 6 |
| timing-api | 3s | 14s | 17.84s | 4 |
| web | 0s | 1.39s | 1.39s | 6 |

The setup column is the median of each job's setup, so it is not always the
sum of the two medians beside it.

Go's boot is large because `go test` compiles each package's test binary on
a fresh runner. A runner image with a warm Go build cache would remove most
of it, which is what the near-zero case in `make setup-what-if` models.
