package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// RedisSessions 把会话历史存在 Redis，TTL 30 分钟。
type RedisSessions struct{ Client *redisx.Client }

// sessionData 是 Redis 里的信封：账号归属 + 最近轮次摘要。
type sessionData struct {
	Owner int64  `json:"owner"`
	Turns []Turn `json:"turns"`
}

// Load 读会话；键不存在返回 (0,nil,nil)。兼容旧版裸数组（owner=0）。
func (s RedisSessions) Load(ctx context.Context, id string) (int64, []Turn, error) {
	if s.Client == nil || id == "" {
		return 0, nil, errors.New("assistant: 会话存储不可用")
	}
	raw, err := s.Client.Do(ctx, "GET", "assistant:session:"+id)
	if errors.Is(err, redisx.ErrNil) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	b, ok := raw.(string)
	if !ok || b == "" {
		return 0, nil, nil
	}
	var data sessionData
	if json.Unmarshal([]byte(b), &data) == nil && data.Turns != nil {
		return data.Owner, data.Turns, nil
	}
	var turns []Turn
	if json.Unmarshal([]byte(b), &turns) == nil {
		return 0, turns, nil
	}
	return 0, nil, nil
}

// Save 覆盖写会话与账号归属，并续 TTL。
func (s RedisSessions) Save(ctx context.Context, id string, owner int64, turns []Turn) error {
	if s.Client == nil || id == "" {
		return errors.New("assistant: 会话存储不可用")
	}
	b, err := json.Marshal(sessionData{Owner: owner, Turns: turns})
	if err != nil {
		return err
	}
	_, err = s.Client.Do(ctx, "SET", "assistant:session:"+id, string(b), "EX", "1800")
	return err
}
