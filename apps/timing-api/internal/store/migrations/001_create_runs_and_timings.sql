-- One row per CI run per project. run_key is whatever identifies the run
-- outside this service, such as "<github run id>-<attempt>".
CREATE TABLE runs (
    id         BIGSERIAL PRIMARY KEY,
    project    TEXT        NOT NULL,
    run_key    TEXT        NOT NULL,
    strategy   TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project, run_key)
);

-- Total duration of one test file in one run. Shards of the same run each
-- post their own files, so a run fills in over several requests.
CREATE TABLE test_timings (
    run_id  BIGINT           NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    file    TEXT             NOT NULL,
    seconds DOUBLE PRECISION NOT NULL CHECK (seconds >= 0),
    tests   INTEGER          NOT NULL DEFAULT 0,
    PRIMARY KEY (run_id, file)
);

CREATE INDEX runs_project_created_at ON runs (project, created_at DESC);
