package ticket

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/width"
)

// ClassicESCPos translates the built-in templates using the Telefax print
// format: raster artwork above printer-native GB18030 text.
func ClassicESCPos(layout Layout, paper Paper, opts PrintOptions) ([]byte, error) {
	if len(layout.Blocks) == 0 || layout.Blocks[0].Type != "header" {
		return nil, fmt.Errorf("classic ticket requires a header")
	}
	columns := paper.Columns()
	header, err := render(Layout{Version: layout.Version, Blocks: layout.Blocks[:1]}, paper, false)
	if err != nil {
		return nil, err
	}
	data := append([]byte{27, 64}, header.ESCPOS()...)
	rule := strings.Repeat("-", columns) + "\n"
	if layout.Blocks[0].Icon != "" {
		data = append(data, rule...)
	}
	for _, block := range layout.Blocks[1:] {
		switch block.Type {
		case "divider":
			data = append(data, rule...)
		case "qr":
			qr, err := Render(Layout{Blocks: []Block{block}}, paper)
			if err != nil {
				return nil, err
			}
			data = append(data, qr.ESCPOS()...)
		case "text":
			data, err = appendClassicText(data, block, columns)
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unsupported classic ticket block %q", block.Type)
		}
	}
	data = append(data, '\n')
	data = append(data, rule...)
	return append(data, opts.Tail()...), nil
}

func appendClassicText(data []byte, block Block, columns int) ([]byte, error) {
	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		if !gbkRepresentable(r) {
			// GB18030 needs four bytes for this character and the printer only
			// knows the two-byte table, so the extra bytes print as digits.
			return '?'
		}
		return r
	}, block.Text))
	if text == "" {
		return data, nil
	}
	size, bold := byte(0), byte(0)
	if block.Style == StyleBold || block.Style == StyleLarge {
		bold = 1
	}
	if block.Style == StyleLarge {
		columns, size = columns/2, 0x11
	}
	var wrapped strings.Builder
	cells := 0
	for _, r := range text {
		if r == '\n' {
			wrapped.WriteRune(r)
			cells = 0
			continue
		}
		n := 1
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n = 2
		}
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
			n = 0
		}
		if cells+n > columns {
			wrapped.WriteByte('\n')
			cells = 0
		}
		wrapped.WriteRune(r)
		cells += n
	}
	encoded, err := simplifiedchinese.GB18030.NewEncoder().String(wrapped.String())
	if err != nil {
		return nil, fmt.Errorf("encode ticket text: %w", err)
	}
	data = append(data, 27, 'a', alignment(block.Align), 27, 'E', bold, 29, '!', size)
	data = append(data, encoded...)
	return append(data, '\n', 27, 'E', 0, 29, '!', 0, 27, 'a', 0), nil
}

// gbkRepresentable reports whether the printer's two-byte Chinese table has a
// glyph for r. GB18030 falls back to four-byte codes outside GBK, and those
// carry ASCII digit bytes that the printer prints literally, so they must be
// filtered before reaching the wire.
func gbkRepresentable(r rune) bool {
	encoded, err := simplifiedchinese.GB18030.NewEncoder().String(string(r))
	if err != nil {
		return false
	}
	return len(encoded) <= 2
}

// alignment maps a layout alignment to ESC/POS ESC a n.
func alignment(align string) byte {
	switch align {
	case AlignCenter:
		return 1
	case AlignRight:
		return 2
	default:
		return 0
	}
}
