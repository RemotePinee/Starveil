#!/usr/bin/env node
/*
 * 依赖方向闸门。
 *
 *   app → routes → features/admin → shared
 *
 * shared 不依赖任何上层；feature 之间只允许通过各自的 index.ts 公开；
 * routes 只做装配；admin 与 C 端互不 import。
 */
import { readdir, readFile } from 'node:fs/promises';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const SRC = fileURLToPath(new URL('../src/', import.meta.url));
const EXTS = ['.ts', '.tsx'];

function layerOf(rel) {
  return rel.split('/')[0] ?? '';
}

async function walk(dir, out = []) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) await walk(full, out);
    else if (EXTS.some((ext) => entry.name.endsWith(ext))) out.push(full);
  }
  return out;
}

function importsOf(text) {
  const out = [];
  for (const match of text.matchAll(/(?:from\s+|import\s*\(\s*)['"]([^'"]+)['"]/g)) {
    if (match[1]) out.push(match[1]);
  }
  return out;
}

function resolveTarget(fromRel, spec) {
  if (spec.startsWith('@/')) return spec.slice(2);
  if (spec.startsWith('.')) {
    return relative('.', join(dirname(fromRel), spec)).replace(/\\/g, '/');
  }
  return null;
}

function violation(fromRel, targetRel) {
  const fromLayer = layerOf(fromRel);
  const targetLayer = layerOf(targetRel);
  const fromFeature = fromRel.match(/^features\/([^/]+)\//)?.[1];
  const targetFeature = targetRel.match(/^features\/([^/]+)\//)?.[1];

  if (fromLayer === 'shared' && ['features', 'admin', 'routes', 'app'].includes(targetLayer)) {
    return `shared 不能依赖 ${targetLayer}`;
  }
  if (fromLayer === 'features') {
    if (['admin', 'routes', 'app'].includes(targetLayer)) return `feature 不能依赖 ${targetLayer}`;
    if (targetLayer === 'features' && fromFeature && targetFeature && fromFeature !== targetFeature) {
      return `feature ${fromFeature} 不能直接依赖 feature ${targetFeature}`;
    }
  }
  if (fromLayer === 'admin' && ['features', 'web', 'routes'].includes(targetLayer)) {
    return `admin 不能依赖 ${targetLayer}`;
  }
  if (fromLayer === 'routes' && targetLayer === 'admin') return 'routes 不能依赖 admin';
  if (fromLayer === 'routes' && targetLayer === 'app') return 'routes 不能依赖 app';
  return null;
}

const files = await walk(SRC);
const errors = [];
for (const file of files) {
  const rel = relative(SRC, file).replace(/\\/g, '/');
  const text = await readFile(file, 'utf8');
  for (const spec of importsOf(text)) {
    const targetRel = resolveTarget(rel, spec);
    if (!targetRel) continue;
    const message = violation(rel, targetRel);
    if (message) errors.push(`${rel} → ${spec}：${message}`);
  }
}

if (errors.length > 0) {
  console.error('✗ 依赖方向违规：');
  for (const line of errors) console.error(`  - ${line}`);
  process.exit(1);
}
console.log(`✓ 依赖方向闸门通过（${files.length} 个文件）`);
