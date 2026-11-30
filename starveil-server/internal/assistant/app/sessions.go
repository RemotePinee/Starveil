package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// RedisSessions 把会话历史存在 Redis，TTL 30 分钟。
type RedisSessions struct{ Client *redisx.Client }

// Load 读会话；键不存在返回空。
func (s RedisSessions) Load(ctx context.Context, id string) ([]Turn, error) {
	if s.Client == nil || id == "" {
		return nil, errors.New("assistant: 会话存储不可用")
	}
	raw, err := s.Client.Do(ctx, "GET", "assistant:session:"+id)
	if errors.Is(err, redisx.ErrNil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b, ok := raw.(string)
	if !ok || b == "" {
		return nil, nil
	}
	var turns []Turn
	if err := json.Unmarshal([]byte(b), &turns); err != nil {
		return nil, nil
	}
	return turns, nil
}

// Save 覆盖写会话并续 TTL。
func (s RedisSessions) Save(ctx context.Context, id string, turns []Turn) error {
	if s.Client == nil || id == "" {
		return errors.New("assistant: 会话存储不可用")
	}
	b, err := json.Marshal(turns)
	if err != nil {
		return err
	}
	_, err = s.Client.Do(ctx, "SET", "assistant:session:"+id, string(b), "EX", "1800")
	return err
}
