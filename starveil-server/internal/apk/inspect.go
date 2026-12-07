package apk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/collect"
)

// MaxInspectBytes 限制单次在线校验的最大安装包体积（512 MiB），防止异常大文件把磁盘写满。
const MaxInspectBytes int64 = 512 << 20

const copyBufferSize = 32 * 1024

// Result 是一次 APK 直链校验与解析的完整产物。
type Result struct {
	Code             int    `json:"code"`
	Name             string `json:"name"`
	Package          string `json:"package"`
	SHA256           string `json:"sha256"`
	SizeBytes        int64  `json:"size_bytes"`
	HasContentLength bool   `json:"has_content_length"`
}

// ValidateHTTPSURL 校验外部传入的 APK 地址：必须是 https 且通过采集同源 SSRF 地址校验。
func ValidateHTTPSURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("下载地址格式非法: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("下载地址必须以 https:// 开头")
	}
	if err := collect.ValidateSourceURL(trimmed); err != nil {
		return fmt.Errorf("不允许校验该地址（请使用公网 https 直链）: %w", err)
	}
	return nil
}

// FetchAndInspect 使用受控 HTTP 客户端流式下载 APK，边写临时文件边算 SHA-256，随后解析清单。
func FetchAndInspect(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	onProgress func(downloaded, total int64),
) (Result, error) {
	if err := ValidateHTTPSURL(rawURL); err != nil {
		return Result{}, err
	}
	if client == nil {
		client = collect.NewSafeHTTPClient(true)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return Result{}, fmt.Errorf("构造请求失败: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("拉取安装包失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if err := checkAPKResponse(resp); err != nil {
		return Result{}, err
	}
	return streamAndInspect(resp, onProgress)
}

func checkAPKResponse(resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载链接返回状态 %d，无法读取安装包", resp.StatusCode)
	}
	if resp.ContentLength > MaxInspectBytes {
		return fmt.Errorf("安装包体积超过 %d MiB 上限", MaxInspectBytes>>20)
	}
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/html") || strings.HasPrefix(ct, "text/plain") {
		return fmt.Errorf("链接返回的是网页或文本（%s），请填写 APK / IPA 文件直链", ct)
	}
	return nil
}

func streamAndInspect(resp *http.Response, onProgress func(downloaded, total int64)) (Result, error) {
	tmp, err := os.CreateTemp("", "starveil-apk-*.apk")
	if err != nil {
		return Result{}, fmt.Errorf("创建临时校验文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	total := resp.ContentLength
	hasher := sha256.New()
	written, err := copyWithProgress(resp.Body, tmp, hasher, total, onProgress)
	if err != nil {
		return Result{}, err
	}
	info, err := InspectZip(tmp, written)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Code:             info.Code,
		Name:             info.Name,
		Package:          info.Package,
		SHA256:           hex.EncodeToString(hasher.Sum(nil)),
		SizeBytes:        written,
		HasContentLength: total > 0,
	}, nil
}

func copyWithProgress(
	src io.Reader,
	dst io.Writer,
	hasher io.Writer,
	total int64,
	onProgress func(downloaded, total int64),
) (int64, error) {
	limited := io.LimitReader(src, MaxInspectBytes+1)
	buf := make([]byte, copyBufferSize)
	var written int64
	for {
		n, rerr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > MaxInspectBytes {
				return 0, fmt.Errorf("安装包体积超过 %d MiB 上限", MaxInspectBytes>>20)
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return 0, fmt.Errorf("写入临时文件失败: %w", werr)
			}
			_, _ = hasher.Write(buf[:n])
			if onProgress != nil {
				onProgress(written, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return 0, fmt.Errorf("读取安装包流失败: %w", rerr)
		}
	}
	return written, nil
}
