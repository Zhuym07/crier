package ticket

import (
	"bytes"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TestGBKRepresentableSeparatesTwoByteFromFourByte pins down the difference the
// printer cares about: GBK characters are two bytes, everything else needs a
// four-byte GB18030 fallback whose digit bytes print as literal text.
func TestGBKRepresentableSeparatesTwoByteFromFourByte(t *testing.T) {
	for _, r := range []rune{'中', '·', '…', '→', '，', 'A'} {
		if !gbkRepresentable(r) {
			t.Fatalf("%q should be printable with the two-byte table", r)
		}
	}
	// U+2022 encodes as 81 36 a6 31, which is what printed "6 1" on paper.
	for _, r := range []rune{'•', '✓', '🎉'} {
		if gbkRepresentable(r) {
			t.Fatalf("%q needs a four-byte sequence and must be filtered", r)
		}
	}
}

// TestClassicESCPosFiltersFourByteCharacters makes sure no four-byte GB18030
// sequence can reach the printer, whatever an email or an AI summary contains.
func TestClassicESCPosFiltersFourByteCharacters(t *testing.T) {
	data, err := ClassicESCPos(Layout{Blocks: []Block{
		{Type: "header", Title: "公告通知", Icon: "notice"},
		{Type: "text", Text: "• 已完成 ✓ 明天见 🎉"},
	}}, DefaultPaper(), PrintOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte{0x81, 0x36}) || bytes.Contains(data, []byte{0x81, 0x37}) {
		t.Fatal("four-byte GB18030 lead bytes reached the printer")
	}
	expected, err := simplifiedchinese.GB18030.NewEncoder().String("? 已完成 ? 明天见 ?")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(expected)) {
		rows := int(data[6]) | int(data[7])<<8
		height := int(data[8]) | int(data[9])<<8
		body := data[10+rows*height:]
		t.Fatalf("unsupported characters should become '?', body = % x (%q)", body, body)
	}
}
