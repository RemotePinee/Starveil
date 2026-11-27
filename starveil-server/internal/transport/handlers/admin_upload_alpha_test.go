package handlers

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/gen2brain/webp"
)

// TestEncodeAlphaImageKeepsTransparency 透明图必须落 WebP 且 alpha 不丢。
//
// 这条钉的是预告页主视觉：换成有损 WebP 后体积从 2MB 级降到 0.2MB 级，
// 但如果编码器把 alpha 压掉，抠图会变成黑底方块——比"图大"严重得多。
func TestEncodeAlphaImageKeepsTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			// 左半边全透明，右半边不透明红
			if x < 32 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 40, A: 255})
		}
	}
	if !hasAlpha(img) {
		t.Fatal("含透明像素的图应判定为带 alpha")
	}

	var buf bytes.Buffer
	if err := encodeImage(&buf, img, ".webp"); err != nil {
		t.Fatalf("WebP 编码失败: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("编码结果为空")
	}

	back, err := webp.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("WebP 回读失败: %v", err)
	}
	if _, _, _, a := back.At(4, 4).RGBA(); a != 0 {
		t.Fatalf("透明像素的 alpha 被破坏: %d", a)
	}
	if _, _, _, a := back.At(60, 60).RGBA(); a != 0xffff {
		t.Fatalf("不透明像素应保持不透明，实际 %d", a)
	}
}

// TestOpaqueImageHasNoAlpha 全不透明的 PNG 不该被当成透明图（否则白多一倍体积）。
func TestOpaqueImageHasNoAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	if hasAlpha(img) {
		t.Fatal("全不透明的图不应判定为带 alpha")
	}
}
