package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/shaping"
	"github.com/rivo/uniseg"
	"golang.org/x/image/math/fixed"
)

// Noto Color Emoji is distributed under the SIL Open Font License; see fonts/emoji/LICENSE.
//
//go:embed fonts/emoji/NotoColorEmoji.ttf
var emojiFontBytes []byte

type emojiGlyph struct {
	png                    []byte
	width, height, advance float64
}
type emojiResult struct {
	glyph emojiGlyph
	err   error
}

var emojiState struct {
	sync.Mutex
	face   *font.Face
	shaper shaping.HarfbuzzShaper
	cache  map[string]emojiResult
	err    error
}

// emojiImage shapes an entire grapheme cluster, including ZWJ and flag sequences.
// The lock protects the font face and HarfBuzz buffers, which are mutable.
func emojiImage(cluster string) (emojiGlyph, error) {
	emojiState.Lock()
	defer emojiState.Unlock()
	if emojiState.cache == nil {
		emojiState.cache = map[string]emojiResult{}
		emojiState.face, emojiState.err = font.ParseTTF(bytes.NewReader(emojiFontBytes))
		if emojiState.err == nil {
			emojiState.face.SetPpem(109, 109)
		}
	}
	if result, ok := emojiState.cache[cluster]; ok {
		return result.glyph, result.err
	}
	if emojiState.err != nil {
		return emojiGlyph{}, emojiState.err
	}
	rs := []rune(cluster)
	out := emojiState.shaper.Shape(shaping.Input{Text: rs, RunEnd: len(rs), Face: emojiState.face, Direction: di.DirectionLTR, Size: fixed.I(100)})
	var glyph emojiGlyph
	var err error
	if len(out.Glyphs) != 1 || out.Glyphs[0].GlyphID == 0 {
		err = fmt.Errorf("ký tự hoặc chuỗi %q chưa được hỗ trợ", cluster)
	} else {
		g := out.Glyphs[0]
		bitmap, ok := emojiState.face.GlyphData(g.GlyphID).(font.GlyphBitmap)
		if !ok || bitmap.Format != font.PNG {
			err = fmt.Errorf("ký tự hoặc chuỗi %q chưa có ảnh glyph", cluster)
		} else {
			glyph = emojiGlyph{png: bitmap.Data, width: float64(g.Width) / 6400, height: -float64(g.Height) / 6400, advance: float64(g.Advance) / 6400}
			if glyph.width <= 0 || glyph.height <= 0 || glyph.advance <= 0 {
				err = fmt.Errorf("kích thước glyph không hợp lệ: %q", cluster)
			}
		}
	}
	if len(emojiState.cache) < 4096 {
		emojiState.cache[cluster] = emojiResult{glyph, err}
	}
	return glyph, err
}

type textSegment struct {
	text  string
	emoji bool
}

func splitEmoji(text string) []textSegment {
	var result []textSegment
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			result = append(result, textSegment{text: plain.String()})
			plain.Reset()
		}
	}
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		cluster := g.Str()
		emoji := false
		for _, r := range cluster {
			if r > 0xffff || r == 0xfe0f || r == 0x20e3 || defaultEmojiPresentation(r) {
				emoji = true
				break
			}
		}
		if strings.ContainsRune(cluster, 0xfe0e) && []rune(cluster)[0] <= 0xffff {
			emoji = false
		}
		if emoji {
			flush()
			result = append(result, textSegment{text: cluster, emoji: true})
		} else {
			plain.WriteString(cluster)
		}
	}
	flush()
	return result
}
func actualTextHex(text string) string {
	var b strings.Builder
	b.WriteString("FEFF")
	for _, v := range utf16.Encode([]rune(text)) {
		fmt.Fprintf(&b, "%04X", v)
	}
	return b.String()
}
