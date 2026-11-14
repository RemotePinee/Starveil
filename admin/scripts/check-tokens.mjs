#!/usr/bin/env node
/**
 * 令牌闸门：禁止在 tokens 之外硬编码视觉常量。
 *
 * 拦截：
 *  - 十六进制颜色（#fff / #cbf22b）
 *  - rgb() / rgba() / hsl() / hsla() 字面量
 *  - Tailwind 任意值语法里的颜色/像素（bg-[#fff]、text-[13px]）
 *
 * 放行目录：src/styles（令牌定义本身）、src/tokens（令牌的 TS 投影）。
 */
import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../src/', import.meta.url));
const ALLOW = ['styles/', 'tokens/'];
const PATTERNS = [
  { re: /#[0-9a-fA-F]{3,8}\b/g, name: '十六进制颜色' },
  { re: /\b(?:rgb|rgba|hsl|hsla)\s*\(/g, name: '色彩函数' },
  { re: /\[(?:#|rgb|hsl)[^\]]*\]/g, name: 'Tailwind 任意色值' },
  { re: /\[[0-9.]+px\]/g, name: 'Tailwind 任意像素值' },
];
const EXTS = ['.ts', '.tsx', '.css', '.js', '.jsx'];

async function walk(dir) {
  const out = [];
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...(await walk(full)));
    else if (EXTS.some((e) => entry.name.endsWith(e))) out.push(full);
  }
  return out;
}

const violations = [];
for (const file of await walk(ROOT)) {
  // 统一正斜杠：Windows 下 relative() 返回反斜杠，会让白名单匹配失效
  const rel = relative(ROOT, file).split('\\').join('/');
  if (ALLOW.some((prefix) => rel.startsWith(prefix))) continue;

  const text = await readFile(file, 'utf8');
  for (const { re, name } of PATTERNS) {
    for (const match of text.matchAll(re)) {
      const line = text.slice(0, match.index).split('\n').length;
      violations.push(`${rel}:${line}  ${name}  ${match[0]}`);
    }
  }
}

if (violations.length > 0) {
  console.error('✗ 发现硬编码视觉常量（请改用 tokens 里的语义令牌）：');
  for (const v of violations) console.error('  ' + v);
  process.exit(1);
}
console.log('✓ 令牌闸门通过：无硬编码颜色与像素值');
