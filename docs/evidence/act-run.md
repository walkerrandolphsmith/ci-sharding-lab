# Running the workflow with act

The workflow was run on the laptop with [act](https://github.com/nektos/act)
0.2.99 and the `catthehacker/ubuntu:act-latest` runner image:

```sh
act workflow_dispatch -W .github/workflows/sharded-tests.yml \
  -e dispatch-event.json \
  -P ubuntu-24.04=catthehacker/ubuntu:act-latest \
  --artifact-server-path "$TMP/act-artifacts" --cache-server-path "$TMP/act-cache"
```

## What it showed

The whole `plan` job ran inside act:

- `actions/setup-node`, `actions/setup-go` and `npm ci` succeeded.
- The affected step listed all three projects (a manual run tests everything).
- The timing API was built and started against the Postgres 18.7 service
  container and answered `/healthz`.
- `actions/cache/restore` found no `timing-history-` cache (first run) and
  the import step started with an empty history.
- Planning produced both strategies for every project and the matrix output
  with one entry per shard (16 entries).

## Where it stopped

The next step uploads the plan with `actions/upload-artifact` v7. act's
built-in artifact server does not accept that version's upload request
(`unknown field "mime_type"`), so the upload failed after five retries and
the `test` and `record` jobs could not start. This is a gap between act
and the current artifact actions, not a problem with the workflow, and the
workflow is not downgraded to suit act. GitHub-hosted runs will cover the
`test` and `record` jobs once the repository is published.

A `pull_request` run could not be done with act from this checkout: it is a
git worktree whose `.git` points at a repository outside the folder act
copies into the container, so `git diff` (and so `nx show projects
--affected`) fails inside act. On the host, the same command gives the
expected result: all three projects against the first commit, and none for a
commit that only changed the pipeline tooling (which the workflow then
widens to every project).

The parts the `test` and `record` jobs run (`run-shard`, `ingest`,
`report`, `history export` and `import`) are the same commands as the
local `make compare` and `make history-demo` runs in the README evidence.

## Excerpt

```text
[sharded unit tests/plan] ⭐ Run Main Affected projects
[sharded unit tests/plan]   🐳  docker exec cmd=[bash -e /var/run/act/workflow/affected] user= workdir=
[sharded unit tests/plan]   | Projects to test: ["timing-api","rails","web"]
[sharded unit tests/plan]   ✅  Success - Main Affected projects [405.9895ms]
[sharded unit tests/plan]   ⚙  ::set-output:: projects=["rails","timing-api","web"]
[sharded unit tests/plan]   | go: downloading golang.org/x/sync v0.22.0
[sharded unit tests/plan]   | timing API ready at http://localhost:8080
[sharded unit tests/plan]   ✅  Success - Main Start the timing API [3.91104075s]
[sharded unit tests/plan]   🐳  docker exec cmd=[/opt/acttoolcache/node/24.23.0/arm64/bin/node /var/run/act/actions/actions-cache-restore@55cc8345863c7cc4c66a329aec7e433d2d1c52a9/dist/restore-only/index.js] user= workdir=
[sharded unit tests/plan]   | Cache not found for input keys: timing-history-1-1, timing-history-
[sharded unit tests/plan]   ✅  Success - Main Restore timing history [887.070333ms]
[sharded unit tests/plan]   | no history at .timing-history/history.json; starting with an empty history
[sharded unit tests/plan]   ✅  Success - Main node tools/shard/cli.mjs history import --in "$HISTORY_DIR/history.json" [51.77525ms]
[sharded unit tests/plan] ⭐ Run Main Plan shards
[sharded unit tests/plan]   🐳  docker exec cmd=[bash -e /var/run/act/workflow/plan] user= workdir=
[sharded unit tests/plan]   | rails naive  3 shards  estimated: 4.0s | 4.0s | 4.0s  longest 4.0s  (12/12 files without history, estimated at 1.0s)
[sharded unit tests/plan]   | rails timing 3 shards  estimated: 4.0s | 4.0s | 4.0s  longest 4.0s  (12/12 files without history, estimated at 1.0s)
[sharded unit tests/plan]   | timing-api naive  2 shards  estimated: 2.0s | 2.0s  longest 2.0s  (4/4 files without history, estimated at 1.0s)
[sharded unit tests/plan]   | timing-api timing 2 shards  estimated: 2.0s | 2.0s  longest 2.0s  (4/4 files without history, estimated at 1.0s)
[sharded unit tests/plan]   | web naive  3 shards  estimated: 4.0s | 4.0s | 4.0s  longest 4.0s  (12/12 files without history, estimated at 1.0s)
[sharded unit tests/plan]   | web timing 3 shards  estimated: 4.0s | 4.0s | 4.0s  longest 4.0s  (12/12 files without history, estimated at 1.0s)
[sharded unit tests/plan]   ✅  Success - Main Plan shards [581.597417ms]
[sharded unit tests/plan]   ⚙  ::set-output:: has_work=true
[sharded unit tests/plan]   | With the provided path, there will be 22 files uploaded
[sharded unit tests/plan]   | Artifact name is valid!
[sharded unit tests/plan]   | Root directory input is valid!
time="2026-12-09T09:07:48-05:00" level=error msg="Error decode request body: proto: (line 1:138): unknown field \"mime_type\""
[sharded unit tests/plan]   | Attempt 1 of 5 failed with error: Unexpected end of JSON input. Retrying request in 8000 ms...
```
