#!/usr/bin/env node
/*
 * 前端构建产物体积预算闸门（gzip 后 JS 体积）。
 *
 * 防止误把重依赖（图表/播放器/未按需拆分的库）打进首屏 chunk；
 * 需在 `npm run build` 后运行。
 */
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const BUDGETS = [
  {
    name: 'C 端（dist/assets）',
    dir: fileURLToPath(new URL('../dist/assets', import.meta.url)),
    maxEntryKb: 80,
    maxChunkKb: 190,
    maxTotalKb: 520,
  },
  {
    name: '后台（dist/admin/assets）',
    dir: fileURLToPath(new URL('../dist/admin/assets', import.meta.url)),
    maxEntryKb: 40,
    maxChunkKb: 180,
    maxTotalKb: 520,
  },
];

const errors = [];

for (const budget of BUDGETS) {
  const entries = await readdir(budget.dir);
  const jsFiles = entries.filter((name) => name.endsWith('.js'));
  let totalBytes = 0;
  let maxChunk = { name: '', kb: 0 };
  let entryChunk = { name: '', kb: 0 };

  for (const name of jsFiles) {
    const gzBytes = gzipSync(await readFile(join(budget.dir, name))).length;
    totalBytes += gzBytes;
    const kb = gzBytes / 1024;
    if (kb > maxChunk.kb) maxChunk = { name, kb };
    if (/^index-.*\.js$/.test(name)) {
      entryChunk = { name, kb };
      if (kb > budget.maxEntryKb) {
        errors.push(`${budget.name} 首屏入口超限：${name} ${kb.toFixed(1)} kB gzip（上限 ${budget.maxEntryKb} kB）`);
      }
    }
    if (kb > budget.maxChunkKb) {
      errors.push(`${budget.name} 单 chunk 超限：${name} ${kb.toFixed(1)} kB gzip（上限 ${budget.maxChunkKb} kB）`);
    }
  }

  const totalKb = totalBytes / 1024;
  if (totalKb > budget.maxTotalKb) {
    errors.push(`${budget.name} JS 总量超限：${totalKb.toFixed(1)} kB gzip（上限 ${budget.maxTotalKb} kB）`);
  }
  console.log(
    `✓ ${budget.name}：${jsFiles.length} 个 JS，合计 ${totalKb.toFixed(1)} kB gzip（上限 ${budget.maxTotalKb} kB），入口 ${entryChunk.name} ${entryChunk.kb.toFixed(1)} kB，最大 ${maxChunk.name} ${maxChunk.kb.toFixed(1)} kB`,
  );
}

if (errors.length > 0) {
  console.error('✗ 前端产物体积超预算：');
  for (const line of errors) console.error(`  - ${line}`);
  process.exit(1);
}
