package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/vivaui/viva/gfx"
)

// Two small images may decode together. A large source reserves both slots.
// Charge up to eight bytes per source pixel plus the bounded BGRA output.
const decodeBudget = 128 << 20

var decodeSlots = make(chan struct{}, 2)
var reserveDecode = make(chan struct{}, 1)

func acquireDecode(ctx context.Context, n int) (func(), error) {
	select {
	case reserveDecode <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-reserveDecode }()
	held := 0
	release := func() {
		for held > 0 {
			<-decodeSlots
			held--
		}
	}
	for held < n {
		select {
		case decodeSlots <- struct{}{}:
			held++
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func decodePicture(data []byte) (gfx.Bitmap, error) {
	return decodePictureContext(context.Background(), data)
}

func decodePictureContext(ctx context.Context, data []byte) (gfx.Bitmap, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 16000000 {
		return gfx.Bitmap{}, errors.New("图片格式无效或尺寸过大")
	}
	pixels := cfg.Width * cfg.Height
	slots := 1
	if pixels*8+min(pixels, maxPreviewPixels)*4 > decodeBudget/2 {
		slots = 2
	}
	release, err := acquireDecode(ctx, slots)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	defer release()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return gfx.Bitmap{}, errors.New("图片解码失败")
	}
	if err := ctx.Err(); err != nil {
		return gfx.Bitmap{}, err
	}
	scale := max(1.0, float64(cfg.Width)/float64(maxPreviewWidth), float64(cfg.Height)/float64(maxPreviewHeight))
	w, h := max(1, int(math.Round(float64(cfg.Width)/scale))), max(1, int(math.Round(float64(cfg.Height)/scale)))
	if w*h > maxPreviewPixels {
		ps := math.Sqrt(float64(w*h) / float64(maxPreviewPixels))
		w = max(1, int(float64(w)/ps))
		h = max(1, int(float64(h)/ps))
	}
	b := gfx.Bitmap{Width: w, Height: h, Stride: w * 4, Pix: make([]byte, w*h*4)}
	bounds := img.Bounds()
	minX, minY := bounds.Min.X, bounds.Min.Y
	if w == cfg.Width && h == cfg.Height {
		copyBitmap1to1(&b, img, minX, minY, w, h)
		return b, nil
	}
	if w*2 == cfg.Width && h*2 == cfg.Height {
		switch src := img.(type) {
		case *image.RGBA:
			halfSize(&b, src.Pix, src.Stride, false)
			return b, nil
		case *image.NRGBA:
			halfSize(&b, src.Pix, src.Stride, true)
			return b, nil
		}
	}
	downsampleBoxFilter(&b, img, minX, minY, cfg.Width, cfg.Height, w, h)
	return b, nil
}

func copyBitmap1to1(b *gfx.Bitmap, img image.Image, minX, minY, w, h int) {
	switch src := img.(type) {
	case *image.RGBA:
		for y := range h {
			rowOff := (minY + y - src.Rect.Min.Y) * src.Stride
			colOff := (minX - src.Rect.Min.X) * 4
			dstOff := y * w * 4
			for x := range w {
				si := rowOff + colOff + x*4
				di := dstOff + x*4
				b.Pix[di] = src.Pix[si+2]
				b.Pix[di+1] = src.Pix[si+1]
				b.Pix[di+2] = src.Pix[si]
				b.Pix[di+3] = src.Pix[si+3]
			}
		}
	case *image.NRGBA:
		for y := range h {
			rowOff := (minY + y - src.Rect.Min.Y) * src.Stride
			colOff := (minX - src.Rect.Min.X) * 4
			dstOff := y * w * 4
			for x := range w {
				si := rowOff + colOff + x*4
				di := dstOff + x*4
				a := uint32(src.Pix[si+3])
				if a == 255 {
					b.Pix[di] = src.Pix[si+2]
					b.Pix[di+1] = src.Pix[si+1]
					b.Pix[di+2] = src.Pix[si]
					b.Pix[di+3] = 255
				} else if a == 0 {
					b.Pix[di], b.Pix[di+1], b.Pix[di+2], b.Pix[di+3] = 0, 0, 0, 0
				} else {
					rr := ((uint32(src.Pix[si]) * 0x101 * a) / 0xff) >> 8
					gg := ((uint32(src.Pix[si+1]) * 0x101 * a) / 0xff) >> 8
					bb := ((uint32(src.Pix[si+2]) * 0x101 * a) / 0xff) >> 8
					b.Pix[di] = byte(bb)
					b.Pix[di+1] = byte(gg)
					b.Pix[di+2] = byte(rr)
					b.Pix[di+3] = byte(a)
				}
			}
		}
	case *image.YCbCr:
		for y := range h {
			sy := minY + y
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x
				yi := src.YOffset(sx, sy)
				ci := src.COffset(sx, sy)
				rr, gg, bb := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				di := dstOff + x*4
				b.Pix[di] = bb
				b.Pix[di+1] = gg
				b.Pix[di+2] = rr
				b.Pix[di+3] = 255
			}
		}
	default:
		for y := range h {
			sy := minY + y
			dstOff := y * w * 4
			for x := range w {
				red, g, blue, alpha := img.At(minX+x, sy).RGBA()
				di := dstOff + x*4
				b.Pix[di], b.Pix[di+1], b.Pix[di+2], b.Pix[di+3] = byte(blue>>8), byte(g>>8), byte(red>>8), byte(alpha>>8)
			}
		}
	}
}

// downsampleBoxFilter 使用区域平均缩小图像，输出预乘 Alpha 的 BGRA 像素，
// 避免最近邻采样跳像素导致截图文字锯齿与线条失真。
func downsampleBoxFilter(b *gfx.Bitmap, img image.Image, minX, minY, srcW, srcH, dstW, dstH int) {
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)
	rgbaSrc, isRGBA := img.(*image.RGBA)
	nrgbaSrc, isNRGBA := img.(*image.NRGBA)
	ycbcrSrc, isYCbCr := img.(*image.YCbCr)

	for dy := range dstH {
		sy0 := float64(dy) * scaleY
		sy1 := min(float64(dy+1)*scaleY, float64(srcH))
		iy0 := max(0, int(math.Floor(sy0)))
		iy1 := min(srcH, int(math.Ceil(sy1)))
		dstOff := dy * dstW * 4
		for dx := range dstW {
			sx0 := float64(dx) * scaleX
			sx1 := min(float64(dx+1)*scaleX, float64(srcW))
			ix0 := max(0, int(math.Floor(sx0)))
			ix1 := min(srcW, int(math.Ceil(sx1)))

			var sumR, sumG, sumB, sumA, sumW float64
			for iy := iy0; iy < iy1; iy++ {
				wy := min(float64(iy+1), sy1) - max(float64(iy), sy0)
				if wy <= 0 {
					continue
				}
				sy := minY + iy
				for ix := ix0; ix < ix1; ix++ {
					wx := min(float64(ix+1), sx1) - max(float64(ix), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					sx := minX + ix
					var rr, gg, bb, aa float64
					switch {
					case isRGBA:
						si := (sy-rgbaSrc.Rect.Min.Y)*rgbaSrc.Stride + (sx-rgbaSrc.Rect.Min.X)*4
						rr = float64(rgbaSrc.Pix[si])
						gg = float64(rgbaSrc.Pix[si+1])
						bb = float64(rgbaSrc.Pix[si+2])
						aa = float64(rgbaSrc.Pix[si+3])
					case isNRGBA:
						si := (sy-nrgbaSrc.Rect.Min.Y)*nrgbaSrc.Stride + (sx-nrgbaSrc.Rect.Min.X)*4
						aa = float64(nrgbaSrc.Pix[si+3])
						af := aa / 255.0
						rr = float64(nrgbaSrc.Pix[si]) * af
						gg = float64(nrgbaSrc.Pix[si+1]) * af
						bb = float64(nrgbaSrc.Pix[si+2]) * af
					case isYCbCr:
						yi := ycbcrSrc.YOffset(sx, sy)
						ci := ycbcrSrc.COffset(sx, sy)
						r8, g8, b8 := color.YCbCrToRGB(ycbcrSrc.Y[yi], ycbcrSrc.Cb[ci], ycbcrSrc.Cr[ci])
						rr, gg, bb, aa = float64(r8), float64(g8), float64(b8), 255
					default:
						r16, g16, b16, a16 := img.At(sx, sy).RGBA()
						rr = float64(r16) / 257.0
						gg = float64(g16) / 257.0
						bb = float64(b16) / 257.0
						aa = float64(a16) / 257.0
					}
					sumR += rr * w
					sumG += gg * w
					sumB += bb * w
					sumA += aa * w
					sumW += w
				}
			}
			di := dstOff + dx*4
			if sumW <= 0 {
				continue
			}
			b.Pix[di] = byte(min(max(math.Round(sumB/sumW), 0), 255))
			b.Pix[di+1] = byte(min(max(math.Round(sumG/sumW), 0), 255))
			b.Pix[di+2] = byte(min(max(math.Round(sumR/sumW), 0), 255))
			b.Pix[di+3] = byte(min(max(math.Round(sumA/sumW), 0), 255))
		}
	}
}

// Exact 2x reduction needs four samples with equal weights. Premultiply
// straight-alpha samples before averaging to avoid color fringes.
func halfSize(b *gfx.Bitmap, pix []byte, stride int, straight bool) {
	for y := range b.Height {
		top := pix[2*y*stride:]
		bottom := top[stride:]
		dst := b.Pix[y*b.Stride:]
		for x := range b.Width {
			i, j := x*8, x*4
			a, b0, c, d := int(top[i+3]), int(top[i+7]), int(bottom[i+3]), int(bottom[i+7])
			sum := a + b0 + c + d
			dst[j+3] = byte((sum + 2) / 4)
			if sum == 0 {
				continue
			}
			for k := range 3 {
				p := i + k
				if straight && sum < 1020 {
					dst[j+2-k] = byte((int(top[p])*a + int(top[p+4])*b0 + int(bottom[p])*c + int(bottom[p+4])*d + 510) / 1020)
				} else {
					dst[j+2-k] = byte((int(top[p]) + int(top[p+4]) + int(bottom[p]) + int(bottom[p+4]) + 2) / 4)
				}
			}
		}
	}
}
