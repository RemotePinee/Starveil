package com.starveil.core.network

// 接口默认值：与 StarveilApi 的方法签名配套，集中在这里避免主文件顶到行数上限。
// 全部是常量语义，不放可变状态。

/** 收藏模块 id，固定 1。 */
internal const val FAVORITE_MODULE_ID = "1"

/** 弹幕列表的每页条数默认值：服务端默认 200，上限 500。 */
internal const val DEFAULT_PAGE_LIMIT = 200

/** `ulog_type` / `type` 的影片取值：query 用数字，表单用字符串。 */
internal const val FAVORITE_TYPE_VOD = 2
internal const val FAVORITE_TYPE_VOD_TEXT = "2"

/** 试看接口的模块 id，恒传 "1"（、`:1861`）。 */
internal const val TRY_SEE_MODULE_ID = "1"
