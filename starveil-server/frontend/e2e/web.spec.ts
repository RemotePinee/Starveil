import { expect, test } from '@playwright/test';

/**
 * 只覆盖浏览器里能证明的交互：渲染顺序、路由、付费墙、弹幕与评论提交。
 * 播放解码、真实签名地址、支付回调不在这一层验证。
 */

test('首页按 home_modules 渲染头图与推荐位', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: '顶部测试推荐' })).toBeVisible();
  await expect(page.getByText('深海测试片').first()).toBeVisible();
});

test('顶栏搜索按关键字出结果', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: '打开搜索' }).click();
  await page.getByLabel('搜索关键词').fill('深海');
  await expect(page.locator('.header-search-panel').getByText('深海测试片')).toBeVisible();
});

test('游客在锁定集看到解锁面板与登录入口', async ({ page }) => {
  await page.goto('/watch/7/0/2');
  await expect(page.getByRole('heading', { name: '本集需解锁后观看' })).toBeVisible();
  await expect(page.getByRole('link', { name: '登录后解锁' })).toBeVisible();
});

test('登录用户用积分解锁后播放器挂载', async ({ page, context }) => {
  await context.addCookies([{ name: 'user_check', value: 'ok', url: 'http://127.0.0.1:4175' }]);
  await page.goto('/watch/7/0/2');

  const unlock = page.getByRole('button', { name: /30 积分解锁本集/ });
  await expect(unlock).toBeVisible();
  await unlock.click();

  await expect(page.getByRole('heading', { name: '本集需解锁后观看' })).toHaveCount(0);
  await expect(page.locator('video')).toBeVisible();
});

test('登录用户可以发弹幕与评论', async ({ page, context }) => {
  await context.addCookies([{ name: 'user_check', value: 'ok', url: 'http://127.0.0.1:4175' }]);
  await page.goto('/watch/7/0/1');

  await page.getByLabel('弹幕内容').fill('E2E 弹幕');
  await page.getByRole('button', { name: '发送' }).click();
  await expect(page.getByText('弹幕已提交，审核通过后可见')).toBeVisible();

  await page.getByLabel('评论内容').fill('E2E 评论');
  await page.getByRole('button', { name: '发表评论' }).click();
  await expect(page.getByText('评论已提交，审核通过后可见')).toBeVisible();
});
