package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
)

func BenchmarkRichText(b *testing.B) {
	for _, n := range []int{50, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := strings.Repeat("检查 #1234 的 *处理过程* 与 @demo 状态，See Task details.\n", n)
			b.SetBytes(int64(len(s)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				extractIssueRefIDs(s, false)
				splitRichSegmentsFull(s, false, false, nil)
				markupWithContext(s, richContext{})
			}
		})
	}
}

func BenchmarkDecodeLargePNG(b *testing.B) {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4000, 4000)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := decodePicture(buf.Bytes())
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUniqueRichText(b *testing.B) {
	var src strings.Builder
	for i := range 500 {
		fmt.Fprintf(&src, "检查 #%d 的 *处理过程* 与 @demo 状态，See Task details %d.\n", 1000+i, i)
	}
	s := src.String()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		extractIssueRefIDs(s, false)
		splitRichSegmentsFull(s, false, false, nil)
		markupWithContext(s, richContext{})
	}
}
