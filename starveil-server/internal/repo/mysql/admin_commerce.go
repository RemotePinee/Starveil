package mysql

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// 后台交易类：卡密生成/导出、支付渠道维护。

// CardRow 是后台卡密行。
type CardRow struct {
	ID      int64   `json:"id"`
	CardNo  string  `json:"card_no"`
	CardPwd string  `json:"card_pwd"`
	Type    string  `json:"card_type"`
	Value   int     `json:"card_value"`
	Money   float64 `json:"card_money"`
	Points  int     `json:"card_points"`
	Status  string  `json:"status"`
	Sale    int     `json:"sale_status"`
	UsedBy  int64   `json:"used_by"`
	AddTime string  `json:"created_at"`
}

// AdminListCards 分页查卡密。
//
//nolint:dupl // 与其它列表 scan 同形，见 admin_catalog.go 说明
func (r *AdminOpsRepo) AdminListCards(ctx context.Context, status string, limit int) ([]CardRow, error) {
	args := make([]any, 0, 2)
	where := "1=1"
	if status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, card_no, card_pwd, card_type, card_value,
 card_money, card_points, status, sale_status, used_by, created_at
FROM card WHERE `+where+" ORDER BY id DESC LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询卡密失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CardRow, 0, limit)
	for rows.Next() {
		var c CardRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.CardNo, &c.CardPwd, &c.Type, &c.Value, &c.Money,
			&c.Points, &c.Status, &c.Sale, &c.UsedBy, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描卡密失败: %w", err)
		}
		c.AddTime = at.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminGenerateCards 批量生成卡密，返回生成条数。
func (r *AdminOpsRepo) AdminGenerateCards(ctx context.Context, count int, kind string, money float64, points, days int) (int, error) {
	if count <= 0 || count > 500 {
		count = 10
	}
	made := 0
	for i := 0; i < count; i++ {
		value := points
		if kind == "vip" {
			value = days
		}
		inserted := false
		// 单码模型：卡密即 card_no，card_pwd 留空。碰撞概率极低（80 bit），
		// 但仍给三次重试；`INSERT IGNORE` 命中唯一键时 RowsAffected=0。
		for attempt := 0; attempt < 3 && !inserted; attempt++ {
			code, err := randomCardCode()
			if err != nil {
				return made, err
			}
			res, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO card
 (card_no, card_pwd, card_type, card_value, card_money, card_points, status, sale_status)
 VALUES (?,'',?,?,?,?, 'unused', 1)`, code, kind, value, money, points)
			if err != nil {
				return made, fmt.Errorf("mysql: 生成卡密失败: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 1 {
				made++
				inserted = true
			}
		}
		if !inserted {
			return made, fmt.Errorf("mysql: 卡密生成连续碰撞，本次已生成 %d 张", made)
		}
	}
	return made, nil
}

// AdminSetCardStatus 停用/启用卡密。
func (r *AdminOpsRepo) AdminSetCardStatus(ctx context.Context, id int64, sale int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE card SET sale_status = ? WHERE id = ?", sale, id); err != nil {
		return fmt.Errorf("mysql: 更新卡密状态失败: %w", err)
	}
	return nil
}

// AdminDeleteCard 删除未使用的卡密。
func (r *AdminOpsRepo) AdminDeleteCard(ctx context.Context, id int64) error {
	res, err := r.db.db.ExecContext(ctx,
		"DELETE FROM card WHERE id = ? AND status = 'unused'", id)
	if err != nil {
		return fmt.Errorf("mysql: 删除卡密失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("mysql: 只能删除未使用的卡密")
	}
	return nil
}

// AdminVoidCard 作废未使用的卡密。
//
// 作废用 status=disabled 而不是删除：卡号要留在库里可追溯，
// 兑换端只认 status='unused'，置成 disabled 之后这张卡自然打不开。
func (r *AdminOpsRepo) AdminVoidCard(ctx context.Context, id int64) error {
	res, err := r.db.db.ExecContext(ctx,
		"UPDATE card SET status = 'disabled' WHERE id = ? AND status = 'unused'", id)
	if err != nil {
		return fmt.Errorf("mysql: 作废卡密失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("mysql: 只能作废未使用的卡密")
	}
	return nil
}

// AdminSettings 读取全部配置键值（支付回调基地址就存在这里）。
//
// 挂在 AdminOpsRepo 上（交易域共用的那个仓库），不另开实现。
func (r *AdminOpsRepo) AdminSettings(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.db.QueryContext(ctx, "SELECT key_name, value FROM setting")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询配置失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]string, 8)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("mysql: 扫描配置失败: %w", err)
		}
		out[k] = v
	}
	return out, rows.Err()
}

// AdminSaveSettings 批量 upsert 配置项。
func (r *AdminOpsRepo) AdminSaveSettings(ctx context.Context, pairs map[string]string) error {
	if len(pairs) == 0 {
		return nil
	}
	keys := make([]any, 0, len(pairs)*2)
	holders := make([]string, 0, len(pairs))
	for k, v := range pairs {
		holders = append(holders, "(?,?)")
		keys = append(keys, k, v)
	}
	//nolint:gosec // 占位符数量来自 map 长度，值全部走参数
	sqlText := "INSERT INTO setting (key_name, value) VALUES " + strings.Join(holders, ",") +
		" ON DUPLICATE KEY UPDATE value=VALUES(value)"
	if _, err := r.db.db.ExecContext(ctx, sqlText, keys...); err != nil {
		return fmt.Errorf("mysql: 保存配置失败: %w", err)
	}
	return nil
}

// PayChannelRow 是后台支付渠道行（config.key 只回掩码）。
type PayChannelRow struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// Icon 是渠道图标 URL（图库 /uploads/... 或外链）；空表示客户端用内置图标。
	Icon     string           `json:"icon"`
	Provider string           `json:"provider"`
	Driver   string           `json:"driver"`
	Config   PayChannelConfig `json:"config"`
	// HasKey 表示库里已有密钥，前端据此提示"留空沿用"，避免把掩码存回去。
	HasKey bool   `json:"has_key"`
	Sort   int    `json:"sort"`
	Status string `json:"status"`
}

// PayChannelConfig 是 pay_channel.config 的固定结构。
//
// 苹果CMS 的易支付插件把网关参数放在渠道配置里，后台改完即生效；
// driver 与行上的 driver 同义，多存一份是为了单看 config 也自洽。
type PayChannelConfig struct {
	Driver string `json:"driver"`
	URL    string `json:"url"`
	PID    string `json:"pid"`
	Key    string `json:"key,omitempty"`
	Type   string `json:"type"`
}

// payDriverEpay 是当前唯一实现的支付驱动。
const payDriverEpay = "epay"

// PayKeyMask 是密钥的回显占位：列表只回它，保存时原样回传表示"不改密钥"。
const PayKeyMask = "******"

// AdminListPayChannels 返回支付渠道。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) AdminListPayChannels(ctx context.Context) ([]PayChannelRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, code, name, icon, provider, driver, config, sort, status
FROM pay_channel ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询支付渠道失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PayChannelRow, 0, 8)
	for rows.Next() {
		var p PayChannelRow
		var raw []byte
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Icon, &p.Provider, &p.Driver, &raw,
			&p.Sort, &p.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描支付渠道失败: %w", err)
		}
		p.Config = decodePayConfig(raw)
		if p.Config.Key != "" {
			p.Config.Key = PayKeyMask
			p.HasKey = true
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AdminSavePayChannel 新增或更新支付渠道。
func (r *AdminOpsRepo) AdminSavePayChannel(ctx context.Context, p PayChannelRow) (int, error) {
	code := strings.TrimSpace(p.Code)
	if code == "" {
		return 0, fmt.Errorf("mysql: 渠道标识不能为空")
	}
	driver := strings.TrimSpace(p.Driver)
	if driver == "" {
		driver = payDriverEpay
	}
	provider := strings.TrimSpace(p.Provider)
	if provider == "" {
		provider = driver
	}
	cfg, err := r.payConfigForSave(ctx, p.ID, p.Config)
	if err != nil {
		return 0, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return 0, fmt.Errorf("mysql: 序列化支付配置失败: %w", err)
	}
	icon := strings.TrimSpace(p.Icon)
	if p.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO pay_channel
 (code, name, icon, provider, driver, config, sort, status) VALUES (?,?,?,?,?,?,?,?)`,
			code, p.Name, icon, provider, driver, raw, p.Sort, p.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增支付渠道失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE pay_channel SET code=?, name=?, icon=?, provider=?,
 driver=?, config=?, sort=?, status=? WHERE id=?`,
		code, p.Name, icon, provider, driver, raw, p.Sort, p.Status, p.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新支付渠道失败: %w", err)
	}
	return p.ID, nil
}

// payConfigForSave 归一化配置，并在"没填密钥"时沿用库里已存的那一份。
//
// 列表只回 PayKeyMask，编辑页把它原样交回来；这里必须拦住，
// 否则保存一次就把真实密钥覆盖成掩码。
func (r *AdminOpsRepo) payConfigForSave(ctx context.Context, id int, cfg PayChannelConfig) (PayChannelConfig, error) {
	cfg.Driver = strings.TrimSpace(cfg.Driver)
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.PID = strings.TrimSpace(cfg.PID)
	cfg.Type = strings.TrimSpace(cfg.Type)
	cfg.Key = strings.TrimSpace(cfg.Key)
	if cfg.Driver == "" {
		cfg.Driver = payDriverEpay
	}
	if cfg.Type == "" {
		cfg.Type = "alipay"
	}
	if id == 0 || (cfg.Key != "" && cfg.Key != PayKeyMask) {
		return cfg, nil
	}
	var raw []byte
	err := r.db.db.QueryRowContext(ctx, "SELECT config FROM pay_channel WHERE id = ?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil // 更新时行可能刚被别处删掉，按"没有旧密钥"处理
	}
	if err != nil {
		return cfg, fmt.Errorf("mysql: 读取支付配置失败: %w", err)
	}
	cfg.Key = decodePayConfig(raw).Key
	return cfg, nil
}

// decodePayConfig 解析 config 列；解析不了就按空配置处理，
// 不阻断列表——后台重新保存一次即可修好坏数据。
func decodePayConfig(raw []byte) PayChannelConfig {
	var cfg PayChannelConfig
	if len(raw) == 0 {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return PayChannelConfig{}
	}
	return cfg
}

// AdminDeletePayChannel 删除支付渠道。
func (r *AdminOpsRepo) AdminDeletePayChannel(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM pay_channel WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除支付渠道失败: %w", err)
	}
	return nil
}

// cardCodeBytes = 10 字节 → Base32 16 字符，80 bit 熵。
//
// 单码模型要求卡密本身不可猜：数字 12 位只有 40 bit，太弱。
const cardCodeBytes = 10

// cardCodeEncoding 只用于卡密；无填充，长度固定 16。
var cardCodeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding) //nolint:gochecknoglobals // 只读编码器

// randomCardCode 生成单码卡密（大写 Base32，16 字符）。
func randomCardCode() (string, error) {
	raw := make([]byte, cardCodeBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("mysql: 生成卡密随机数失败: %w", err)
	}
	return cardCodeEncoding.EncodeToString(raw), nil
}
