#!/usr/bin/env node
/*
 * 前端文件行数闸门。
 *
 * 为什么需要它：Android 侧有 Gradle 的 verifyFileLength 管 Kotlin 的 450 行，
 * 但 admin 这一半（ts/tsx/css）之前没有任何行数约束——一个组件长到 500 行也
 * 不会有人拦住。这个脚本把同一条线补到前端，规则和 Kotlin 侧一致：
 * 400 行是目标，450 是硬上限。
 *
 * 豁免：确实内聚、拆开反而更难读的文件登记在 EXEMPT 里，并写明理由。
 * 豁免不是"以后再改"的待办，是已经过判断的结论——加一条就要能说出为什么。
 *
 * 用法：node scripts/check-file-length.mjs
 */

import { readFileSync } from 'node:fs';
import { readdir } from 'node:fs/promises';
import { join, relative } from 'node:path';

const SOFT_LIMIT = 400;
const HARD_LIMIT = 450;

/*
 * 已判定保留的文件。键是相对 admin/ 的路径，值是理由。
 * 新增条目必须写清楚"为什么拆了更差"，否则不如直接拆。
 */
const EXEMPT = new Map([
  [
    'src/components/charts/GlobeRegions.tsx',
    'cobe 地球：几何投影 + 拖拽 + 锚点标签 + 主题监听同属一个渲染单元，拆开要在两个文件间来回跳',
  ],
]);

const ROOTS = ['src'];
const EXTENSIONS = ['.ts', '.tsx', '.css'];
/* 测试与脚本不进产物，但一样按同一条线管 */
const SKIP_DIRS = new Set(['node_modules', 'dist', 'coverage']);

async function walk(dir, out = []) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      await walk(full, out);
    } else if (EXTENSIONS.some((ext) => entry.name.endsWith(ext))) {
      out.push(full);
    }
  }
  return out;
}

const files = [];
for (const root of ROOTS) {
  await walk(root, files);
}

const over = [];
const warned = [];

for (const file of files) {
  const rel = relative('.', file).replace(/\\/g, '/');
  // 行数按换行符算，和 wc -l 一致；末尾没有换行时不额外计一行
  const lines = readFileSync(file, 'utf8').split('\n').length - 1;

  if (EXEMPT.has(rel)) continue;
  if (lines > HARD_LIMIT) over.push({ rel, lines });
  else if (lines > SOFT_LIMIT) warned.push({ rel, lines });
}

if (warned.length > 0) {
  console.log(`提示：以下文件超过目标线 ${SOFT_LIMIT} 行（未超硬上限 ${HARD_LIMIT}，下次加功能前先考虑拆分）：`);
  for (const { rel, lines } of warned) console.log(`  ${lines}  ${rel}`);
  console.log('');
}

if (over.length > 0) {
  console.error(`✗ 以下文件超过硬上限 ${HARD_LIMIT} 行：`);
  for (const { rel, lines } of over) console.error(`  ${lines}  ${rel}`);
  console.error('');
  console.error('处理方式：拆文件，或在 scripts/check-file-length.mjs 的 EXEMPT 里');
  console.error('登记并写明"为什么拆了更差"。不要靠删注释或合并代码行蒙混过去。');
  process.exit(1);
}

const exempted = [...EXEMPT.keys()].filter((rel) => files.some((f) => relative('.', f).replace(/\\/g, '/') === rel));
if (exempted.length > 0) {
  console.log(`已豁免 ${exempted.length} 个文件（登记在 scripts/check-file-length.mjs）：`);
  for (const rel of exempted) console.log(`  ${rel}`);
}

console.log(`✓ 文件行数闸门通过（${files.length} 个文件，硬上限 ${HARD_LIMIT}）`);
