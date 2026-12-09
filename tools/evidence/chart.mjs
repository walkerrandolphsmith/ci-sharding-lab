#!/usr/bin/env node
// Renders measured shard wall times from a `report --json` file as an SVG:
// one group per strategy, one bar per shard.
//
//   node tools/evidence/chart.mjs <report.json> <out.svg> [title]
//
// Colors are the first three validated categorical slots (blue, orange,
// aqua) on a white surface. Every bar carries its value and the projects it
// ran as text, so identity and value never rely on color alone, and the
// README has the same numbers as a table.
import { readFileSync, writeFileSync } from "node:fs";

const [input, output, title = "Wall time per shard"] = process.argv.slice(2);
if (!input || !output) {
  console.error("usage: chart.mjs <report.json> <out.svg> [title]");
  process.exit(1);
}
const data = JSON.parse(readFileSync(input, "utf8"));

const C = {
  surface: "#ffffff",
  text: "#191919",
  muted: "#666666",
  grid: "#e6e6e6",
  naive: "#257de0",
  timing: "#f47230",
  setup: "#00b894",
};
const LABEL = { naive: "naive (by file count)", timing: "timing-based (bin packing)", setup: "setup-aware (setup + tests)" };
const STRATEGIES = ["naive", "timing", "setup"].filter((s) => data.strategies[s]);

const W = 980;
const left = 150;
const right = 330;
const plotW = W - left - right;
const barH = 16;
const gap = 2; // surface gap between adjacent bars
const groupGap = 18;

const shardsOf = (s) => data.strategies[s].shards;
const maxWall = Math.max(...STRATEGIES.flatMap((s) => shardsOf(s).map((x) => x.wall_seconds ?? 0)));
const step = maxWall > 30 ? 10 : 5;
const xMax = Math.ceil(maxWall / step) * step;
const x = (v) => left + (v / xMax) * plotW;
const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;");
const composition = (files) =>
  Object.entries(files)
    .map(([p, list]) => `${p} ${list.length}`)
    .join(", ") || "empty";

const parts = [];

// Legend, above the plot.
let lx = left;
for (const s of STRATEGIES) {
  parts.push(`<rect x="${lx}" y="44" width="12" height="12" rx="3" fill="${C[s]}"/>`);
  parts.push(`<text x="${lx + 18}" y="54" class="t">${LABEL[s]}</text>`);
  lx += 18 + LABEL[s].length * 6.6 + 28;
}

const top = 84;
const plotH = STRATEGIES.reduce((h, s) => h + shardsOf(s).length * (barH + gap), 0) + (STRATEGIES.length - 1) * groupGap;

// Recessive vertical gridlines with tick labels below the plot.
for (let v = 0; v <= xMax; v += step) {
  parts.push(`<line x1="${x(v)}" x2="${x(v)}" y1="${top - 4}" y2="${top + plotH}" stroke="${C.grid}" stroke-width="1"/>`);
  parts.push(`<text x="${x(v)}" y="${top + plotH + 16}" class="m" text-anchor="middle">${v}s</text>`);
}

let by = top;
for (const s of STRATEGIES) {
  const st = data.strategies[s];
  const longest = st.longest_wall_seconds;
  st.shards.forEach((sh, i) => {
    const v = sh.wall_seconds ?? 0;
    const w = Math.max(1, x(v) - left);
    const isLongest = v === longest;
    if (i === 0) parts.push(`<text x="16" y="${by + barH - 4}" class="h">${s}</text>`);
    parts.push(`<text x="${left - 8}" y="${by + barH - 4}" class="m" text-anchor="end">shard ${i + 1}</text>`);
    // Square at the baseline, 4px rounded at the data end.
    const r = Math.min(4, w / 2);
    const setup = sh.setup_seconds === undefined ? "" : `, ${sh.setup_seconds.toFixed(1)}s setup`;
    parts.push(
      `<path d="M${left},${by} h${w - r} a${r},${r} 0 0 1 ${r},${r} v${barH - 2 * r} a${r},${r} 0 0 1 -${r},${r} h-${w - r} z" fill="${C[s]}">` +
        `<title>${s} shard ${i + 1}: ${v.toFixed(1)}s wall${setup}; ${esc(composition(sh.files))}</title></path>`,
    );
    parts.push(
      `<text x="${x(v) + 6}" y="${by + barH - 4}" class="${isLongest ? "tb" : "m"}">${v.toFixed(1)}s${isLongest ? " longest" : ""}` +
        `<tspan class="m" dx="8">${esc(composition(sh.files))}</tspan></text>`,
    );
    by += barH + gap;
  });
  by += groupGap - gap;
}

const H = top + plotH + 30;
const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(title)}">
<style>
  text { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif; }
  .title { font-size: 16px; font-weight: 600; fill: ${C.text}; }
  .h { font-size: 13px; font-weight: 600; fill: ${C.text}; }
  .t { font-size: 12px; fill: ${C.text}; }
  .tb { font-size: 12px; font-weight: 600; fill: ${C.text}; }
  .m { font-size: 11px; font-weight: 400; fill: ${C.muted}; }
</style>
<rect width="100%" height="100%" fill="${C.surface}"/>
<text x="16" y="26" class="title">${esc(title)}</text>
${parts.join("\n")}
</svg>
`;
writeFileSync(output, svg);
console.log(`wrote ${output}`);
