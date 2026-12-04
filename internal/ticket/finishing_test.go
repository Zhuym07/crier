package ticket

import (
	"bytes"
	"testing"
)

// TestPrintOptionsTail checks the two optional finishing commands documented in
// the printer manual: GS V 66 0 for the cutter and ESC B 1 2 for the beeper.
func TestPrintOptionsTail(t *testing.T) {
	cases := []struct {
		name string
		opts PrintOptions
		want []byte
	}{
		{"neither", PrintOptions{}, nil},
		{"cut only", PrintOptions{Cut: true}, []byte{29, 86, 66, 0}},
		{"beep only", PrintOptions{Beep: true}, []byte{27, 66, 1, 2}},
		{"both", PrintOptions{Cut: true, Beep: true}, []byte{29, 86, 66, 0, 27, 66, 1, 2}},
	}
	for _, tc := range cases {
		if got := tc.opts.Tail(); !bytes.Equal(got, tc.want) {
			t.Fatalf("%s: tail = % x, want % x", tc.name, got, tc.want)
		}
	}
}

// TestClassicESCPosRespectsPrintOptions makes sure the ticket body does not end
// with a cut when the cutter is disabled, and can beep instead.
func TestClassicESCPosRespectsPrintOptions(t *testing.T) {
	layout := Layout{Blocks: []Block{
		{Type: "header", Icon: "code", Title: "验证码"},
		{Type: "text", Text: "验证码  123456"},
	}}
	plain, err := ClassicESCPos(layout, DefaultPaper(), PrintOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasSuffix(plain, []byte{29, 86, 66, 0}) || bytes.HasSuffix(plain, []byte{27, 66, 1, 2}) {
		t.Fatalf("no finishing command expected: % x", plain[len(plain)-8:])
	}
	beep, err := ClassicESCPos(layout, DefaultPaper(), PrintOptions{Beep: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(beep, []byte{27, 66, 1, 2}) {
		t.Fatalf("beep command missing: % x", beep[len(beep)-8:])
	}
	both, err := ClassicESCPos(layout, DefaultPaper(), PrintOptions{Cut: true, Beep: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(both, []byte{29, 86, 66, 0, 27, 66, 1, 2}) {
		t.Fatalf("cut then beep expected: % x", both[len(both)-10:])
	}
}
