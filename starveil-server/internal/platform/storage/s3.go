package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	defaultS3Region  = "us-east-1"
	defaultS3Timeout = 30 * time.Second
	maxS3ListPages   = 5
)

// S3Config 描述 S3/OSS/COS/R2/MinIO 兼容对象存储的连接参数。
type S3Config struct {
	Endpoint     string
	Region       string
	Bucket       string
	AccessKey    string
	SecretKey    string
	Prefix       string
	UsePathStyle bool
	Client       *http.Client
	Now          func() time.Time
}

// S3 是零第三方 SDK 依赖的 S3 兼容存储驱动（AWS SigV4）。
type S3 struct {
	endpoint     *url.URL
	region       string
	bucket       string
	accessKey    string
	secretKey    string
	prefix       string
	usePathStyle bool
	client       *http.Client
	now          func() time.Time
}

// NewS3 校验参数并构造 S3 兼容驱动。
func NewS3(cfg S3Config) (*S3, error) {
	ep, err := parseS3Endpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" || strings.ContainsAny(bucket, "/\\ \t") {
		return nil, errors.New("storage: S3_BUCKET 不能为空或含非法字符")
	}
	if strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, errors.New("storage: S3_ACCESS_KEY 与 S3_SECRET_KEY 不能为空")
	}
	prefix, err := CleanPrefix(cfg.Prefix)
	if err != nil {
		return nil, fmt.Errorf("storage: S3_PREFIX 非法: %w", err)
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = defaultS3Region
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: defaultS3Timeout}
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &S3{
		endpoint:     ep,
		region:       region,
		bucket:       bucket,
		accessKey:    strings.TrimSpace(cfg.AccessKey),
		secretKey:    strings.TrimSpace(cfg.SecretKey),
		prefix:       prefix,
		usePathStyle: cfg.UsePathStyle,
		client:       client,
		now:          nowFn,
	}, nil
}

func parseS3Endpoint(raw string) (*url.URL, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return nil, errors.New("storage: S3_ENDPOINT 不能为空")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("storage: S3_ENDPOINT 非法: %q", raw)
	}
	return u, nil
}

// Put 上传对象到 S3/OSS 兼容桶。
func (s *S3) Put(ctx context.Context, key string, r io.Reader, contentType string) error {
	objKey, err := s.fullKey(key)
	if err != nil {
		return err
	}
	payload, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("storage: 读取上传内容失败: %w", err)
	}
	reqURL := s.objectURL(objKey, nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, reqURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(payload))
	if ct := strings.TrimSpace(contentType); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	signRequestV4(req, sha256Hex(payload), s.region, s.accessKey, s.secretKey, s.now())
	resp, err := s.client.Do(req) //nolint:gosec // Endpoint 来自服务端受控环境变量 S3_ENDPOINT
	if err != nil {
		return fmt.Errorf("storage: 上传对象失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("storage: S3 Put 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// Open 流式读取对象；404 统一映射为 ErrNotFound。
func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	clean, err := CleanKey(key)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	objKey := s.joinPrefix(clean)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.objectURL(objKey, nil), nil)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	signRequestV4(req, emptyPayloadSHA256, s.region, s.accessKey, s.secretKey, s.now())
	resp, err := s.client.Do(req) //nolint:gosec // Endpoint 来自服务端受控环境变量 S3_ENDPOINT
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage: 读取对象失败: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, fmt.Errorf("storage: S3 Get 返回 HTTP %d", resp.StatusCode)
	}
	modTime, _ := http.ParseTime(resp.Header.Get("Last-Modified"))
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = mime.TypeByExtension(strings.ToLower(path.Ext(clean)))
	}
	return resp.Body, ObjectInfo{
		Key:         clean,
		Size:        resp.ContentLength,
		ModTime:     modTime,
		ContentType: ct,
	}, nil
}

// Delete 删除对象；404 映射为 ErrNotFound。
func (s *S3) Delete(ctx context.Context, key string) error {
	objKey, err := s.fullKey(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.objectURL(objKey, nil), nil)
	if err != nil {
		return err
	}
	signRequestV4(req, emptyPayloadSHA256, s.region, s.accessKey, s.secretKey, s.now())
	resp, err := s.client.Do(req) //nolint:gosec // Endpoint 来自服务端受控环境变量 S3_ENDPOINT
	if err != nil {
		return fmt.Errorf("storage: 删除对象失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("storage: S3 Delete 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

type listBucketResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
}

// List 通过 S3 ListObjectsV2 分页列举指定前缀对象（最多拉 maxS3ListPages 页防无界扫描）。
func (s *S3) List(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	cleanPrefix, err := CleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	fullPrefix := s.joinPrefix(cleanPrefix)
	if cleanPrefix != "" {
		fullPrefix += "/"
	} else if fullPrefix != "" {
		fullPrefix += "/"
	}
	out := make([]ObjectInfo, 0, 64)
	token := ""
	for page := 0; page < maxS3ListPages; page++ {
		res, err := s.listPage(ctx, fullPrefix, token)
		if err != nil {
			return nil, err
		}
		for _, item := range res.Contents {
			rel := s.stripPrefix(item.Key)
			if rel == "" || strings.HasSuffix(rel, "/") {
				continue
			}
			modTime, _ := time.Parse(time.RFC3339, item.LastModified)
			out = append(out, ObjectInfo{
				Key:         rel,
				Size:        item.Size,
				ModTime:     modTime,
				ContentType: mime.TypeByExtension(strings.ToLower(path.Ext(rel))),
			})
		}
		if !res.IsTruncated || res.NextContinuationToken == "" {
			break
		}
		token = res.NextContinuationToken
	}
	return out, nil
}

func (s *S3) listPage(ctx context.Context, prefix, token string) (listBucketResult, error) {
	q := url.Values{}
	q.Set("list-type", "2")
	q.Set("max-keys", strconv.Itoa(1000))
	if prefix != "" {
		q.Set("prefix", prefix)
	}
	if token != "" {
		q.Set("continuation-token", token)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.objectURL("", q), nil)
	if err != nil {
		return listBucketResult{}, err
	}
	signRequestV4(req, emptyPayloadSHA256, s.region, s.accessKey, s.secretKey, s.now())
	resp, err := s.client.Do(req) //nolint:gosec // Endpoint 来自服务端受控环境变量 S3_ENDPOINT
	if err != nil {
		return listBucketResult{}, fmt.Errorf("storage: 列举对象失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return listBucketResult{}, fmt.Errorf("storage: S3 List 返回 HTTP %d", resp.StatusCode)
	}
	var res listBucketResult
	if err := xml.NewDecoder(resp.Body).Decode(&res); err != nil {
		return listBucketResult{}, fmt.Errorf("storage: 解析 S3 列表失败: %w", err)
	}
	return res, nil
}

func (s *S3) fullKey(raw string) (string, error) {
	clean, err := CleanKey(raw)
	if err != nil {
		return "", err
	}
	return s.joinPrefix(clean), nil
}

func (s *S3) joinPrefix(rel string) string {
	if s.prefix == "" {
		return rel
	}
	if rel == "" {
		return s.prefix
	}
	return s.prefix + "/" + rel
}

func (s *S3) stripPrefix(key string) string {
	if s.prefix == "" {
		return strings.TrimPrefix(key, "/")
	}
	return strings.TrimPrefix(strings.TrimPrefix(key, "/"), s.prefix+"/")
}

func (s *S3) objectURL(key string, query url.Values) string {
	u := *s.endpoint
	basePath := strings.TrimRight(u.Path, "/")
	if s.usePathStyle {
		u.Path = basePath + "/" + s.bucket
	} else {
		u.Host = s.bucket + "." + u.Host
		u.Path = basePath
	}
	if key != "" {
		u.Path += "/" + strings.TrimPrefix(key, "/")
	} else if u.Path == "" {
		u.Path = "/"
	}
	u.RawQuery = query.Encode()
	return u.String()
}
