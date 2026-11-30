package llmconfig

import "net/http"

// httpClient 是带 SSRF Dialer 的 http.Client 别名；避免在 resolver 里重复构造。
type httpClient = http.Client
