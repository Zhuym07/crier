package ticket

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestClassicESCPosUsesNativeTextAfterRasterHeader(t *testing.T) {
	data, err := ClassicESCPos(Layout{Blocks: []Block{
		{Type: "header", Icon: "code", Title: "验证码"},
		{Type: "text", Style: StyleBold, Text: strings.Repeat("中", 17) + "\x1b\x00\n尾"},
		{Type: "divider", Dash: true},
		{Type: "text", Style: StyleLarge, Text: "验证码  123456"},
	}}, DefaultPaper(), PrintOptions{Cut: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{27, 64, 29, 118, 48, 0, 48, 0}) {
		t.Fatalf("unexpected raster header: % x", data[:min(10, len(data))])
	}
	rows := int(data[8]) | int(data[9])<<8
	body := data[10+48*rows:]
	encoded, err := simplifiedchinese.GB18030.NewEncoder().String(strings.Repeat("中", 16) + "\n中\n尾\n")
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(strings.Repeat("-", 32)+"\n"), 27, 'a', 0, 27, 'E', 1, 29, '!', 0)
	want = append(want, encoded...)
	if !bytes.HasPrefix(body, want) || !bytes.Contains(body, []byte{29, '!', 0x11}) || !bytes.HasSuffix(body, []byte{29, 86, 66, 0}) {
		t.Fatalf("unexpected native body: % x", body)
	}
}

// TestClassicESCPos80mmFillsTheWiderRoll checks the 80 mm roll: a 576 dot
// header and 48 column text lines, so Chinese wording is not wrapped at 32.
func TestClassicESCPos80mmFillsTheWiderRoll(t *testing.T) {
	paper := PaperFor(Paper80)
	if paper.Width != 576 || paper.Columns() != 48 {
		t.Fatalf("80 mm paper = %+v, columns %d", paper, paper.Columns())
	}
	data, err := ClassicESCPos(Layout{Blocks: []Block{
		{Type: "header", Icon: "event", Title: "日程提醒", Meta: "11-27 10:33"},
		{Type: "text", Text: strings.Repeat("中", 24)},
	}}, paper, PrintOptions{Cut: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := int(data[8]) | int(data[9])<<8
	if got := (int(data[6]) | int(data[7])<<8) * 8; got != Paper80 {
		t.Fatalf("raster width = %d, want %d", got, Paper80)
	}
	body := data[10+rows*72:]
	if !bytes.HasPrefix(body, []byte(strings.Repeat("-", 48)+"\n")) {
		t.Fatalf("divider is not 48 columns: %q", body[:52])
	}
	// 24 full-width characters fit one 48 column line, so the text is not split.
	encoded, err := simplifiedchinese.GB18030.NewEncoder().String(strings.Repeat("中", 24) + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(encoded)) {
		t.Fatalf("24 Chinese characters should stay on one line")
	}
	if !bytes.HasSuffix(body, []byte{29, 86, 66, 0}) {
		t.Fatalf("missing cut command")
	}
}
