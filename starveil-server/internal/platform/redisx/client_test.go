package redisx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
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

// TestBRPopDeadlineStartsAfterLockWait 是「队列空着却报 i/o timeout」的回归用例。
//
// 采集的多个 worker 共用同一条阻塞连接：一个 goroutine 占着它等 BRPOP，
// 其余的在 c.mu 上排队。读超时若按调用方建 ctx 的时刻算，排队那几秒就会被
// 当成已阻塞时间，等轮到它时余量已经不够——实测 4 个并发时每次轮转都有
// 一条 "read tcp ...: i/o timeout"，队列却一直是空的。
func TestBRPopDeadlineStartsAfterLockWait(t *testing.T) {
	const blockSeconds = 1
	addr := serveBRPop(t, 900*time.Millisecond)

	// timeout 取 300ms：(1s+300ms) 的余量让新实现剩 400ms 富余；
	// 旧实现按建 ctx 起算，排队 850ms 后只剩 450ms < 服务端 900ms 延迟，仍必现超时。
	client, err := Dial(addr.String(), 300*time.Millisecond)
	if err != nil {
		t.Fatalf("拨号失败: %v", err)
	}
	defer func() { _ = client.Close() }()

	first := make(chan error, 1)
	go func() {
		_, e := client.BRPop(context.Background(), "q", blockSeconds)
		first <- e
	}()
	// 等第一个抢占到连接再发第二个，保证第二个确实在锁上排队
	time.Sleep(50 * time.Millisecond)
	second := make(chan error, 1)
	go func() {
		_, e := client.BRPop(context.Background(), "q", blockSeconds)
		second <- e
	}()

	if e := <-first; !errors.Is(e, ErrNil) {
		t.Fatalf("第一个 BRPOP 应为队列空，实际 %v", e)
	}
	select {
	case e := <-second:
		if !errors.Is(e, ErrNil) {
			t.Fatalf("排队后的 BRPOP 应为队列空，实际 %v（deadline 没从拿到连接后重算）", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("排队后的 BRPOP 未返回")
	}
}

// serveBRPop 起一个假 Redis：收到 BRPOP 后等 delay 再回空数组，其它命令回 +OK。
func serveBRPop(t *testing.T, delay time.Duration) net.Addr {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(conn net.Conn) {
				defer func() { _ = conn.Close() }()
				r := bufio.NewReader(conn)
				for {
					args, rerr := readCommand(r)
					if rerr != nil {
						return
					}
					reply := "+OK\r\n"
					if len(args) > 0 && args[0] == "BRPOP" {
						time.Sleep(delay)
						reply = "*-1\r\n"
					}
					if _, werr := conn.Write([]byte(reply)); werr != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr()
}

// readCommand 读一条 RESP2 数组命令；客户端只会发这种。
func readCommand(r *bufio.Reader) ([]string, error) {
	head, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(head[1:]))
	if err != nil || n < 0 {
		return nil, fmt.Errorf("命令头非法: %q", head)
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		sizeLine, serr := r.ReadString('\n')
		if serr != nil {
			return nil, serr
		}
		size, perr := strconv.Atoi(strings.TrimSpace(sizeLine[1:]))
		if perr != nil {
			return nil, perr
		}
		buf := make([]byte, size+2)
		if _, rerr := io.ReadFull(r, buf); rerr != nil {
			return nil, rerr
		}
		args = append(args, string(buf[:size]))
	}
	return args, nil
}
