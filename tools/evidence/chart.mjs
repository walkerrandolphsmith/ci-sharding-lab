#!/usr/bin/env node
// Renders measured shard wall times from a `report --json` file as an SVG:
// one panel per project, one bar per shard, naive above timing-based.
//
//   node tools/evidence/chart.mjs <report.json> <out.svg> [title]
//
// Colors are two validated categorical slots (blue, orange) on a white
// surface. Every bar carries its value as text, so identity and value never
// rely on color alone, and the README has the same numbers as a table.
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
};
const LABEL = { naive: "naive (by file count)", timing: "timing-based (bin packing)" };
const STRATEGIES = ["naive", "timing"];

const W = 860;
const left = 150;
const right = 90;
const plotW = W - left - right;
const barH = 14;
const gap = 2; // surface gap between adjacent bars
const groupGap = 12;
const panelGap = 34;

const maxWall = Math.max(
  ...data.flatMap((p) => STRATEGIES.flatMap((s) => (p.strategies[s]?.shards ?? []).map((x) => x.wall_seconds ?? 0))),
);
const step = maxWall > 30 ? 10 : 5;
const xMax = Math.ceil(maxWall / step) * step;
const x = (v) => left + (v / xMax) * plotW;
const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;");

const parts = [];
let y = 70;

// Legend (two series), above the panels.
let lx = left;
for (const s of STRATEGIES) {
  parts.push(`<rect x="${lx}" y="44" width="12" height="12" rx="3" fill="${C[s]}"/>`);
  parts.push(`<text x="${lx + 18}" y="54" class="t">${LABEL[s]}</text>`);
  lx += 18 + LABEL[s].length * 7 + 28;
}

for (const p of data) {
  const present = STRATEGIES.filter((s) => p.strategies[s]);
  const n = Math.max(...present.map((s) => p.strategies[s].shards.length));
  const panelH = present.length * n * (barH + gap) + (present.length - 1) * groupGap;
  const top = y + 22;

  parts.push(`<text x="16" y="${y + 10}" class="h">${esc(p.project)}</text>`);
  // Recessive vertical gridlines with tick labels below the panel.
  for (let v = 0; v <= xMax; v += step) {
    parts.push(`<line x1="${x(v)}" x2="${x(v)}" y1="${top - 4}" y2="${top + panelH}" stroke="${C.grid}" stroke-width="1"/>`);
    parts.push(`<text x="${x(v)}" y="${top + panelH + 14}" class="m" text-anchor="middle">${v}s</text>`);
  }

  let by = top;
  for (const s of present) {
    const st = p.strategies[s];
    const longest = st.longest_wall_seconds;
    st.shards.forEach((sh, i) => {
      const v = sh.wall_seconds ?? 0;
      const w = Math.max(1, x(v) - left);
      const isLongest = v === longest;
      if (i === 0) parts.push(`<text x="16" y="${by + barH - 3}" class="t">${s}</text>`);
      parts.push(`<text x="${left - 8}" y="${by + barH - 3}" class="m" text-anchor="end">shard ${i + 1}</text>`);
      // Square at the baseline, 4px rounded at the data end.
      const r = Math.min(4, w / 2);
      parts.push(
        `<path d="M${left},${by} h${w - r} a${r},${r} 0 0 1 ${r},${r} v${barH - 2 * r} a${r},${r} 0 0 1 -${r},${r} h-${w - r} z" fill="${C[s]}">` +
          `<title>${esc(p.project)} ${s} shard ${i + 1}: ${v.toFixed(1)}s wall, ${sh.files.length} files</title></path>`,
      );
      parts.push(
        `<text x="${x(v) + 6}" y="${by + barH - 3}" class="${isLongest ? "tb" : "m"}">${v.toFixed(1)}s${isLongest ? "  longest" : ""}</text>`,
      );
      by += barH + gap;
    });
    by += groupGap - gap;
  }
  y = top + panelH + panelGap;
}

const H = y - 6;
const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(title)}">
<style>
  text { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif; }
  .title { font-size: 16px; font-weight: 600; fill: ${C.text}; }
  .h { font-size: 14px; font-weight: 600; fill: ${C.text}; }
  .t { font-size: 12px; fill: ${C.text}; }
  .tb { font-size: 12px; font-weight: 600; fill: ${C.text}; }
  .m { font-size: 11px; fill: ${C.muted}; }
</style>
<rect width="100%" height="100%" fill="${C.surface}"/>
<text x="16" y="26" class="title">${esc(title)}</text>
${parts.join("\n")}
</svg>
`;
writeFileSync(output, svg);
console.log(`wrote ${output}`);
