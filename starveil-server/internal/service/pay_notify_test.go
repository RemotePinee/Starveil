package service

import "testing"

func TestNormalizeNotifyBase(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		bad  bool
	}{
		{"空串表示不配置", "", "", false},
		{"只给站点根", "https://api.example.com", "https://api.example.com", false},
		{"去掉尾部斜杠", "https://api.example.com/", "https://api.example.com", false},
		{"允许直接粘完整回调地址", "https://api.example.com/api/v1.Payment/notify", "https://api.example.com", false},
		{"跳转地址同样收敛", "https://api.example.com/api/v1.Payment/return", "https://api.example.com", false},
		{"带端口保留端口", "http://192.168.1.188:8443", "http://192.168.1.188:8443", false},
		{"拒绝非 http 协议", "ftp://api.example.com", "", true},
		{"拒绝子路径", "https://api.example.com/api", "", true},
		{"拒绝 query", "https://api.example.com?a=1", "", true},
		{"拒绝没有主机", "https://", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := NormalizeNotifyBase(c.in)
			if c.bad {
				if err == nil {
					t.Fatalf("应当拒绝 %q，实际返回 %q", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if got != c.want {
				t.Fatalf("期望 %q，实际 %q", c.want, got)
			}
		})
	}
}

func TestConfigWithNotifyBase(t *testing.T) {
	cfg := PaymentConfig{NotifyURL: "http://127.0.0.1:8080/api/v1.Payment/notify"}
	// 没配时保持环境变量原值
	if got := cfg.WithNotifyBase(""); got.NotifyURL != cfg.NotifyURL {
		t.Fatalf("空基地址不应改写回调地址: %q", got.NotifyURL)
	}
	got := cfg.WithNotifyBase("https://api.example.com")
	if got.NotifyURL != "https://api.example.com/api/v1.Payment/notify" {
		t.Fatalf("回调地址拼接错误: %q", got.NotifyURL)
	}
	if got.ReturnURL != "https://api.example.com/api/v1.Payment/return" {
		t.Fatalf("跳转地址拼接错误: %q", got.ReturnURL)
	}
}
