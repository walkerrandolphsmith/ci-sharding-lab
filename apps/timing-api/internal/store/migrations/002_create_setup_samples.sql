-- How long one shard of a run spent getting the project ready to run its
-- first test (toolchain, dependencies, test runner boot). One row per shard
-- that ran the project.
CREATE TABLE setup_samples (
    run_id  BIGINT           NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    shard   TEXT             NOT NULL,
    seconds DOUBLE PRECISION NOT NULL CHECK (seconds >= 0),
    PRIMARY KEY (run_id, shard)
);
