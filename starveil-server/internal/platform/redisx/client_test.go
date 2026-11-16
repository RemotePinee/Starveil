package redisx

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestEncodeCommand(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"PING"}, "*1\r\n$4\r\nPING\r\n"},
		{[]string{"LPUSH", "q", "a b"}, "*3\r\n$5\r\nLPUSH\r\n$1\r\nq\r\n$3\r\na b\r\n"},
		{[]string{"SET", "k", ""}, "*3\r\n$3\r\nSET\r\n$1\r\nk\r\n$0\r\n\r\n"},
	}
	for _, c := range cases {
		if got := EncodeCommand(c.args); got != c.want {
			t.Fatalf("%v 编码结果 %q 期望 %q", c.args, got, c.want)
		}
	}
}

func TestParseReply(t *testing.T) {
	cases := []struct {
		raw     string
		want    any
		wantErr error
	}{
		{"+OK\r\n", "OK", nil},
		{":42\r\n", int64(42), nil},
		{"$3\r\nfoo\r\n", "foo", nil},
		{"*2\r\n$1\r\na\r\n:1\r\n", []any{"a", int64(1)}, nil},
		{"$-1\r\n", nil, ErrNil},
		{"*-1\r\n", nil, ErrNil},
	}
	for _, c := range cases {
		got, err := ParseReply(bufio.NewReader(strings.NewReader(c.raw)))
		if c.wantErr != nil {
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("%q 期望 %v，实际 %v / %v", c.raw, c.wantErr, got, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q 解析失败: %v", c.raw, err)
		}
		if !same(got, c.want) {
			t.Fatalf("%q 结果 %#v 期望 %#v", c.raw, got, c.want)
		}
	}
}

func same(got, want any) bool {
	switch w := want.(type) {
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !same(g[i], w[i]) {
				return false
			}
		}
		return true
	default:
		return got == want
	}
}

func TestParseReplyRejectsGarbage(t *testing.T) {
	for _, raw := range []string{"\r\n", "?x\r\n", "-ERR boom\r\n", "$x\r\n"} {
		if _, err := ParseReply(bufio.NewReader(strings.NewReader(raw))); err == nil {
			t.Fatalf("%q 应报错", raw)
		}
	}
}

// TestDoHonoursContextDeadline 是"半开连接永久阻塞"的回归用例。
//
// 对端只 accept 不回复（TCP 握手成功、应用层再也不响），
// 没有 deadline 时 ReadString('\n') 会一直等下去，worker 连关停都退不出。
func TestDoHonoursContextDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer func() { _ = ln.Close() }()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			// 收下连接后什么都不做，模拟半开连接；ctx 取消时统一关闭
			go func() {
				<-stop
				_ = conn.Close()
			}()
		}
	}()

	client, err := DialAuth(ln.Addr().String(), 2*time.Second, "")
	if err != nil {
		t.Fatalf("拨号失败: %v", err)
	}
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, err := client.Do(ctx, "GET", "k")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("半开连接上 Do 应返回错误，实际 %v", out)
	}
	if elapsed > time.Second {
		t.Fatalf("Do 用了 %s，远超过 ctx deadline", elapsed)
	}
	// 出错后连接必须被丢弃，下次 Do 重拨——否则残留回复会让 RESP 流永久错位
	client.mu.Lock()
	leftover := client.conn
	client.mu.Unlock()
	if leftover != nil {
		t.Fatal("出错后连接应被丢弃")
	}
}
