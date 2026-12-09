#!/usr/bin/env node
// Shard client for the lab. It talks to the timing API and runs Nx test
// targets. CI and the local Makefile both use it, so the two flows match.
// No dependencies beyond Node itself.
//
//   node tools/shard/cli.mjs <command> [--flag value ...]
//
// Commands
//   wait                         wait until the API answers /healthz
//   list <project>               print the project's test files (its list-tests target)
//   plan                         ask the API for shard plans and write them to --plan-dir
//   matrix                       print a GitHub Actions matrix for the plans in --plan-dir
//   run-shard                    run one shard's files through the project's Nx test target
//   run-all                      run every shard of one strategy in parallel (local)
//   ingest                       send every shard's JUnit (or one --file) to the API
//   report                       compare strategies per shard (text, markdown, json)
//   simulate                     estimate the longest shard for several shard counts
//   compare                      plan, run both strategies, ingest and report (local)
//   history export|import        save or restore the API's history as a JSON file
//
// Environment: TIMING_API_URL (default http://localhost:8080)

import { spawn, execFileSync } from "node:child_process";
import { createWriteStream, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const CONFIG = JSON.parse(readFileSync(join(ROOT, "tools/shard/config.json"), "utf8"));
const API = (process.env.TIMING_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const NX = join(ROOT, "node_modules/.bin/nx");
const STRATEGIES = ["naive", "timing"];

const DEFAULTS = {
  "plan-dir": join(ROOT, "dist/shard-plan"),
  "results-dir": join(ROOT, "dist/shard-results"),
};

// ---------- helpers ----------

function fail(message) {
  console.error(`shard: ${message}`);
  process.exit(1);
}

function csv(value, fallback) {
  if (!value) return fallback;
  return value.split(/[\s,]+/).filter(Boolean);
}

function shardCount(project, override) {
  const n = Number(override ?? CONFIG.shards[project] ?? CONFIG.defaultShards);
  if (!Number.isInteger(n) || n < 1) fail(`bad shard count for ${project}: ${n}`);
  return n;
}

async function api(method, path, body, contentType = "application/json") {
  const res = await fetch(API + path, {
    method,
    headers: body === undefined ? {} : { "Content-Type": contentType },
    body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
  });
  const text = await res.text();
  let data;
  try {
    data = JSON.parse(text);
  } catch {
    data = { raw: text };
  }
  if (!res.ok) fail(`${method} ${path} -> ${res.status}: ${data.error ?? text}`);
  return data;
}

function fmt(seconds) {
  return seconds === undefined || seconds === null ? "-" : `${seconds.toFixed(1)}s`;
}

function planPath(dir, project, strategy) {
  return join(dir, `${project}.${strategy}.json`);
}

function shardListPath(dir, project, strategy, index) {
  return join(dir, `${project}.${strategy}.shard-${index}.txt`);
}

function resultBase(dir, project, strategy, index) {
  return join(dir, `${project}.${strategy}.shard-${index}`);
}

function readPlans(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir)
    .filter((f) => /\.(naive|timing)\.json$/.test(f))
    .sort()
    .map((f) => JSON.parse(readFileSync(join(dir, f), "utf8")));
}

// Nx is the source of truth for how to list a project's tests: read the
// project's list-tests target and run its command in its cwd.
function nxTarget(project, target) {
  const json = execFileSync(NX, ["show", "project", project, "--json"], { cwd: ROOT, encoding: "utf8" });
  const t = JSON.parse(json).targets?.[target];
  if (!t?.options?.command) fail(`${project} has no ${target} target with a command`);
  return { command: t.options.command, cwd: join(ROOT, t.options.cwd ?? ".") };
}

function listTests(project) {
  const { command, cwd } = nxTarget(project, "list-tests");
  return execFileSync("bash", ["-c", command], { cwd, encoding: "utf8" })
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);
}

// Sum of test case durations in a JUnit file, per file key. Good enough for
// the three known formats. The API has the real parser.
function junitSeconds(path) {
  if (!existsSync(path)) return undefined;
  const xml = readFileSync(path, "utf8");
  let total = 0;
  for (const m of xml.matchAll(/<testcase\b[^>]*?\btime="([0-9.eE+-]+)"/g)) total += Number(m[1]);
  return total;
}

// ---------- commands ----------

async function cmdWait(opts) {
  const deadline = Date.now() + Number(opts.timeout ?? 60) * 1000;
  for (;;) {
    try {
      const res = await fetch(`${API}/healthz`);
      if (res.ok) return console.log(`timing API ready at ${API}`);
    } catch {
      // not up yet
    }
    if (Date.now() > deadline) fail(`timing API at ${API} did not become ready`);
    await new Promise((r) => setTimeout(r, 500));
  }
}

async function cmdPlan(opts) {
  const dir = opts["plan-dir"];
  mkdirSync(dir, { recursive: true });
  const projects = csv(opts.projects, Object.keys(CONFIG.shards));
  const strategies = csv(opts.strategies, STRATEGIES);
  for (const project of projects) {
    const files = listTests(project);
    const shards = shardCount(project, opts.shards);
    for (const strategy of strategies) {
      const plan = await api("POST", `/v1/projects/${project}/plan`, { shards, strategy, files });
      writeFileSync(planPath(dir, project, strategy), JSON.stringify(plan, null, 2) + "\n");
      for (const s of plan.shards) {
        writeFileSync(shardListPath(dir, project, strategy, s.index), s.files.map((f) => f + "\n").join(""));
      }
      const est = plan.shards.map((s) => fmt(s.estimated_seconds)).join(" | ");
      const cold = plan.files_without_history.length;
      console.log(
        `${project} ${strategy.padEnd(6)} ${shards} shards  estimated: ${est}  longest ${fmt(plan.estimated_critical_path_seconds)}` +
          (cold ? `  (${cold}/${files.length} files without history, estimated at ${fmt(plan.default_seconds)})` : ""),
      );
    }
  }
}

function cmdMatrix(opts) {
  const include = [];
  for (const plan of readPlans(opts["plan-dir"])) {
    for (const s of plan.shards) {
      include.push({
        project: plan.project,
        strategy: plan.strategy,
        shard: s.index,
        shards: plan.shards.length,
        label: `${s.index + 1}/${plan.shards.length}`,
        files: s.files.length,
      });
    }
  }
  console.log(JSON.stringify({ include }));
}

function runShard({ project, strategy, shard, planDir, resultsDir, logFile }) {
  const list = shardListPath(planDir, project, strategy, shard);
  if (!existsSync(list)) fail(`no shard list at ${list}; run plan first`);
  mkdirSync(resultsDir, { recursive: true });
  const base = resultBase(resultsDir, project, strategy, shard);
  const files = readFileSync(list, "utf8").split("\n").filter(Boolean);

  return new Promise((resolvePromise) => {
    const started = Date.now();
    const child = spawn(NX, ["run", `${project}:test`, "--output-style=static", "--skip-nx-cache"], {
      cwd: ROOT,
      env: { ...process.env, SHARD_FILES: list, JUNIT_FILE: `${base}.xml`, NX_DAEMON: "false", NX_TUI: "false" },
      stdio: logFile ? ["ignore", "pipe", "pipe"] : "inherit",
    });
    if (logFile) {
      const log = createWriteStream(logFile);
      child.stdout.pipe(log);
      child.stderr.pipe(log);
    }
    child.on("close", (code) => {
      const wall = (Date.now() - started) / 1000;
      const result = {
        project,
        strategy,
        shard,
        files,
        exit_code: code,
        wall_seconds: Math.round(wall * 1000) / 1000,
        test_seconds: junitSeconds(`${base}.xml`),
      };
      writeFileSync(`${base}.json`, JSON.stringify(result, null, 2) + "\n");
      resolvePromise(result);
    });
  });
}

async function cmdRunShard(opts) {
  const result = await runShard({
    project: opts.project,
    strategy: opts.strategy,
    shard: Number(opts.shard),
    planDir: opts["plan-dir"],
    resultsDir: opts["results-dir"],
  });
  console.log(
    `${result.project} ${result.strategy} shard ${result.shard + 1}: ${result.files.length} files, ` +
      `tests ${fmt(result.test_seconds)}, wall ${fmt(result.wall_seconds)}, exit ${result.exit_code}`,
  );
  process.exitCode = result.exit_code;
}

async function runAll(opts, strategy) {
  const plans = readPlans(opts["plan-dir"]).filter((p) => p.strategy === strategy);
  const projects = csv(opts.projects, undefined);
  const selected = projects ? plans.filter((p) => projects.includes(p.project)) : plans;
  if (selected.length === 0) fail(`no ${strategy} plans in ${opts["plan-dir"]}`);
  const logDir = join(opts["results-dir"], "logs");
  mkdirSync(logDir, { recursive: true });
  console.log(`running every ${strategy} shard in parallel (${selected.map((p) => `${p.project} x${p.shards.length}`).join(", ")})`);
  const started = Date.now();
  const results = await Promise.all(
    selected.flatMap((p) =>
      p.shards.map((s) =>
        runShard({
          project: p.project,
          strategy,
          shard: s.index,
          planDir: opts["plan-dir"],
          resultsDir: opts["results-dir"],
          logFile: join(logDir, `${p.project}.${strategy}.shard-${s.index}.log`),
        }).then((r) => {
          console.log(
            `  ${r.project.padEnd(10)} ${strategy} shard ${r.shard + 1}/${p.shards.length}: ${String(r.files.length).padStart(2)} ${r.files.length === 1 ? "file " : "files"}  ` +
              `tests ${fmt(r.test_seconds).padStart(6)}  wall ${fmt(r.wall_seconds).padStart(6)}` +
              (r.exit_code === 0 ? "" : `  FAILED (exit ${r.exit_code})`),
          );
          return r;
        }),
      ),
    ),
  );
  console.log(`  all ${strategy} shards finished in ${fmt((Date.now() - started) / 1000)}`);
  return results;
}

async function cmdRunAll(opts) {
  const results = await runAll(opts, opts.strategy);
  if (results.some((r) => r.exit_code !== 0)) process.exitCode = 1;
}

async function cmdIngest(opts) {
  const runKey = opts["run-key"] ?? fail("--run-key is required");
  // One JUnit file from an unsharded run, e.g. dist/junit/web/all.xml.
  if (opts.file) {
    const project = opts.project ?? fail("--project is required with --file");
    const res = await api(
      "POST",
      `/v1/projects/${project}/runs?run_key=${encodeURIComponent(runKey)}&strategy=unsharded`,
      readFileSync(opts.file, "utf8"),
      "application/xml",
    );
    console.log(`ingested ${opts.file}: ${res.files_recorded} files`);
    return;
  }
  const dir = opts["results-dir"];
  const xmls = existsSync(dir) ? readdirSync(dir).filter((f) => f.endsWith(".xml")).sort() : [];
  if (xmls.length === 0) fail(`no JUnit files in ${dir}`);
  const counts = {};
  for (const f of xmls) {
    const m = /^(.+)\.(naive|timing)\.shard-(\d+)\.xml$/.exec(f);
    if (!m) continue;
    const [, project, strategy] = m;
    const key = encodeURIComponent(`${runKey}-${strategy}`);
    const res = await api(
      "POST",
      `/v1/projects/${project}/runs?run_key=${key}&strategy=${strategy}`,
      readFileSync(join(dir, f), "utf8"),
      "application/xml",
    );
    const label = `${project} ${strategy}`;
    counts[label] = (counts[label] ?? { shards: 0, files: 0 });
    counts[label].shards += 1;
    counts[label].files += res.files_recorded;
  }
  for (const [label, c] of Object.entries(counts)) {
    console.log(`recorded ${label}: ${c.files} files from ${c.shards} shards (run ${runKey})`);
  }
}

// Collects plans and results into one structure per project.
function collect(planDir, resultsDir) {
  const byProject = new Map();
  for (const plan of readPlans(planDir)) {
    const entry = byProject.get(plan.project) ?? { project: plan.project, strategies: {} };
    entry.strategies[plan.strategy] = {
      plan,
      shards: plan.shards.map((s) => {
        const resultFile = `${resultBase(resultsDir, plan.project, plan.strategy, s.index)}.json`;
        const result = existsSync(resultFile) ? JSON.parse(readFileSync(resultFile, "utf8")) : undefined;
        return {
          index: s.index,
          files: s.files,
          estimated_seconds: s.estimated_seconds,
          test_seconds: result?.test_seconds,
          wall_seconds: result?.wall_seconds,
          exit_code: result?.exit_code,
        };
      }),
    };
    byProject.set(plan.project, entry);
  }
  for (const entry of byProject.values()) {
    for (const s of Object.values(entry.strategies)) {
      const walls = s.shards.map((x) => x.wall_seconds).filter((x) => x !== undefined);
      const tests = s.shards.map((x) => x.test_seconds).filter((x) => x !== undefined);
      s.longest_wall_seconds = walls.length ? Math.max(...walls) : undefined;
      s.longest_test_seconds = tests.length ? Math.max(...tests) : undefined;
      s.longest_estimated_seconds = s.plan.estimated_critical_path_seconds;
    }
  }
  return [...byProject.values()];
}

function textReport(data) {
  const lines = [];
  for (const { project, strategies } of data) {
    const names = STRATEGIES.filter((s) => strategies[s]);
    const n = Math.max(...names.map((s) => strategies[s].shards.length));
    lines.push(`${project} (${n} shards)`);
    lines.push(
      "  shard  " + names.map((s) => `${s.padEnd(6)}: files   tests    wall`.padEnd(32)).join(""),
    );
    for (let i = 0; i < n; i++) {
      const cells = names.map((s) => {
        const sh = strategies[s].shards[i];
        if (!sh) return "".padEnd(32);
        return `        ${String(sh.files.length).padStart(5)} ${fmt(sh.test_seconds).padStart(7)} ${fmt(sh.wall_seconds).padStart(7)}`.padEnd(32);
      });
      lines.push(`  ${String(i + 1).padStart(5)}  ${cells.join("")}`);
    }
    const longest = names.map((s) =>
      `        ${"".padStart(5)} ${fmt(strategies[s].longest_test_seconds).padStart(7)} ${fmt(strategies[s].longest_wall_seconds).padStart(7)}`.padEnd(32),
    );
    lines.push(`  ${"max".padStart(5)}  ${longest.join("")}`);
    lines.push("");
  }
  return lines.join("\n");
}

function markdownReport(data, title) {
  const out = [];
  if (title) out.push(`## ${title}`, "");
  out.push("| Project | Shards | Naive longest shard | Timing longest shard | Saved |", "|---|---|---|---|---|");
  for (const { project, strategies } of data) {
    const naive = strategies.naive?.longest_wall_seconds;
    const timing = strategies.timing?.longest_wall_seconds;
    const n = (strategies.timing ?? strategies.naive).shards.length;
    const saved = naive !== undefined && timing !== undefined ? `${fmt(naive - timing)} (${Math.round((1 - timing / naive) * 100)}%)` : "-";
    out.push(`| ${project} | ${n} | ${fmt(naive)} | ${fmt(timing)} | ${saved} |`);
  }
  out.push("", "Wall time per shard (test time from JUnit in parentheses):", "");
  for (const { project, strategies } of data) {
    const names = STRATEGIES.filter((s) => strategies[s]);
    const n = Math.max(...names.map((s) => strategies[s].shards.length));
    out.push(`**${project}**`, "", `| Shard | ${names.map((s) => `${s} files | ${s} wall`).join(" | ")} |`);
    out.push(`|---|${names.map(() => "---|---").join("|")}|`);
    for (let i = 0; i < n; i++) {
      const cells = names.map((s) => {
        const sh = strategies[s].shards[i];
        return sh ? `${sh.files.length} | ${fmt(sh.wall_seconds)} (${fmt(sh.test_seconds)})` : " | ";
      });
      out.push(`| ${i + 1} | ${cells.join(" | ")} |`);
    }
    out.push("");
    out.push("<details><summary>Files per shard</summary>", "");
    for (const s of names) {
      for (const sh of strategies[s].shards) {
        out.push(`- ${s} shard ${sh.index + 1}: ${sh.files.map((f) => `\`${f}\``).join(", ") || "(empty)"}`);
      }
    }
    out.push("", "</details>", "");
  }
  return out.join("\n");
}

function cmdReport(opts) {
  const data = collect(opts["plan-dir"], opts["results-dir"]);
  if (data.length === 0) fail(`no plans in ${opts["plan-dir"]}`);
  if (opts.json) writeFileSync(opts.json, JSON.stringify(data, null, 2) + "\n");
  if (opts.markdown) writeFileSync(opts.markdown, markdownReport(data, opts.title) + "\n");
  console.log(textReport(data));
}

async function cmdSimulate(opts) {
  const projects = csv(opts.projects, Object.keys(CONFIG.shards));
  const counts = csv(opts.shards, ["2", "3", "4", "5", "6"]).map(Number);
  const rows = [];
  for (const project of projects) {
    const files = listTests(project);
    const { files: stats } = await api("GET", `/v1/projects/${project}/timings`);
    const known = new Map(stats.map((s) => [s.file, s.seconds]));
    const durations = files.map((f) => known.get(f)).filter((x) => x !== undefined);
    const total = durations.reduce((a, b) => a + b, 0);
    const slowest = Math.max(0, ...durations);
    console.log(`${project}: ${files.length} files, ${known.size} with history, serial total ${fmt(total)}, slowest file ${fmt(slowest)}`);
    console.log("  shards   naive longest   timing longest   lower bound");
    for (const n of counts) {
      const est = {};
      for (const strategy of STRATEGIES) {
        const plan = await api("POST", `/v1/projects/${project}/plan`, { shards: n, strategy, files });
        est[strategy] = plan.estimated_critical_path_seconds;
      }
      // No split can beat the slowest single file or an even share of the total.
      const bound = Math.max(slowest, total / n);
      rows.push({ project, shards: n, naive: est.naive, timing: est.timing, lower_bound: Math.round(bound * 1000) / 1000, serial: total });
      console.log(`  ${String(n).padStart(6)}   ${fmt(est.naive).padStart(13)}   ${fmt(est.timing).padStart(14)}   ${fmt(bound).padStart(11)}`);
    }
    console.log("");
  }
  if (opts.json) writeFileSync(opts.json, JSON.stringify(rows, null, 2) + "\n");
}

async function cmdCompare(opts) {
  await cmdWait({ timeout: 60 });
  console.log("== plan both strategies from the same history ==");
  await cmdPlan({ ...opts, strategies: STRATEGIES.join(",") });
  const failed = [];
  for (const strategy of STRATEGIES) {
    console.log(`\n== run ${strategy} shards ==`);
    const results = await runAll(opts, strategy);
    failed.push(...results.filter((r) => r.exit_code !== 0));
  }
  console.log("\n== record results ==");
  await cmdIngest({ ...opts, "run-key": opts["run-key"] ?? `local-${Date.now()}` });
  console.log("\n== report ==");
  cmdReport(opts);
  if (failed.length) fail(`${failed.length} shard(s) failed; see ${join(opts["results-dir"], "logs")}`);
}

async function cmdHistory(opts, action) {
  if (action === "export") {
    const h = await api("GET", "/v1/history");
    const out = opts.out ?? fail("--out is required");
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, JSON.stringify(h) + "\n");
    console.log(`exported ${h.runs.length} runs to ${out}`);
  } else if (action === "import") {
    const file = opts.in ?? fail("--in is required");
    if (!existsSync(file)) {
      console.log(`no history at ${file}; starting with an empty history`);
      return;
    }
    const res = await api("PUT", "/v1/history", readFileSync(file, "utf8"));
    console.log(`imported ${res.runs_imported} runs from ${file}`);
  } else {
    fail("usage: history export --out FILE | history import --in FILE");
  }
}

// ---------- main ----------

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    projects: { type: "string" },
    project: { type: "string" },
    strategies: { type: "string" },
    strategy: { type: "string" },
    shards: { type: "string" },
    shard: { type: "string" },
    "plan-dir": { type: "string" },
    "results-dir": { type: "string" },
    "run-key": { type: "string" },
    markdown: { type: "string" },
    json: { type: "string" },
    title: { type: "string" },
    timeout: { type: "string" },
    out: { type: "string" },
    in: { type: "string" },
    file: { type: "string" },
  },
});
const opts = { ...DEFAULTS, ...values };
const [command, ...rest] = positionals;

switch (command) {
  case "wait":
    await cmdWait(opts);
    break;
  case "list":
    console.log(listTests(rest[0] ?? fail("usage: list <project>")).join("\n"));
    break;
  case "plan":
    await cmdPlan(opts);
    break;
  case "matrix":
    cmdMatrix(opts);
    break;
  case "run-shard":
    await cmdRunShard(opts);
    break;
  case "run-all":
    await cmdRunAll(opts);
    break;
  case "ingest":
    await cmdIngest(opts);
    break;
  case "report":
    cmdReport(opts);
    break;
  case "simulate":
    await cmdSimulate(opts);
    break;
  case "compare":
    await cmdCompare(opts);
    break;
  case "history":
    await cmdHistory(opts, rest[0]);
    break;
  default:
    fail(`unknown command ${command ?? "(none)"}; see the header of tools/shard/cli.mjs`);
}
