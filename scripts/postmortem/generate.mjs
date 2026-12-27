#!/usr/bin/env node
/**
 * 把一段区间里的 fix 提交交给 LLM，生成 postmortem 复盘报告。
 *
 * 用法：
 *   node scripts/postmortem/generate.mjs [baseRef] [headRef]
 * 不传时 head=HEAD，base=上一个 tag（没有就首个 commit）。
 *
 * 流程：fix 提交 → LLM 分组（同一事故/同一根因）→ 每组生成一篇中文复盘
 *       → 写入 postmortem/NNN-<slug>.md → 重建 postmortem/README.md 索引。
 * 打 v* tag 时由 .github/workflows/postmortem-generate.yml 自动运行。
 */
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import {
  POSTMORTEM_DIR,
  apiKey,
  appendSummary,
  clip,
  listCommits,
  llmChat,
  loadPostmortems,
  nextPostmortemId,
  parseJsonObject,
  resolveRange,
  writeGithubOutput,
  writeIndex,
} from './lib.mjs';

function slugify(s) {
  const slug = String(s || '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
  return slug || '';
}

/** 把 LLM 返回的 commit 标识（短 hash / 完整 hash）匹配回提交对象。 */
function findCommit(commits, id) {
  const key = String(id || '').trim();
  if (!key) return null;
  return (
    commits.find((c) => c.hash === key) ||
    commits.find((c) => c.hash.startsWith(key) || key.startsWith(c.short)) ||
    null
  );
}

async function main() {
  apiKey(); // 先确认有 key，避免跑到一半才失败
  const { base, head } = resolveRange(process.argv.slice(2));
  console.log(`分析区间：${base || '(首个提交)'}..${head}`);
  const commits = listCommits(base, head, { onlyFix: true });
  if (commits.length === 0) {
    console.log('区间内没有 fix 提交，跳过。');
    writeGithubOutput('count', 0);
    return;
  }
  console.log(`找到 ${commits.length} 个 fix 提交`);

  // 1) 分组：同一事故 / 同一根因的提交归为一组。
  const listText = commits
    .map((c) => `[${c.short}] ${c.subject}\n文件：${c.files.join(', ')}`)
    .join('\n\n---\n\n');
  let categories = [];
  try {
    const grouped = parseJsonObject(
      await llmChat({
        json: true,
        maxTokens: 4096,
        messages: [
          {
            role: 'user',
            content: `你是资深软件工程师，负责把一批 fix 提交整理成事故复盘（postmortem）。

## fix 提交
${listText}

## 任务
按「同一事故 / 同一根因 / 同一功能模块」把这些提交分组。每条提交至少归入一个组；单条修复也可以单独成组。
只返回 JSON：
{
  "categories": [
    {
      "titleChinese": "中文标题（简短描述问题）",
      "titleEnglish": "kebab-case-english-slug（2-5 个词，用于文件名）",
      "severity": "P0|P1|P2|P3",
      "commitHashes": ["短 hash", "..."]
    }
  ]
}
严重级别：P0 数据安全/功能完全不可用；P1 主要功能受影响；P2 功能受损但有绕过；P3 影响很小。`,
          },
        ],
      }),
    );
    categories = Array.isArray(grouped.categories) ? grouped.categories : [];
  } catch (e) {
    console.error(`分组失败，回退为每条提交单独一组：${e.message}`);
  }

  // 规范化分组：匹配提交、去重、保证每个提交都有归属。
  const normalized = [];
  const used = new Set();
  for (const cat of categories) {
    const group = (cat.commitHashes || []).map((h) => findCommit(commits, h)).filter(Boolean);
    const fresh = group.filter((c) => !used.has(c.hash));
    if (fresh.length === 0) continue;
    for (const c of fresh) used.add(c.hash);
    normalized.push({
      titleChinese: String(cat.titleChinese || fresh[0].subject).trim(),
      titleEnglish: slugify(cat.titleEnglish) || `incident-${fresh[0].short}`,
      severity: /^P[0-3]$/.test(String(cat.severity || '')) ? cat.severity : 'P2',
      commits: fresh,
    });
  }
  for (const c of commits) {
    if (used.has(c.hash)) continue;
    normalized.push({
      titleChinese: c.subject.replace(/^fix(?:\([^)]*\))?!?:\s*/i, '') || c.subject,
      titleEnglish: `incident-${c.short}`,
      severity: 'P2',
      commits: [c],
    });
  }

  // 2) 逐组生成复盘。
  const existing = loadPostmortems();
  let idNum = parseInt(nextPostmortemId(existing), 10);
  const templatePath = join(POSTMORTEM_DIR, 'TEMPLATE.md');
  const sample =
    existing.length > 0
      ? existing[existing.length - 1].content
      : existsSync(templatePath)
        ? readFileSync(templatePath, 'utf8')
        : '';
  // 先在内存里生成全部复盘，全部成功再写盘；任何一组失败就整体失败，
  // 不留半成品/兜底垃圾进仓库。
  const pending = [];
  for (const cat of normalized) {
    const id = String(idNum).padStart(3, '0');
    const detail = cat.commits
      .map(
        (c) =>
          `### Commit \`${c.short}\`: ${c.subject}\n**日期**：${c.date}\n**文件**：${c.files.join(', ')}\n\n<diff>\n${c.diff}\n</diff>`,
      )
      .join('\n\n---\n\n');
    let out;
    try {
      out = parseJsonObject(
        await llmChat({
          json: true,
          maxTokens: 8192,
          messages: [
            {
              role: 'user',
              content: `你是资深软件工程师，正在写 postmortem（事故复盘）。请参考下面的格式/示例，用中文写本次事故的复盘。

## 参考示例
${clip(sample, 8000)}

## 本次事故
- 标题：${cat.titleChinese}
- 严重级别：${cat.severity}
- 涉及提交：
${detail}

## 输出要求
只返回 JSON：
{
  "platform": "Android / iOS / 服务端 / Web / 后台 / 多端（按改动文件判断）",
  "severity": "P0|P1|P2|P3",
  "markdown": "从 ## 现象 开始的完整 Markdown，必须包含 ## 现象、## 根因、## 修复、## 验证、## 教训、## 相关 六节；写具体，引用真实的文件名和提交 hash；不要编造 diff 里没有的验证结果，没有就写「未记录自动验证」。"
}`,
            },
          ],
        }),
      );
    } catch (e) {
      throw new Error(`生成 ${id}（${cat.titleChinese}）的复盘失败：${e.message}`);
    }
    const markdown = String(out.markdown || '').trim();
    if (!markdown) throw new Error(`生成 ${id}（${cat.titleChinese}）的复盘失败：LLM 没有返回 markdown`);
    const platform = String(out.platform || '多端').trim();
    const severity = /^P[0-3]$/.test(String(out.severity || '')) ? out.severity : cat.severity;
    const date = cat.commits[cat.commits.length - 1].date.slice(0, 10);
    const content = `# ${id}: ${cat.titleChinese}\n\n日期：${date} · 平台：${platform} · 严重级别：${severity} · 版本：—\n\n${markdown}\n`;
    const file = `${id}-${cat.titleEnglish}.md`;
    pending.push({ id, file, title: cat.titleChinese, severity, platform, content });
    idNum += 1;
  }

  for (const p of pending) {
    writeFileSync(join(POSTMORTEM_DIR, p.file), p.content, 'utf8');
    console.log(`写入 postmortem/${p.file}`);
  }
  const created = pending;

  // 3) 重建索引。
  writeIndex(loadPostmortems());
  console.log('已更新 postmortem/README.md');

  const summary = [
    '## Postmortem 生成结果',
    '',
    `区间：\`${base || '(首个提交)'}..${head}\`，fix 提交 ${commits.length} 个，生成 ${created.length} 篇复盘：`,
    '',
    ...created.map((c) => `- [${c.id}](./postmortem/${c.file}) ${c.title}（${c.severity}，${c.platform}）`),
  ].join('\n');
  appendSummary(summary);
  writeGithubOutput('count', created.length);
}

main().catch((e) => {
  console.error(`生成 postmortem 失败：${e.message}`);
  process.exit(1);
});
