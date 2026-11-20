package mysql

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 交易域数据访问：订单、支付渠道、卡密、提现。

// OrderRow 是订单（后台与客户端共用）。
//
// PlanID / Days 是下单时的套餐快照（迁移 0050）：结算按 Days 发权益，
// 不再由 plan 字符串或当前套餐价反推。0/0 表示改版前的老订单。
type OrderRow struct {
	ID        int64   `json:"id"`
	OrderNo   string  `json:"order_no"`
	AccountID int64   `json:"account_id"`
	Amount    float64 `json:"amount"`
	// PriceCents 是这笔单的金额（分）：建单时由服务层填，读出时来自 amount_cents。
	// 不出 JSON——客户端看到的金额仍是 amount 那个两位小数字符串。
	PriceCents int64  `json:"-"`
	Payment    string `json:"payment"`
	Status     string `json:"status"`
	Plan       string `json:"plan"`
	PlanID     int    `json:"plan_id"`
	Days       int    `json:"days"`
	GroupID    int    `json:"group_id"`
	CreatedAt  string `json:"created_at"`
}

// CreateOrder 建单；order_no 由服务层生成，唯一键兜住并发重复。
//
// plan_id / days 必须与金额一起落库：结算发生在下单之后，那时套餐可能已经改价、
// 下架甚至被删，只有订单上的快照能说明"这笔钱买的是什么"。
//
// 金额只做「分 → 元」一个方向：amount_cents 是整数分的唯一真相，amount 由它反算
// 出来给客户端与后台看。反过来（元 → 分，原来是 int64(o.Amount*100+0.5)）两头都不稳：
// 29.90 这种价格先过一遍 float64 再四舍五入，同一笔钱可能和套餐价差一分；
// 而回调比对金额用的是整数分——差一分就是"金额不符、拒绝结算"。
func (r *AccountRepo) CreateOrder(ctx context.Context, o OrderRow) (int64, error) {
	cents := o.PriceCents
	if cents <= 0 {
		// 0 元单进不了结算（回调金额必然比对失败），建出来只会是一条脏数据。
		return 0, fmt.Errorf("mysql: 订单金额必须大于 0，实际 %d 分", cents)
	}
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO `+"`order`"+`
 (order_no, account_id, amount, amount_cents, payment, status, plan, plan_id, days, group_id)
 VALUES (?,?,?,?,?,?,?,?,?,?)`,
		o.OrderNo, o.AccountID, centsToYuan(cents), cents, o.Payment, "pending",
		o.Plan, o.PlanID, o.Days, o.GroupID)
	if err != nil {
		return 0, fmt.Errorf("mysql: 建单失败: %w", err)
	}
	return res.LastInsertId()
}

// centsToYuan 把整数分换成 DECIMAL(10,2) 列需要的元值。
//
// 除 100 在 10^15 以内是精确的（分是 10^-2，float64 表示这些值没有误差），
// 且只在写入时做这一次：读回来一直用的是 amount_cents，不参与任何金额判断。
func centsToYuan(cents int64) float64 { return float64(cents) / 100 }

// ListOrders 返回账号的订单（分页）。
func (r *AccountRepo) ListOrders(ctx context.Context, accountID int64, page, limit int) ([]OrderRow, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM `order` WHERE account_id = ?", accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计订单失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, order_no, account_id, amount, amount_cents, "+
		"payment, status, plan, plan_id, days, group_id, created_at FROM `order` WHERE account_id = ? "+
		"ORDER BY id DESC LIMIT ? OFFSET ?",
		accountID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OrderRow, 0, limit)
	for rows.Next() {
		var o OrderRow
		var created time.Time
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.AccountID, &o.Amount, &o.PriceCents, &o.Payment,
			&o.Status, &o.Plan, &o.PlanID, &o.Days, &o.GroupID, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描订单失败: %w", err)
		}
		o.CreatedAt = created.Format(time.DateTime)
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// OrderByNo 按单号取订单（回调与详情用）。
func (r *AccountRepo) OrderByNo(ctx context.Context, orderNo string, accountID int64) (OrderRow, error) {
	var o OrderRow
	var created time.Time
	err := r.db.db.QueryRowContext(ctx, "SELECT id, order_no, account_id, amount, amount_cents, "+
		"payment, status, plan, plan_id, days, group_id, created_at FROM `order`"+
		" WHERE order_no = ? AND account_id = ?",
		orderNo, accountID).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.Amount, &o.PriceCents, &o.Payment,
		&o.Status, &o.Plan, &o.PlanID, &o.Days, &o.GroupID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return OrderRow{}, ErrNotFound
	}
	if err != nil {
		return OrderRow{}, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	o.CreatedAt = created.Format(time.DateTime)
	return o, nil
}

// PayChannels 返回启用的支付渠道。
//
//nolint:dupl // 与首页仓库的同名方法同形，合并会让依赖方向变乱
func (r *AccountRepo) PayChannels(ctx context.Context) ([]map[string]string, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT code, name, icon FROM pay_channel WHERE status = 'published' ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询支付渠道失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]map[string]string, 0, 4)
	for rows.Next() {
		var code, name, icon string
		if err := rows.Scan(&code, &name, &icon); err != nil {
			return nil, fmt.Errorf("mysql: 扫描支付渠道失败: %w", err)
		}
		out = append(out, map[string]string{"code": code, "name": name, "icon": icon})
	}
	return out, rows.Err()
}

// RedeemCard 核销卡密：事务内锁定卡、标记已用、发权益（会员卡还会写一条订单）。
//
// 返回 (卡类型, 面值/天数, 新到期时间)。
func (r *AccountRepo) RedeemCard(ctx context.Context, accountID int64, cardNo, cardPwd string, now time.Time) (string, int, time.Time, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	id, kind, value, points, err := lockCard(ctx, tx, cardNo, cardPwd)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	if kind == "points" {
		if err := redeemPointsCard(ctx, tx, accountID, id, cardNo, points, now); err != nil {
			return "", 0, time.Time{}, err
		}
		return kind, points, time.Time{}, nil
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE card SET status='used', used_by=?, used_at=? WHERE id=?", accountID, now, id); err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 标记卡密失败: %w", err)
	}
	expires, err := redeemVipCardTx(ctx, tx, accountID, value, now)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 提交卡密核销失败: %w", err)
	}
	return kind, value, expires, nil
}

// insertCardOrderSQL 落一条卡密来源的订单。
//
// amount / amount_cents 都是 0：卡密不是现金单，它是一张早就卖出过的凭证，
// 记上金额会让日对账把它当成"平台少给了钱"。
// status 直接落 paid、granted_at 与发放区间同一条语句写进去：这张单在同一事务里
// 立刻发完权益，不经历 pending → 回调结算那一段，也不该再被 SettleUngranted 扫到。
const insertCardOrderSQL = "INSERT INTO `order`" +
	" (order_no, account_id, amount, amount_cents, payment, status, plan, plan_id, days, group_id," +
	" paid_at, notified_at, granted_at, grant_from, grant_to)" +
	" VALUES (?,?,0,0,'card','paid','',0,?,?,?,?,?,?,?)"

// newCardOrderNo 生成卡密订单的单号：SF + 秒级时间戳 + 6 位十六进制。
//
// 为什么不用 service.NewOrderNo：service 依赖 repo，repo 不能反向 import 它。
// 而卡密订单必须与"发权益"在同一个事务里写，单号只能在这一层生成。
// 两份实现的一致性由 TestCardOrderNoFormat 钉住（格式漂移会让后台按单号搜索引擎失效）。
func newCardOrderNo(now time.Time) string {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("SF%d000000", now.Unix())
	}
	return fmt.Sprintf("SF%d%s", now.Unix(), strings.ToUpper(hex.EncodeToString(buf)))
}

// redeemVipCardTx 给会员卡发权益：先发会员（拿到发放区间），再落一条 paid 订单。
//
// 旧实现只改 account.expires_at（extendAccount），卡密发的会员在订单表里完全查不到：
// 退款追溯不到，日对账也看不出"这个人的会员是哪来的"。现在一律留订单，
// payment='card' 就是来源，days 是卡面天数，plan_id=0（card 表上没有 plan_id）。
//
// 组仍按 setting.vip_group_id 解析，且不动已有组（Membership.KeepGroup）：
// card 表只有 vip/points 两种类型，没有"这张卡对应哪档套餐"的信息，
// 硬造一个套餐 id 会把"卡 → 权益"绑在错误的数据上。这是过渡口径——
// 等 card 表补上 plan_id，这里改成按套餐取组即可，订单形状不用再动。
func redeemVipCardTx(
	ctx context.Context, tx *sql.Tx, accountID int64, days int, now time.Time,
) (time.Time, error) {
	if days <= 0 {
		// 脏数据（运营把天数配成 0）：不发权益也不落单，整笔回滚。
		// 不映射成"卡密无效"——这不是用户输错，回 500 才会有人去改数据。
		return time.Time{}, fmt.Errorf("mysql: 会员卡的天数配置为 %d，无法发放", days)
	}
	groupID, err := vipGroupID(ctx, tx)
	if err != nil {
		return time.Time{}, err
	}
	from, to, err := grantWindowTx(ctx, tx, Membership{
		AccountID: accountID, GroupID: groupID, Days: days, KeepGroup: true,
	}, now)
	if err != nil {
		return time.Time{}, err
	}
	if _, err := tx.ExecContext(ctx, insertCardOrderSQL,
		newCardOrderNo(now), accountID, days, groupID, now, now, now, from, to); err != nil {
		return time.Time{}, fmt.Errorf("mysql: 落卡密订单失败: %w", err)
	}
	return to, nil
}

// 卡密核销的哨兵错误：service 用 errors.Is 判定，改文案不会再让错误静默变成 500。
var (
	// ErrCardNotFound 卡密不存在。
	ErrCardNotFound = errors.New("mysql: 卡密不存在")
	// ErrCardUsed 卡密已被使用。
	ErrCardUsed = errors.New("mysql: 卡密已被使用")
	// ErrCardPasswordWrong 卡密口令错误。
	ErrCardPasswordWrong = errors.New("mysql: 卡密口令错误")
	// ErrCardStopped 卡密已停售。
	ErrCardStopped = errors.New("mysql: 卡密已停售")
)

// ErrRateMissing 表示兑换比例没配或配错。
//
// 金额卡的面值要按这个比例折成积分，猜一个默认值就是给用户多发或少发积分，
// 而且账面上看不出来——涉及金额的一律报错，让上层中止。
var ErrRateMissing = errors.New("mysql: 兑换比例未配置")

// cardPoints 把金额卡的面值按「1 元 = 多少积分」折成本次要发的积分。
//
// 比例只认 setting.gold_per_yuan（与提现侧同源）：读不到或配错就报错，
// 不拿默认值兜底——猜错比例等于悄悄多发或少发积分，账面上还看不出来。
func cardPoints(ctx context.Context, tx *sql.Tx, money float64) (int, error) {
	var raw string
	err := tx.QueryRowContext(ctx,
		"SELECT value FROM setting WHERE key_name = 'gold_per_yuan'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrRateMissing
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取兑换比例失败: %w", err)
	}
	rate, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil || rate <= 0 {
		return 0, fmt.Errorf("mysql: 兑换比例 %q 非法: %w", raw, ErrRateMissing)
	}
	return int(money * float64(rate)), nil
}

// lockCard 锁住卡密行并校验状态与口令。
//
// 口令目前是**明文存储**（card.card_pwd 存的就是口令本身），本轮只把比较改成恒定
// 时间，挡的是"按耗时逐位试"；它挡不住库被读走之后拿着明文直接核销。
// 根治要把 card_pwd 换成 pwd_hash（bcrypt/argon2）：GenerateCards 发卡时只落 hash，
// 明文只在生成的那一刻回给运营去打印。本轮没做，因为它是独立的一次改造——
// 发卡、导出（后台要把明文打给运营）、核销、以及所有历史卡密的数据迁移必须一起动，
// 只改一半的结果是"新卡能核销、老卡全失效"。这里先把恒定时间比较锁住，
// 等 card 表加 pwd_hash 时只需替换这一段与发卡侧。
func lockCard(ctx context.Context, tx *sql.Tx, cardNo, cardPwd string) (int64, string, int, int, error) {
	var (
		id       int64
		kind     string
		value    int
		money    float64
		points   int
		status   string
		sale     int
		storedPw string
	)
	err := tx.QueryRowContext(ctx, "SELECT id, card_type, card_value, card_money, card_points, "+
		"status, sale_status, card_pwd FROM card WHERE card_no = ? FOR UPDATE", cardNo).
		Scan(&id, &kind, &value, &money, &points, &status, &sale, &storedPw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", 0, 0, ErrCardNotFound
	}
	if err != nil {
		return 0, "", 0, 0, fmt.Errorf("mysql: 查询卡密失败: %w", err)
	}
	if status != "unused" {
		return 0, "", 0, 0, ErrCardUsed
	}
	// 单码卡（card_pwd 为空）：卡号即凭据，忽略附加密码。
	// 历史两段卡（card_pwd 非空）仍要求密码，避免把旧卡降级成单码。
	if storedPw != "" {
		if cardPwd == "" || !cardPasswordMatches(storedPw, cardPwd) {
			return 0, "", 0, 0, ErrCardPasswordWrong
		}
	}
	if sale == 0 {
		return 0, "", 0, 0, ErrCardStopped
	}
	// 金额卡按「元 → 积分」折算，点数卡直接用卡面积分，会员卡按天数。
	if money > 0 {
		extra, extraErr := cardPoints(ctx, tx, money)
		if extraErr != nil {
			return 0, "", 0, 0, extraErr
		}
		points, kind = points+extra, "points"
	}
	return id, kind, value, points, nil
}

// cardPasswordMatches 用恒定时间比较卡密口令。
//
// 普通的 != 在第一个不同的字节就返回，攻击者能按耗时逐位猜出正确口令（卡号印在
// 卡上，口令空间不大，慢速试错完全可行）。先比长度不算泄露：ConstantTimeCompare
// 对不等长输入直接返回 0，而口令长度由生成规则固定，提前返回省掉一次无意义的比较。
func cardPasswordMatches(stored, given string) bool {
	if len(stored) != len(given) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(given)) == 1
}

// vipGroupID 读 setting.vip_group_id——「买了会员之后进哪个组」。
//
// 原来这条 SQL 里写的是字面量 1：运营在后台改 vip_group_id 不生效，
// 换一个组 id 不是 1 的环境就会把付费用户塞进错误的组
// （组决定日/周/月赠送与积分倍率，错了等于发错权益）。
//
// 读不到或值非法时**直接返回错误**，不用默认值兜底：这段跑在核销卡密的事务里，
// 静默兜底的结果是"钱收了、权益发错组"，比核销失败贵得多。
func vipGroupID(ctx context.Context, tx *sql.Tx) (int, error) {
	var raw string
	err := tx.QueryRowContext(ctx,
		"SELECT value FROM setting WHERE key_name = 'vip_group_id'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("mysql: 缺少配置 vip_group_id，无法确定会员组（先在后台设置里补上）")
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取配置 vip_group_id 失败: %w", err)
	}
	groupID, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil || groupID <= 0 {
		return 0, fmt.Errorf("mysql: 配置 vip_group_id 非法（%q），无法确定会员组", raw)
	}
	return groupID, nil
}

// CreateWithdraw 提交提现申请（扣积分在同事务内完成）。
//
// 先插 withdraw 拿 id 再扣分：流水 ref 写 withdraw.id，退款与对账才能按单查；
// 扣分走 addPointsTx 的余额守卫，余额不足时整个事务回滚（申请单一并撤销）。
func (r *AccountRepo) CreateWithdraw(ctx context.Context, w WithdrawRow) (int64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `INSERT INTO withdraw
 (account_id, amount, points, method, account_info, realname, qrcode, status) VALUES (?,?,?,?,?,?,?, 'pending')`,
		w.AccountID, w.Amount, w.Points, w.Method, w.AccountInfo, w.Realname, w.Qrcode)
	if err != nil {
		return 0, fmt.Errorf("mysql: 提交提现失败: %w", err)
	}
	id, _ := res.LastInsertId()
	if _, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: w.AccountID, delta: -w.Points, reason: "withdraw", ref: fmt.Sprintf("%d", id),
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交提现事务失败: %w", err)
	}
	return id, nil
}

// WithdrawRow 是提现记录。
type WithdrawRow struct {
	ID          int64   `json:"id"`
	AccountID   int64   `json:"account_id"`
	Amount      float64 `json:"amount"`
	Points      float64 `json:"-"`
	Method      string  `json:"method"`
	AccountInfo string  `json:"account_info"`
	Realname    string  `json:"realname"`
	Qrcode      string  `json:"qrcode"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"created_at"`
}

// ListWithdraws 返回账号的提现记录。
func (r *AccountRepo) ListWithdraws(ctx context.Context, accountID int64, limit int) ([]WithdrawRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, account_id, amount, method, account_info,
 realname, qrcode, status, created_at FROM withdraw WHERE account_id = ? ORDER BY id DESC LIMIT ?`,
		accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询提现失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]WithdrawRow, 0, limit)
	for rows.Next() {
		var w WithdrawRow
		var created time.Time
		if err := rows.Scan(&w.ID, &w.AccountID, &w.Amount, &w.Method, &w.AccountInfo,
			&w.Realname, &w.Qrcode, &w.Status, &created); err != nil {
			return nil, fmt.Errorf("mysql: 扫描提现失败: %w", err)
		}
		w.CreatedAt = created.Format(time.DateTime)
		out = append(out, w)
	}
	return out, rows.Err()
}

// redeemPointsCard 核销积分卡：加积分 + 标记卡密已用，同一事务。
func redeemPointsCard(
	ctx context.Context, tx *sql.Tx, accountID, cardID int64, cardNo string, points int, now time.Time,
) error {
	if _, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: float64(points), reason: "card", ref: cardNo,
	}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE card SET status='used', used_by=?, used_at=? WHERE id=?", accountID, now, cardID); err != nil {
		return fmt.Errorf("mysql: 标记卡密失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交卡密核销失败: %w", err)
	}
	return nil
}
