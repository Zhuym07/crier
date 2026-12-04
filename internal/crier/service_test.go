package crier

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Zhuym07/crier/internal/ticket"
)

func TestTestTicket(t *testing.T) {
	opts := ticket.PrintOptions{Cut: true}
	data, err := printData(testLayout(), ticket.DefaultPaper(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{27, 64, 29, 118, 48, 0, 48, 0}) {
		t.Fatalf("invalid ESC/POS header: %x", data[:min(len(data), 10)])
	}
	h := int(data[8]) + int(data[9])*256
	// ESC @, the raster command, the 3 line feeds and the finishing tail.
	want := 2 + 8 + 48*h + 3 + len(opts.Tail())
	if h == 0 || len(data) != want {
		t.Fatalf("raster height %d gives %d bytes, want %d", h, len(data), want)
	}
	if !bytes.HasSuffix(data, opts.Tail()) {
		t.Fatalf("missing finishing tail: % x", data[len(data)-8:])
	}
}

func TestPluginControlsAI(t *testing.T) {
	cfg := AIConfig{Enabled: true}
	layout := ticket.Layout{Blocks: []ticket.Block{{Type: "text", Text: "plugin layout"}}}
	got, err := prepare(context.Background(), event{Layout: &layout, AI: "summarize"}, cfg, true)
	if err != nil || got.Blocks[0].Text != "plugin layout" {
		t.Fatalf("plugin layout: %+v, %v", got, err)
	}
	got, err = prepare(context.Background(), event{Template: "reminder", Title: "title", Body: "original", AI: "summarize"}, cfg, false)
	if err != nil || !strings.Contains(got.Blocks[1].Text, "original") {
		t.Fatalf("template without AI permission: %+v, %v", got, err)
	}
}
