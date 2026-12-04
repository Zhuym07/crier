package crier

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"

	"github.com/Zhuym07/crier/internal/ticket"
)

func testService(t *testing.T) *Service {
	t.Helper()
	return &Service{dir: t.TempDir(), queue: queue{Cursors: make(map[string]string)}}
}

// TestPaperSettingDrivesPreviewAndTicketWidth covers the 80 mm upgrade path:
// the saved setting must reach both the raster preview and the classic ticket.
func TestPaperSettingDrivesPreviewAndTicketWidth(t *testing.T) {
	s := testService(t)
	if got := s.Config().Paper; got != ticket.Paper58 {
		t.Fatalf("default paper = %d, want %d", got, ticket.Paper58)
	}
	cfg := s.Config()
	cfg.Paper = ticket.Paper80
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if got := s.Config().Paper; got != ticket.Paper80 {
		t.Fatalf("saved paper = %d, want %d", got, ticket.Paper80)
	}

	preview, err := s.TestPreview()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(preview, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Dx(); got != ticket.Paper80 {
		t.Fatalf("preview width = %d, want %d", got, ticket.Paper80)
	}

	data, err := ticket.ClassicESCPos(testLayout(), s.paper(), s.printOptions())
	if err != nil {
		t.Fatal(err)
	}
	header := data[2:] // skip ESC @
	if got := (int(header[4]) | int(header[5])<<8) * 8; got != ticket.Paper80 {
		t.Fatalf("ticket raster width = %d, want %d", got, ticket.Paper80)
	}
}

func TestSaveRejectsUnknownPaperWidth(t *testing.T) {
	s := testService(t)
	cfg := s.Config()
	cfg.Paper = 999
	if err := s.Save(cfg); err == nil {
		t.Fatal("unknown paper width must be rejected")
	}
}
