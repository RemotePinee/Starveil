package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

// 扫码登录：Web 生成二维码 → App 扫码确认 → Web 轮询拿到会话。
//
// 票据只存在内存里：
//   - 有效期 2 分钟，单实例后端（调度器同样是单实例，见 README）；
//   - `secret` 只回给创建二维码的浏览器，轮询必须带上，防止别人拿到 ticket 抢会话；
//   - 确认后票据立即作废，重放无效。

const (
	qrTicketTTL = 2 * time.Minute
	// 单进程最多同时保留多少张票：防止有人刷创建接口把内存打爆。
	qrTicketLimit = 4096
	// 同一 IP 每分钟最多生成多少张票：二维码是公开接口，不限流等于给内存放大留门。
	qrCreatePerMinute = 20
)

// QRStatus 是扫码票据状态。
type QRStatus string

const (
	QRPending   QRStatus = "pending"
	QRConfirmed QRStatus = "confirmed"
)

var (
	// ErrQRExpired 票据不存在或已过期。
	ErrQRExpired = errors.New("qrlogin: 二维码已过期")
	// ErrQRUsed 票据已经被确认过（或重复确认）。
	ErrQRUsed = errors.New("qrlogin: 二维码已被使用")
	// ErrQRInvalid 轮询密钥不匹配。
	ErrQRInvalid = errors.New("qrlogin: 二维码无效")
	// ErrQRTooMany 同一 IP 创建太频繁。
	ErrQRTooMany = errors.New("qrlogin: 创建过于频繁")
)

// qrCreateWindow 是单 IP 的创建限流窗口。
type qrCreateWindow struct {
	count int
	reset time.Time
}

type qrTicket struct {
	secret    string
	accountID int64
	status    QRStatus
	createdAt time.Time
}

// SessionIssuer 把"账号 id → 会话"抽出来，单测不必造整套账号服务。
type SessionIssuer interface {
	SessionByID(ctx context.Context, id int64) (Session, error)
}

// QRLoginService 管理扫码票据并复用账号服务签发会话。
type QRLoginService struct {
	accounts SessionIssuer
	mu       sync.Mutex
	tickets  map[string]*qrTicket
	creates  map[string]*qrCreateWindow
	now      func() time.Time
}

// NewQRLoginService 构造扫码服务。
func NewQRLoginService(accounts SessionIssuer) *QRLoginService {
	return &QRLoginService{
		accounts: accounts,
		tickets:  make(map[string]*qrTicket, 64),
		creates:  make(map[string]*qrCreateWindow, 64),
		now:      time.Now,
	}
}

// Create 生成一张新票据，返回 ticket / secret / 有效期。
//
// ip 用来做创建限流：二维码接口不需要登录，不限流就能被刷成内存放大器。
func (s *QRLoginService) Create(ip string) (ticket, secret string, ttl time.Duration, err error) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.allowCreateLocked(ip, now) {
		return "", "", 0, ErrQRTooMany
	}
	s.cleanupLocked(now)
	if len(s.tickets) >= qrTicketLimit {
		// 满了先清一遍过期票；仍然满就淘汰最早的一张，保证创建永远可用。
		s.evictOldestLocked()
	}
	ticket = randomToken(32)
	secret = randomToken(32)
	s.tickets[ticket] = &qrTicket{secret: secret, status: QRPending, createdAt: now}
	return ticket, secret, qrTicketTTL, nil
}

// allowCreateLocked 检查并推进单 IP 的分钟窗口（调用方持锁）。
func (s *QRLoginService) allowCreateLocked(ip string, now time.Time) bool {
	if ip == "" {
		ip = "unknown"
	}
	window, ok := s.creates[ip]
	if !ok || now.After(window.reset) {
		s.creates[ip] = &qrCreateWindow{count: 1, reset: now.Add(time.Minute)}
		return true
	}
	if window.count >= qrCreatePerMinute {
		return false
	}
	window.count++
	return true
}

// Confirm 由 App 调用：把 ticket 绑定到当前登录账号。
func (s *QRLoginService) Confirm(ticket string, accountID int64) error {
	if ticket == "" || accountID <= 0 {
		return ErrQRInvalid
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.tickets[ticket]
	if !ok || now.Sub(item.createdAt) > qrTicketTTL {
		delete(s.tickets, ticket)
		return ErrQRExpired
	}
	if item.accountID != 0 {
		return ErrQRUsed
	}
	item.accountID = accountID
	item.status = QRConfirmed
	return nil
}

// Poll 由 Web 调用：pending 原样返回；confirmed 时签发会话并作废票据。
//
// 会话在锁外构建：查库可能慢，不能挡住其它轮询。
func (s *QRLoginService) Poll(ctx context.Context, ticket, secret string) (QRStatus, Session, error) {
	if ticket == "" || secret == "" {
		return "", Session{}, ErrQRInvalid
	}
	now := s.now()

	s.mu.Lock()
	item, ok := s.tickets[ticket]
	if !ok || now.Sub(item.createdAt) > qrTicketTTL {
		delete(s.tickets, ticket)
		s.mu.Unlock()
		return "", Session{}, ErrQRExpired
	}
	if subtle.ConstantTimeCompare([]byte(item.secret), []byte(secret)) != 1 {
		s.mu.Unlock()
		return "", Session{}, ErrQRInvalid
	}
	if item.status != QRConfirmed || item.accountID <= 0 {
		s.mu.Unlock()
		return QRPending, Session{}, nil
	}
	accountID := item.accountID
	delete(s.tickets, ticket)
	s.mu.Unlock()

	sess, err := s.accounts.SessionByID(ctx, accountID)
	if err != nil {
		return "", Session{}, err
	}
	return QRConfirmed, sess, nil
}

// cleanupLocked 清掉过期票据（调用方持锁）。
func (s *QRLoginService) cleanupLocked(now time.Time) {
	for ticket, item := range s.tickets {
		if now.Sub(item.createdAt) > qrTicketTTL {
			delete(s.tickets, ticket)
		}
	}
}

// evictOldestLocked 淘汰最早的一张票（调用方持锁）。
func (s *QRLoginService) evictOldestLocked() {
	var oldest string
	var at time.Time
	for ticket, item := range s.tickets {
		if oldest == "" || item.createdAt.Before(at) {
			oldest, at = ticket, item.createdAt
		}
	}
	if oldest != "" {
		delete(s.tickets, oldest)
	}
}

// randomToken 生成 base64url 随机串；失败直接 panic——crypto/rand 不可用时
// 任何登录链路都不该继续（票据可预测等于会话可伪造）。
func randomToken(bytesLen int) string {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		panic("qrlogin: rand.Read failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
