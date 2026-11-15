// 后台图片上传。
//
// 苹果 CMS 的后台到处都能传图（轮播、快捷入口背景、广告素材），
// 新后台之前只让运营填 URL，等于把"先把图传到别处"外包给用户。
// 这里补统一入口：POST /admin/api/upload（multipart，字段名 file），
// 存到 data/uploads/YYYYMM/，返回 {"url": "/uploads/..."}；
// 该前缀已由 router 用 http.FileServer 暴露。
//
// 不做原图落盘：手机截图动辄 3–8MB、海报常见 2160 宽，直接存会让首屏拖慢。
// 策略：长边超过 maxLongEdge 就等比缩到该尺寸，带透明通道输出 PNG，
// 其余转 JPEG(q82)，同时丢弃 EXIF（重新编码即天然剥离，避免泄露拍摄位置）。
package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

const (
	// uploadMaxBytes 单张 12MB：够放未压缩的手机截图，再大就该先处理了。
	uploadMaxBytes = 12 << 20
	// maxLongEdge 长边上限：1600 在 2x 屏上做封面/横幅都够清楚。
	maxLongEdge = 1600
	// jpegQuality 82：体积与观感的分界点，海报肉眼看不出差别。
	jpegQuality = 82
)

var allowedImageExt = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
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
	root := filepath.Join("data", "uploads")
	months, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		transport.Fail(w, apierr.Internal)
		return
	}
	out := make([]UploadedFile, 0, 64)
	for _, m := range months {
		if !m.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, m.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !allowedImageExt[strings.ToLower(filepath.Ext(f.Name()))] {
				continue
			}
			info, err := f.Info()
			if err != nil {
				continue
			}
			out = append(out, UploadedFile{
				URL:   "/uploads/" + m.Name() + "/" + f.Name(),
				Size:  info.Size(),
				Month: m.Name(),
				Time:  info.ModTime().Format("2006-01-02 15:04"),
			})
		}
	}
	// 新的排前面：目录名是 YYYYMM，文件名前缀是时分秒
	sort.Slice(out, func(i, j int) bool { return out[i].URL > out[j].URL })
	if len(out) > 300 {
		out = out[:300]
	}
	transport.OK(w, map[string]any{"list": out})
}

// AdminUpload 处理后台的图片上传。
func (r *AdminRouter) Upload(w http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(w, req.Body, uploadMaxBytes)
	if err := req.ParseMultipartForm(uploadMaxBytes); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "文件太大或表单不合法")
		return
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "没有收到文件（字段名 file）")
		return
	}
	defer func() { _ = file.Close() }()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedImageExt[ext] {
		transport.FailMsg(w, apierr.ParamInvalid, "只支持 jpg / png / gif")
		return
	}

	// 先解一次配置：超大图直接拒，避免解码阶段吃满内存
	cfg, _, err := image.DecodeConfig(io.LimitReader(file, uploadMaxBytes))
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "这个文件不是有效图片")
		return
	}
	if cfg.Width > 8192 || cfg.Height > 8192 {
		transport.FailMsg(w, apierr.ParamInvalid, "图片尺寸过大（上限 8192px）")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}

	src, _, err := image.Decode(file)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "图片解码失败")
		return
	}
	scaled := fitLongEdge(src, maxLongEdge)

	month := time.Now().Format("200601")
	dir := filepath.Join("data", "uploads", month)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}

	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	base := time.Now().Format("150405") + hex.EncodeToString(buf)

	outExt := ".jpg"
	if hasAlpha(scaled) {
		outExt = ".png"
	}
	dst := filepath.Join(dir, base+outExt)
	out, err := os.Create(dst)
	if err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	defer func() { _ = out.Close() }()

	if outExt == ".png" {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		err = enc.Encode(out, scaled)
	} else {
		err = jpeg.Encode(out, scaled, &jpeg.Options{Quality: jpegQuality})
	}
	if err != nil {
		_ = os.Remove(dst)
		transport.Fail(w, apierr.Internal)
		return
	}

	transport.OK(w, map[string]string{
		"url":    fmt.Sprintf("/uploads/%s/%s%s", month, base, outExt),
		"width":  fmt.Sprint(scaled.Bounds().Dx()),
		"height": fmt.Sprint(scaled.Bounds().Dy()),
	})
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
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xRatio := float64(sw) / float64(dw)
	yRatio := float64(sh) / float64(dh)

	for y := 0; y < dh; y++ {
		sy := float64(y) * yRatio
		y0 := int(sy)
		if y0 >= sh {
			y0 = sh - 1
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		dy := sy - float64(y0)
		for x := 0; x < dw; x++ {
			sx := float64(x) * xRatio
			x0 := int(sx)
			if x0 >= sw {
				x0 = sw - 1
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			dx := sx - float64(x0)

			r00, g00, b00, a00 := src.At(sb.Min.X+x0, sb.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(sb.Min.X+x1, sb.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(sb.Min.X+x0, sb.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(sb.Min.X+x1, sb.Min.Y+y1).RGBA()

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
	}
	return dst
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
