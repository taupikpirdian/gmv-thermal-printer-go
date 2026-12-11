package desktop

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Colors use Windows COLORREF (0x00bbggrr).
type textStyle struct {
	fg, bg        uint32
	bold, reverse bool
}
type span struct {
	x, y, cells int
	text        string
	style       textStyle
}

var palette = [16]uint32{
	0x0c0c0c, 0x3131c5, 0x0ea113, 0x009cc1,
	0xda3700, 0x981788, 0xdd963a, 0xcccccc,
	0x767676, 0x5656e7, 0x0cc616, 0xa5f1f9,
	0xff783b, 0x9e00b4, 0xd6d661, 0xf2f2f2,
}

func rgb(r, g, b int) uint32 { return uint32(r&255) | uint32(g&255)<<8 | uint32(b&255)<<16 }
func indexedColor(n int) uint32 {
	if n < 16 {
		return palette[max(0, n)]
	}
	if n >= 232 {
		v := 8 + (min(n, 255)-232)*10
		return rgb(v, v, v)
	}
	n -= 16
	levels := [6]int{0, 95, 135, 175, 215, 255}
	return rgb(levels[n/36], levels[n/6%6], levels[n%6])
}

func applySGR(s textStyle, seq string) textStyle {
	values := strings.Split(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m"), ";")
	for i := 0; i < len(values); i++ {
		n, _ := strconv.Atoi(values[i])
		switch {
		case n == 0:
			s = textStyle{fg: palette[7], bg: palette[0]}
		case n == 1:
			s.bold = true
		case n == 22:
			s.bold = false
		case n == 7:
			s.reverse = true
		case n == 27:
			s.reverse = false
		case n == 39:
			s.fg = palette[7]
		case n == 49:
			s.bg = palette[0]
		case n >= 30 && n <= 37:
			s.fg = palette[n-30]
		case n >= 40 && n <= 47:
			s.bg = palette[n-40]
		case n >= 90 && n <= 97:
			s.fg = palette[n-90+8]
		case n >= 100 && n <= 107:
			s.bg = palette[n-100+8]
		case n == 38 || n == 48:
			var c uint32
			if i+2 < len(values) && values[i+1] == "5" {
				index, _ := strconv.Atoi(values[i+2])
				c = indexedColor(max(0, min(255, index)))
				i += 2
			} else if i+4 < len(values) && values[i+1] == "2" {
				r, _ := strconv.Atoi(values[i+2])
				g, _ := strconv.Atoi(values[i+3])
				b, _ := strconv.Atoi(values[i+4])
				c = rgb(r, g, b)
				i += 4
			} else {
				continue
			}
			if n == 38 {
				s.fg = c
			} else {
				s.bg = c
			}
		}
	}
	return s
}

// Parse the existing Bubble Tea view, preserving its layout, ANSI colors and
// grapheme widths. No terminal emulation or extra UI model is introduced.
func layoutFrame(frame string) []span {
	style := textStyle{fg: palette[7], bg: palette[0]}
	var spans []span
	x, y := 0, 0
	for len(frame) > 0 {
		seq, width, n, _ := ansi.DecodeSequence(frame, 0, nil)
		if n == 0 {
			break
		}
		frame = frame[n:]
		switch {
		case seq == "\n":
			x = 0
			y++
		case seq == "\r":
			x = 0
		case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
			style = applySGR(style, seq)
		case width > 0:
			spans = append(spans, span{x: x, y: y, cells: width, text: seq, style: style})
			x += width
		}
	}
	return spans
}
