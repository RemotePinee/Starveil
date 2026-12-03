#!/usr/bin/env node
/*
 * 依赖方向与端间隔离闸门（覆盖 C 端 src/ 与后台 admin/src/）。
 *
 * C 端：app → routes → features → shared（feature 间禁止互引；不得引入后台重依赖）
 * 后台：features → components → lib（lib/components 不得反向依赖上层；不得引入 C 端代码或播放器库）
 */
import { readdir, readFile } from 'node:fs/promises';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const WEB_SRC = fileURLToPath(new URL('../src/', import.meta.url));
const ADMIN_SRC = fileURLToPath(new URL('../admin/src/', import.meta.url));
const EXTS = ['.ts', '.tsx'];

const ADMIN_ONLY_PKGS = new Set(['cobe', 'recharts']);
const WEB_ONLY_PKGS = new Set(['xgplayer', 'xgplayer-hls', 'hls.js']);
/** 后台存量 3 处 components → features 反向依赖基线：只许减不许增，禁止新增同类依赖。 */
const ADMIN_COMPONENT_LEGACY_ALLOW = new Set([
  'components/shell/TopNav.tsx -> features/assistant/AdminAssistantDialog',
  'components/ui/FieldControl.tsx -> features/resources/schema',
  'components/ui/FieldControl.tsx -> features/settings/ImageField',
]);

function layerOf(rel) {
  return rel.split('/')[0] ?? '';
}

function packageRoot(spec) {
  if (spec.startsWith('@')) {
    const [scope, name] = spec.split('/');
    return name ? `${scope}/${name}` : spec;
  }
  return spec.split('/')[0] ?? spec;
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

function webViolation(fromRel, spec) {
  if (ADMIN_ONLY_PKGS.has(packageRoot(spec))) {
    return `C 端禁止引入后台专属依赖 ${spec}`;
  }
  const targetRel = resolveTarget(fromRel, spec);
  if (!targetRel) return null;
  if (targetRel.startsWith('../admin/') || targetRel === '../admin') {
    return 'C 端不能依赖 admin';
  }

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

function adminViolation(fromRel, spec) {
  if (WEB_ONLY_PKGS.has(packageRoot(spec))) {
    return `后台禁止引入 C 端播放依赖 ${spec}`;
  }
  const targetRel = resolveTarget(fromRel, spec);
  if (!targetRel) return null;
  if (targetRel.startsWith('../') || targetRel.startsWith('../../src/')) {
    return '后台不能跨出 admin/src 引用 C 端源码';
  }

  const fromLayer = layerOf(fromRel);
  const targetLayer = layerOf(targetRel);
  if (fromLayer === 'lib' && ['components', 'features'].includes(targetLayer)) {
    return `admin/lib 不能依赖 ${targetLayer}`;
  }
  if (fromLayer === 'components' && targetLayer === 'features') {
    const key = `${fromRel} -> ${targetRel}`;
    if (!ADMIN_COMPONENT_LEGACY_ALLOW.has(key)) {
      return 'admin/components 不能依赖 features';
    }
  }
  return null;
}

const errors = [];
const webFiles = await walk(WEB_SRC);
for (const file of webFiles) {
  const rel = relative(WEB_SRC, file).replace(/\\/g, '/');
  const text = await readFile(file, 'utf8');
  for (const spec of importsOf(text)) {
    const message = webViolation(rel, spec);
    if (message) errors.push(`src/${rel} → ${spec}：${message}`);
  }
}

const adminFiles = await walk(ADMIN_SRC);
for (const file of adminFiles) {
  const rel = relative(ADMIN_SRC, file).replace(/\\/g, '/');
  const text = await readFile(file, 'utf8');
  for (const spec of importsOf(text)) {
    const message = adminViolation(rel, spec);
    if (message) errors.push(`admin/src/${rel} → ${spec}：${message}`);
  }
}

if (errors.length > 0) {
  console.error('✗ 依赖方向违规：');
  for (const line of errors) console.error(`  - ${line}`);
  process.exit(1);
}
console.log(`✓ 依赖方向闸门通过（C 端 ${webFiles.length} + 后台 ${adminFiles.length} 个文件）`);
