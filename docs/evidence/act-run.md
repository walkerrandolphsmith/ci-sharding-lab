# Running the workflow with act

The workflow was run on the laptop with [act](https://github.com/nektos/act)
0.2.99 and the `catthehacker/ubuntu:act-latest` runner image, as a manual
run with every strategy:

```sh
echo '{"inputs":{"strategies":"all"}}' > dispatch-event.json
act workflow_dispatch -W .github/workflows/sharded-tests.yml -j plan \
  -e dispatch-event.json \
  -P ubuntu-24.04=catthehacker/ubuntu:act-latest \
  --artifact-server-path "$TMP/act-artifacts" --cache-server-path "$TMP/act-cache"
```

## What it showed

The whole `plan` job ran inside act:

- `actions/setup-node`, `actions/setup-go` and `npm ci` succeeded.
- The affected step listed all three projects with a `test:unit` target (a
  manual run tests everything) and output `pipeline_changed=false`.
- The timing API was built and started against the Postgres 18.7 service
  container and answered `/healthz`.
- `actions/cache/restore` found no `timing-history-` cache (first run) and
  the import step started with an empty history.
- Planning produced one plan per strategy covering all 28 test files of the
  three projects, and a matrix with one entry per strategy and shard (12
  entries, 3 strategies x 4 shards). Each entry says which projects the
  shard runs and whether it needs Ruby (`ruby`) or Go (`go`). With no
  history, the timing-based and setup-aware plans deal files out in turn,
  so every one of their shards runs all three projects and needs both
  toolchains; naive shards 1 and 4 need only one project's.

## Where it stopped

The next step uploads the plan with `actions/upload-artifact` v7. act's
built-in artifact server does not accept that version's upload request
(`unknown field "mime_type"`), so the upload failed after five retries and
the `test` and `record` jobs could not start. This is a gap between act
and the current artifact actions, not a problem with the workflow, and the
workflow is not downgraded to suit act.

A `pull_request` run could not be done with act from this checkout: it is a
git worktree whose `.git` points at a repository outside the folder act
copies into the container, so `git diff` (and so `nx affected`) fails inside
act.

The `test` job's command was run on the host instead, the way the workflow
runs it, against a plan from the local API and a hand-written setup marks
file:

```sh
SETUP_MARKS=marks node tools/shard/cli.mjs run-shard --strategy setup --shard 3 -- \
  npx nx affected -t test:unit --base=<first commit> --head=HEAD \
  --parallel=1 --output-style=static --skip-nx-cache
```

Nx ran `test:unit` for all three affected projects. Rails and web ran their
files on that shard, `timing-api` printed that it had no packages there and
exited 0, and the client wrote the shard's wall time, JUnit test time and
per-project setup (the marks file's rails step plus each project's boot).
The `ingest`, `report` and `history` commands the `record` job runs are the
same ones the local `make compare` and `make history-demo` runs in the
README evidence use.

## Excerpt

```text
[sharded unit tests/plan] ⭐ Run Main Affected projects
[sharded unit tests/plan]   | Projects to test: ["timing-api","rails","web"]
[sharded unit tests/plan]   ✅  Success - Main Affected projects [354.3535ms]
[sharded unit tests/plan]   ⚙  ::set-output:: projects=["rails","timing-api","web"]
[sharded unit tests/plan]   ⚙  ::set-output:: pipeline_changed=false
[sharded unit tests/plan] ⭐ Run Main Start the timing API
[sharded unit tests/plan]   | timing API ready at http://localhost:8080
[sharded unit tests/plan]   ✅  Success - Main Start the timing API [4.495164875s]
[sharded unit tests/plan] ⭐ Run Main Restore timing history
[sharded unit tests/plan]   | Cache not found for input keys: timing-history-1-1, timing-history-
[sharded unit tests/plan]   ✅  Success - Main Restore timing history [919.563ms]
[sharded unit tests/plan] ⭐ Run Main node tools/shard/cli.mjs history import --in "$HISTORY_DIR/history.json"
[sharded unit tests/plan]   | no history at .timing-history/history.json; starting with an empty history
[sharded unit tests/plan]   ✅  Success - Main node tools/shard/cli.mjs history import --in "$HISTORY_DIR/history.json" [50.813833ms]
[sharded unit tests/plan] ⭐ Run Main Plan shards
[sharded unit tests/plan]   | 28 test files in rails, timing-api, web, 4 shards per strategy
[sharded unit tests/plan]   | naive  estimated longest shard 7.0s  (28/28 files without history)
[sharded unit tests/plan]   |   shard 1/4:   7.0s  rails 7
[sharded unit tests/plan]   |   shard 2/4:   7.0s  rails 5, timing-api 2
[sharded unit tests/plan]   |   shard 3/4:   7.0s  timing-api 2, web 5
[sharded unit tests/plan]   |   shard 4/4:   7.0s  web 7
[sharded unit tests/plan]   | timing estimated longest shard 7.0s  (28/28 files without history)
[sharded unit tests/plan]   |   shard 1/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 2/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 3/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 4/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   | setup  estimated longest shard 7.0s  (28/28 files without history; no setup history: same as timing)
[sharded unit tests/plan]   |   shard 1/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 2/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 3/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   |   shard 4/4:   7.0s  rails 3, timing-api 1, web 3
[sharded unit tests/plan]   ✅  Success - Main Plan shards [596.550875ms]
[sharded unit tests/plan]   ⚙  ::set-output:: matrix={"include":[{"strategy":"naive","shard":0,"label":"1/4","files":7,"projects":"rails","ruby":true,"go":false},{"strategy":"naive","shard":1,"label":"2/4","files":7,"projects":"rails,timing-api","ruby":true,"go":true}, ... 12 entries]}
```
