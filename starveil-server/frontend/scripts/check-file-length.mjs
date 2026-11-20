#!/usr/bin/env node
/*
 * C 端文件行数闸门：400 目标、450 触发判断。
 * 豁免与 Android/Go/Admin 共用仓库根的 config/file-size-exemptions.json。
 */
import { readFileSync } from 'node:fs';
import { readdir } from 'node:fs/promises';
import { join, relative, resolve } from 'node:path';

const SOFT_LIMIT = 400;
const HARD_LIMIT = 450;
const REPO_PREFIX = 'starveil-server/frontend/';
const EXEMPTIONS_PATH = resolve(process.cwd(), '../../config/file-size-exemptions.json');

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
  const map = new Map();
  for (const entry of JSON.parse(raw).exemptions ?? []) {
    if (entry?.path) map.set(String(entry.path).replace(/\\/g, '/'), entry);
  }
  return map;
}

async function walk(dir, out = []) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue;
    const full = join(dir, entry.name);
    if (entry.isDirectory()) await walk(full, out);
    else if (EXTENSIONS.some((ext) => entry.name.endsWith(ext))) out.push(full);
  }
  return out;
}

function problems(ex, lines, today) {
  const out = [];
  if (lines > ex.maxLines) out.push(`豁免上限 ${ex.maxLines}，当前 ${lines} 行，涨了要重新评估`);
  if (!String(ex.reason ?? '').trim()) out.push('豁免缺少 reason');
  if (!String(ex.owner ?? '').trim()) out.push('豁免缺少 owner');
  const reviewBy = new Date(`${ex.reviewBy ?? ''}T00:00:00`);
  if (Number.isNaN(reviewBy.getTime()) || reviewBy < today) {
    out.push(`豁免 reviewBy 缺失或已过期（${ex.reviewBy ?? '空'}）`);
  }
  return out;
}

const files = [];
for (const root of ROOTS) await walk(root, files);
const exemptions = loadExemptions();
const today = new Date();
today.setHours(0, 0, 0, 0);

const over = [];
const warned = [];
const seen = new Set();

for (const file of files) {
  const rel = relative('.', file).replace(/\\/g, '/');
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
  seen.add(repoPath);
  const detail = problems(ex, lines, today);
  if (detail.length > 0) over.push({ rel, problems: detail });
}

for (const [repoPath] of exemptions) {
  // 后台是同一个 package 下的第二个入口（admin/），它的豁免由 admin 的闸门校验。
  if (!repoPath.startsWith(`${REPO_PREFIX}src/`)) continue;
  if (!seen.has(repoPath)) {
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
  for (const { rel, problems: detail } of over) {
    for (const item of detail) console.error(`  - ${rel}: ${item}`);
  }
  process.exit(1);
}

console.log(`✓ 文件行数闸门通过（${files.length} 个文件，目标 ${SOFT_LIMIT} / 触发 ${HARD_LIMIT}）`);
