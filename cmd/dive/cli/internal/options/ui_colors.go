package options

import (
	"github.com/anchore/clio"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/format"
	"github.com/wagoodman/dive/internal/log"
)

var _ interface {
	clio.PostLoader
	clio.FieldDescriber
} = (*UIColors)(nil)

// UIColors provides configuration for the colors used by the TUI. Values are black, red, green, yellow, blue,
// magenta, cyan, white, or default (the terminal's own color).
type UIColors struct {
	StatusSelectedFg string `yaml:"status-selected-fg" mapstructure:"status-selected-fg"`
	StatusSelectedBg string `yaml:"status-selected-bg" mapstructure:"status-selected-bg"`
	CompareTopBg     string `yaml:"compare-top-bg" mapstructure:"compare-top-bg"`
	CompareBottomBg  string `yaml:"compare-bottom-bg" mapstructure:"compare-bottom-bg"`
}

func DefaultUIColors() UIColors {
	theme := format.DefaultTheme()
	return UIColors{
		StatusSelectedFg: theme.StatusSelectedFg.String(),
		StatusSelectedBg: theme.StatusSelectedBg.String(),
		CompareTopBg:     theme.CompareTopBg.String(),
		CompareBottomBg:  theme.CompareBottomBg.String(),
	}
}

func (c *UIColors) DescribeFields(descriptions clio.FieldDescriptionSet) {
	descriptions.Add(&c.StatusSelectedFg, "text color of the selected key hint in the footer bar")
	descriptions.Add(&c.StatusSelectedBg, "background color of the selected key hint in the footer bar")
	descriptions.Add(&c.CompareTopBg, "background color of the top layer in layer comparisons")
	descriptions.Add(&c.CompareBottomBg, "background color of the bottom layer in layer comparisons")
}

// PostLoad resets invalid colors to their defaults so a bad value can't stop the TUI from starting.
func (c *UIColors) PostLoad() error {
	def := DefaultUIColors()
	check := func(field *string, fallback string, name string) {
		if _, err := format.ParseColor(*field); err != nil {
			log.Warnf("ui.colors.%s: %v, resetting to default %q", name, err, fallback)
			*field = fallback
		}
	}
	check(&c.StatusSelectedFg, def.StatusSelectedFg, "status-selected-fg")
	check(&c.StatusSelectedBg, def.StatusSelectedBg, "status-selected-bg")
	check(&c.CompareTopBg, def.CompareTopBg, "compare-top-bg")
	check(&c.CompareBottomBg, def.CompareBottomBg, "compare-bottom-bg")
	return nil
}

// Theme returns the parsed colors. Values are validated by PostLoad, so the defaults fill in anything unparsable.
func (c UIColors) Theme() format.Theme {
	def := format.DefaultTheme()
	parse := func(s string, fallback format.Color) format.Color {
		if col, err := format.ParseColor(s); err == nil {
			return col
		}
		return fallback
	}
	return format.Theme{
		StatusSelectedFg: parse(c.StatusSelectedFg, def.StatusSelectedFg),
		StatusSelectedBg: parse(c.StatusSelectedBg, def.StatusSelectedBg),
		CompareTopBg:     parse(c.CompareTopBg, def.CompareTopBg),
		CompareBottomBg:  parse(c.CompareBottomBg, def.CompareBottomBg),
	}
}
