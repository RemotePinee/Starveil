import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';

const SCRIPT = resolve(fileURLToPath(new URL('./commit-size.mjs', import.meta.url)));

function git(cwd, args) {
  return execFileSync('git', args, { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
}

function writeText(root, rel, content) {
  const full = join(root, rel);
  mkdirSync(dirname(full), { recursive: true });
  writeFileSync(full, content, 'utf8');
}

function writeBinary(root, rel, size = 128) {
  const full = join(root, rel);
  mkdirSync(dirname(full), { recursive: true });
  const buf = Buffer.alloc(size);
  buf[0] = 0;
  buf[1] = 0xff;
  buf[2] = 0;
  writeFileSync(full, buf);
}

function linesText(count, prefix = 'line') {
  return Array.from({ length: count }, (_, i) => `${prefix}_${i}`).join('\n') + '\n';
}

function initRepo() {
  const dir = mkdtempSync(join(tmpdir(), 'starveil-commit-size-'));
  git(dir, ['init', '-b', 'main']);
  git(dir, ['config', 'user.name', 'GateTester']);
  git(dir, ['config', 'user.email', 'tester@starveil.local']);
  writeText(dir, 'README.md', 'init\n');
  git(dir, ['add', '.']);
  git(dir, ['commit', '-m', 'chore: init']);
  return dir;
}

function runGate(cwd, args, extraEnv = {}) {
  return spawnSync(process.execPath, [SCRIPT, '--cwd', cwd, ...args], {
    encoding: 'utf8',
    env: { ...process.env, ...extraEnv },
  });
}

describe('真实 Git 仓库端到端红绿对抗测试', () => {
  it('E2E 绿例 1: 暂存 2500 行锁文件 + 40 行业务代码 + 二进制图标应放行', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'starveil-server/frontend/package-lock.json', linesText(2500, 'lock'));
      writeText(dir, 'src/feature.ts', linesText(40, 'code'));
      writeBinary(dir, 'docs/images/icon.webp');
      git(dir, ['add', '.']);

      const res = runGate(dir, ['--mode', 'staged']);
      assert.equal(res.status, 0, res.stderr + res.stdout);
      assert.match(res.stdout, /有效文件 2\/30/);
      assert.match(res.stdout, /共 40\/1500 行/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红例 1: 暂存 31 个 1 行小文件必须被 staged 门禁拦截', () => {
    const dir = initRepo();
    try {
      for (let i = 0; i < 31; i += 1) writeText(dir, `src/f_${i}.ts`, `export const n = ${i};\n`);
      git(dir, ['add', '.']);

      const res = runGate(dir, ['--mode', 'staged']);
      assert.equal(res.status, 1, res.stdout);
      assert.match(res.stderr, /提交规模超限/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红例 2: 纯删除 1600 行大文件也必须被拦截，不能被 ACMR 过滤漏掉', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'src/legacy.ts', linesText(1600, 'old'));
      git(dir, ['add', '.']);
      git(dir, ['commit', '-m', 'chore: seed legacy']);

      unlinkSync(join(dir, 'src/legacy.ts'));
      git(dir, ['add', '-u']);

      const res = runGate(dir, ['--mode', 'staged']);
      assert.equal(res.status, 1, res.stdout);
      assert.match(res.stderr, /提交规模超限/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红例 3: 含空格文件名 + 环境变量篡改 MAX_LINES/MAX_FILES 试图绕过必须拦截', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'src/space dir/big file.ts', linesText(1600, 'code'));
      git(dir, ['add', '.']);

      const res = runGate(dir, ['--mode', 'staged'], {
        MAX_FILES: '9999',
        MAX_LINES: '999999',
        STARVEIL_ALLOW_LARGE_COMMIT: '1',
        STARVEIL_LARGE_COMMIT_REASON: 'ok',
      });
      assert.equal(res.status, 1, res.stdout);
      assert.match(res.stderr, /STARVEIL_LARGE_COMMIT_REASON 不合规/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 绿例 2: 本地显式豁免提供实质理由时放行', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'src/big.ts', linesText(1600, 'code'));
      git(dir, ['add', '.']);

      const res = runGate(dir, ['--mode', 'staged'], {
        STARVEIL_ALLOW_LARGE_COMMIT: '1',
        STARVEIL_LARGE_COMMIT_REASON: '首次引入独立解码表静态数据，拆分后无法通过单测校验',
      });
      assert.equal(res.status, 0, res.stderr + res.stdout);
      assert.match(res.stdout, /已按合规豁免放行/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红绿对抗 4: 把锁文件改名成业务源码（rename 欺骗）必须如实拦截', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'package-lock.json', linesText(1600, 'payload'));
      git(dir, ['add', '.']);
      git(dir, ['commit', '-m', 'chore: add lock']);

      mkdirSync(join(dir, 'src'), { recursive: true });
      git(dir, ['mv', 'package-lock.json', 'src/disguised.ts']);
      const res = runGate(dir, ['--mode', 'staged']);
      assert.equal(res.status, 1, res.stdout);
      assert.match(res.stderr, /提交规模超限/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红绿对抗 5: PR 分支模式（无标签拦 -> 有标签无理由拦 -> 有标签有理由过）', () => {
    const dir = initRepo();
    try {
      git(dir, ['checkout', '-b', 'feat/huge']);
      writeText(dir, 'src/feature.ts', linesText(1600, 'feat'));
      git(dir, ['add', '.']);
      git(dir, ['commit', '-m', 'feat: big change']);

      // 红：无标签
      const r1 = runGate(dir, ['--mode', 'pr'], { PR_BASE_REF: 'main', PR_LABELS_JSON: '[]', PR_BODY: '' });
      assert.equal(r1.status, 1);

      // 红：有标签但描述空
      const r2 = runGate(dir, ['--mode', 'pr'], {
        PR_BASE_REF: 'main',
        PR_LABELS_JSON: JSON.stringify([{ name: 'large-pr' }]),
        PR_BODY: '## 说明\n（设计取舍、为什么不选另一种做法、评审时该重点看哪里）',
      });
      assert.equal(r2.status, 1);
      assert.match(r2.stderr, /缺少实质不可拆分理由/);

      // 绿：精确标签 + 实质说明
      const r3 = runGate(dir, ['--mode', 'pr'], {
        PR_BASE_REF: 'main',
        PR_LABELS_JSON: JSON.stringify([{ name: 'large-pr' }]),
        PR_BODY: '## 说明\n本次为跨模块契约字段原子重构，拆分会导致中间提交编译断裂。',
      });
      assert.equal(r3.status, 0, r3.stderr + r3.stdout);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it('E2E 红绿对抗 6: commit 模式（超限无 trailer 拦 / 含合法 trailer 过）与非法 base 必 fail-closed', () => {
    const dir = initRepo();
    try {
      writeText(dir, 'src/a.ts', linesText(1600, 'a'));
      git(dir, ['add', '.']);
      git(dir, ['commit', '-m', 'feat: oversize without trailer']);
      assert.equal(runGate(dir, ['--mode', 'commit', '--ref', 'HEAD']).status, 1);

      writeText(dir, 'src/b.ts', linesText(1600, 'b'));
      git(dir, ['add', '.']);
      git(dir, ['commit', '-m', 'feat: oversize with trailer\n\nLarge-Commit-Reason: 历史接口契约原子升级无法拆分为中间态']);
      assert.equal(runGate(dir, ['--mode', 'commit', '--ref', 'HEAD']).status, 0);

      // 非法 base SHA 绝不可当 0 行放行
      const invalidBase = runGate(dir, ['--mode', 'range', '--base', 'deadbeefdeadbeef', '--head', 'HEAD']);
      assert.equal(invalidBase.status, 1);
      assert.match(invalidBase.stderr, /fail-closed/);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
