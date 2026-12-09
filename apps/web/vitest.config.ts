import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { defineConfig } from "vitest/config";

// When SHARD_FILES is set, run exactly the files it lists. scripts/test.sh
// sets it to this project's part of the shard plan.
const shardFiles = process.env.SHARD_FILES
  ? readFileSync(process.env.SHARD_FILES, "utf8")
      .split("\n")
      .map((line) => line.trim())
      .filter(Boolean)
  : undefined;

export default defineConfig({
  test: {
    root: __dirname,
    include: shardFiles ?? ["src/**/*.test.ts", "src/**/*.test.tsx"],
    // One file at a time, like a single-core CI runner. This keeps the
    // shard arithmetic visible: a shard takes as long as the sum of its files.
    fileParallelism: false,
    reporters: ["default", "junit"],
    outputFile: {
      junit: process.env.JUNIT_FILE ?? resolve(__dirname, "../../dist/junit/web.xml"),
    },
  },
});
