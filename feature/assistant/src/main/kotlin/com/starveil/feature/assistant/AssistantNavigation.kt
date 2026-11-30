package com.starveil.feature.assistant

/**
 * AI 找片页路由。供 :app 的 NavHost 汇总注册（AGENTS.md 第 8 节）。
 *
 * 本轮**不加可见入口**：首页 logo / BrandLogo / PNG 资源一律不动，入口等 owner 的
 * Lottie 落地后调 `HomeActions.onAssistant`。在那之前测试直接导航到这条路由。
 */
const val ASSISTANT_ROUTE = "assistant"
