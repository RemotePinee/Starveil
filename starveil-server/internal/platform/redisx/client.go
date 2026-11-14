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

// Client 是一条连接的 Redis 客户端。
//
// 采集队列是单写少读的低频场景，用单连接 + 互斥即可，不必上连接池。
type Client struct {
	addr string
	conn net.Conn
	rw   *bufio.ReadWriter

	// mu 保证"写命令 + 读回复"原子：一条连接同时被 worker 与 HTTP 使用时，
	// 交错读写会让 RESP 流错位（表现为"未知回复类型"）。
	mu sync.Mutex
}

// Dial 建立连接。
func Dial(addr string, timeout time.Duration) (*Client, error) {
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("redisx: 连接 %s 失败: %w", addr, err)
	}
	return &Client{
		addr: addr,
		conn: conn,
		rw:   bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn)),
	}, nil
}

// Close 关闭连接。
func (c *Client) Close() error { return c.conn.Close() }

// Do 执行一条命令并返回解析结果。
func (c *Client) Do(args ...string) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil, fmt.Errorf("redisx: 连接未建立")
	}
	if err := c.writeCommand(args); err != nil {
		return nil, err
	}
	return c.readReply()
}

// LPush 从左侧推入，返回队列长度。
func (c *Client) LPush(key, value string) (int64, error) {
	out, err := c.Do("LPUSH", key, value)
	if err != nil {
		return 0, err
	}
	return toInt(out)
}

// BRPop 阻塞弹出（timeout 秒）；超时返回 ErrNil。
func (c *Client) BRPop(key string, timeoutSeconds int) (string, error) {
	out, err := c.Do("BRPOP", key, strconv.Itoa(timeoutSeconds))
	if err != nil {
		return "", err
	}
	// BRPOP 返回 [key, value]
	list, ok := out.([]any)
	if !ok || len(list) != 2 {
		return "", fmt.Errorf("redisx: BRPOP 返回格式异常")
	}
	if s, ok := list[1].(string); ok {
		return s, nil
	}
	return "", fmt.Errorf("redisx: BRPOP 值类型异常")
}

// LLen 返回队列长度。
func (c *Client) LLen(key string) (int64, error) {
	out, err := c.Do("LLEN", key)
	if err != nil {
		return 0, err
	}
	return toInt(out)
}

// LRange 返回区间元素。
func (c *Client) LRange(key string, start, stop int64) ([]string, error) {
	out, err := c.Do("LRANGE", key, strconv.FormatInt(start, 10), strconv.FormatInt(stop, 10))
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
func (c *Client) Ping() error {
	_, err := c.Do("PING")
	return err
}

func (c *Client) writeCommand(args []string) error {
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
	if _, err := c.rw.WriteString(b.String()); err != nil {
		return fmt.Errorf("redisx: 写命令失败: %w", err)
	}
	return c.rw.Flush()
}

func (c *Client) readReply() (any, error) {
	line, err := c.rw.ReadString('\n')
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
		return c.readBulk(line[1:])
	case '*':
		return c.readArray(line[1:])
	default:
		return nil, fmt.Errorf("redisx: 未知回复类型 %q", line[0])
	}
}

func (c *Client) readBulk(size string) (any, error) {
	n, err := strconv.Atoi(size)
	if err != nil {
		return nil, fmt.Errorf("redisx: 长度解析失败")
	}
	if n < 0 {
		return nil, ErrNil
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(c.rw, buf); err != nil {
		return nil, fmt.Errorf("redisx: 读 bulk 失败: %w", err)
	}
	return string(buf[:n]), nil
}

func (c *Client) readArray(size string) (any, error) {
	n, err := strconv.Atoi(size)
	if err != nil {
		return nil, fmt.Errorf("redisx: 数组长度解析失败")
	}
	if n < 0 {
		return nil, ErrNil
	}
	items := make([]any, 0, n)
	for i := 0; i < n; i++ {
		item, err := c.readReply()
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
