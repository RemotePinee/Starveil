// Package ratelimit 实现面向客户端的滑动窗口频控与失败指数退避。
//
// 为什么单独成包：登录、注册、找回密码、发短信、发弹幕都要"按维度限次"，
// 而计数必须落库（进程重启归零等于每次发布都给攻击者重开一轮额度）。
// 策略与存储拆开：本包只回答"该不该拒、还要等多久"，SQL 全在 repo 层。
package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Scope 是频控场景。同一 scope 下不同 subject 各自独立计数，
// 跨 scope 不共享：登录失败不该把发短信的额度吃掉。
type Scope string

const (
	// ScopeLogin 口令登录。
	ScopeLogin Scope = "login"
	// ScopeRegister 注册。
	ScopeRegister Scope = "register"
	// ScopeFindPass 验证码找回密码（校验码 + IP 维度）。
	ScopeFindPass Scope = "findpass"
	// ScopeSmsSend 短信发送。
	ScopeSmsSend Scope = "sms_send"
	// ScopeDanmaku 弹幕发送。
	ScopeDanmaku Scope = "danmaku"
)

// globalSubject 是全局配额共用的固定键。
const globalSubject = "all"

// Key 是一组计数维度。
type Key struct {
	Scope   Scope
	Subject string
}

// IP 返回按来源 IP 的计数维度。
func IP(scope Scope, ip string) Key { return Key{Scope: scope, Subject: subjectOr("ip", ip)} }

// User 返回按账号名 / 用户名的计数维度。
func User(scope Scope, name string) Key { return Key{Scope: scope, Subject: subjectOr("user", name)} }

// Phone 返回按手机号的计数维度。
func Phone(scope Scope, phone string) Key {
	return Key{Scope: scope, Subject: subjectOr("phone", phone)}
}

// Global 返回全局配额维度（全站共用一行）。
func Global(scope Scope) Key { return Key{Scope: scope, Subject: globalSubject} }

// subjectOr 把空值折叠成固定占位：空 IP / 空用户名不能变成"谁都不受限"
// 的旁路——取不到就只能共用一个更紧的桶。
func subjectOr(kind, v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return kind + ":unknown"
	}
	return kind + ":" + v
}

// Stat 是窗口内的计数快照。
type Stat struct {
	// Total 是窗口内的全部记录数（配额型维度看它）。
	Total int
	// Failed 是窗口内的失败数（退避型维度看它）。
	Failed int
	// LastFailedAt 是窗口内最近一次失败的时间；没有失败时为零值。
	LastFailedAt time.Time
}

// Store 是计数落库契约：生产用 MySQL，单测用内存实现。
type Store interface {
	AttemptStat(ctx context.Context, key Key, since time.Time) (Stat, error)
	RecordAttempt(ctx context.Context, key Key, succeeded bool, at time.Time) error
	// ClearAttempts 清掉某维度的计数（登录成功后用它把正常用户放出来）。
	ClearAttempts(ctx context.Context, key Key) error
}

// Policy 描述一个维度的限次规则。
type Policy struct {
	// Limit 是窗口内允许的次数；<=0 表示该维度不限（配置里可以整条关掉）。
	Limit int
	// Window 是滑动窗口长度。
	Window time.Duration
	// Backoff 为真：只统计失败次数，并按失败次数指数退避（登录、验码）；
	// 为假：每次请求都计数（配额型：注册、发短信、发弹幕）。
	Backoff bool
	// Base 是刚到阈值时的等待时长；Max 是退避封顶，0 表示不封顶。
	Base time.Duration
	Max  time.Duration
}

// Rule 把维度与策略绑在一起。
type Rule struct {
	Key    Key
	Policy Policy
}

// Limiter 依策略判断请求是否放行。
type Limiter struct {
	store Store
	log   *slog.Logger
	now   func() time.Time
}

// New 构造限流器；logger 为 nil 时退回 slog.Default。
func New(store Store, logger *slog.Logger) *Limiter {
	if logger == nil {
		logger = slog.Default()
	}
	return &Limiter{store: store, log: logger, now: time.Now}
}

// WithClock 替换时钟（测试用）。
func (l *Limiter) WithClock(f func() time.Time) *Limiter {
	if l != nil && f != nil {
		l.now = f
	}
	return l
}

// Ready 报告限流器是否已接上存储；未接上时一律放行（见调用方的构造注释）。
func (l *Limiter) Ready() bool { return l != nil && l.store != nil }

// Allow 检查所有维度，被拦时返回还需等待的时长（0 表示放行）。
//
// 多维度取最长等待：IP 与账号任一被锁都该拒绝，提示按最久的那条算，
// 免得攻击者从"较短的那个维度"摸出剩余等待时间。
func (l *Limiter) Allow(ctx context.Context, rules ...Rule) (time.Duration, error) {
	if !l.Ready() {
		return 0, nil
	}
	now := l.now()
	var longest time.Duration
	for _, rule := range rules {
		d, err := l.blockedFor(ctx, rule, now)
		if err != nil {
			return 0, err
		}
		if d > longest {
			longest = d
		}
	}
	return longest, nil
}

// blockedFor 算单个维度还要等多久。
func (l *Limiter) blockedFor(ctx context.Context, rule Rule, now time.Time) (time.Duration, error) {
	p := rule.Policy
	if p.Limit <= 0 || p.Window <= 0 {
		return 0, nil
	}
	stat, err := l.store.AttemptStat(ctx, rule.Key, now.Add(-p.Window))
	if err != nil {
		return 0, fmt.Errorf("ratelimit: 读取计数失败: %w", err)
	}
	if !p.Backoff {
		if stat.Total < p.Limit {
			return 0, nil
		}
		// 配额型没有退避，只能等窗口滑过去；回满窗口是保守上界。
		return p.Window, nil
	}
	if stat.Failed < p.Limit {
		return 0, nil
	}
	until := stat.LastFailedAt.Add(backoff(stat.Failed, p))
	if now.Before(until) {
		return until.Sub(now), nil
	}
	return 0, nil
}

// backoff 把窗口内的失败次数翻译成"必须等待多久"。
//
// 线性等待挡不住把爆破摊平的攻击者：5 次后固定等 15 分钟，一小时仍能试上百次。
// 指数退避让持续尝试的成本随时间快速上升，而正常用户的手误远到不了阈值。
func backoff(failures int, p Policy) time.Duration {
	if p.Limit <= 0 {
		return 0
	}
	base := p.Base
	if base <= 0 {
		base = p.Window
	}
	extra := failures - p.Limit
	if extra < 0 {
		return 0
	}
	// 每多一个阈值的失败翻一倍，最多翻 16 倍：Duration 是 int64，
	// 不封顶的话长时间爆破后移位会溢出成负数，反而把锁解开。
	shift := extra / p.Limit
	if shift > 4 {
		shift = 4
	}
	d := base << shift
	if p.Max > 0 && d > p.Max {
		return p.Max
	}
	return d
}

// Fail 记录一次失败（口令错、验证码错）。
func (l *Limiter) Fail(ctx context.Context, rules ...Rule) { l.record(ctx, rules, false) }

// Count 记录一次请求（配额型维度用：不论成败都占额度）。
func (l *Limiter) Count(ctx context.Context, rules ...Rule) { l.record(ctx, rules, true) }

// Reset 清空失败计数：登录成功说明是本人，继续压着会把正常用户锁在门外。
func (l *Limiter) Reset(ctx context.Context, rules ...Rule) {
	if !l.Ready() {
		return
	}
	for _, rule := range rules {
		if !rule.Policy.Backoff {
			continue
		}
		if err := l.store.ClearAttempts(ctx, rule.Key); err != nil {
			l.log.Warn("频控计数清理失败",
				slog.String("scope", string(rule.Key.Scope)),
				slog.String("subject", rule.Key.Subject),
				slog.String("err", err.Error()))
		}
	}
}

// record 写计数；写失败只记日志。
//
// 为什么不让错误冒到调用方：频控是附加防线，它挂掉时的正确行为是继续做
// 业务校验（口令照样要比对），而不是把整个登录接口打死。但必须留日志——
// 落库失败若被静默吞掉，等于"没有频控"却没人知道。
func (l *Limiter) record(ctx context.Context, rules []Rule, succeeded bool) {
	if !l.Ready() {
		return
	}
	now := l.now()
	for _, rule := range rules {
		if err := l.store.RecordAttempt(ctx, rule.Key, succeeded, now); err != nil {
			l.log.Warn("频控计数写入失败",
				slog.String("scope", string(rule.Key.Scope)),
				slog.String("subject", rule.Key.Subject),
				slog.String("err", err.Error()))
		}
	}
}
