#!/usr/bin/env node
/*
 * 前端文件行数闸门。
 *
 * 400 行是目标，450 是触发判断，不是"必须拆"。为了行数把一个内聚单元切成
 * Part2 / helpers2，会让一个不变量散落在两个文件里，比超限更难维护。
 *
 * 超过 450 时：拆按职责切；不拆必须登记仓库根的
 * config/file-size-exemptions.json（path/maxLines/reason/owner/reviewBy）。
 * 豁免是固定额度，不是永久通行证：涨过 maxLines、文件回到 450 以内、或
 * reviewBy 过期，都会让闸门失败。
 *
 * 用法：node scripts/check-file-length.mjs
 */

import { readFileSync } from 'node:fs';
import { readdir } from 'node:fs/promises';
import { join, relative, resolve } from 'node:path';

const SOFT_LIMIT = 400;
const HARD_LIMIT = 450;
const REPO_PREFIX = 'starveil-server/frontend/admin/';
const EXEMPTIONS_PATH = resolve(process.cwd(), '../../../config/file-size-exemptions.json');

const ROOTS = ['src'];
const EXTENSIONS = ['.ts', '.tsx', '.css'];
const SKIP_DIRS = new Set(['node_modules', 'dist', 'coverage']);

function loadExemptions() {
  let raw;
  try {
    raw = readFileSync(EXEMPTIONS_PATH, 'utf8');
  } catch (err) {
    if (err.code === 'ENOENT') return new Map();
    throw err;
  }
  const doc = JSON.parse(raw);
  const map = new Map();
  for (const entry of doc.exemptions ?? []) {
    if (entry?.path) map.set(String(entry.path).replace(/\\/g, '/'), entry);
  }
  return map;
}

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

function exemptionProblems(ex, lines, today) {
  const problems = [];
  if (lines > ex.maxLines) {
    problems.push(`豁免上限 ${ex.maxLines}，当前 ${lines} 行，涨了要重新评估`);
  }
  if (!String(ex.reason ?? '').trim()) problems.push('豁免缺少 reason');
  if (!String(ex.owner ?? '').trim()) problems.push('豁免缺少 owner');
  const reviewBy = new Date(`${ex.reviewBy ?? ''}T00:00:00`);
  if (Number.isNaN(reviewBy.getTime()) || reviewBy < today) {
    problems.push(`豁免 reviewBy 缺失或已过期（${ex.reviewBy ?? '空'}）`);
  }
  return problems;
}

const files = [];
for (const root of ROOTS) await walk(root, files);
const exemptions = loadExemptions();
const today = new Date();
today.setHours(0, 0, 0, 0);

const over = [];
const warned = [];
const seenExemptions = new Set();

for (const file of files) {
  const rel = relative('.', file).replace(/\\/g, '/');
  // 行数按换行符算，和 wc -l 一致；末尾没有换行时不额外计一行
  const lines = readFileSync(file, 'utf8').split('\n').length - 1;
  if (lines <= SOFT_LIMIT) continue;

  if (lines <= HARD_LIMIT) {
    warned.push({ rel, lines });
    continue;
  }

  const repoPath = REPO_PREFIX + rel;
  const ex = exemptions.get(repoPath);
  if (!ex) {
    over.push({ rel, problems: [`超过 ${HARD_LIMIT} 行，且无豁免；请拆分或登记 config/file-size-exemptions.json`] });
    continue;
  }
  seenExemptions.add(repoPath);
  const problems = exemptionProblems(ex, lines, today);
  if (problems.length > 0) over.push({ rel, problems });
}

// 文件回到 450 以内、或文件不存在，豁免即失效；不允许留着当永久额度。
for (const [repoPath] of exemptions) {
  if (!repoPath.startsWith(REPO_PREFIX)) continue; // 其它模块的豁免由各自闸门检查
  if (!seenExemptions.has(repoPath)) {
    over.push({
      rel: repoPath.slice(REPO_PREFIX.length),
      problems: ['豁免已失效（文件不存在或已不超过 450 行），请删除'],
    });
  }
}

if (warned.length > 0) {
  console.log(`提示：以下文件超过目标线 ${SOFT_LIMIT} 行（未超 ${HARD_LIMIT}，下次加功能前先考虑拆分）：`);
  for (const { rel, lines } of warned) console.log(`  ${lines}  ${rel}`);
  console.log('');
}

if (over.length > 0) {
  console.error('✗ 文件规模闸门失败：450 行是触发判断，不是必须拆。');
  console.error('拆分按职责切；不拆请在 config/file-size-exemptions.json 登记 reason/owner/reviewBy。');
  for (const { rel, problems } of over) {
    for (const problem of problems) console.error(`  - ${rel}: ${problem}`);
  }
  console.error('');
  process.exit(1);
}

console.log(`✓ 文件行数闸门通过（${files.length} 个文件，目标 ${SOFT_LIMIT} / 触发 ${HARD_LIMIT}）`);
