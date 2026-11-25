/**
 * 令牌闸门：禁止在 tokens 之外硬编码视觉常量。
 *
 * 拦截五类：
 *  1. 十六进制颜色（#fff / #cbf22b）
 *  2. rgb() / rgba() / hsl() / hsla() 字面量
 *  3. Tailwind 任意值语法里的颜色/像素（bg-[#fff]、text-[13px]）
 *  4. Tailwind 内置调色板类名（text-white / bg-black/70 / text-red-500）
 *     —— 这些颜色不跟主题走，深色模式会直接瞎
 *  5. 内联 style 里的颜色与像素（style={{ color: '#fff', width: '40px' }}）
 *
 * 放行：src/styles/tokens.css（令牌定义本身）。
 * 这里不做目录级豁免——上一版把整个 styles/ 放行，
 * 结果 controls.css 里再写 #fff 也没人拦。
 */
import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ROOT = fileURLToPath(new URL('../src/', import.meta.url));
const ALLOW = new Set(['styles/tokens.css']);

/** @theme 里定义过的颜色：用这些名字写工具类是对的。 */
const TOKEN_COLORS = new Set([
  'canvas',
  'tile',
  'tile2',
  'tile3',
  'line',
  'soft',
  'fg',
  'fg2',
  'fg3',
  'lime',
  'success',
  'btn',
  'elevated',
  'toast-line',
  'warn',
  'tomato',
  'ink',
  'onimage',
]);

/** Tailwind 内置调色板（不含 transparent：语义是"无背景"，放行）。 */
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
    // bg-[palette] / text-[palette]-500 这类内置调色板，不跟主题走
    re: new RegExp(
      `\\b(?:${UTILITIES.join('|')})-(?:${PALETTE.join('|')})(?:-(?:50|[1-9]00))?(?:\\/[0-9]{1,3})?\\b`,
      'g',
    ),
    name: 'Tailwind 内置调色板',
  },
];

const EXTS = ['.ts', '.tsx', '.css', '.js', '.jsx', '.mjs'];

/**
 * scanText 扫一段源码，返回 {line, name, snippet} 列表。
 *
 * 导出给单元测试用：闸门本身也要有回归测试，
 * 否则改一条正则就可能把整个仓库的门放空。
 */
export function scanText(text) {
  const out = [];
  const push = (index, name, snippet) => {
    out.push({ line: text.slice(0, index).split('\n').length, name, snippet });
  };

  for (const { re, name } of PATTERNS) {
    for (const match of text.matchAll(re)) {
      // 命中的是令牌名（text-lime / bg-tile2）就跳过：它们就是 @theme 里定义的
      const whole = match[0];
      const color = whole.split('-').slice(1).join('-').split('/')[0];
      if (TOKEN_COLORS.has(color)) continue;
      push(match.index ?? 0, name, whole);
    }
  }

  // 内联 style：颜色与像素同样不许硬写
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
    else if (EXTS.some((e) => entry.name.endsWith(e))) out.push(full);
  }
  return out;
}

/** findViolations 扫整个 src，返回 "文件:行 说明 片段" 列表。 */
export async function findViolations(root = ROOT) {
  const violations = [];
  for (const file of await walk(root)) {
    // 统一正斜杠：Windows 下 relative() 返回反斜杠，会让白名单匹配失效
    const rel = relative(root, file).split('\\').join('/');
    if (ALLOW.has(rel)) continue;
    // 测试里断言的是"解析器怎么读色值"，不是页面上的设计常量：
    // 不许写色值就变成用拼接去绕闸门，测试反而更难读。
    if (/\.test\.[jt]sx?$/.test(rel)) continue;

    const text = await readFile(file, 'utf8');
    for (const v of scanText(text)) {
      violations.push(`${rel}:${v.line}  ${v.name}  ${v.snippet}`);
    }
  }
  return violations;
}

// 只有直接执行才跑 CLI；被测试 import 时保持安静
const isMain = process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url;
if (isMain) {
  const violations = await findViolations();
  if (violations.length > 0) {
    console.error('✗ 发现硬编码视觉常量（请改用 tokens 里的语义令牌）：');
    for (const v of violations) console.error('  ' + v);
    process.exit(1);
  }
  console.log('✓ 令牌闸门通过：无硬编码颜色与像素值');
}
