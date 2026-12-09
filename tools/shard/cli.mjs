#!/usr/bin/env node
// Shard client for the lab. It talks to the timing API and runs the Nx
// test:unit target. CI and the local Makefile both use it, so the two flows
// match. No dependencies beyond Node itself.
//
//   node tools/shard/cli.mjs <command> [--flag value ...]
//
// A plan covers every project it is given: the test files of all of them
// are packed into one set of shards per strategy, so one shard can run web,
// rails and Go tests. Each project's test:unit target reads its own part of
// the plan from two environment variables:
//
//   SHARD_PLAN   path to one strategy's plan, e.g. dist/shard-plan/timing.json
//                (relative to the workspace root)
//   SHARD_INDEX  zero-based shard index
//
// Strategies: naive (equal file counts), timing (balance file durations) and
// setup (balance file durations plus the setup each project costs a shard).
//
// Setup is measured per shard and project: the time a CI step spent on the
// project's toolchain (from the SETUP_MARKS file the workflow writes, if
// any) plus the project's boot time (its test:unit run minus the time of its
// test cases).
//
// Commands
//   wait                         wait until the API answers /healthz
//   projects                     print the projects that have a test:unit target
//   list <project>               print the project's test files (its list-tests target)
//   plan                         ask the API for one plan per strategy and write them to --plan-dir
//   matrix                       print a GitHub Actions matrix for the plans in --plan-dir
//   slice <project>              print the project's files on shard SHARD_INDEX of SHARD_PLAN
//   run-shard [-- command ...]   run one shard: the Nx command (default: nx run-many -t
//                                test:unit for the plan's projects) with SHARD_PLAN and
//                                SHARD_INDEX set, and record its wall time
//   run-all                      run every shard of one strategy in parallel (local)
//   ingest                       send every shard's JUnit (or one --file) to the API
//   report                       compare strategies per shard (text, markdown, json)
//   simulate                     estimate the longest shard for several shard counts
//
// plan and simulate take --setup, inline JSON or a JSON file such as
// '{"rails":0}', to replace the setup history of the projects it names:
// "what if setup cost this much".
//   compare                      plan, run both strategies, ingest and report (local)
//   history export|import        save or restore the API's history as a JSON file
//
// Environment: TIMING_API_URL (default http://localhost:8080)

import { spawn, execFileSync } from "node:child_process";
import { createWriteStream, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const CONFIG = JSON.parse(readFileSync(join(ROOT, "tools/shard/config.json"), "utf8"));
const API = (process.env.TIMING_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const NX = join(ROOT, "node_modules/.bin/nx");
const TARGET = "test:unit";
const STRATEGIES = ["naive", "timing", "setup"];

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

function shardCount(override) {
  const n = Number(override ?? CONFIG.shards);
  if (!Number.isInteger(n) || n < 1) fail(`bad shard count: ${n}`);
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

function planPath(dir, strategy) {
  return join(dir, `${strategy}.json`);
}

// A shard's results: a directory with one JUnit file per project, and a
// JSON summary next to it.
function resultDir(dir, strategy, index) {
  return join(dir, `${strategy}.shard-${index}`);
}

function readPlans(dir) {
  if (!existsSync(dir)) return [];
  return STRATEGIES.map((s) => planPath(dir, s))
    .filter((f) => existsSync(f))
    .map((f) => JSON.parse(readFileSync(f, "utf8")));
}

function readPlan(dir, strategy) {
  const file = planPath(dir, strategy);
  if (!existsSync(file)) fail(`no ${strategy} plan at ${file}; run plan first`);
  return JSON.parse(readFileSync(file, "utf8"));
}

const round3 = (x) => Math.round(x * 1000) / 1000;

// "rails 4, web 3": which projects a shard runs, and how many files each.
function composition(files) {
  return Object.entries(files)
    .map(([p, list]) => `${p} ${list.length}`)
    .join(", ") || "empty";
}

function planProjects(plan) {
  return [...new Set(plan.shards.flatMap((s) => Object.keys(s.files)))].sort();
}

function projectsWithTarget() {
  const json = execFileSync(NX, ["show", "projects", `--withTarget=${TARGET}`, "--json"], { cwd: ROOT, encoding: "utf8" });
  return JSON.parse(json).sort();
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

function setupOverride(value) {
  if (!value) return undefined;
  return JSON.parse(value.trim().startsWith("{") ? value : readFileSync(value, "utf8"));
}

function listAll(projects) {
  return Object.fromEntries(projects.map((p) => [p, listTests(p)]));
}

// Sum of test case durations in a JUnit file. Good enough for the three
// known formats. The API has the real parser.
function junitSeconds(path) {
  if (!existsSync(path)) return undefined;
  const xml = readFileSync(path, "utf8");
  let total = 0;
  for (const m of xml.matchAll(/<testcase\b[^>]*?\btime="([0-9.eE+-]+)"/g)) total += Number(m[1]);
  return total;
}

// The workflow appends "<label> <epoch seconds>" to SETUP_MARKS after each
// setup step: "start" first, "base" once the shared setup (checkout, Node,
// npm ci) is done, then the name of each project whose toolchain it set up.
// Each label gets the time since the line before it.
function readSetupMarks(file) {
  const out = {};
  if (!file || !existsSync(file)) return out;
  let last;
  for (const line of readFileSync(file, "utf8").split("\n")) {
    const [label, t] = line.trim().split(/\s+/);
    if (!label || !Number.isFinite(Number(t))) continue;
    if (last !== undefined) out[label] = (out[label] ?? 0) + Math.max(0, Number(t) - last);
    last = Number(t);
  }
  return out;
}

// Setup per project on one shard: toolchain step time plus boot, where boot
// is the project's test:unit run (from <project>.time) minus its test cases.
function measureSetup(junitDir, projects, marks) {
  const setup = {};
  for (const p of projects) {
    const timeFile = join(junitDir, `${p}.time`);
    if (!existsSync(timeFile)) continue;
    const [start, end] = readFileSync(timeFile, "utf8").trim().split(/\s+/).map(Number);
    if (!Number.isFinite(start) || !Number.isFinite(end)) continue;
    const boot = Math.max(0, end - start - (junitSeconds(join(junitDir, `${p}.xml`)) ?? 0));
    setup[p] = round3((marks[p] ?? 0) + boot);
  }
  return setup;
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
  const projects = csv(opts.projects, undefined) ?? projectsWithTarget();
  const strategies = csv(opts.strategies, STRATEGIES);
  const files = listAll(projects);
  const total = Object.values(files).reduce((n, l) => n + l.length, 0);
  const shards = shardCount(opts.shards);
  console.log(`${total} test files in ${projects.join(", ")}, ${shards} shards per strategy`);
  for (const strategy of strategies) {
    const plan = await api("POST", "/v1/plan", { shards, strategy, files, setup: setupOverride(opts.setup) });
    writeFileSync(planPath(dir, strategy), JSON.stringify(plan, null, 2) + "\n");
    const cold = Object.values(plan.files_without_history).reduce((n, l) => n + l.length, 0);
    const notes = [];
    if (cold) notes.push(`${cold}/${total} files without history`);
    if (strategy === "setup") {
      const known = Object.entries(plan.project_setup_seconds).filter(([p]) => !plan.projects_without_setup.includes(p));
      notes.push(known.length ? `setup ${known.map(([p, v]) => `${p} ${fmt(v)}`).join(", ")}` : "no setup history: same as timing");
    }
    console.log(
      `${strategy.padEnd(6)} estimated longest shard ${fmt(plan.estimated_critical_path_seconds)}` +
        (notes.length ? `  (${notes.join("; ")})` : ""),
    );
    for (const s of plan.shards) {
      const setup = s.setup_seconds ? ` incl. ${fmt(s.setup_seconds)} setup` : "";
      console.log(`  shard ${s.index + 1}/${shards}: ${fmt(s.estimated_seconds).padStart(6)}${setup}  ${composition(s.files)}`);
    }
  }
}

function cmdMatrix(opts) {
  const include = [];
  for (const plan of readPlans(opts["plan-dir"])) {
    for (const s of plan.shards) {
      const projects = Object.keys(s.files).sort();
      include.push({
        strategy: plan.strategy,
        shard: s.index,
        label: `${s.index + 1}/${plan.shards.length}`,
        files: s.file_count,
        projects: projects.join(","),
        // Toolchains the shard needs beyond Node. A project with no files on
        // the shard no-ops before it touches its toolchain.
        ruby: projects.includes("rails"),
        go: projects.includes("timing-api"),
      });
    }
  }
  console.log(JSON.stringify({ include }));
}

// Used by every project's test:unit target to find its own files.
function cmdSlice(project) {
  // A relative path is from the workspace root: targets run in their project.
  const planFile = resolve(ROOT, process.env.SHARD_PLAN ?? fail("SHARD_PLAN is not set"));
  const index = Number(process.env.SHARD_INDEX);
  if (!Number.isInteger(index) || index < 0) fail(`SHARD_INDEX must be a shard index, got ${process.env.SHARD_INDEX}`);
  if (!existsSync(planFile)) fail(`no shard plan at ${planFile}`);
  const plan = JSON.parse(readFileSync(planFile, "utf8"));
  const shard = plan.shards[index] ?? fail(`${planFile} has no shard ${index}`);
  for (const f of shard.files[project] ?? []) console.log(f);
}

function runShard({ strategy, shard, planDir, resultsDir, command, logFile }) {
  const plan = readPlan(planDir, strategy);
  const s = plan.shards[shard] ?? fail(`the ${strategy} plan has no shard ${shard}`);
  const junitDir = resultDir(resultsDir, strategy, shard);
  // Start clean: a report left by an earlier run of this shard would be
  // ingested again as if this run had produced it.
  rmSync(junitDir, { recursive: true, force: true });
  mkdirSync(junitDir, { recursive: true });
  const [cmd, ...args] = command?.length
    ? command
    : [NX, "run-many", "-t", TARGET, `--projects=${planProjects(plan).join(",")}`, "--parallel=1", "--output-style=static", "--skip-nx-cache"];

  return new Promise((resolvePromise) => {
    const started = Date.now();
    const child = spawn(cmd, args, {
      cwd: ROOT,
      env: {
        ...process.env,
        SHARD_PLAN: planPath(planDir, strategy),
        SHARD_INDEX: String(shard),
        JUNIT_DIR: junitDir,
        NX_DAEMON: "false",
        NX_TUI: "false",
      },
      stdio: logFile ? ["ignore", "pipe", "pipe"] : "inherit",
    });
    if (logFile) {
      const log = createWriteStream(logFile);
      child.stdout.pipe(log);
      child.stderr.pipe(log);
    }
    child.on("error", (err) => fail(`could not start ${cmd}: ${err.message}`));
    child.on("close", (code) => {
      const wall = (Date.now() - started) / 1000;
      const projects = Object.keys(s.files);
      const tests = projects.map((p) => junitSeconds(join(junitDir, `${p}.xml`)));
      const marks = readSetupMarks(process.env.SETUP_MARKS);
      const setup = measureSetup(junitDir, projects, marks);
      const result = {
        strategy,
        shard,
        files: s.files,
        file_count: s.file_count,
        exit_code: code,
        wall_seconds: round3(wall),
        test_seconds: tests.some((t) => t !== undefined) ? round3(tests.reduce((a, t) => a + (t ?? 0), 0)) : undefined,
        // Per project: toolchain steps plus boot. Shared setup (checkout,
        // Node, npm ci) is the same on every shard and kept apart.
        setup,
        setup_seconds: round3(Object.values(setup).reduce((a, b) => a + b, 0)),
        shared_setup_seconds: marks.base === undefined ? undefined : round3(marks.base),
      };
      writeFileSync(`${junitDir}.json`, JSON.stringify(result, null, 2) + "\n");
      resolvePromise(result);
    });
  });
}

async function cmdRunShard(opts, command) {
  const result = await runShard({
    strategy: opts.strategy ?? fail("--strategy is required"),
    shard: Number(opts.shard ?? fail("--shard is required")),
    planDir: opts["plan-dir"],
    resultsDir: opts["results-dir"],
    command,
  });
  console.log(
    `${result.strategy} shard ${result.shard + 1}: ${result.file_count} files (${composition(result.files)}), ` +
      `tests ${fmt(result.test_seconds)}, wall ${fmt(result.wall_seconds)}, ` +
      `setup ${Object.entries(result.setup).map(([p, v]) => `${p} ${fmt(v)}`).join(", ") || "-"}, exit ${result.exit_code}`,
  );
  process.exitCode = result.exit_code;
}

async function runAll(opts, strategy) {
  const plan = readPlan(opts["plan-dir"], strategy);
  const n = plan.shards.length;
  const logDir = join(opts["results-dir"], "logs");
  mkdirSync(logDir, { recursive: true });
  console.log(`running all ${n} ${strategy} shards in parallel, each one nx run-many -t ${TARGET}`);
  const started = Date.now();
  const results = await Promise.all(
    plan.shards.map((s) =>
      runShard({
        strategy,
        shard: s.index,
        planDir: opts["plan-dir"],
        resultsDir: opts["results-dir"],
        logFile: join(logDir, `${strategy}.shard-${s.index}.log`),
      }).then((r) => {
        console.log(
          `  ${strategy} shard ${r.shard + 1}/${n}: ${String(r.file_count).padStart(2)} ${r.file_count === 1 ? "file " : "files"}  ` +
            `tests ${fmt(r.test_seconds).padStart(6)}  setup ${fmt(r.setup_seconds).padStart(5)}  wall ${fmt(r.wall_seconds).padStart(6)}  ${composition(r.files)}` +
            (r.exit_code === 0 ? "" : `  FAILED (exit ${r.exit_code})`),
        );
        return r;
      }),
    ),
  );
  console.log(`  all ${strategy} shards finished in ${fmt((Date.now() - started) / 1000)}`);
  return results;
}

async function cmdRunAll(opts) {
  const results = await runAll(opts, opts.strategy ?? fail("--strategy is required"));
  if (results.some((r) => r.exit_code !== 0)) process.exitCode = 1;
}

async function cmdIngest(opts) {
  const runKey = opts["run-key"] ?? fail("--run-key is required");
  // One JUnit file from an unsharded run, e.g. dist/junit/web.xml.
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
  const shardDirs = existsSync(dir) ? readdirSync(dir).filter((d) => /^(naive|timing|setup)\.shard-\d+$/.test(d)).sort() : [];
  const counts = {};
  const setups = {};
  for (const d of shardDirs) {
    const strategy = d.split(".")[0];
    const summary = join(dir, `${d}.json`);
    if (existsSync(summary)) {
      for (const [project, seconds] of Object.entries(JSON.parse(readFileSync(summary, "utf8")).setup ?? {})) {
        if (!Number.isFinite(seconds)) continue;
        const k = `${project} ${strategy}`;
        (setups[k] ??= { project, strategy, setups: [] }).setups.push({ shard: d, seconds });
      }
    }
    for (const f of readdirSync(join(dir, d)).filter((x) => x.endsWith(".xml")).sort()) {
      const project = f.slice(0, -".xml".length);
      const key = encodeURIComponent(`${runKey}-${strategy}`);
      const res = await api(
        "POST",
        `/v1/projects/${project}/runs?run_key=${key}&strategy=${strategy}`,
        readFileSync(join(dir, d, f), "utf8"),
        "application/xml",
      );
      const label = `${project} ${strategy}`;
      counts[label] = counts[label] ?? { shards: 0, files: 0 };
      counts[label].shards += 1;
      counts[label].files += res.files_recorded;
    }
  }
  if (Object.keys(counts).length === 0) fail(`no JUnit files in ${dir}`);
  for (const { project, strategy, setups: list } of Object.values(setups)) {
    await api("POST", `/v1/projects/${project}/setups`, { run_key: `${runKey}-${strategy}`, strategy, setups: list });
  }
  for (const [label, c] of Object.entries(counts).sort()) {
    const st = setups[label];
    const setupNote = st ? `, setup ${st.setups.map((x) => fmt(x.seconds)).join(" ")}` : "";
    console.log(`recorded ${label}: ${c.files} files from ${c.shards} shards${setupNote} (run ${runKey})`);
  }
}

// Collects plans and results into one structure per strategy.
function collect(planDir, resultsDir) {
  const strategies = {};
  for (const plan of readPlans(planDir)) {
    const shards = plan.shards.map((s) => {
      const resultFile = `${resultDir(resultsDir, plan.strategy, s.index)}.json`;
      const result = existsSync(resultFile) ? JSON.parse(readFileSync(resultFile, "utf8")) : undefined;
      return {
        index: s.index,
        files: s.files,
        file_count: s.file_count,
        estimated_seconds: s.estimated_seconds,
        estimated_setup_seconds: s.setup_seconds,
        test_seconds: result?.test_seconds,
        setup: result?.setup,
        setup_seconds: result?.setup_seconds,
        wall_seconds: result?.wall_seconds,
        exit_code: result?.exit_code,
      };
    });
    const walls = shards.map((x) => x.wall_seconds).filter((x) => x !== undefined);
    const tests = shards.map((x) => x.test_seconds).filter((x) => x !== undefined);
    strategies[plan.strategy] = {
      plan,
      shards,
      longest_wall_seconds: walls.length ? Math.max(...walls) : undefined,
      longest_test_seconds: tests.length ? Math.max(...tests) : undefined,
      longest_estimated_seconds: plan.estimated_critical_path_seconds,
    };
  }
  if (Object.keys(strategies).length === 0) return undefined;
  const projects = [...new Set(Object.values(strategies).flatMap((s) => planProjects(s.plan)))].sort();
  const shards = Math.max(...Object.values(strategies).map((s) => s.shards.length));
  return { projects, shards, strategies };
}

function textReport(data) {
  const { strategies, shards: n, projects } = data;
  const names = STRATEGIES.filter((s) => strategies[s]);
  const lines = [`${projects.join(", ")} in ${n} shards per strategy`, ""];
  for (const s of names) {
    const st = strategies[s];
    lines.push(`${s}`);
    lines.push("  shard  files    tests    setup     wall  projects");
    for (const sh of st.shards) {
      lines.push(
        `  ${String(sh.index + 1).padStart(5)}  ${String(sh.file_count).padStart(5)}  ${fmt(sh.test_seconds).padStart(7)}  ${fmt(sh.setup_seconds).padStart(7)}  ${fmt(sh.wall_seconds).padStart(7)}  ${composition(sh.files)}`,
      );
    }
    lines.push(`  ${"max".padStart(5)}  ${"".padStart(5)}  ${fmt(st.longest_test_seconds).padStart(7)}  ${"".padStart(7)}  ${fmt(st.longest_wall_seconds).padStart(7)}`);
    lines.push("");
  }
  return lines.join("\n");
}

function markdownReport(data, title) {
  const { strategies, shards: n, projects } = data;
  const names = STRATEGIES.filter((s) => strategies[s]);
  const out = [];
  if (title) out.push(`## ${title}`, "");
  out.push(`Projects: ${projects.map((p) => `\`${p}\``).join(", ")}. ${n} shards per strategy.`, "");
  out.push("| Strategy | Longest shard (wall) | Longest shard (tests) | Estimated longest |", "|---|---|---|---|");
  for (const s of names) {
    const st = strategies[s];
    out.push(`| ${s} | ${fmt(st.longest_wall_seconds)} | ${fmt(st.longest_test_seconds)} | ${fmt(st.longest_estimated_seconds)} |`);
  }
  const naive = strategies.naive?.longest_wall_seconds;
  for (const s of names.filter((x) => x !== "naive")) {
    const v = strategies[s].longest_wall_seconds;
    if (naive !== undefined && v !== undefined) {
      out.push("", `${s} saved ${fmt(naive - v)} (${Math.round((1 - v / naive) * 100)}%) on the longest shard against naive.`);
    }
  }
  out.push("", "Wall time per shard, with test time from JUnit and measured setup (toolchain steps plus boot) in parentheses:", "");
  out.push(`| Shard | ${names.map((s) => `${s} files | ${s} wall (tests, setup)`).join(" | ")} |`);
  out.push(`|---|${names.map(() => "---|---").join("|")}|`);
  for (let i = 0; i < n; i++) {
    const cells = names.map((s) => {
      const sh = strategies[s].shards[i];
      return sh ? `${sh.file_count} (${composition(sh.files)}) | ${fmt(sh.wall_seconds)} (${fmt(sh.test_seconds)}, ${fmt(sh.setup_seconds)})` : " | ";
    });
    out.push(`| ${i + 1} | ${cells.join(" | ")} |`);
  }
  out.push("", "<details><summary>Files per shard</summary>", "");
  for (const s of names) {
    for (const sh of strategies[s].shards) {
      const parts = Object.entries(sh.files).map(([p, list]) => `${p}: ${list.map((f) => `\`${f}\``).join(", ")}`);
      out.push(`- ${s} shard ${sh.index + 1}: ${parts.join("; ") || "(empty)"}`);
    }
  }
  out.push("", "</details>", "");
  return out.join("\n");
}

function cmdReport(opts) {
  const data = collect(opts["plan-dir"], opts["results-dir"]);
  if (!data) fail(`no plans in ${opts["plan-dir"]}`);
  if (opts.json) writeFileSync(opts.json, JSON.stringify(data, null, 2) + "\n");
  if (opts.markdown) writeFileSync(opts.markdown, markdownReport(data, opts.title) + "\n");
  console.log(textReport(data));
}

async function cmdSimulate(opts) {
  const projects = csv(opts.projects, undefined) ?? projectsWithTarget();
  const counts = csv(opts.shards, ["2", "3", "4", "5", "6"]).map(Number);
  const files = listAll(projects);
  const durations = [];
  let known = 0;
  for (const project of projects) {
    const { files: stats } = await api("GET", `/v1/projects/${project}/timings`);
    const byFile = new Map(stats.map((s) => [s.file, s.seconds]));
    for (const f of files[project]) {
      if (byFile.has(f)) {
        durations.push(byFile.get(f));
        known += 1;
      }
    }
  }
  const total = durations.reduce((a, b) => a + b, 0);
  const slowest = Math.max(0, ...durations);
  const count = Object.values(files).reduce((n, l) => n + l.length, 0);
  const setup = setupOverride(opts.setup);
  console.log(`${projects.join(", ")}: ${count} files, ${known} with history, serial test total ${fmt(total)}, slowest file ${fmt(slowest)}`);
  const rows = [];
  let setupLine;
  for (const n of counts) {
    const row = { shards: n };
    for (const strategy of STRATEGIES) {
      const plan = await api("POST", "/v1/plan", { shards: n, strategy, files, setup });
      row[strategy] = plan.estimated_critical_path_seconds;
      row[`${strategy}_shards`] = plan.shards.map((s) => ({ files: s.files, estimated_seconds: s.estimated_seconds, setup_seconds: s.setup_seconds }));
      setupLine ??= Object.entries(plan.project_setup_seconds)
        .map(([p, v]) => `${p} ${plan.projects_without_setup.includes(p) ? "none" : fmt(v)}`)
        .join(", ");
    }
    rows.push(row);
  }
  console.log(`setup per project: ${setupLine}`);
  console.log("estimated longest shard, setup included:");
  console.log("  shards   naive longest   timing longest    setup longest");
  for (const r of rows) {
    console.log(`  ${String(r.shards).padStart(6)}   ${fmt(r.naive).padStart(13)}   ${fmt(r.timing).padStart(14)}   ${fmt(r.setup).padStart(14)}`);
  }
  if (opts.json) writeFileSync(opts.json, JSON.stringify({ setup: setup ?? null, rows }, null, 2) + "\n");
}

async function cmdCompare(opts) {
  await cmdWait({ timeout: 60 });
  console.log("== plan every strategy from the same history ==");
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
    setup: { type: "string" },
  },
});
const opts = { ...DEFAULTS, ...values };
const [command, ...rest] = positionals;

switch (command) {
  case "wait":
    await cmdWait(opts);
    break;
  case "projects":
    console.log(projectsWithTarget().join("\n"));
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
  case "slice":
    cmdSlice(rest[0] ?? fail("usage: slice <project>"));
    break;
  case "run-shard":
    await cmdRunShard(opts, rest);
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
