import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';
import {
  LARGE_PR_LABEL,
  LIMITS,
  evaluateSizeGate,
  extractCommitReason,
  isExcludedLockfile,
  parseCliArgs,
  parseLabelsJson,
  parseNumstatZ,
  summarizeDiff,
  validateReason,
} from './commit-size.mjs';

const REPO_ROOT = resolve(fileURLToPath(new URL('../..', import.meta.url)));

function makeSummary(overrides = {}) {
  return {
    totalFiles: 5,
    effectiveFiles: 5,
    excludedFiles: 0,
    binaryFiles: 0,
    added: 100,
    deleted: 50,
    lines: 150,
    ...overrides,
  };
}

describe('绿队用例（合法与贴边提交不得误杀）', () => {
  it('G1: 空改动直接放行', () => {
    const summary = summarizeDiff(parseNumstatZ(''));
    const res = evaluateSizeGate({ mode: 'staged', summary });
    assert.equal(res.ok, true);
    assert.equal(res.warnings.length, 0);
  });

  it('G2: 刚好卡在上限边界（30 文件 / 1500 行）放行并输出软告警', () => {
    const res = evaluateSizeGate({
      mode: 'pr',
      summary: makeSummary({ totalFiles: 30, effectiveFiles: 30, added: 900, deleted: 600, lines: 1500 }),
    });
    assert.equal(res.ok, true);
    assert.equal(res.exempted, false);
    assert.equal(res.warnings.length, 1);
  });

  it('G3: 全是锁文件改动（50000 行）放行，不触发空输出报错', () => {
    const raw = [
      '20000\t10000\tstarveil-server/frontend/package-lock.json',
      '10000\t5000\tstarveil-server/go.sum',
      '3000\t2000\tstarveil-ios/Starveil.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved',
      '500\t500\tpnpm-lock.yaml',
      '400\t400\tyarn.lock',
      '100\t100\tgradle.lockfile',
    ].join('\0') + '\0';
    const summary = summarizeDiff(parseNumstatZ(raw));
    assert.equal(summary.effectiveFiles, 0);
    assert.equal(summary.excludedFiles, 6);
    assert.equal(summary.lines, 0);
    assert.equal(evaluateSizeGate({ mode: 'pr', summary }).ok, true);
  });

  it('G4: 锁文件暴涨 + 小型业务改动 + 二进制图片 + 空格中文路径全部放行', () => {
    const raw = [
      '30000\t12000\tpackage-lock.json',
      '-\t-\tdocs/images/hero.webp',
      '80\t20\tdocs/设计 规范.md',
    ].join('\0') + '\0';
    const summary = summarizeDiff(parseNumstatZ(raw));
    assert.equal(summary.effectiveFiles, 2);
    assert.equal(summary.excludedFiles, 1);
    assert.equal(summary.binaryFiles, 1);
    assert.equal(summary.lines, 100);
    assert.equal(evaluateSizeGate({ mode: 'staged', summary }).ok, true);
  });

  it('G5: PR 超限但同时具备精确 large-pr 标签与实质说明时放行并记审计告警', () => {
    const prBody = [
      '## 改了什么',
      '新增 iOS 独立工程骨架与 SwiftPM 契约单测，拆为多次提交会造成 xcodeproj 与 Package.swift 失配无法编译。',
      '## 影响范围',
      '- [x] iOS 客户端',
    ].join('\n');
    const res = evaluateSizeGate({
      mode: 'pr',
      summary: makeSummary({ effectiveFiles: 45, lines: 3200 }),
      labels: ['enhancement', LARGE_PR_LABEL],
      prBody,
    });
    assert.equal(res.ok, true);
    assert.equal(res.exempted, true);
    assert.ok(res.warnings.some((w) => w.includes(LARGE_PR_LABEL)));
  });

  it('G6: staged 与 commit 模式提供合规具体理由时放行', () => {
    const staged = evaluateSizeGate({
      mode: 'staged',
      summary: makeSummary({ effectiveFiles: 35, lines: 1800 }),
      allowLargeCommit: true,
      largeCommitReason: '批量迁移 35 个 DTO 契约夹具以对齐后端新响应结构',
    });
    assert.equal(staged.ok, true);
    assert.equal(staged.exempted, true);

    const commit = evaluateSizeGate({
      mode: 'commit',
      summary: makeSummary({ effectiveFiles: 35, lines: 1800 }),
      commitMessage: 'refactor: 批量对齐契约\n\nLarge-Commit-Reason: 后端字段重命名需原子同步所有端侧契约测试',
    });
    assert.equal(commit.ok, true);
    assert.equal(commit.exempted, true);
    assert.ok(extractCommitReason('fix: a\nLarge-Commit-Reason: 一次性迁移原因说明').includes('一次性迁移'));
  });
});

describe('红队对抗用例（违规与绕过尝试必须全部拦截）', () => {
  it('R1: 有效文件数超 30 或有效行数超 1500（含增删合计）必拦', () => {
    const overFiles = evaluateSizeGate({
      mode: 'staged',
      summary: makeSummary({ effectiveFiles: LIMITS.maxFiles + 1, lines: 31 }),
    });
    assert.equal(overFiles.ok, false);

    const overLines = evaluateSizeGate({
      mode: 'pr',
      summary: makeSummary({ effectiveFiles: 1, added: 800, deleted: 701, lines: 1501 }),
    });
    assert.equal(overLines.ok, false);
  });

  it('R2: 伪装锁文件名、子目录借名、契约 JSON 与生成物均不得绕过排除', () => {
    const disguisePaths = [
      'fake-package-lock.json',
      'package-lock.json.ts',
      'foo package-lock.json',
      'package-lock.json/evil.ts',
      'starveil-server/go.sum.bak',
      'starveil-server/my_go.sum',
      'starveil-ios/Package.resolved.swift',
      'core/network/src/test/resources/fixtures/huge.json',
      'starveil-server/internal/assistant/kb/data/settings.generated.md',
    ];
    for (const p of disguisePaths) {
      assert.equal(isExcludedLockfile(p), false, `伪装路径不应被排除：${p}`);
    }
    const raw = disguisePaths.map((p) => `200\t0\t${p}`).join('\0') + '\0';
    const summary = summarizeDiff(parseNumstatZ(raw));
    assert.equal(summary.effectiveFiles, disguisePaths.length);
    assert.equal(summary.lines, disguisePaths.length * 200);
    assert.equal(evaluateSizeGate({ mode: 'pr', summary }).ok, false);
  });

  it('R3: 二进制文件轰炸（31 个 0 行二进制）必须被文件数上限拦截', () => {
    const raw = Array.from({ length: 31 }, (_, i) => `-\t-\tassets/img_${i}.webp`).join('\0') + '\0';
    const summary = summarizeDiff(parseNumstatZ(raw));
    assert.equal(summary.effectiveFiles, 31);
    assert.equal(summary.binaryFiles, 31);
    assert.equal(summary.lines, 0);
    assert.equal(evaluateSizeGate({ mode: 'staged', summary }).ok, false);
  });

  it('R4: 模糊/伪造 large-pr 标签不得放行', () => {
    const validBody = '这里填写了非常充分且详细的不可拆分理由说明，超过十个有效字。';
    for (const badLabels of [['large-pr-approved'], ['not-large-pr'], ['LARGE-PR'], ['large'], [' large-pr ']]) {
      const res = evaluateSizeGate({
        mode: 'pr',
        summary: makeSummary({ lines: 2000 }),
        labels: badLabels,
        prBody: validBody,
      });
      assert.equal(res.ok, false, `伪造标签不应放行：${JSON.stringify(badLabels)}`);
    }
  });

  it('R5: 贴了 large-pr 但 PR 描述为空、仅未填模板、HTML 注释伪装或灌水重复字符必须拦截', () => {
    const emptyTemplate = readFileSync(resolve(REPO_ROOT, '.github/PULL_REQUEST_TEMPLATE.md'), 'utf8');
    const badBodies = [
      '',
      '   \n\t  ',
      emptyTemplate,
      '<!-- 这里塞了一大段不可见注释试图蒙混过关 -->\n## 改了什么\n- [x] Android 客户端',
      'aaaaaaaaaaaa',
      '123123123123',
      '............',
      'large-pr',
      'skip',
      '改大了一点',
    ];
    for (const body of badBodies) {
      const res = evaluateSizeGate({
        mode: 'pr',
        summary: makeSummary({ lines: 2000 }),
        labels: [LARGE_PR_LABEL],
        prBody: body,
      });
      assert.equal(res.ok, false, `灌水/空模板 PR 描述不应放行：${JSON.stringify(body.slice(0, 40))}`);
    }
  });

  it('R6: 本地豁免无理由 / 短理由 / 灌水理由必须拦截', () => {
    for (const badReason of ['', '   ', 'ok', '111111111111', 'abababababab', '跳过']) {
      const res = evaluateSizeGate({
        mode: 'staged',
        summary: makeSummary({ lines: 2000 }),
        allowLargeCommit: true,
        largeCommitReason: badReason,
      });
      assert.equal(res.ok, false, `不合规本地理由不应放行：${JSON.stringify(badReason)}`);
    }
    assert.equal(validateReason('测试').valid, false);
  });

  it('R7: 非法 numstat、非法标签 JSON 与非法 CLI 阈值参数一律 fail-closed', () => {
    assert.throws(() => parseNumstatZ('malformed-line-without-tabs\0'));
    assert.throws(() => parseLabelsJson('{not-an-array}'));
    assert.throws(() => parseLabelsJson('not-json'));
    assert.throws(() => parseCliArgs(['--mode', 'unknown']));
    assert.throws(() => parseCliArgs(['--max-lines', '0']));
    assert.throws(() => parseCliArgs(['--max-files', '-1']));
    assert.throws(() => parseCliArgs(['--max-lines', 'abc']));
    assert.throws(() => parseCliArgs(['--bogus']));
  });
});

describe('门禁自身的门禁（防悄悄降级、防注入、防脱钩）', () => {
  it('M1: .github/workflows/pr-size.yml 必须阻断、无脚本注入、绑定统一门禁与红绿对抗测试', () => {
    const workflow = readFileSync(resolve(REPO_ROOT, '.github/workflows/pr-size.yml'), 'utf8');
    assert.equal(/continue-on-error\s*:\s*true/i.test(workflow), false, 'pr-size.yml 禁止退回 continue-on-error: true');
    assert.match(workflow, /scripts\/gates\/commit-size\.mjs\s+--mode\s+pr/);
    assert.match(workflow, /node\s+--test\s+scripts\/gates\/commit-size\.test\.mjs\s+scripts\/gates\/commit-size-e2e\.test\.mjs/);
    assert.match(workflow, /types:\s*\[[^\]]*\bedited\b[^\]]*\]/);
    assert.match(workflow, /types:\s*\[[^\]]*\blabeled\b[^\]]*\]/);
    assert.match(workflow, /\bpush:/);
    // 防 GitHub Actions shell 注入：run: 行内不得直接拼接 github.base_ref 或 pull_request 上下文
    for (const line of workflow.split(/\r?\n/)) {
      if (/^\s*run\s*:/.test(line)) {
        assert.equal(/\$\{\{\s*github\./.test(line), false, `run 行禁止直接插值 github 上下文：${line}`);
      }
    }
  });

  it('M2: scripts/hooks/pre-commit 必须接入 commit-size --mode staged、保持 LF 换行且不静默跳过', () => {
    const rawBuf = readFileSync(resolve(REPO_ROOT, 'scripts/hooks/pre-commit'));
    assert.equal(rawBuf.includes(0x0d), false, 'scripts/hooks/pre-commit 禁止 CRLF，否则 Linux/macOS shebang 会失败');
    const hook = rawBuf.toString('utf8');
    assert.match(hook, /node\s+scripts\/gates\/commit-size\.mjs\s+--mode\s+staged/);
    // 不能先用 --diff-filter=ACMR 提前 exit 0 把纯删文件大提交漏掉
    const gatePos = hook.indexOf('commit-size.mjs --mode staged');
    const acmrPos = hook.indexOf('--diff-filter=ACMR');
    assert.ok(gatePos > 0 && (acmrPos === -1 || gatePos < acmrPos), '提交规模门禁必须位于 ACMR 过滤之前');
  });

  it('M3: 门禁实现脚本自身严守仓库 400 行目标规模线', () => {
    for (const rel of ['scripts/gates/commit-size.mjs', 'scripts/gates/commit-size-rules.mjs']) {
      const src = readFileSync(resolve(REPO_ROOT, rel), 'utf8');
      const lineCount = src.split('\n').length - 1;
      assert.ok(lineCount <= 400, `${rel} 当前 ${lineCount} 行，超过 400 行目标线`);
    }
  });
});
