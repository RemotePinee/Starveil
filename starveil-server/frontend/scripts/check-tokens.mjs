#!/usr/bin/env node
/*
 * 令牌闸门：除 tokens.css 外禁止颜色字面量。
 *
 * 拦截：十六进制 / rgb() / hsl() / Tailwind 任意色值 / 内置调色板工具类 /
 * 内联 style 的颜色与像素。C 端 tokens.css 是唯一允许定义颜色的位置。
 */
import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../src/', import.meta.url));
const ALLOW = new Set(['shared/styles/tokens.css']);

/** tokens.css 里定义过的颜色名；只有这些可以出现在工具类里。 */
const TOKEN_COLORS = new Set([
  'void',
  'ink-950',
  'ink-900',
  'ink-850',
  'ink-800',
  'ink-700',
  'ink-600',
  'ink-500',
  'ink-300',
  'ink-100',
  'ink-50',
  'aqua',
  'aqua-soft',
  'gold',
  'gold-warm',
  'coral',
  'onimage',
  'onimage-soft',
  'onimage-faint',
  'glass',
  'scrim',
  'divider',
]);

const PALETTE = [
  'white',
  'black',
  'slate',
  'gray',
  'zinc',
  'neutral',
  'stone',
  'red',
  'orange',
  'amber',
  'yellow',
  'lime',
  'green',
  'emerald',
  'teal',
  'cyan',
  'sky',
  'blue',
  'indigo',
  'violet',
  'purple',
  'fuchsia',
  'pink',
  'rose',
];

const UTILITIES = [
  'bg',
  'text',
  'border',
  'border-t',
  'border-b',
  'border-l',
  'border-r',
  'from',
  'via',
  'to',
  'fill',
  'stroke',
  'ring',
  'divide',
  'outline',
  'placeholder',
  'shadow',
  'caret',
  'accent',
  'decoration',
];

const PATTERNS = [
  { re: /#[0-9a-fA-F]{3,8}\b/g, name: '十六进制颜色' },
  { re: /\b(?:rgb|rgba|hsl|hsla)\s*\(/g, name: '色彩函数' },
  { re: /\[(?:#|rgb|hsl)[^\]]*\]/g, name: 'Tailwind 任意色值' },
  { re: /\[[0-9.]+px\]/g, name: 'Tailwind 任意像素值' },
  {
    re: new RegExp(
      `\\b(?:${UTILITIES.join('|')})-(?:${PALETTE.join('|')})(?:-(?:50|[1-9]00))?(?:\\/[0-9]{1,3})?\\b`,
      'g',
    ),
    name: 'Tailwind 内置调色板',
  },
];

const EXTS = ['.ts', '.tsx', '.css', '.js', '.jsx', '.mjs'];

export function scanText(text) {
  const out = [];
  const push = (index, name, snippet) => {
    out.push({ line: text.slice(0, index).split('\n').length, name, snippet });
  };

  for (const { re, name } of PATTERNS) {
    for (const match of text.matchAll(re)) {
      const whole = match[0];
      const color = whole.split('-').slice(1).join('-').split('/')[0];
      if (TOKEN_COLORS.has(color)) continue;
      push(match.index ?? 0, name, whole);
    }
  }

  for (const match of text.matchAll(/style=\{\{([\s\S]*?)\}\}/g)) {
    const body = match[1] ?? '';
    const at = match.index ?? 0;
    if (/#[0-9a-fA-F]{3,8}\b/.test(body) || /\b(?:rgb|rgba|hsl|hsla)\s*\(/.test(body)) {
      push(at, '内联 style 颜色', body.trim().slice(0, 60));
    }
    if (/\b\d+(?:\.\d+)?px\b/.test(body)) {
      push(at, '内联 style 像素', body.trim().slice(0, 60));
    }
  }

  return out;
}

async function walk(dir) {
  const out = [];
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...(await walk(full)));
    else if (EXTS.some((ext) => entry.name.endsWith(ext))) out.push(full);
  }
  return out;
}

async function main() {
  const violations = [];
  for (const file of await walk(ROOT)) {
    const rel = relative(ROOT, file).replace(/\\/g, '/');
    if (ALLOW.has(rel)) continue;
    const text = await readFile(file, 'utf8');
    for (const hit of scanText(text)) {
      violations.push(`${rel}:${hit.line}  ${hit.name}  ${hit.snippet}`);
    }
  }

  if (violations.length > 0) {
    console.error('✗ 颜色/像素字面量只能出现在 src/shared/styles/tokens.css：');
    for (const line of violations) console.error(`  - ${line}`);
    process.exit(1);
  }
  console.log('✓ 令牌闸门通过');
}

await main();
