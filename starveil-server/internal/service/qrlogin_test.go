package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeSessionIssuer struct {
	id     int64
	called int
}

func (f *fakeSessionIssuer) SessionByID(_ context.Context, id int64) (Session, error) {
	f.id = id
	f.called++
	return Session{AccountID: id, Username: "tester"}, nil
}

func TestQRLoginFlow(t *testing.T) {
	issuer := &fakeSessionIssuer{}
	svc := NewQRLoginService(issuer)

	ticket, secret, ttl, err := svc.Create("203.0.113.9")
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if ticket == "" || secret == "" || ttl <= 0 {
		t.Fatalf("票据不完整: %q %q %v", ticket, secret, ttl)
	}

	status, _, err := svc.Poll(context.Background(), ticket, secret)
	if err != nil || status != QRPending {
		t.Fatalf("确认前应 pending: %v %v", status, err)
	}

	// 密钥不对不能看到 confirmed 状态，也不能消费票据。
	if _, _, err := svc.Poll(context.Background(), ticket, "wrong"); !errors.Is(err, ErrQRInvalid) {
		t.Fatalf("错误 secret 应拒绝，实际 %v", err)
	}

	if err := svc.Confirm(ticket, 42); err != nil {
		t.Fatalf("确认失败: %v", err)
	}
	if err := svc.Confirm(ticket, 42); !errors.Is(err, ErrQRUsed) {
		t.Fatalf("重复确认应报已使用，实际 %v", err)
	}

	status, sess, err := svc.Poll(context.Background(), ticket, secret)
	if err != nil || status != QRConfirmed || sess.AccountID != 42 {
		t.Fatalf("确认后应签发会话: %v %+v %v", status, sess, err)
	}
	if issuer.called != 1 {
		t.Fatalf("SessionByID 调用次数 = %d", issuer.called)
	}

	// 票据一次性：再轮询就是过期。
	if _, _, err := svc.Poll(context.Background(), ticket, secret); !errors.Is(err, ErrQRExpired) {
		t.Fatalf("已消费票据应过期，实际 %v", err)
	}
}

func TestQRLoginExpires(t *testing.T) {
	now := time.Now()
	svc := NewQRLoginService(&fakeSessionIssuer{})
	svc.now = func() time.Time { return now }

	ticket, secret, _, err := svc.Create("203.0.113.9")
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	now = now.Add(qrTicketTTL + time.Second)

	if _, _, err := svc.Poll(context.Background(), ticket, secret); !errors.Is(err, ErrQRExpired) {
		t.Fatalf("过期票据应拒绝，实际 %v", err)
	}
	if err := svc.Confirm(ticket, 1); !errors.Is(err, ErrQRExpired) {
		t.Fatalf("过期票据不应能确认，实际 %v", err)
	}
}

func TestQRLoginCreateRateLimit(t *testing.T) {
	now := time.Now()
	svc := NewQRLoginService(&fakeSessionIssuer{})
	svc.now = func() time.Time { return now }

	for i := 0; i < qrCreatePerMinute; i++ {
		if _, _, _, err := svc.Create("198.51.100.7"); err != nil {
			t.Fatalf("第 %d 次创建失败: %v", i+1, err)
		}
	}
	if _, _, _, err := svc.Create("198.51.100.7"); !errors.Is(err, ErrQRTooMany) {
		t.Fatalf("超过每分钟上限应拒绝，实际 %v", err)
	}
	now = now.Add(time.Minute + time.Second)
	if _, _, _, err := svc.Create("198.51.100.7"); err != nil {
		t.Fatalf("窗口重置后应恢复: %v", err)
	}
}
