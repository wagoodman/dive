package format

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fatih/color"
)

// Color is a parsed terminal color, usable as a foreground or background.
type Color struct {
	spec string // the value as written by the user, e.g. "magenta" or "#89b4fa"
	fg   string // SGR parameters for the foreground, empty when unset
	bg   string // SGR parameters for the background, empty when unset
}

// ansiNames are the colors gocui can draw. dive's TUI runs gocui in its 8-color output mode, which ignores bright
// colors and misreads 256-color and hex escape codes, so these (and "default") are the only accepted values.
// They use the terminal's own palette, so a terminal theme still decides the exact shades.
var ansiNames = map[string]int{
	"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
}

// ParseColor parses one of black, red, green, yellow, blue, magenta, cyan or white, or "default" for the
// terminal's own color.
func ParseColor(s string) (Color, error) {
	spec := strings.ToLower(strings.TrimSpace(s))
	if spec == "default" {
		return Color{spec: spec, fg: "39", bg: "49"}, nil
	}
	index, ok := ansiNames[spec]
	if !ok {
		return Color{}, fmt.Errorf("invalid color %q: use one of black, red, green, yellow, blue, magenta, cyan, white, or default", s)
	}
	return Color{spec: spec, fg: strconv.Itoa(30 + index), bg: strconv.Itoa(40 + index)}, nil
}

// String returns the color as the user wrote it.
func (c Color) String() string {
	return c.spec
}

// Theme holds the colors of the styled parts of the TUI. Each field is a color role.
type Theme struct {
	// StatusSelectedFg and StatusSelectedBg style the selected key hint in the footer bar.
	StatusSelectedFg Color
	StatusSelectedBg Color
	// CompareTopBg and CompareBottomBg are the background colors of the layer comparison markers.
	CompareTopBg    Color
	CompareBottomBg Color
}

// DefaultTheme is the look dive has always had.
func DefaultTheme() Theme {
	must := func(s string) Color {
		c, err := ParseColor(s)
		if err != nil {
			panic(err)
		}
		return c
	}
	return Theme{
		StatusSelectedFg: must("white"),
		StatusSelectedBg: must("magenta"),
		CompareTopBg:     must("magenta"),
		CompareBottomBg:  must("green"),
	}
}

// ApplyTheme sets the colors used when rendering the TUI. Unset roles keep their default color.
// It must be called before the TUI starts drawing.
func ApplyTheme(t Theme) {
	def := DefaultTheme()
	if t.StatusSelectedFg.spec == "" {
		t.StatusSelectedFg = def.StatusSelectedFg
	}
	if t.StatusSelectedBg.spec == "" {
		t.StatusSelectedBg = def.StatusSelectedBg
	}
	if t.CompareTopBg.spec == "" {
		t.CompareTopBg = def.CompareTopBg
	}
	if t.CompareBottomBg.spec == "" {
		t.CompareBottomBg = def.CompareBottomBg
	}

	StatusSelected = styled(t.StatusSelectedFg.fg, t.StatusSelectedBg.bg)
	StatusControlSelected = styled(t.StatusSelectedFg.fg, t.StatusSelectedBg.bg, "1")
	CompareTop = styled(t.CompareTopBg.bg)
	CompareBottom = styled(t.CompareBottomBg.bg)
}

// styled returns a formatter that wraps text in the given SGR parameters, empty parameters are skipped.
// Like the fatih/color formatters it returns plain text when color is disabled.
func styled(params ...string) func(...any) string {
	var set []string
	for _, p := range params {
		if p != "" {
			set = append(set, p)
		}
	}
	return func(a ...any) string {
		text := fmt.Sprint(a...)
		if color.NoColor || len(set) == 0 {
			return text
		}
		return "\x1b[" + strings.Join(set, ";") + "m" + text + "\x1b[0m"
	}
}
