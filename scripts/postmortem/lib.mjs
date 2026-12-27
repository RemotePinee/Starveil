/**
 * postmortem 复盘工作流的公共工具（零外部依赖，Node 22 原生 ESM + fetch）。
 *
 * 供 generate.mjs（打 tag 后把本版 fix 提交写成复盘）与 check.mjs（发版前对照历史复盘
 * 检查回归风险）共用。LLM 走 OpenAI 兼容的 /chat/completions，默认 DeepSeek，
 * 可用环境变量换服务/模型：
 *   key:   POSTMORTEM_API_KEY || DEEPSEEK_API_KEY || OPENAI_API_KEY
 *   base:  POSTMORTEM_BASE_URL || DEEPSEEK_BASE_URL || OPENAI_BASE_URL || https://api.deepseek.com
 *   model: POSTMORTEM_MODEL || DEEPSEEK_MODEL || deepseek-chat
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync, appendFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

export const REPO_ROOT = fileURLToPath(new URL('../..', import.meta.url));
export const POSTMORTEM_DIR = join(REPO_ROOT, 'postmortem');

/** 运行 git，返回 trim 后的 stdout。 */
export function git(args) {
  return execFileSync('git', args, {
    cwd: REPO_ROOT,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  }).trim();
}

/** 运行 git，失败返回空字符串。 */
export function gitOrNull(args) {
  try {
    return git(args);
  } catch {
    return '';
  }
}

/** 截断字符串，给 LLM 的上下文控制体积。 */
export function clip(s, n) {
  const text = String(s ?? '').trim();
  if (text.length <= n) return text;
  return `${text.slice(0, n)}\n…（已截断）`;
}

/** 解析 `[baseRef] [headRef]`：base 缺省取上一个 tag（没有就首个 commit），head 缺省 HEAD。 */
export function resolveRange(args) {
  const [baseArg, headArg] = args;
  const head = headArg || 'HEAD';
  let base = baseArg;
  if (!base) {
    base = gitOrNull(['describe', '--tags', '--abbrev=0', 'HEAD^']);
    if (!base) base = gitOrNull(['rev-list', '--max-parents=0', 'HEAD']).split('\n').pop() || '';
  }
  return { base, head };
}

/** 判断一个提交的 subject 是否是 fix 提交（fix(...) / fix: / fix!）。 */
export function isFixSubject(subject) {
  return /^fix(?:\([^)]*\))?!?:/i.test(subject) || /^fix\b/i.test(subject);
}

/**
 * 读取区间内的提交（含 hash、subject、body、日期、文件、stat、截断 diff）。
 * onlyFix=true 时只保留 fix 提交。
 */
export function listCommits(base, head, { onlyFix = false } = {}) {
  const range = base ? `${base}..${head}` : head;
  const raw = git(['log', '--format=%H%x1f%s%x1f%ci%x1f%b%x1e', range]);
  if (!raw) return [];
  const commits = [];
  for (const record of raw.split('\x1e')) {
    const rec = record.trim();
    if (!rec) continue;
    const [hash, subject, date, body = ''] = rec.split('\x1f');
    if (!hash || !subject) continue;
    if (onlyFix && !isFixSubject(subject)) continue;
    // 已经带手写复盘编号（(postmortem NNN)）的 fix 提交不再重复生成一篇。
    if (onlyFix && /\(postmortem\s+\d+\)/i.test(`${subject}\n${body}`)) continue;
    const files = git(['show', '--name-only', '--format=', hash])
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean);
    const stat = git(['show', '--stat', '--format=', hash]);
    const diff = git(['show', '-p', '--format=', hash]);
    commits.push({
      hash,
      short: hash.slice(0, 7),
      subject,
      body: body.trim(),
      date,
      files,
      stat: clip(stat, 3000),
      diff: clip(diff, 15000),
    });
  }
  return commits;
}

/** 读取 postmortem/ 下所有编号报告，按编号升序。 */
export function loadPostmortems() {
  if (!existsSync(POSTMORTEM_DIR)) return [];
  const files = readdirSync(POSTMORTEM_DIR)
    .filter((f) => /^\d+.*\.md$/.test(f))
    .sort((a, b) => parseInt(a, 10) - parseInt(b, 10));
  return files.map((file) => {
    const content = readFileSync(join(POSTMORTEM_DIR, file), 'utf8');
    const id = (file.match(/^(\d+)/) || [])[1] || '000';
    const firstLine = content.split('\n').find((l) => l.startsWith('# ')) || '';
    const title = firstLine.replace(/^#\s*(?:\d+[:：]\s*)?/, '').trim() || file;
    const metaLine = content.split('\n').find((l) => l.includes('日期：')) || '';
    const meta = {};
    for (const part of metaLine.split('·')) {
      const i = part.indexOf('：');
      if (i > 0) meta[part.slice(0, i).trim()] = part.slice(i + 1).trim();
    }
    const sections = {};
    const re = /^##\s+(.+?)\s*$/gm;
    const marks = [];
    let m;
    while ((m = re.exec(content)) !== null) marks.push({ name: m[1].trim(), start: m.index, end: re.lastIndex });
    for (let i = 0; i < marks.length; i++) {
      const end = i + 1 < marks.length ? marks[i + 1].start : content.length;
      sections[marks[i].name] = content.slice(marks[i].end, end).trim();
    }
    return {
      id,
      file,
      title,
      date: meta['日期'] || '',
      platform: meta['平台'] || '',
      severity: meta['严重级别'] || '',
      content,
      sections,
    };
  });
}

/** 下一个 postmortem 编号（三位补零）。 */
export function nextPostmortemId(postmortems) {
  const max = postmortems.reduce((acc, p) => Math.max(acc, parseInt(p.id, 10) || 0), 0);
  return String(max + 1).padStart(3, '0');
}

/** 根据所有 postmortem 文件重建 postmortem/README.md 的索引表。 */
export function writeIndex(postmortems) {
  const rows = postmortems
    .map(
      (p) =>
        `| [${p.id}](./${p.file}) | ${p.title.replace(/\|/g, '\\|')} | ${p.severity || '—'} | ${p.platform || '—'} | ${p.date || '—'} |`,
    )
    .join('\n');
  const content = `# Postmortem 复盘索引

这里记录修过的 bug / 事故：现象、根因、修复、验证和教训。**修 bug 前先在这里搜一下**，避免重复踩坑；修完在 \`postmortem/\` 新增或更新一篇，并更新本表。

## 报告列表

| ID | 标题 | 严重级别 | 平台 | 日期 |
|----|------|---------|------|------|
${rows}

## 怎么新增

- 手动：复制 \`TEMPLATE.md\` 为 \`NNN-<english-slug>.md\`（编号取当前最大 + 1），写完更新上面的索引表。
- 自动：打 \`v*\` tag 会触发 \`.github/workflows/postmortem-generate.yml\`，让 AI 把本版 fix 提交写成复盘并自动提 PR 合并；发版前可手动触发 \`postmortem-check.yml\`，让 AI 对照历史复盘检查回归风险。
- 自动修复：给 issue 打 \`ai-fix\` 标签会触发 \`.github/workflows/issue-agent.yml\`，由 omp 修复、跑闸门、写复盘并提 PR，CI 全绿后自动合并、升版打 tag；提交已带 \`(postmortem NNN)\` 时生成流程会跳过，不重复生成。
`;
  writeFileSync(join(POSTMORTEM_DIR, 'README.md'), content, 'utf8');
}

/** 读取 LLM API key；没配就抛出清晰的错误。 */
export function apiKey() {
  const key =
    process.env.POSTMORTEM_API_KEY || process.env.DEEPSEEK_API_KEY || process.env.OPENAI_API_KEY || '';
  if (!key) {
    throw new Error(
      '缺少 LLM API key：请设置 DEEPSEEK_API_KEY（或 POSTMORTEM_API_KEY / OPENAI_API_KEY）环境变量',
    );
  }
  return key;
}

/** 调 OpenAI 兼容的 /chat/completions，返回文本内容。 */
export async function llmChat({ messages, maxTokens = 8192, json = false }) {
  const key = apiKey();
  const base = (
    process.env.POSTMORTEM_BASE_URL ||
    process.env.DEEPSEEK_BASE_URL ||
    process.env.OPENAI_BASE_URL ||
    'https://api.deepseek.com'
  ).replace(/\/+$/, '');
  const model =
    process.env.POSTMORTEM_MODEL || process.env.DEEPSEEK_MODEL || 'deepseek-chat';
  let res;
  try {
    res = await fetch(`${base}/chat/completions`, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        authorization: `Bearer ${key}`,
      },
      body: JSON.stringify({
        model,
        messages,
        max_tokens: maxTokens,
        ...(json ? { response_format: { type: 'json_object' } } : {}),
      }),
    });
  } catch (e) {
    throw new Error(`LLM 请求失败（${base}）：${e.message}`);
  }
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`LLM 请求失败：HTTP ${res.status} ${clip(text, 300)}`);
  }
  let data;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error(`LLM 返回的不是 JSON：${clip(text, 200)}`);
  }
  const content = data?.choices?.[0]?.message?.content;
  if (!content) throw new Error(`LLM 返回为空：${clip(text, 200)}`);
  return content;
}

/** 从 LLM 文本里抠出第一个 JSON 对象并解析。 */
export function parseJsonObject(text) {
  const start = text.indexOf('{');
  const end = text.lastIndexOf('}');
  if (start < 0 || end <= start) throw new Error(`LLM 输出里找不到 JSON 对象：${clip(text, 200)}`);
  try {
    return JSON.parse(text.slice(start, end + 1));
  } catch (e) {
    throw new Error(`LLM 输出 JSON 解析失败：${e.message}；原文：${clip(text, 200)}`);
  }
}

/** 写 GitHub Actions 的 $GITHUB_OUTPUT（本地运行时什么都不做）。 */
export function writeGithubOutput(key, value) {
  const file = process.env.GITHUB_OUTPUT;
  if (!file) return;
  appendFileSync(file, `${key}=${value}\n`, 'utf8');
}

/** 追加 GitHub Actions 的 $GITHUB_STEP_SUMMARY（本地运行时什么都不做）。 */
export function appendSummary(markdown) {
  const file = process.env.GITHUB_STEP_SUMMARY;
  if (!file) return;
  appendFileSync(file, `${markdown}\n`, 'utf8');
}
