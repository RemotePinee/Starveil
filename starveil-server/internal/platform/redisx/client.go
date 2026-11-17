// Package redisx 是一个只覆盖采集队列所需命令的最小 Redis 客户端。
//
// 为什么不用第三方库：AGENTS.md 要求零第三方依赖，而队列只需要
// LPUSH / BRPOP / LLEN / LRANGE / DEL 几个命令。手写 RESP 协议约 150 行，
// 换来的是没有依赖、没有版本漂移、行为完全可控。
//
// 只实现 RESP2 的简单功能；不支持集群、哨兵、pipeline 批量。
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
	"sync"
	"time"
)

// ErrNil 表示键不存在（对应 Redis 的 (nil) 回复）。
var ErrNil = errors.New("redisx: 键不存在")

// DefaultTimeout 是单条命令的兜底上限。
//
// 为什么必须有：ctx 没带 deadline 时，ReadString('\n') 会一直等下去。
// 半开连接（对端掉线、防火墙静默丢包、Redis 被 SIGSTOP）不会返回任何错误，
// worker 就永久卡在这里，连关停都退不出来。
const DefaultTimeout = 5 * time.Second

// Client 是一条连接的 Redis 客户端。
//
// 采集队列是单写少读的低频场景，用单连接 + 互斥即可，不必上连接池。
// 任何一次读写失败都会把连接丢弃、下次 Do 重拨：只报错不重拨的话，
// 命令可能已写出去一半，下一条命令会读到残留回复，RESP 流永久错位。
type Client struct {
	addr     string
	password string
	timeout  time.Duration

	// mu 保证"拨号 + 写命令 + 读回复"原子：一条连接被多个 goroutine 同时使用时，
	// 交错读写会让 RESP 流错位（表现为"未知回复类型"）。
	mu   sync.Mutex
	conn net.Conn
	rw   *bufio.ReadWriter
}

// Dial 建立无认证连接。
func Dial(addr string, timeout time.Duration) (*Client, error) {
	return DialAuth(addr, timeout, "")
}

// DialAuth 建立连接，password 非空时先发 AUTH。
//
// 生产 Redis 往往带 requirepass：只有裸 TCP 的客户端在那种环境里直接不可用，
// 而把所有命令都失败成"NOAUTH"排查起来又像网络问题。
func DialAuth(addr string, timeout time.Duration, password string) (*Client, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	c := &Client{addr: addr, password: password, timeout: timeout}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.connectLocked(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// connectLocked 拨号并认证；调用方必须持锁。
func (c *Client) connectLocked(ctx context.Context) error {
	dialer := &net.Dialer{Timeout: c.timeout} // SO 超时：TCP 握手不能无限等
	conn, err := dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return fmt.Errorf("redisx: 连接 %s 失败: %w", c.addr, err)
	}
	c.conn = conn
	c.rw = bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	if c.password == "" {
		return nil
	}
	if _, err := c.roundTrip(ctx, "AUTH", c.password); err != nil {
		c.dropLocked()
		return fmt.Errorf("redisx: AUTH 失败: %w", err)
	}
	return nil
}

// dropLocked 丢弃当前连接；调用方必须持锁。
func (c *Client) dropLocked() {
	if c.conn != nil {
		// 连接已判定不可用，关闭错误没有补救价值
		_ = c.conn.Close()
	}
	c.conn = nil
	c.rw = nil
}

// Close 关闭连接；连接已被丢弃过时返回 nil，可安全重复调用。
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	c.rw = nil
	return err
}

// Do 执行一条命令并返回解析结果。
//
// ctx 的 deadline 同时是这次读写的 deadline；ctx 没有 deadline 时用 timeout 兜底。
// 调用方取消要能打断阻塞中的读，所以 deadline 必须在每次 Do 前重设。
func (c *Client) Do(ctx context.Context, args ...string) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureLocked(ctx); err != nil {
		return nil, err
	}
	out, err := c.roundTrip(ctx, args...)
	if err != nil {
		/*
		 * ErrNil 是正常回复（GET 的键不存在、BRPOP 阻塞超时），连接是好的，
		 * 不能把它当故障丢连接。
		 *
		 * 丢掉它的代价很实在：队列空时每次 BRPOP 都要先重连一次，
		 * 而重连是最容易撞上网络抖动的一步——采集 worker 于是卡在
		 * 「取任务失败: read tcp ...: i/o timeout」，一条任务都取不到。
		 */
		if !errors.Is(err, ErrNil) {
			c.dropLocked()
		}
		return nil, err
	}
	return out, nil
}

// ensureLocked 保证有一条可用连接：上次失败丢掉的连接在这里重建。
func (c *Client) ensureLocked(ctx context.Context) error {
	if c.conn != nil {
		return nil
	}
	return c.connectLocked(ctx)
}

// roundTrip 在已建立的连接上完成一次写+读，并设置本次的 deadline。
func (c *Client) roundTrip(ctx context.Context, args ...string) (any, error) {
	if err := c.conn.SetDeadline(deadlineFor(ctx, c.timeout)); err != nil {
		return nil, fmt.Errorf("redisx: 设置读写超时失败: %w", err)
	}
	if err := c.writeCommand(args); err != nil {
		return nil, err
	}
	return ParseReply(c.rw.Reader)
}

// deadlineFor 取本次读写的截止时间：优先用 ctx 的 deadline，没有就用兜底值。
func deadlineFor(ctx context.Context, fallback time.Duration) time.Time {
	if dl, ok := ctx.Deadline(); ok {
		return dl
	}
	return time.Now().Add(fallback)
}

// LPush 从左侧推入，返回队列长度。
func (c *Client) LPush(ctx context.Context, key, value string) (int64, error) {
	out, err := c.Do(ctx, "LPUSH", key, value)
	if err != nil {
		return 0, err
	}
	return toInt(out)
}

// BRPop 阻塞弹出（timeoutSeconds 秒）；队列空到超时返回 ErrNil。
//
// 阻塞命令的 deadline 必须比阻塞时长更长，否则连接会被自己的超时打断：
// 这里取"调用方 ctx 的 deadline"与"now+阻塞时长+读写余量"中较晚的一个。
// 调用方（采集 worker）传下来的 ctx 一旦取消，读会立刻返回，关停不必等满阻塞时长。
func (c *Client) BRPop(ctx context.Context, key string, timeoutSeconds int) (string, error) {
	block := time.Duration(timeoutSeconds)*time.Second + c.timeout
	cmdCtx := ctx
	if dl, ok := ctx.Deadline(); !ok || dl.After(time.Now().Add(block)) {
		var cancel context.CancelFunc
		cmdCtx, cancel = context.WithTimeout(ctx, block)
		defer cancel()
	}
	out, err := c.Do(cmdCtx, "BRPOP", key, strconv.Itoa(timeoutSeconds))
	if err != nil {
		return "", err
	}
	list, ok := out.([]any)
	if !ok || len(list) < 2 {
		return "", fmt.Errorf("redisx: BRPOP 返回格式异常")
	}
	if s, ok := list[1].(string); ok {
		return s, nil
	}
	return "", fmt.Errorf("redisx: BRPOP 值类型异常")
}

// LLen 返回队列长度。
func (c *Client) LLen(ctx context.Context, key string) (int64, error) {
	out, err := c.Do(ctx, "LLEN", key)
	if err != nil {
		return 0, err
	}
	return toInt(out)
}

// LRange 返回区间元素。
func (c *Client) LRange(ctx context.Context, key string, start, stop int64) ([]string, error) {
	out, err := c.Do(ctx, "LRANGE", key,
		strconv.FormatInt(start, 10), strconv.FormatInt(stop, 10))
	if err != nil {
		return nil, err
	}
	list, ok := out.([]any)
	if !ok {
		return nil, fmt.Errorf("redisx: LRANGE 返回格式异常")
	}
	res := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			res = append(res, s)
		}
	}
	return res, nil
}

// Ping 探活。
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Do(ctx, "PING")
	return err
}

func (c *Client) writeCommand(args []string) error {
	if _, err := c.rw.WriteString(EncodeCommand(args)); err != nil {
		return fmt.Errorf("redisx: 写命令失败: %w", err)
	}
	if err := c.rw.Flush(); err != nil {
		return fmt.Errorf("redisx: 刷新缓冲失败: %w", err)
	}
	return nil
}

// EncodeCommand 把一条命令编码成 RESP2 数组。
//
// 独立成纯函数是为了能被测试直接断言字节序列：协议编码错一个 \r\n
// 在真实连接上只表现为"读回复卡住"，靠集成环境几乎查不出来。
func EncodeCommand(args []string) string {
	var b strings.Builder
	b.WriteString("*")
	b.WriteString(strconv.Itoa(len(args)))
	b.WriteString("\r\n")
	for _, a := range args {
		b.WriteString("$")
		b.WriteString(strconv.Itoa(len(a)))
		b.WriteString("\r\n")
		b.WriteString(a)
		b.WriteString("\r\n")
	}
	return b.String()
}

// ParseReply 读取并解析一条 RESP2 回复。
func ParseReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("redisx: 读回复失败: %w", err)
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return nil, fmt.Errorf("redisx: 空回复")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, fmt.Errorf("redisx: %s", line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		return parseBulk(r, line[1:])
	case '*':
		return parseArray(r, line[1:])
	default:
		return nil, fmt.Errorf("redisx: 未知回复类型 %q", line[0])
	}
}

func parseBulk(r *bufio.Reader, size string) (any, error) {
	n, err := strconv.Atoi(size)
	if err != nil {
		return nil, fmt.Errorf("redisx: 长度解析失败: %w", err)
	}
	if n < 0 {
		return nil, ErrNil
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("redisx: 读 bulk 失败: %w", err)
	}
	return string(buf[:n]), nil
}

func parseArray(r *bufio.Reader, size string) (any, error) {
	n, err := strconv.Atoi(size)
	if err != nil {
		return nil, fmt.Errorf("redisx: 数组长度解析失败: %w", err)
	}
	if n < 0 {
		return nil, ErrNil
	}
	items := make([]any, 0, n)
	for i := 0; i < n; i++ {
		item, err := ParseReply(r)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func toInt(v any) (int64, error) {
	n, ok := v.(int64)
	if !ok {
		return 0, fmt.Errorf("redisx: 期望整数回复，得到 %T", v)
	}
	return n, nil
}
