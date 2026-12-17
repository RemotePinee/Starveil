#!/usr/bin/env node
/**
 * 提交 / PR 规模门禁 CLI 入口（零外部依赖，Git 采集与退出码控制）。
 *
 * 统一服务三处入口：
 * - 本地提交前钩子（scripts/hooks/pre-commit）：`--mode staged`
 * - GitHub PR 门禁（.github/workflows/pr-size.yml）：`--mode pr`
 * - 单提交 / 任意区间审计：`--mode commit --ref <rev>` / `--mode range --base <a> --head <b>`
 *
 * 纯规则逻辑在 ./commit-size-rules.mjs；阈值不读环境变量，异常一律 fail-closed（退出 1）。
 */
import { execFileSync } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  LIMITS,
  evaluateSizeGate,
  parseLabelsJson,
  parseNumstatZ,
  summarizeDiff,
} from './commit-size-rules.mjs';

export {
  EXCLUDED_LOCKFILES,
  LARGE_PR_LABEL,
  LIMITS,
  evaluateSizeGate,
  extractCommitReason,
  isExcludedLockfile,
  parseLabelsJson,
  parseNumstatZ,
  summarizeDiff,
  validateReason,
} from './commit-size-rules.mjs';

function runGit(args, cwd) {
  return execFileSync('git', args, {
    cwd,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

function verifyCommit(ref, cwd) {
  const sha = runGit(['rev-parse', '--verify', `${ref}^{commit}`], cwd).trim();
  if (!sha) throw new Error(`无效 git 提交引用：${ref}`);
  return sha;
}

function resolvePrBase(opts, env, cwd) {
  if (opts.base) return verifyCommit(opts.base, cwd);
  const baseRef = String(env.PR_BASE_REF ?? '').trim();
  const baseSha = String(env.PR_BASE_SHA ?? '').trim();
  if (baseRef) {
    try {
      runGit(['fetch', '--no-tags', 'origin', baseRef], cwd);
    } catch {
      // 离线或本地无 origin 时退回本地引用 / PR_BASE_SHA
    }
    for (const candidate of [`origin/${baseRef}`, baseRef]) {
      try {
        return runGit(['merge-base', candidate, opts.head], cwd).trim();
      } catch {
        // 继续尝试下一个候选基准
      }
    }
  }
  if (baseSha) return verifyCommit(baseSha, cwd);
  throw new Error('PR 模式缺少有效基准（需要 --base、PR_BASE_REF 或 PR_BASE_SHA）');
}

function parsePositiveInt(flag, value) {
  if (!/^\d+$/.test(String(value ?? ''))) {
    throw new Error(`${flag} 必须是正整数，实际值：${value}`);
  }
  const n = Number(value);
  if (!Number.isSafeInteger(n) || n <= 0) {
    throw new Error(`${flag} 必须是正整数，实际值：${value}`);
  }
  return n;
}

export function parseCliArgs(argv) {
  const opts = {
    mode: 'staged',
    base: '',
    head: 'HEAD',
    ref: 'HEAD',
    cwd: process.cwd(),
    maxFiles: LIMITS.maxFiles,
    maxLines: LIMITS.maxLines,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    const next = argv[i + 1];
    switch (arg) {
      case '--mode':
        opts.mode = next ?? '';
        i += 1;
        break;
      case '--base':
        opts.base = next ?? '';
        i += 1;
        break;
      case '--head':
        opts.head = next ?? '';
        i += 1;
        break;
      case '--ref':
        opts.ref = next ?? '';
        i += 1;
        break;
      case '--cwd':
        opts.cwd = next ?? '';
        i += 1;
        break;
      case '--max-files':
        opts.maxFiles = parsePositiveInt('--max-files', next);
        i += 1;
        break;
      case '--max-lines':
        opts.maxLines = parsePositiveInt('--max-lines', next);
        i += 1;
        break;
      default:
        throw new Error(`未知参数：${arg}`);
    }
  }
  if (!['staged', 'pr', 'range', 'commit'].includes(opts.mode)) {
    throw new Error(`不支持的模式：${opts.mode}（可选：staged / pr / range / commit）`);
  }
  return opts;
}

function collectRawDiff(opts, env, cwd) {
  if (opts.mode === 'staged') {
    return { raw: runGit(['diff', '--cached', '--numstat', '--no-renames', '-z'], cwd), commitMessage: '' };
  }
  if (opts.mode === 'pr') {
    const head = verifyCommit(opts.head, cwd);
    const base = resolvePrBase(opts, env, cwd);
    return { raw: runGit(['diff', '--numstat', '--no-renames', '-z', base, head], cwd), commitMessage: '' };
  }
  if (opts.mode === 'range') {
    if (!opts.base) throw new Error('range 模式必须提供 --base');
    const base = verifyCommit(opts.base, cwd);
    const head = verifyCommit(opts.head, cwd);
    return { raw: runGit(['diff', '--numstat', '--no-renames', '-z', base, head], cwd), commitMessage: '' };
  }
  const ref = verifyCommit(opts.ref, cwd);
  const commitMessage = runGit(['show', '-s', '--format=%B', ref], cwd);
  const raw = runGit(
    ['diff-tree', '--no-commit-id', '--numstat', '--no-renames', '-z', '-r', '--root', '-m', '--first-parent', ref],
    cwd,
  );
  return { raw, commitMessage };
}

export function runCli(argv = process.argv.slice(2), env = process.env) {
  const opts = parseCliArgs(argv);
  const cwd = resolve(opts.cwd);
  const { raw, commitMessage } = collectRawDiff(opts, env, cwd);
  const summary = summarizeDiff(parseNumstatZ(raw));
  const labels = opts.mode === 'pr' ? parseLabelsJson(env.PR_LABELS_JSON) : [];
  const result = evaluateSizeGate({
    mode: opts.mode,
    summary,
    limits: { ...LIMITS, maxFiles: opts.maxFiles, maxLines: opts.maxLines },
    labels,
    prBody: env.PR_BODY ?? '',
    allowLargeCommit: env.STARVEIL_ALLOW_LARGE_COMMIT === '1',
    largeCommitReason: env.STARVEIL_LARGE_COMMIT_REASON ?? '',
    commitMessage,
  });

  const lockNote = summary.excludedFiles > 0 ? `，已排除锁文件 ${summary.excludedFiles} 个` : '';
  const binNote = summary.binaryFiles > 0 ? `，含二进制 ${summary.binaryFiles} 个` : '';
  console.log(
    `[commit-size:${opts.mode}] 有效文件 ${summary.effectiveFiles}/${opts.maxFiles}，有效改动 +${summary.added}/-${summary.deleted}（共 ${summary.lines}/${opts.maxLines} 行${lockNote}${binNote}）`,
  );
  for (const w of result.warnings) console.warn(`⚠ ${w}`);
  if (!result.ok) {
    for (const e of result.errors) console.error(`✗ ${e}`);
    return 1;
  }
  console.log(result.exempted ? '✓ 提交规模门禁已按合规豁免放行' : '✓ 提交规模门禁通过');
  return 0;
}

const isDirectRun =
  Boolean(process.argv[1]) &&
  resolve(fileURLToPath(import.meta.url)).toLowerCase() === resolve(process.argv[1]).toLowerCase();

if (isDirectRun) {
  try {
    process.exit(runCli());
  } catch (err) {
    console.error(`✗ 提交规模门禁执行失败（fail-closed）：${err.message}`);
    process.exit(1);
  }
}
