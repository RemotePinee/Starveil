#!/usr/bin/env node
/**
 * 发版/部署前对照历史 postmortem，让 LLM 检查本次改动有没有重蹈覆辙的风险。
 *
 * 用法：
 *   node scripts/postmortem/check.mjs <baseRef> [headRef]
 * 环境变量：
 *   FAIL_ON_ISSUES=1  发现问题时退出码 1（默认只报告不失败）
 *
 * 由 .github/workflows/postmortem-check.yml 手动触发。
 */
import {
  appendSummary,
  clip,
  listCommits,
  llmChat,
  loadPostmortems,
  parseJsonObject,
} from './lib.mjs';

async function main() {
  const [base, headArg] = process.argv.slice(2);
  if (!base) {
    console.error('用法：node scripts/postmortem/check.mjs <baseRef> [headRef]');
    process.exit(2);
  }
  const head = headArg || 'HEAD';
  console.log(`检查区间：${base}..${head}`);

  const commits = listCommits(base, head, { onlyFix: false });
  if (commits.length === 0) {
    console.log('区间内没有提交，跳过。');
    return;
  }
  const postmortems = loadPostmortems();
  if (postmortems.length === 0) {
    console.log('postmortem/ 里还没有报告，跳过检查。');
    return;
  }

  const pmText = postmortems
    .map(
      (p) =>
        `### PM-${p.id}: ${p.title}（${p.severity || '—'}，${p.platform || '—'}）\n现象：${clip(p.sections['现象'], 300)}\n根因：${clip(p.sections['根因'], 500)}\n教训：${clip(p.sections['教训'], 400)}\n相关：${clip(p.sections['相关'], 300)}`,
    )
    .join('\n\n');
  const commitText = commits
    .map(
      (c) =>
        `[${c.short}] ${c.subject}\n${c.body ? `正文：${clip(c.body, 400)}\n` : ''}文件：${c.files.join(', ')}\n${clip(c.stat, 1200)}`,
    )
    .join('\n\n---\n\n');

  let result;
  try {
    result = parseJsonObject(
      await llmChat({
        json: true,
        maxTokens: 4096,
        messages: [
          {
            role: 'user',
            content: `你是资深代码审查员。下面是本次改动区间内的提交和历史 postmortem（事故复盘）摘要。

请判断这些改动是否可能重蹈历史复盘的覆辙：同类根因、违反「教训」、改了相关文件却没按教训做、或重新引入曾经修过的 bug。
只返回 JSON：
{
  "hasIssues": true | false,
  "issues": [
    {
      "commit": "短 hash",
      "postmortemId": "NNN",
      "reason": "为什么有风险（具体到代码/文件）",
      "recommendation": "建议怎么改/怎么验证"
    }
  ]
}
没有问题就返回 {"hasIssues": false, "issues": []}。不要编造，找不到关联就不报。

## 历史 postmortem
${pmText}

## 本次改动
${commitText}`,
          },
        ],
      }),
    );
  } catch (e) {
    console.error(`检查失败：${e.message}`);
    process.exit(1);
  }

  const issues = Array.isArray(result.issues) ? result.issues : [];
  const hasIssues = Boolean(result.hasIssues) && issues.length > 0;
  const lines = [
    '## Postmortem 回归检查结果',
    '',
    `区间：\`${base}..${head}\`，提交 ${commits.length} 个，对照历史复盘 ${postmortems.length} 篇。`,
    '',
  ];
  if (!hasIssues) {
    lines.push('✅ 没有发现重蹈历史复盘的风险。');
  } else {
    lines.push(`⚠️ 发现 ${issues.length} 处可能重蹈历史复盘的风险：`, '');
    for (const it of issues) {
      lines.push(
        `- **\`${it.commit || '?'}\`**（对照 PM-${it.postmortemId || '?'}）：${it.reason || ''}`,
        `  - 建议：${it.recommendation || '—'}`,
      );
    }
    lines.push('', '这些是 LLM 基于历史复盘给出的提示，请逐条人工确认。');
  }
  const markdown = lines.join('\n');
  console.log(markdown);
  appendSummary(markdown);

  if (hasIssues && process.env.FAIL_ON_ISSUES === '1') {
    console.error('FAIL_ON_ISSUES=1 且发现问题，退出码 1。');
    process.exit(1);
  }
}

main().catch((e) => {
  console.error(`检查失败：${e.message}`);
  process.exit(1);
});
