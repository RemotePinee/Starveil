// 后台图片上传。
//
// 苹果 CMS 的后台到处都能传图（轮播、快捷入口背景、广告素材），
// 新后台之前只让运营填 URL，等于把"先把图传到别处"外包给用户。
// 这里补统一入口：POST /admin/api/upload（multipart，字段名 file），
// 存到 data/uploads/YYYYMM/，返回 {"url": "/uploads/..."}；
// 该前缀已由 router 用 http.FileServer 暴露。
//
// 不做原图落盘：手机截图动辄 3–8MB、海报常见 2160 宽，直接存会让首屏拖慢。
// 策略：长边超过 maxLongEdge 就等比缩到该尺寸；带透明通道输出 WebP(q82，保留 alpha)，
// 其余转 JPEG(q82)，同时丢弃 EXIF（重新编码即天然剥离，避免泄露拍摄位置）。
//
// 透明图曾经输出 PNG(BestCompression)：一张 1600×1600 的人物抠图 2–3MB，
// 预告页一排 5 张就是 10MB+。WebP 有损保留 alpha，同样的图 0.2–0.5MB。
package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // 注册 PNG 解码：运营上传的素材大多是 PNG
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gen2brain/webp"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

const (
	// defaultUploadMaxBytes 单张 12MB：够放未压缩的手机截图，再大就该先处理了。
	// 实际值可由 config 的 UPLOAD_MAX_BYTES 覆盖（见 AdminRouter.SetUploadMaxBytes）。
	defaultUploadMaxBytes = 12 << 20
	// maxImagePixels 是解码前允许的最大像素数（4000 万 ≈ 160MB 的 RGBA）。
	//
	// 按像素而不是按边长拒：8192×8192 是 6700 万像素，只判边长会放它进来，
	// 解码一张就是 256MB，几个并发就把进程 OOM 掉——比"慢"严重得多。
	maxImagePixels = 40_000_000
	// maxLongEdge 长边上限：1600 在 2x 屏上做封面/横幅都够清楚。
	maxLongEdge = 1600
	// jpegQuality 82：体积与观感的分界点，海报肉眼看不出差别。
	jpegQuality = 82
	// webpQuality / webpMethod：有损 WebP 的观感与耗时平衡点。
	// Method 2 比 4 快一倍（~1.4s/张 vs ~3s），体积只差几个百分点。
	webpQuality = 82
	webpMethod  = 2

	// maxListedUploads 图库最多回 300 条：选择器按 URL 倒序只用最新的，
	// 目录攒几年也不至于把一次列表响应撑到几 MB。
	maxListedUploads = 300
)

// uploadLimit 返回当前上传体积上限（配置可覆盖，缺省 12MB）。
func (r *AdminRouter) uploadLimit() int64 {
	if r.uploadMax > 0 {
		return r.uploadMax
	}
	return defaultUploadMaxBytes
}

// checkImagePixels 在解码前按头部宽高估算内存占用。
//
// 必须在 image.Decode 之前：解码本身才是 256MB 的来源，
// 事后再检查等于已经付过内存代价。
func checkImagePixels(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("图片尺寸非法")
	}
	if int64(width)*int64(height) > maxImagePixels {
		return fmt.Errorf("图片像素过大（上限 %d 万），请先压缩再上传", maxImagePixels/10000)
	}
	return nil
}

// isAllowedImageExt 判断扩展名是否在准入白名单内（jpg / png / gif / webp）。
//
// 用 switch 而不是包级 map：这张表决定"什么能落盘"，
// 全局可变等于运行时可被改写成允许任意扩展名。
// webp 是给"已经压过的素材"留的入口：服务端注册了 webp 解码，能照常校验像素。
func isAllowedImageExt(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	}
	return false
}

// UploadedFile 是图库里的一个条目。
type UploadedFile struct {
	URL   string `json:"url"`
	Size  int64  `json:"size"`
	Month string `json:"month"`
	Time  string `json:"time"`
}

// ListUploads 返回已上传的图片，供后台"从已上传里选"使用。
//
// 只列一层 data/uploads/YYYYMM/：目录结构是我们自己写的，
// 不做递归，避免有人塞了别的东西进来被当成素材展示。
func (r *AdminRouter) ListUploads(w http.ResponseWriter, _ *http.Request) {
	out, err := collectUploads(filepath.Join("data", "uploads"))
	if err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, map[string]any{"list": newestUploads(out)})
}

// collectUploads 列一层月份目录下的图片；根目录不存在视为空图库。
func collectUploads(root string) ([]UploadedFile, error) {
	months, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return []UploadedFile{}, nil
		}
		return nil, err
	}
	out := make([]UploadedFile, 0, 64)
	for _, m := range months {
		if m.IsDir() {
			out = append(out, monthUploads(root, m.Name())...)
		}
	}
	return out, nil
}

// monthUploads 列单个 YYYYMM 目录下的图片；读不到就整月跳过。
func monthUploads(root, month string) []UploadedFile {
	files, err := os.ReadDir(filepath.Join(root, month))
	if err != nil {
		return nil
	}
	out := make([]UploadedFile, 0, len(files))
	for _, f := range files {
		if uf, ok := toUploadedFile(month, f); ok {
			out = append(out, uf)
		}
	}
	return out
}

// toUploadedFile 过滤目录与非图片，拼出后台能直接用的条目。
func toUploadedFile(month string, f os.DirEntry) (UploadedFile, bool) {
	if f.IsDir() || !isAllowedImageExt(strings.ToLower(filepath.Ext(f.Name()))) {
		return UploadedFile{}, false
	}
	info, err := f.Info()
	if err != nil {
		return UploadedFile{}, false
	}
	return UploadedFile{
		URL:   "/uploads/" + month + "/" + f.Name(),
		Size:  info.Size(),
		Month: month,
		Time:  info.ModTime().Format("2006-01-02 15:04"),
	}, true
}

// newestUploads 按 URL 倒序（新的在前）并截到 maxListedUploads 条：
// 目录名是 YYYYMM、文件名前缀是时分秒，倒序即时间倒序。
func newestUploads(out []UploadedFile) []UploadedFile {
	sort.Slice(out, func(i, j int) bool { return out[i].URL > out[j].URL })
	if len(out) > maxListedUploads {
		out = out[:maxListedUploads]
	}
	return out
}

// rejectUpload 标记"请求本身有问题"：handler 把它翻成 400 + 具体文案，
// 其余错误按内部错误处理，不把落盘细节透给调用方。
type rejectUpload struct{ msg string }

func (e rejectUpload) Error() string { return e.msg }

// AdminUpload 处理后台的图片上传。
func (r *AdminRouter) Upload(w http.ResponseWriter, req *http.Request) {
	file, err := r.acceptUpload(w, req)
	if err != nil {
		var reject rejectUpload
		if errors.As(err, &reject) {
			transport.FailMsg(w, apierr.ParamInvalid, reject.msg)
			return
		}
		failInternal(w, req, "读取上传文件失败", err)
		return
	}
	defer func() { _ = file.Close() }()

	src, _, err := image.Decode(file)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "图片解码失败")
		return
	}
	month := time.Now().Format("200601")
	url, width, height, err := writeUpload(fitLongEdge(src, maxLongEdge), month)
	if err != nil {
		failInternal(w, req, "保存图片失败", err)
		return
	}
	transport.OK(w, map[string]string{
		"url":    url,
		"width":  fmt.Sprint(width),
		"height": fmt.Sprint(height),
	})
}

// acceptUpload 做完请求侧的全部校验，返回已复位到开头的文件。
func (r *AdminRouter) acceptUpload(w http.ResponseWriter, req *http.Request) (multipart.File, error) {
	limit := r.uploadLimit()
	req.Body = http.MaxBytesReader(w, req.Body, limit)
	// limit 来自配置 UPLOAD_MAX_BYTES（缺省 12MB），上面又用 MaxBytesReader
	// 把整个 body 掐在该值内，multipart 解析不会无界。
	if err := req.ParseMultipartForm(limit); err != nil { //nolint:gosec // limit 有界，见上
		return nil, rejectUpload{"文件太大或表单不合法"}
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		return nil, rejectUpload{"没有收到文件（字段名 file）"}
	}
	if err := checkUpload(file, header, limit); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// checkUpload 校验扩展名白名单与解码前的像素上限，并把文件复位到开头。
//
// 像素判定必须在 image.Decode 之前：解码本身才是那 256MB 的来源。
func checkUpload(file multipart.File, header *multipart.FileHeader, limit int64) error {
	if !isAllowedImageExt(strings.ToLower(filepath.Ext(header.Filename))) {
		return rejectUpload{"只支持 jpg / png / gif / webp"}
	}
	// 只读头部拿宽高：超大图在解码前就拒，不让它进 image.Decode
	cfg, _, err := image.DecodeConfig(io.LimitReader(file, limit))
	if err != nil {
		return rejectUpload{"这个文件不是有效图片"}
	}
	if err := checkImagePixels(cfg.Width, cfg.Height); err != nil {
		return rejectUpload{err.Error()}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return nil
}

// writeUpload 把处理后的图片落盘，返回可访问 URL 与最终尺寸。
//
// 文件名由服务端拼（时分秒 + 8 字节随机），扩展名按是否带透明通道决定：
// 用客户端传来的文件名会留下路径穿越与 double-extension 的口子。
func writeUpload(img image.Image, month string) (string, int, int, error) {
	dir := filepath.Join("data", "uploads", month)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", 0, 0, fmt.Errorf("创建上传目录失败: %w", err)
	}
	base, err := uploadBaseName()
	if err != nil {
		return "", 0, 0, err
	}
	outExt := ".jpg"
	if hasAlpha(img) {
		// 透明通道用 WebP：有损但保留 alpha，同样的 1600px 抠图比 PNG 小 85%~90%
		outExt = ".webp"
	}
	dst := filepath.Join(dir, base+outExt)
	// dst 全由服务端拼成：month 取自 time.Now，base 是时分秒 + 8 字节随机，
	// outExt 只有上面两个固定分支，客户端输入不参与路径。
	out, err := os.Create(dst) //nolint:gosec // dst 由服务端生成，不含客户端输入
	if err != nil {
		return "", 0, 0, fmt.Errorf("创建文件失败: %w", err)
	}
	defer func() { _ = out.Close() }()
	if err := encodeImage(out, img, outExt); err != nil {
		_ = os.Remove(dst)
		return "", 0, 0, fmt.Errorf("编码图片失败: %w", err)
	}
	return fmt.Sprintf("/uploads/%s/%s%s", month, base, outExt),
		img.Bounds().Dx(), img.Bounds().Dy(), nil
}

// uploadBaseName 生成文件名主干：时分秒 + 8 字节随机，撞名概率可忽略。
func uploadBaseName() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成文件名失败: %w", err)
	}
	return time.Now().Format("150405") + hex.EncodeToString(buf), nil
}

// encodeImage 按扩展名选编码器：带透明通道走 WebP(q82)，其余走 JPEG(q82)。
// 重新编码天然丢掉 EXIF，拍摄位置不会跟着图一起公开。
func encodeImage(w io.Writer, img image.Image, ext string) error {
	if ext == ".webp" {
		return webp.Encode(w, img, webp.Options{Quality: webpQuality, Method: webpMethod})
	}
	return jpeg.Encode(w, img, &jpeg.Options{Quality: jpegQuality})
}

// fitLongEdge 等比缩到长边不超过 limit；没超过就原样返回。
func fitLongEdge(src image.Image, limit int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	long := w
	if h > long {
		long = h
	}
	if long <= limit {
		return src
	}
	ratio := float64(limit) / float64(long)
	nw, nh := int(float64(w)*ratio+0.5), int(float64(h)*ratio+0.5)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return bilinear(src, nw, nh)
}

// bilinear 双线性缩放：stdlib 没有 resize，最近邻缩海报会出现锯齿，
// 这里自己算一次（后台单次上传的量级，几十毫秒足够）。
func bilinear(src image.Image, dw, dh int) image.Image {
	rs := resamplerOf(src, dw, dh)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			rs.blend(dst, x, y)
		}
	}
	return dst
}

// resampler 把源图与目标尺寸之间的映射收在一处，
// 免得逐像素调用要传一长串下标（参数个数也被限制在 5 个以内）。
type resampler struct {
	src    image.Image
	min    image.Point
	sw, sh int
	xRatio float64
	yRatio float64
}

func resamplerOf(src image.Image, dw, dh int) resampler {
	b := src.Bounds()
	return resampler{
		src:    src,
		min:    b.Min,
		sw:     b.Dx(),
		sh:     b.Dy(),
		xRatio: float64(b.Dx()) / float64(dw),
		yRatio: float64(b.Dy()) / float64(dh),
	}
}

// blend 算出目标像素 (x, y) 的双线性插值并写入 dst。
func (rs resampler) blend(dst *image.RGBA, x, y int) {
	x0, x1, dx := lerp(x, rs.xRatio, rs.sw)
	y0, y1, dy := lerp(y, rs.yRatio, rs.sh)
	sx, sy := rs.min.X, rs.min.Y

	r00, g00, b00, a00 := rs.src.At(sx+x0, sy+y0).RGBA()
	r10, g10, b10, a10 := rs.src.At(sx+x1, sy+y0).RGBA()
	r01, g01, b01, a01 := rs.src.At(sx+x0, sy+y1).RGBA()
	r11, g11, b11, a11 := rs.src.At(sx+x1, sy+y1).RGBA()

	mix := func(c00, c10, c01, c11 uint32) uint8 {
		top := float64(c00)*(1-dx) + float64(c10)*dx
		bot := float64(c01)*(1-dx) + float64(c11)*dx
		return uint8((top*(1-dy) + bot*dy) / 257)
	}
	off := dst.PixOffset(x, y)
	dst.Pix[off+0] = mix(r00, r10, r01, r11)
	dst.Pix[off+1] = mix(g00, g10, g01, g11)
	dst.Pix[off+2] = mix(b00, b10, b01, b11)
	dst.Pix[off+3] = mix(a00, a10, a01, a11)
}

// lerp 把目标下标 i 映射到源图相邻的两个下标与权重；越界一律夹到 n-1。
func lerp(i int, ratio float64, n int) (int, int, float64) {
	s := float64(i) * ratio
	i0 := int(s)
	if i0 >= n {
		i0 = n - 1
	}
	i1 := i0 + 1
	if i1 >= n {
		i1 = n - 1
	}
	return i0, i1, s - float64(i0)
}

// hasAlpha 判断是否有半透明像素：有就存 PNG，否则 JPEG 体积小得多。
func hasAlpha(img image.Image) bool {
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xffff {
				return true
			}
		}
	}
	return false
}
