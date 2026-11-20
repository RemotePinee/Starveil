# 问题清单与修复方案（2026-10-31 审查）

> **历史归档，不再维护。** 本文审查的 PHP 苹果 CMS 插件（`server/starveilapi/`）已于
> 2026-11-21 从仓库删除，项目改为独立 Go 后端。文中路径、表名与结论只适用于旧插件，
> 不要按本文修改当前代码；保留此文件仅作迁移与安全复盘记录。
>
> 审查范围：`server/starveilapi`（已删除的苹果CMS V10 插件）、Android 客户端、工程治理。
> 每一条都按插件代码逐行核实过；服务端条目另外结合 `maccms10-master` 源码判定，凡"原判断与 CMS 实际不符"的已单列在最后一节，**不要照着旧结论改**。
> 级别：`P0` 线上正在漏钱或必然崩溃 · `P1` 可被利用 / 必错 · `P2` 功能缺陷 · `P3` 体验与规范。

---

## 一、服务端 · 资金链路

### S1 [P0] 支付网关地址被覆盖成站点自身

**位置**：`src/Service/Payment.php:378-406`（`payUrl()`），关键在 `:381`、`:388`、`:405`。

**现象与影响**：
`:381` 从通道配置里读出网关地址 `$config['url']`，`:384` 判空通过后，`:388` 又无条件执行 `$base = $this->siteBase()`，把网关地址覆盖掉。`:405` 用 `$base` 拼最终 URL，于是 `pay_url` 永远是本站根地址，**网关域名一次都不会出现**。用户点支付落回首页，订单永远停在 `order_status=0`。

`:387` 那句注释（"回调地址必须由服务端生成"）说明本意只是给 `notify_url`/`return_url` 兜底，但错误地复用了同一个变量。

**改法**：优先直接调用 CMS 的驱动，不要自己拼 URL：

```php
// 通道配置来自 macCMS 的 extra/maccms.php pay 段时
$driver = new \app\common\extend\pay\Epay();
return $driver->submit($user, $order, $params, true); // 第四参 true = 返回 URL
```

若必须保留自拼逻辑，至少拆成两个变量：

```php
$gateway = (string)($config['url'] ?? '');
$site = $this->siteBase();
if ($gateway === '' || $pid === '' || $key === '') return '';
$params = [
    'pid' => $pid,
    'type' => (string)($config['type'] ?? 'epay'),
    'out_trade_no' => $orderCode,
    'notify_url' => (string)($config['notify_url'] ?? ($site . '/api/v1.Payment/notify')),
    'return_url' => (string)($config['return_url'] ?? ($site . '/')),
    'name' => $subject,
    'money' => number_format($price, 2, '.', ''),
];
ksort($params);
// …拼 sign…
return $gateway . (str_contains($gateway, '?') ? '&' : '?') . http_build_query($params);
```

---

### S2 [P0] 回调永远匹配不到通道

**位置**：`src/Service/Payment.php:393`、`src/Controller/PaymentController.php:30`、`src/Service/Payment.php:290`。

**现象与影响**：
`notify_url` 生成成 `.../v1.Payment/notify`，**不带通道标识**。`PaymentController::notify()` 取 `pay_type`（取不到取 `channel`），拿到空串 → `channelRow('')` 落空 → 返回 404「通道未开启」。网关只看到 fail，无意义重试，订单永不置已付。

同时要注意：`Payment.php:391` 发给网关的是 `type=alipay`，易支付回调回的也是 `type`，而控制器从不读 `type`。

**改法**（二选一）：

- **A（推荐，和 CMS 一致）**：notify_url 带上 `pay_type` 路径段，与 `extend/pay/Epay.php:20` 的 `/index.php/payment/notify/pay_type/epay` 同构：

  ```php
  'notify_url' => $site . '/api/v1.Payment/notify/pay_type/' . rawurlencode($channelCode),
  ```

  控制器侧同时接受路径段、`pay_type`、`type` 三个来源。

- **B（不依赖回调参数）**：验签时遍历所有启用通道逐个校验，命中即用。

> S1 与 S2 必须一起改，只改一条支付链仍然不通。

---

### S3 [P0] 单集购买实际解锁整部剧

**位置**：`src/Service/Payment.php:246-278`（`buyEpisode()`）、`src/Service/Playback.php:66`、`src/Repo/Orders.php:76-85`。

**现象与影响**：
`buyEpisode(int $userId, int $vodId, int $payType)` **没有集号参数**，落库只写 `target_id = vodId`；`hasPaidEpisode(userId, vodId)` 也只按 vod 判。结果：花一集的钱买下整部（40 集）。

**改法**（有现成的 CMS 结构可复用）：

- `mac_ulog` 有 `ulog_sid` / `ulog_nid`，CMS 自己的 `api/controller/Payment.php:372` 的 `buy_popedom($mid,$id,$type,$sid,$nid)` 就是按集扣分并落集号的；
- 短期最小改：`cuican_order` 增加 `episode_number` 快照列（`ulog_data` 里也可以塞），`hasPaidEpisode` 增加集号条件，`postBuypopedom` 接收 `nid`；
- 注意 `mac_ulog` 是 **MyISAM**，无法与 `cuican_order` 同事务。要么接受最终一致，要么改引擎。

---

### S4 [P1] 回调不校验订单所属通道

**位置**：`src/Service/Payment.php:288-317`。

**现象与影响**：
验签用的是"传入通道"的密钥，全程不比对 `$order['order_pay_type'] === $channel`。多通道并存时，**知道弱通道密钥就能给强通道的订单伪造成功回调**。

**改法**：`markPaid()` 之前加一行：

```php
if ((string)$order['order_pay_type'] !== $channel) {
    return $this->fail('通道不匹配');
}
```

---

### S5 [P1] 提现被拒按当前比例退款，可套利

**位置**：`src/Admin/Page/WithdrawPage.php:91`、`src/Controller/UserController.php:315-326`。

**现象与影响**：
退款额 = `amount * Setting::int('gold_per_yuan')`，用的是**当前**比例；扣款发生在申请时（`UserController.php:315` 读比例、`:320` 算 `needGold`、`:326` `deductGold`），而提现行只存了 `amount`，没存实扣金币数。运营把比例从 10 调到 100 后批量拒绝历史申请，每单按 10 倍金币退回，还能再提一次。

**改法**：申请时把实扣金币写进提现行（新增 `gold_cost` 列，`Installer` 的迁移机制已支持加列），拒绝时**原额退回** `gold_cost`，不再乘比例。

---

### S6 [P2] 订单号可枚举，支付页无频控

**位置**：`src/Service/Payment.php:75`、`src/Controller/UserController.php:249-260`。

**现象与影响**：
`order_code = 'PAY'.date('YmdHis').random_int(1000,9999)`，每秒只有 9000 种组合（CMS 自己是 `date + rand(100000,999999)`，6 位，比这强）。`getPay` 免登录，且用 404/409/200 三态区分"订单不存在/已支付/待支付"。

**改法**：

- 单号改成 `'PAY'.date('Ymd').bin2hex(random_bytes(8))`；
- `createOrder` 按用户做频控（复用 `Service/Account.php` 里 `cache()` 的计数写法，60 秒 3 次）；
- `getPay` 增加一次性 token 或登录校验。

---

## 二、服务端 · 安全与鉴权

### S7 [P0] 付费墙完全可绕过，一条无 cookie 的 GET 拿到全片

**位置**：`src/Kernel.php:60`（白名单含 `getDetail`）、`src/Repo/Vods.php:308`（`detail()` 无条件调 `playSources()`）、`src/Controller/VodController.php:44-53`（不做 trySee 判断）。

**现象与影响**：
`vod_play_list[].urls[].url` 原样下发 `mac_vod.vod_play_url` 里的每集直链。会员、试看、单集积分、广告解锁四种收费**只在前端生效**，服务端零校验。

**定性修正**：不是"macCMS 原生也这样"。CMS 网页 index 模块在 `All.php:756-1043` 是服务端拦的（`check_user_popedom` + `vod_trysee` + 按 `ulog_sid/nid` 判已购）。真正不拦的是 **CMS 自家的 `api/controller/Vod.php:150-207`**。所以插件是"和 CMS api 同级、低于 CMS web"。

**改法**（推荐直接复用 CMS 的闸门）：

1. `src/entry.php:37` 已经 `define('ENTRANCE','api')`，把控制器 `extends \app\common\controller\All`，就能用 `check_user_popedom()`（`All.php:1076`）；
2. `detail()` 增加 `$userId`，命中非放行态时把 `urls[].url` 全部置空，只回 `nid/name` 与 `trysee` 秒数；
3. 另开 `GET v1.vod/playUrl?vod_id&nid`，校验后下发**短时签名地址**，写法参考已有的 `ShortPlayController::episodeUrl`。

---

### S8 [P1] 短剧解锁密钥内置客户端，验签等于没有

**位置**：`src/Controller/ShortPlayController.php:44`、`:73-86`。

**现象与影响**：
`$secret = Setting::get('ad_ssv_secret')`，客户端看完广告后自己算 `sign` 提交。密钥只能编进 APK，反编译后可用任意 `vod_id/episode` 自签解锁全部付费集，无需看广告。当前 `AdGateway` 是 Noop，属接上即失效。

**改法**（二选一）：

- **A（推荐）**：只认平台 SSV 回调（服务端↔平台共享的密钥），客户端不再验签，改为轮询解锁记录是否落库；
- **B**：如果必须客户端触发，服务端签发**一次性 nonce**（`v1.ad/session` 已有先例），非对称或双因子校验。

---

### S9 [P1] SSV 回调签名不覆盖 user_id

**位置**：`src/Controller/AdSsvController.php:44`、`:110`、`:114`。

**现象与影响**：
签名原料是 `trans_id|vod_id|episode|timestamp|secret`，**不含 user_id**；`user_id` 直接取自请求体，时间窗只挡 ±300 秒。抓过一次合法回调的人，5 分钟内改 `user_id` 重放就能把奖励记到别人账上（`trans_id` 唯一索引挡不住，因为改的是 user_id）。

**改法**：把 `user_id` 并入签名原料，并通过平台 `custom_data` 回传 `uid:vod:episode` 整体，服务端只认这个整体。

---

### S10 [P1] 评论硬编码 `comment_status=1`，绕过 CMS 审核

**位置**：`src/Controller/CommentController.php:83-93`。

**现象与影响**：
写入恒为 `comment_status=1`，正文只做 `mb_substr` 截断。任何登录账号（含 `deviceLogin` 一键建号）都能绕过审核把任意内容推到 PC 站评论区；macCMS 模板不转义时即为存储型 XSS。

**改法**：对齐 CMS 的做法（`api/controller/Comment.php:169`）：

```php
'comment_status' => ($config['comment']['audit'] == 1) ? 0 : 1,
```

外加 `mac_filter_words()` 敏感词过滤与 `comment.login` 开关判断。

---

### S11 [P2] `ensureRandom()` 落库失败静默返回旧 user

**位置**：`src/Auth/Session.php:152-165`。

**现象与影响**：
`UPDATE mac_user SET user_random=...` 失败时 `catch` 后直接 return 旧 `$user`，但调用方已经拿它算了 cookie —— 下发的还是旧 random 算出的 `user_check`，下次请求必然校验失败掉线。同文件 `revoke()`（`:133-136`）至少会 `error_log`，这里连日志都没有。

**改法**：失败时不要下发 cookie（返回未登录），或至少打一条日志并让调用方感知。

---

### S12 [P2] `session_secret` 是死配置

**位置**：`src/Installer.php:575`、`:579`。

**现象与影响**：
写入的 `session_secret` 全仓没有任何读取方；`Session.php:142-149` 是裸 `md5(user_random-user_name-user_id-)`。文档却写"HMAC 签名会话"，误导后来人。

**改法**：要么真的用它做 HMAC（但会与 CMS 的 `user_check` 互斥，见最后"撤回"节），要么删掉这个配置并把 README 改准确。

---

### S13 [P2] `getVersion` 白名单空挂，请求必 500

**位置**：`src/Kernel.php:41`；`src/Controller/MainController.php` 无此方法。

**现象与影响**：
路由先通过，再 `$instance->getVersion()` 触发 `Error`，被 `Kernel.php:158` 兜成 `{"code":500}`（不是 404）。README 承诺了这个接口。

**改法**：补一个方法返回 `config('version')` 或插件 `info.ini` 的版本；或者从 `ROUTES` 删掉这一项。

---

### S14 [P2] 没有登出接口，会话 30 天无法撤销

**位置**：`src/Auth/Session.php:104-139`（`revoke()`/`clear()` 全仓零调用）、`src/Kernel.php:50-57`（auth 段无 logout）。

**现象与影响**：
App 退出只删本地 cookie，服务端 `user_check` 仍有效 30 天。macCMS 改密码也不轮换 `user_random`，改密不踢旧会话。

**改法**：
加 `POST v1.auth/logout` 进白名单。但要注意 CMS 的语义：`model/User.php:800-808` 的 `logout()` **只清 cookie、不轮换 random**；插件 `revoke()` 会轮换，等于顺手把网页会话也踢掉。建议 logout 对齐 CMS 的 clear-only，`revoke()` 只留给"强制下线/改密"。

---

### S15 [P2] 会员判定口径与 CMS 不一致

**位置**：`src/Service/Playback.php:151-155`。

**现状**：数据源是同一条（`mac_user.group_id`，逗号串解析，开通也写这列），但判定用 `in_array(vip_group_id, groups)` 等值匹配；CMS 是 `max(group_id) >= 3`（`All.php:1014`）。

| 用户组 | 插件 | macCMS |
|---|---|---|
| `1,3` | 会员 | 会员 |
| `1,4`（VIP4） | **不算** | 会员 |

**影响**：站点一旦开 3/4/5 多档 VIP，高等级用户在网页是会员、App 不是。另外插件不读 `mac_group.group_popedom`（分类级权限），这部分 App 端确实无视。

**改法**（App 端零改动，会员仍只有一种语义）：

```php
$vipGroupId = Setting::int('vip_group_id', 3);
$groups = array_map('intval', array_map('trim', explode(',', (string)($user['group_id'] ?? ''))));
// App 只有一种会员：等级 >= vip_group_id 都算，与 macCMS 的 max(group_id) >= 3 对齐。
$level = $groups === [] ? 0 : max($groups);
return $level >= $vipGroupId && ($endTime === 0 || $endTime > time());
```

**前置确认**：站点 4/5 组如果是"管理员/黑名单"之类的特殊用途，改成 `>=` 会误判，改前先看用户组的实际语义。

---

## 三、服务端 · 其它

### S16 [P2] 签到/分享/任务 check-then-insert，并发必 500

**位置**：`src/Controller/UserController.php:453-463`、`:661-665`、`:517-529`。

**影响**：先 `find()` 再 `insert()`，唯一键冲突抛 1062，被 `Kernel.php:158` 兜成 500。积分不会重复发，但连点即报错。唯一键确实存在（`cuican_sign UNIQUE(user_id,sign_date)`、`cuican_setting` 主键）。

**改法**：`insert` 外面包 `try/catch` 捕 1062 直接返回"今天已领"。插件自己在 `ShortPlayController.php:111`、`AdSsvController.php:140` 已经这么写过，照抄即可。

---

### S17 [P2] 上传文件名可枚举，收款码属金融 PII

**位置**：`src/Controller/UploadController.php:95`。

**影响**：文件名 `$uid.'_'.time().$ext`，落在公开的 `/upload/withdraw/`、`/upload/avatar/`。uid 可从 `v1.user/detail` 拿到，按 10 位时间戳枚举即可拉到别人的微信/支付宝收款码。同秒两次上传还会互相覆盖。

**改法**：文件名加 `bin2hex(random_bytes(12))`；或改为经 `GET v1.user/qrcode?id=` 校验归属后重定向。更彻底的是复用 CMS 的 `model('Upload')->upload()`（它按 `md5(microtime(true))` 命名，还支持 CDN）。

---

### S18 [P2] M3U 导入成功却因未定义变量 500

**位置**：`src/Admin/Page/LivePage.php:426`。

**影响**：该函数里变量叫 `$duplicated`（`:387` 定义），`:426` 却拼 `$skipped`（只在另一个渲染方法的 `:82` 定义）。PHP 8 产生 warning，被 CMS 的 `think\Error::appError`（`Error.php:66-76`，`error_reporting(E_ALL)`）抛成 ErrorException → 后台回 500。**频道其实已写库**，运营看到的是报错。

**改法**：改成 `'&skipped=' . $duplicated`。

---

### S19 [P2] 验证码先入库后发送，失败也锁 60 秒

**位置**：`src/Service/Account.php:302-314`。

**影响**：先 `insert` 再 `Sms::send()`，失败只回 500 不删记录。该行仍占用 60 秒冷却（`:288-291`）与当日额度，用户被自己的失败记录锁住。

**改法**：发送成功后再落库，或失败时删除该行 / 置无效。

---

### S20 [P2] 迁移里的 DROP TABLE 时机反了，卸载残留

**位置**：`install/schema/v2_5_4.sql:12`、`:14`；`src/Starveilapi.php:29-34`；`src/Installer.php:107-112`。

**影响**：DROP 只在**升级**时执行（`repair()` 还会再跑一次）；而 FastAdmin 卸载只调 `uninstall()` 再删插件目录，插件传的是 `uninstall(false)`，`Installer.php:107-112` 直接返回什么都不删 —— 表、站点根 `api`、快捷菜单全部残留。与 README 宣称的"不删表"也对不上（DROP 实际在升级路径上）。

**改法**：把 DROP 移进 `uninstall(true)`，卸载时一并删根入口与菜单；升级说明里写明这两张表会被丢弃，升级前强制备份。

---

### S21 [P3] 测试种子含固定密钥与硬编码前缀

**位置**：`tests/seed_demo.sql:21`（`"key":"testkey"`）、`:26`（`ad_ssv_secret='smoke-ssv-secret'`）。

**影响**：`:26` 带 `ON DUPLICATE KEY UPDATE v=VALUES(v)`，误导入生产会**覆盖真实密钥**，等于给 S8 送去现成弹药。同文件 20 处硬编码 `mac_` 前缀，非默认前缀站点导入直接失败。

**改法**：换成占位符 `<YOUR_EPAY_KEY>` 并加注释；表前缀交给安装器替换。

---

### S22 [P3] 死代码

**位置**：`src/Repo/Users.php:55-63` 的 `findByOpenid` 全仓零调用（`OPENID_FIELDS` 白名单也只服务它）。

**改法**：删掉；`docs/security.md` 里对应的自查项一并更新。

---

### S23 [P3] README 与实现三处漂移

- `README.md:63` 说"本版未实现上传（下一批）"，但同文件 `:113-114` 已列 `v1.upload/user`、`v1.upload/withdraw`，`UploadController.php:35-62` 已完整实现；
- `README.md:68` 说"HMAC 签名会话"，实际是 `md5(user_random-user_name-user_id-)`；
- `README.md:55` 说只有 `CREATE TABLE IF NOT EXISTS`，与 `v2_5_4.sql` 的两条 DROP 矛盾。

**改法**：逐条改成与代码一致；行号不要写进文档（会漂），改成引用任务名或常量名。

---

## 四、Android 客户端

### A1 [P0] WebView 嗅探在非 UI 线程销毁 View，必崩

**位置**：`app/src/main/kotlin/com/starveil/app/probe/RestrictedWebProbe.kt:84-93`，`finish()` 在 `:71-79`。

**影响**：
`shouldInterceptRequest` 回调跑在 WebView 的拦截线程（非 UI 线程），命中后直接调 `finish(candidate)`，而 `finish()` 同步执行 `view.stopLoading()`（`:74`）与 `view.destroy()`（`:75`），两者都带 `checkThread()` 断言。**嗅探成功正是成功路径**，所以每条走 WebView 兜底且成功的线路都会踩到。同文件 `:119-126` 的取消回调已经用 `handler.post{}` 切主线程，说明作者知道约束，唯独 `:90` 漏了。

**改法**：

```kotlin
// shouldInterceptRequest 里只做投递，不碰 View
handler.post { finish(candidate) }
```

并把 `resume` 与 `destroy` 全部收敛回主线程（`finish()` 现在是先 resume 再销毁，调用方协程可能已经回主线程继续跑）。

---

### A2 [P1] 直播全屏换分类后数组越界 / 播错台

**位置**：`feature/live/src/main/kotlin/com/starveil/feature/live/LiveFullscreenPlayer.kt:104`、`:117`。

**影响**：
`remember { mutableIntStateOf(initialIndex.coerceIn(...)) }` 只在首次组合夹取一次，`:117` 直接 `channels[index]`。而 `selectGroup`（`LiveViewModel.kt:59-65`）→ `load` → `fetchFirst` 是**原地替换 items**（不回落 Loading），全屏组件收到新分类只 `showPicker = false`、不 `onDismiss`。全屏看"全部"的第 40 台时切到只有 12 台的分组 → `IndexOutOfBoundsException`；不崩时顶栏是台 B、画面还是台 A。

**改法**：用 `channel.id` 做身份而不是下标；加 `remember(model.activeGroup)` 或 `LaunchedEffect(channels.size)` 重新夹取。

---

### A3 [P1] 单集购买的 sid 靠下标猜，付费打到错线路

**位置**：`core/data/.../PayRepository.kt:261`；`core/network/.../mapper/VodMapper.kt:33`；`core/network/.../dto/VodDto.kt:38`。

**影响**：
`"sid" to (sourceIndex + SOURCE_SID_OFFSET).toString()`，注释自己承认是猜。而 DTO 里是有真 sid 的，`VodMapper.kt:33-34` 主动丢弃换成了数组下标。后端源顺序与 sid 不一致时，用户为 A 源付费、解锁的是 B 源。

**改法**：`PlaySource` 补 `sid` 字段，`buyEpisodeFields` 用真实 sid，下标只留给 `episodeNumber`/`urlIndex`。

---

### A4 [P1] 弹幕地址不校验解析站下发的 URL

**位置**：`core/network/.../ApiClient.kt:254-255`。

**影响**：
`Request.Builder().url(url)`，`url` 来自 `PlayStream.danmuUrl`，全链路不过 `ParseHostPolicy`（它只在 `RestrictedWebProbe.kt:53/89/98` 出现）。被控的解析站可让设备去请求任意地址（含内网），且走的是带签名拦截器的同一个 OkHttpClient。

**改法**：`fetchOfficialDanmu` 入口加 `ParseHostPolicy.permits(url)` 前置校验。

---

### A5 [P2] `SessionCookiePolicy` 是死代码

**位置**：`core/network/.../SessionCookiePolicy.kt:15-46`；`ApiClient.kt:60`。

**影响**：类里定义了 `LOGIN_REQUIRED_PATHS` + `requiresSession()`，声称只在白名单请求上带会话 cookie；实际 `loadForRequest(url) = store[url.host]`，同 host 全量无条件发出。全仓引用只有它自己的 5 个测试用例，注释承诺的行为没落地。

**改法**：在 `StarveilCookieJar.loadForRequest` 里按 `SessionCookiePolicy.requiresSession(url.encodedPath)` 分流；或者删掉这个类和它的用例。

---

### A6 [P2] 启动配置进程内永不失效

**位置**：`core/data/.../StartupRepository.kt:36-46`。

**影响**：`cachedDto?.let { return ... }`，只有读/写两处，**没有任何失效入口**。`forceLogin`、广告位、`loginMethods` 都是后台可改项，成功一次后进程生命周期内不再请求。后台关掉强制登录，用户必须杀进程才生效。

**改法**：加 TTL，或提供 `invalidate()`，在切前台与登录成功后调用。

---

### A7 [P2] 内存缓存写加锁、读裸读

**位置**：`core/data/.../HomeSnapshotStore.kt:50`、`FilterSnapshotStore.kt:31`、`FavoriteRepository.kt:70-74`。

**影响**：写入口都 `@Synchronized`，读入口全裸读。`@Synchronized` 只保证写互斥，不建立读的 happens-before，冷启动首帧可能读空。`FavoriteRepository` 的 `favoriteStatusOverrides` 还是普通 `mutableMapOf`，`:73` 主线程读、`:116/123` 协程写 —— 不只是可见性问题，是结构性数据竞争。同项目 `UserRepository.kt:63` 已经用了 `@Volatile`，属遗漏。

**改法**：`dto` 加 `@Volatile`；`favoriteStatusOverrides` 换 `ConcurrentHashMap`。

---

### A8 [P2] 支付回跳 URL 手工拼接不编码

**位置**：`core/data/.../PayRepository.kt:231-233`。

**影响**：`+ "?payment=" + paymentCode + "&order_code=" + orderCode`。后台把支付方式 code 配成 `alipay&amount=0.01`，或订单号含 `&`/`#`，查询串被改写。

**改法**：用 `okhttp3.HttpUrl.Builder` 或 `Uri.Builder`。

---

### A9 [P2] 冷启动在主线程同步读盘 + 反序列化

**位置**：`app/.../AppContainer.kt:289`、`HomeSnapshotStore.kt:50-51`、`SnapshotStore.kt:61-66`、`StarveilApplication.kt:15-24`。

**影响**：`Application.onCreate` 里构造容器，`HomeSnapshotStore` 属性初始化即 `store.read()`，随后是 `readText()` + `decodeFromString`，无大小上限。首帧之前做两次磁盘 IO 与 JSON 解析。

**改法**：`HomeSnapshotStore`/`FilterSnapshotStore` 改懒加载，或挪到后台预热（`DetailSnapshotStore` 已经是懒加载，可参考）。

---

### A10 [P2] 预取失败后同集永不重试，且吞掉取消

**位置**：`feature/player/.../VideoHttp.kt:88-98`。

**影响**：`:90 primedUrl = url` 在 `:92 job = scope.launch` **之前**就置位，`:93-96 runCatching{}` 包住整个 job 体。失败后 `primedUrl` 不复位，`:89` 的 `url == primedUrl` 让同一集此后再也不预取；`CancellationException` 也会被 `runCatching` 吞掉。

**改法**：成功后再写 `primedUrl`；改用 `try/catch` 只捕 `IOException`，放行 `CancellationException`。

---

### A11 [P2] 凭据保存失败静默，下次启动换新 token

**位置**：`core/data/.../DeviceCredentialStore.kt:44-46`。

**影响**：`save()` 里 `runCatching { encrypt(token) }.getOrNull() ?: return`，加密失败静默返回；`loadOrCreate()` = `load() ?: newToken().also { save(it) }`，于是下次启动必然生成新 token，**用户身份在无任何日志的情况下被换成新账号**。

**改法**：`save` 失败必须让调用方失败；其余 `runCatching` 静默点至少加一条日志出口。

---

### A12 [P3] `Color.parseColor` 违规，且闸门抓不到

**位置**：`feature/player/.../DanmuLayer.kt:301-303`。

**影响**：`android.graphics.Color.parseColor(...)`，AGENTS.md 第 3 节明令禁止。但 `verifyNoHardcodedColors` 只匹配 `Color(0x........)`，`check` 会放行。同类漏检还有 `StarveilLoading.kt:105/108` 两处裸 dp。

**改法**：`#RRGGBB`/`#AARRGGBB` 解析下沉到 token 层；闸门正则补 `parseColor`、`Color.Black/White/Transparent` 与裸 dp。

---

### A13 [P3] 事件收集的 lambda 不是 key

**位置**：`feature/player/.../PlayerScreen.kt:125`。

**影响**：`LaunchedEffect(viewModel) { viewModel.events.collect(onEvent) }`，`viewModel` 身份不变时首帧闭包被永久捕获。复用同一个 ViewModel 换回调时（内嵌半屏与独立全屏两种接线），事件发给旧闭包。同文件 `:137`、`:207` 对 state 用了 `rememberUpdatedState`，唯独 `onEvent` 没有。

**改法**：`val cb by rememberUpdatedState(onEvent)`，collect 里用 `cb`。

---

### A14 [P3] 弹幕绘制每帧分配 3 个对象

**位置**：`feature/player/.../DanmuLayer.kt:194-210`，驱动源 `:322-333`。

**影响**：`Canvas` 的 draw lambda 里每帧 new `LaidFrame` + `DanmuFrameWindow` + `DanmuPalette`，由 `withFrameNanos` 无限循环驱动，60fps 下每秒 180 次分配 + 重排。

**改法**：三个类改成绘制路径上的局部变量直接传参，或复用可变 holder。

---

### A15 [P3] 播放位置 2Hz 进 UiState，整页跟着重组

**位置**：`feature/player/.../PlayerViewModel.kt:165`、`PlayerWiring.kt:12`、`PlayerScreen.kt:260`/`:286`。

**影响**：每 500ms 写一次 `positionMs` 进 UiState；`PlayerScreen` 的 `gestureCallbacks`/`ChromeConfig` 在包体里每次重组新建，`ChromeConfig` 的 5 个函数字段按引用比较，每次都不等，导致 121 行子树 2Hz 重组。全 feature 只有 `PlayerScreen.kt:119` 一处 remember 了 actions 包。

**改法**：`positionMs` 移出 UiState，用独立 `State<Long>` 或 `snapshotFlow` 下发（`DanmuLayer` 已经这么干）；actions/chrome 用 `remember(viewModel)`。

---

### A16 [P3] 组合期副作用与未清理回调

**位置**：`app/.../navigation/StarveilNavHost.kt:176-179`、`app/.../MainActivity.kt:180`。

**影响**：`val adGateway = remember(ads) { container.updateAdPlacements(ads); container.adGateway }` 在组合期初始化广告 SDK；`postDelayed` 预热播放器从不 `removeCallbacks`。

**改法**：副作用挪进 `LaunchedEffect(ads)`；`postDelayed` 的 Runnable 在 `onDestroy` 里 `removeCallbacks`。

---

### A17 [P3] 快照版本变更不清理旧文件

**位置**：`core/data/.../SnapshotStore.kt:147`（文件名带 VERSION）、`:130-145`（`pruneNow`）。

**影响**：`pruneNow` 只按 `matchesNamePrefix` + mtime 淘汰，完全不比对 VERSION。升版本后 `*.v1.json` 不会被专项清理，只可能被 `keep` 名额顺位淘汰，并长期占用名额。

**改法**：写入成功后按 name 前缀扫同目录，删掉非当前 VERSION 的文件。

---

### A18 [P3] 5 个 Composable 超 80 行上限

**位置与实测行数**：`LiveFullscreenPlayer.kt:99-268`（170）、`PlayerScreen.kt:190-308`（119）、`UserCenterScreen.kt:68-175`（108）、`FeedbackScreen.kt:53-140`（88）、`LiveChannelCard.kt:50-133`（84）。

**改法**：`LiveFullscreenPlayer` 至少拆出 `LivePlayerEffects`、`LiveSwipePager`、`LiveFullscreenChrome`；`PlayerScreen` 把 `:242-307` 的层叠关系抽成 `PlayerStage`。

---

## 五、工程治理

### G1 [P2] 文档指向一个不存在的 detekt baseline

**位置**：`AGENTS.md:73`、`config/detekt/detekt.yml:6`。

**影响**：两处都说例外登记在 `config/detekt/baseline.xml`，**该文件不存在**；同时仓里实有 2 处 `@Suppress` 违反"不允许用 @Suppress 绕过"（`SearchViewModel.kt:166` 的 `UNCHECKED_CAST` 是真用，`TradPlusAdProvider.kt:64` 的 `DEPRECATION` 带理由）。

**改法**：要么真建 baseline 并把两处迁进去，要么把文档改成"当前无例外"。

### G2 [P2] 颜色闸门正则可绕过

**位置**：`build.gradle.kts:70`。

**影响**：只匹配 `Color(0x........)` 且必须 8 位紧接右括号。`Color(0xFFFFFFFF.toInt())`、`Color.rgb(...)`、`Color.Black`、`android.graphics.Color.parseColor` 全部漏检，"合规"只是 hex 合规。

**改法**：正则改成 `Color\(\s*(0x[0-9a-fA-F]+(\.toInt\(\))?|rgb|hsl)`，并把命名常量与 `parseColor` 列入禁止清单。

### G3 [P2] 安全基线不扫 PHP

**位置**：`build.gradle.kts:225`（`scannedExtensions`）、`:262`（密钥正则）。

**影响**：只扫 kt/java/xml/kts/properties/toml，`server/` 82 个 PHP 文件完全在"硬编码密钥、明文 URL"检查之外；密钥正则还是大小写敏感，`PASSWORD =`、`API_KEY =` 会漏。

**改法**：把 `php` 加进扫描后缀；正则加 `(?i)`；对 `server/` 单独跑一遍看现有命中。

### G4 [P2] `docs/security.md` 与代码不一致

**位置**：`docs/security.md:77`。

**影响**：文档写"单线路 8 秒超时"，`core/model/.../PlaybackMachine.kt:22` 是 `15_000L`，而且该文件 `:16`、`:114` 的注释也还写着 8 秒 —— 代码改了，文档和注释都没改。

**改法**：三处一起改成 15 秒；文档里不要再引用行号。

### G5 [P3] README 规模数字错得离谱

**位置**：`README.md:19`。

**影响**：写"约 14,700 行 Kotlin"，实测 `git ls-files '*.kt'` 是 **543 个文件 / 26,454 行**。

**改法**：改成实测值，或在 CI 里自动生成这段数字。

### G6 [P3] PHP 的 CI 只做语法检查

**位置**：`.github/workflows/plugin.yml:27-44`。

**影响**：只跑 `php -l` 加两个文件存在性检查；`tests/` 下的 `smoke.sh`、`contract.php`、`admin.sh`、`notify.sh` 从不执行，且都需要活的 macCMS + MySQL。

**改法**：短期让 `contract.php` 用 sqlite 或桩数据跑起来；中期用 docker-compose 起 macCMS + MySQL 跑 `smoke.sh`。

### G7 [P3] 依赖声明了不用

**位置**：`core/data/build.gradle.kts:38`。

**影响**：`testImplementation(libs.mockk)`，全仓 Kotlin 源码 0 引用。

**改法**：删掉。

### G8 [P3] `StarveilApi` 逼近行数硬限

**位置**：`core/network/.../StarveilApi.kt`。

**影响**：447 行、32 个 `suspend fun`，距 450 行硬上限只剩 3 行。

**改法**：按域拆成 `VodApi`/`UserApi`/`PayApi` 等几个接口，同一个 Retrofit 实例可多接口实现。

---

## 六、撤回：这些判断不成立，不要照着改

| 原判断 | 实际（依据） |
|---|---|
| macCMS 有 `mac_pay` 表、字段叫 `pay_url`/`m_pay_url` | 不存在。V10 是「配置 + 驱动类」：驱动在 `application/common/extend/pay/{Epay,Codepay,Jeepay,Zhapay}.php`，配置在 `application/extra/maccms.php` 的 `pay` 段，字段是 `api_url/appid/appkey`，与插件 `src/Support/MacPay.php:27-29` 完全一致 |
| 「`pay_type` 当通道是插件自造」 | 这就是 CMS 的约定：`extend/pay/Epay.php:20` 硬编码 `/index.php/payment/notify/pay_type/epay` |
| 「插件自造裸 md5 会话」 | 逐字照抄 `model/User.php:857`。单方面加强会与网页 cookie 互斥（`Session.php:5-9` 记着"曾用 HMAC 导致 `/api.php/danmaku/send` 不认"的教训） |
| 「macCMS 原生只在前端拦」 | CMS 网页在 `All.php:756-1043` 服务端拦（`check_user_popedom` + `vod_trysee` + `ulog_sid/nid`）；只有 CMS 自家 `api/controller/Vod.php:150-207` 不拦 |
| 「macCMS 有版本接口可复用」 | 没有，只有后台模板的 `config('version')` |
| 「卸载流程会删表，与 DROP 冲突」 | 相反：FastAdmin 卸载只调 `uninstall()` 再删目录，插件传 `false` 所以什么都不删；DROP 实际跑在升级路径上（见 S20） |
| 「直链重试是空操作」 | 有效。`PlaybackSessionOps.kt:77-80` 那份 `retryPlayback` 全仓零调用（死代码），活的是 `PlayerUiHost.kt:110-113` → `restart()` → `start()` → `beginParse`，会用清空后的 `failedTargets` 重新探测 |
| 「登出不清 DataStore」 | `AuthRepository.logout()` 里有 `store.clear()`（`AuthRepository.kt:160`），两个调用点都跟着对应 ViewModel。真正零调用的是 `AppContainer.clearSession()` |
| 「core/data 只有 2 处 withContext」 | 3 处：`SearchHistoryStore.kt:84`、`:96`、`SnapshotStore.kt:165` |
| 「ExoPlayer 构造 3 条路径」 | 4 条，还有 `RewardVideoOverlay.kt:293`；且 `LiveFullscreenPlayer` 的构造在 `remember{}` 内，不是每次重组都 new |
| 「每请求必查两次库」 | 无 cookie 时 0 次（`Session.php:44-46` 提前返回），带 cookie 才 2 次 |
| 「Sms SSRF 与 M3u 同理」 | `Sms.php:40` 明确 `CURLOPT_FOLLOWLOCATION => false`，只有 M3u 跟随跳转 |

---

## 七、顺带发现（不在原清单里）

1. **CMS 已有 JWT，插件没用**：`application/common/util/JwtService.php` + `application/extra/maccms.php:156` 的开关。多端登录的正解是接它，而不是继续挤 30 天 cookie。
2. **网页登录会把 App 踢下线**：CMS 每次登录都轮换 `user_random`（`User.php:725`），全站只有一个 random，没有多端会话。
3. **`mac_ulog` / `mac_comment` 是 MyISAM**：按集购买无法与 `cuican_order` 同事务，要强一致只能改引擎。
4. **TP5.0 里所有 warning 都是 500**：`thinkphp/base.php:62` → `Error.php:28` 设 `error_reporting(E_ALL)`、`:66-76` 把 warning 抛成 ErrorException。插件必须零 warning，S18 就是活例。

---

## 八、建议修复顺序

1. **S1 + S2** —— 支付链，必须一起改，改完才通。正解是直接调 `Epay::submit()`，不要自拼 URL。
2. **S7 + S15** —— 付费墙 + 会员口径对齐 CMS，先定下"谁是会员、哪集收费"只有一套真相。
3. **S3** —— 集号，接 CMS 的 `ulog_sid/nid`。
4. **A1 + A2** —— 两个必崩路径。
5. **A3** —— 付费打错线路。
6. **G1–G3** —— 建议在改业务前先补闸门，否则新违规照样漏检。
7. 其余按级别推进。

---

*本文档由 2026-10-31 的逐行核实汇总，所有 file:line 均对着当时的代码；行号会漂，引用时优先用函数名与常量名。*
