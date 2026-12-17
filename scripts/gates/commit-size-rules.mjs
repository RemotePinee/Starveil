/**
 * 提交 / PR 规模门禁纯规则模块（零 IO、零子进程，便于红绿对抗单测）。
 *
 * 拆分原因：规则判定（锁文件白名单、numstat 解析、理由校验、门禁决策）与
 * Git/CLI 壳各自独立演进，拆开后两个文件均严格控制在 250 行以内。
 */
import { posix } from 'node:path';

export const LIMITS = Object.freeze({
  warnFiles: 20,
  warnLines: 1000,
  maxFiles: 30,
  maxLines: 1500,
  minReasonChars: 10,
  minReasonDistinct: 4,
});

export const LARGE_PR_LABEL = 'large-pr';

export const EXCLUDED_LOCKFILES = Object.freeze(
  new Set([
    'package-lock.json',
    'pnpm-lock.yaml',
    'yarn.lock',
    'go.sum',
    'Package.resolved',
    'gradle.lockfile',
  ]),
);

const TEMPLATE_NOISE_PATTERNS = [
  /<!--[\s\S]*?-->/g,
  /^\s*[-*]\s*\[[ xX]\].*$/gm,
  /^\s*#{1,6}\s*(改了什么|影响范围|契约变化|自检|说明)\s*$/gm,
  /^\s*(改了\s*Android\s*客户端|改了\s*iOS\s*客户端|改了服务端|改了\s*Web\/后台|都适用)\s*[:：]?\s*$/gm,
  /（设计取舍、为什么不选另一种做法、评审时该重点看哪里）/g,
];

const TRIVIAL_REASON_WORDS = new Set([
  'ok',
  'test',
  'testing',
  'tmp',
  'temp',
  'todo',
  'none',
  'na',
  'skip',
  'bypass',
  'largepr',
  '无',
  '略',
  '测试',
  '跳过',
  '忽略',
]);

/** 判断路径是否属于精确白名单锁文件（只认末段文件名，防止伪装文件名绕过）。 */
export function isExcludedLockfile(filePath) {
  const normalized = String(filePath ?? '').replace(/\\/g, '/');
  if (!normalized || normalized.endsWith('/')) return false;
  return EXCLUDED_LOCKFILES.has(posix.basename(normalized));
}

/**
 * 解析 `git diff --numstat --no-renames -z` 的 NUL 分隔输出。
 * 任一非空记录不符合 `<add|->\t<del|->\t<path>` 格式时直接抛错（fail-closed）。
 */
export function parseNumstatZ(raw) {
  if (!raw) return [];
  const entries = [];
  for (const record of raw.split('\0')) {
    if (record === '') continue;
    const match = /^(\d+|-)\t(\d+|-)\t([\s\S]+)$/.exec(record);
    if (!match) {
      throw new Error(`无法解析 git numstat 记录：${JSON.stringify(record.slice(0, 80))}`);
    }
    const binary = match[1] === '-' || match[2] === '-';
    entries.push({
      path: match[3],
      added: binary ? 0 : Number(match[1]),
      deleted: binary ? 0 : Number(match[2]),
      binary,
    });
  }
  return entries;
}

/** 统计有效改动规模：锁文件不计入有效文件数和行数，二进制文件计入文件数、行数计 0。 */
export function summarizeDiff(entries) {
  let totalFiles = 0;
  let effectiveFiles = 0;
  let excludedFiles = 0;
  let binaryFiles = 0;
  let added = 0;
  let deleted = 0;

  for (const item of entries) {
    totalFiles += 1;
    if (isExcludedLockfile(item.path)) {
      excludedFiles += 1;
      continue;
    }
    effectiveFiles += 1;
    if (item.binary) {
      binaryFiles += 1;
      continue;
    }
    added += item.added;
    deleted += item.deleted;
  }

  return {
    totalFiles,
    effectiveFiles,
    excludedFiles,
    binaryFiles,
    added,
    deleted,
    lines: added + deleted,
  };
}

/** 解析 PR 标签 JSON（支持 GitHub label 对象数组或纯字符串数组），非合法数组直接报错。 */
export function parseLabelsJson(raw) {
  const text = String(raw ?? '').trim();
  if (!text) return [];
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch (err) {
    throw new Error(`PR_LABELS_JSON 不是合法 JSON：${err.message}`);
  }
  if (!Array.isArray(parsed)) {
    throw new Error('PR_LABELS_JSON 必须是数组');
  }
  return parsed.map((item) => {
    if (typeof item === 'string') return item;
    if (item && typeof item === 'object' && typeof item.name === 'string') return item.name;
    throw new Error('PR_LABELS_JSON 包含非法标签项');
  });
}

/** 校验豁免理由是否具备实质内容（防空文本、纯模板、重复字符灌水与无意义占位词）。 */
export function validateReason(rawText, { stripPrTemplate = false } = {}) {
  let text = String(rawText ?? '');
  if (stripPrTemplate) {
    for (const pattern of TEMPLATE_NOISE_PATTERNS) {
      text = text.replace(pattern, ' ');
    }
  }
  const chars = [...text.matchAll(/[\p{L}\p{N}]/gu)].map((m) => m[0].toLowerCase());
  const compact = chars.join('');
  if (chars.length < LIMITS.minReasonChars) {
    return {
      valid: false,
      detail: `理由有效字数不足（至少需要 ${LIMITS.minReasonChars} 个文字/数字，当前 ${chars.length}）`,
    };
  }
  if (new Set(chars).size < LIMITS.minReasonDistinct) {
    return {
      valid: false,
      detail: `理由疑似重复灌水（至少需要 ${LIMITS.minReasonDistinct} 个不同字符）`,
    };
  }
  if (TRIVIAL_REASON_WORDS.has(compact)) {
    return { valid: false, detail: '理由不能是无意义的占位词' };
  }
  return { valid: true, detail: '' };
}

/** 从 commit message 中提取 `Large-Commit-Reason: ...` trailer 理由。 */
export function extractCommitReason(message) {
  const lines = String(message ?? '').split(/\r?\n/);
  const reasons = [];
  for (const line of lines) {
    const match = /^\s*Large-Commit-Reason\s*:\s*(.+)$/i.exec(line);
    if (match) reasons.push(match[1].trim());
  }
  return reasons.join(' ');
}

function evaluatePrOversize(headline, summary, labels, prBody) {
  if (!labels.includes(LARGE_PR_LABEL)) {
    return {
      ok: false,
      exempted: false,
      warnings: [],
      errors: [headline, `请拆分 PR，或在 PR 描述中说明不可拆分理由后由维护者添加精确标签 "${LARGE_PR_LABEL}"`],
    };
  }
  const reasonCheck = validateReason(prBody, { stripPrTemplate: true });
  if (!reasonCheck.valid) {
    return {
      ok: false,
      exempted: false,
      warnings: [],
      errors: [headline, `已贴标签 "${LARGE_PR_LABEL}"，但 PR 描述缺少实质不可拆分理由：${reasonCheck.detail}`],
    };
  }
  return {
    ok: true,
    exempted: true,
    warnings: [`已通过标签 "${LARGE_PR_LABEL}" 豁免放行（${summary.effectiveFiles} 文件 / ${summary.lines} 行），请维护者重点审阅`],
    errors: [],
  };
}

function evaluateStagedOversize(headline, allowLargeCommit, largeCommitReason) {
  if (!allowLargeCommit) {
    return {
      ok: false,
      exempted: false,
      warnings: [],
      errors: [
        headline,
        '请拆分提交；确需单次大提交时须同时设置 STARVEIL_ALLOW_LARGE_COMMIT=1 与 STARVEIL_LARGE_COMMIT_REASON="<具体原因>"',
      ],
    };
  }
  const reasonCheck = validateReason(largeCommitReason);
  if (!reasonCheck.valid) {
    return {
      ok: false,
      exempted: false,
      warnings: [],
      errors: [headline, `已设置 STARVEIL_ALLOW_LARGE_COMMIT=1，但 STARVEIL_LARGE_COMMIT_REASON 不合规：${reasonCheck.detail}`],
    };
  }
  return {
    ok: true,
    exempted: true,
    warnings: [`已通过显式理由豁免本次大提交：${largeCommitReason.trim()}`],
    errors: [],
  };
}

function evaluateCommitOversize(headline, commitMessage) {
  const reason = extractCommitReason(commitMessage);
  if (!reason) {
    return { ok: false, exempted: false, warnings: [], errors: [headline, '请按职责拆分为多个小提交后重试'] };
  }
  const reasonCheck = validateReason(reason);
  if (!reasonCheck.valid) {
    return { ok: false, exempted: false, warnings: [], errors: [headline, `Large-Commit-Reason 不合规：${reasonCheck.detail}`] };
  }
  return { ok: true, exempted: true, warnings: [`已通过 Large-Commit-Reason 豁免放行：${reason}`], errors: [] };
}

/** 核心门禁判定（纯函数）。 */
export function evaluateSizeGate({
  mode,
  summary,
  limits = LIMITS,
  labels = [],
  prBody = '',
  allowLargeCommit = false,
  largeCommitReason = '',
  commitMessage = '',
}) {
  const overFiles = summary.effectiveFiles > limits.maxFiles;
  const overLines = summary.lines > limits.maxLines;
  if (!overFiles && !overLines) {
    const warnings = [];
    if (summary.effectiveFiles > limits.warnFiles || summary.lines > limits.warnLines) {
      warnings.push(
        `改动接近上限（${summary.effectiveFiles}/${limits.maxFiles} 文件，${summary.lines}/${limits.maxLines} 行），建议尽早拆分`,
      );
    }
    return { ok: true, exempted: false, warnings, errors: [] };
  }
  const headline = `提交规模超限：有效改动 ${summary.effectiveFiles} 文件 / ${summary.lines} 行（上限 ${limits.maxFiles} 文件 / ${limits.maxLines} 行）`;
  if (mode === 'pr') return evaluatePrOversize(headline, summary, labels, prBody);
  if (mode === 'staged') return evaluateStagedOversize(headline, allowLargeCommit, largeCommitReason);
  if (mode === 'commit') return evaluateCommitOversize(headline, commitMessage);
  return { ok: false, exempted: false, warnings: [], errors: [headline, '请按职责拆分为多个小提交后重试'] };
}
