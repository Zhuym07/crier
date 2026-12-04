// Package ticket turns a declarative layout into one-bit print data.
//
// A plugin describes what its receipt looks like; this package owns how the
// dots are produced. Nothing outside this package may emit raster data, so
// every ticket keeps the same paper width, font set and ink threshold.
package ticket

// Layout is one complete receipt body. Version allows later schema changes
// without silently misreading an older plugin's output.
type Layout struct {
	Version int     `json:"version,omitempty"`
	Blocks  []Block `json:"blocks"`
}

// Block is one element of a layout. A block's meaning is chosen by Type; the
// fields a type ignores stay empty.
type Block struct {
	Type string `json:"type"`

	// text
	Text  string `json:"text,omitempty"`
	Style string `json:"style,omitempty"` // normal | bold | large | dim
	Align string `json:"align,omitempty"` // left | center | right

	// kv (one label/value row), rows (many of them)
	Key  string `json:"key,omitempty"`
	Val  string `json:"val,omitempty"`
	Rows []Row  `json:"rows,omitempty"`

	// divider
	Dash bool `json:"dash,omitempty"`

	// spacer
	Dots int `json:"dots,omitempty"`

	// header
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// Icon selects the category glyph drawn beside the header title, matching
	// the original Telefax header artwork: event, deadline, submission,
	// notice, code, todo, bill, ad, sender, general. Empty keeps the plain
	// centred header; any other value falls back to the envelope.
	Icon string `json:"icon,omitempty"`
	// Meta is a short timestamp shown at the right edge of the header when it
	// fits beside the title, otherwise on its own line above the subtitle.
	Meta string `json:"meta,omitempty"`

	// qr
	Data string `json:"data,omitempty"`

	// image: base64-encoded PNG or JPEG
	Image string `json:"image,omitempty"`

	// box
	Blocks []Block `json:"blocks,omitempty"`
}

// Row is a label/value pair inside a kv block.
type Row struct {
	Key string `json:"key"`
	Val string `json:"val"`
}

// PrintOptions are the finishing steps appended to every ticket. The printer
// manual defines both commands: GS V 66 0 feeds to the cutting position and
// cuts, and ESC B 1 2 beeps once for 100 ms.
type PrintOptions struct {
	Cut  bool
	Beep bool
}

// Tail encodes the finishing commands. It must follow a newline so the cutter
// runs at the start of a line, which is when ESC/POS accepts it.
func (o PrintOptions) Tail() []byte {
	var out []byte
	if o.Cut {
		out = append(out, 29, 86, 66, 0)
	}
	if o.Beep {
		out = append(out, 27, 66, 1, 2)
	}
	return out
}

// Paper is the printable geometry of one roll.
type Paper struct {
	// Width is the printable width in dots. A 58 mm head is 384.
	Width int
	// MaxHeight bounds the canvas; content beyond it is clipped.
	MaxHeight int
}

// Paper widths in dots at 203 dpi, the resolution both supported rolls use.
const (
	Paper58 = 384 // 48 mm printable area on a 58 mm roll
	Paper80 = 576 // 72 mm printable area on an 80 mm roll
)

// DefaultPaper matches the 58 mm printers this project targets.
func DefaultPaper() Paper {
	return Paper{Width: Paper58, MaxHeight: 4096}
}

// PaperFor turns a configured dot width into a canvas size. Unknown or missing
// widths fall back to the 58 mm roll, so older settings files keep working.
func PaperFor(width int) Paper {
	paper := DefaultPaper()
	if width == Paper80 {
		paper.Width = Paper80
	}
	return paper
}

// Columns is the number of half-width ESC/POS cells on one line: the resident
// CJK font is 24 dots tall and a full-width glyph spans 24 dots (two cells of
// 12), which gives 32 columns at 384 dots and 48 at 576.
func (p Paper) Columns() int {
	if p.Width <= 0 {
		return Paper58 / 12
	}
	return p.Width / 12
}
