/**
 * 从后台设置 schema 生成知识库语料，避免「schema 加了设置项、助手却不认识」。
 *
 * 单一事实源：admin/src/features/settings/schema.ts（含 schema/assistant.ts）。
 * 产物：starveil-server/internal/assistant/kb/data/settings.generated.md，被 Go 的 embed 收进二进制。
 *
 * 用法：
 *   node scripts/gen-kb-settings.mjs          重新生成
 *   node scripts/gen-kb-settings.mjs --check  只校验是否过期（CI / gate 用，过期退出 1）
 *
 * 为什么用 TypeScript 编译器而不是正则：schema 里字段是对象字面量、还从别的文件 import，
 * 正则只能吃到单文件里长得规则的那部分，改个换行或抽成常量就静默漏项。
 */
import fs from 'node:fs';
import path from 'node:path';
import ts from 'typescript';

const root = path.resolve(import.meta.dirname, '..');
const entry = path.join(root, 'admin/src/features/settings/schema.ts');
const outFile = path.resolve(root, '../internal/assistant/kb/data/settings.generated.md');

const program = ts.createProgram([entry], {
  target: ts.ScriptTarget.ES2022,
  module: ts.ModuleKind.ESNext,
  jsx: ts.JsxEmit.ReactJSX,
  allowJs: false,
  noEmit: true,
});
const checker = program.getTypeChecker();
const entrySf = program.getSourceFile(entry);
if (!entrySf) throw new Error(`读不到 schema：${entry}`);

/**
 * 把 Identifier 还原成它对应的对象字面量。
 *
 * 分组可以是本地声明的字面量（`const GROUP = {...}`），也可以是从 `schema/*.ts`
 * import 进来的（`ASSISTANT_GROUP`）。import 拿到的是别名符号，要先
 * `getAliasedSymbol` 才能跳到真正的声明，否则整组设置会被静默漏掉——
 * 生成物写着「全部后台设置项」，实际少了「AI 助手」一组。
 */
function resolveObject(node) {
  if (!node) return null;
  if (ts.isObjectLiteralExpression(node)) return node;
  if (ts.isIdentifier(node)) {
    let sym = checker.getSymbolAtLocation(node);
    if (sym && (sym.flags & ts.SymbolFlags.Alias) !== 0) sym = checker.getAliasedSymbol(sym);
    const decl = sym?.declarations?.find(ts.isVariableDeclaration);
    if (decl?.initializer) return resolveObject(decl.initializer);
  }
  return null;
}

function propName(p) {
  if (p.name && ts.isIdentifier(p.name)) return p.name.text;
  if (p.name && ts.isStringLiteralLike(p.name)) return p.name.text;
  return '';
}

function prop(obj, name) {
  if (!obj) return undefined;
  for (const p of obj.properties) {
    if (ts.isPropertyAssignment(p) && propName(p) === name) return p.initializer;
  }
  return undefined;
}

function text(node) {
  return node && ts.isStringLiteralLike(node) ? node.text : '';
}

let groupsInit;
entrySf.forEachChild((node) => {
  if (!ts.isVariableStatement(node)) return;
  for (const d of node.declarationList.declarations) {
    if (ts.isIdentifier(d.name) && d.name.text === 'SETTING_GROUPS') groupsInit = d.initializer;
  }
});
if (!groupsInit || !ts.isArrayLiteralExpression(groupsInit)) {
  throw new Error('schema.ts 里找不到 SETTING_GROUPS 数组字面量');
}

const lines = [
  '---',
  'title: 设置项总览',
  'kind: reference',
  'description: 全部后台设置项的字段语义（自动生成）；查某个配置键的作用、默认值语义时用。',
  '---',
  '',
  '# 设置项总览（自动生成）',
  '',
  '> 由 `frontend/admin/src/features/settings/schema.ts` 生成，**不要手改**。',
  '> 改完 schema 跑 `node scripts/gen-kb-settings.mjs`，`gate:tokens` 之外的 `gate:kb` 会校验它是否过期。',
  '',
];

let fieldCount = 0;
for (const el of groupsInit.elements) {
  const group = resolveObject(el);
  if (!group) continue;
  const title = text(prop(group, 'title'));
  if (!title) continue;
  lines.push(`## ${title}`, '');
  const note = text(prop(group, 'note'));
  if (note) lines.push(note, '');

  const fieldsInit = prop(group, 'fields');
  const sections = new Map();
  if (fieldsInit && ts.isArrayLiteralExpression(fieldsInit)) {
    for (const f of fieldsInit.elements) {
      const field = resolveObject(f);
      if (!field) continue;
      const key = text(prop(field, 'key'));
      if (!key) continue;
      const label = text(prop(field, 'label'));
      const section = text(prop(field, 'section'));
      const hint = text(prop(field, 'hint'));
      const bucket = sections.get(section) ?? [];
      bucket.push({ key, label, hint });
      sections.set(section, bucket);
      fieldCount += 1;
    }
  }
  for (const [section, items] of sections) {
    if (section) lines.push(`### ${section}`, '');
    for (const it of items) {
      const name = it.label || it.key;
      lines.push(it.hint ? `- ${name}（\`${it.key}\`）：${it.hint}` : `- ${name}（\`${it.key}\`）`);
    }
    lines.push('');
  }
}

const md = `${lines.join('\n').trimEnd()}\n`;
if (fieldCount === 0) throw new Error('生成结果为空：schema 结构可能变了，检查 SETTING_GROUPS 的 shape');

if (process.argv.includes('--check')) {
  const current = fs.existsSync(outFile) ? fs.readFileSync(outFile, 'utf8') : '';
  if (current !== md) {
    console.error('设置项语料已过期：运行 node scripts/gen-kb-settings.mjs 重新生成');
    process.exit(1);
  }
  console.log(`设置项语料是最新的（${fieldCount} 项）`);
} else {
  fs.writeFileSync(outFile, md, 'utf8');
  console.log(`已生成 ${path.relative(root, outFile)}（${fieldCount} 项）`);
}
