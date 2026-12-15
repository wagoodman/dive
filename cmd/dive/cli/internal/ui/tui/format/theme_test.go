package format

import (
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseColor_valid(t *testing.T) {
	tests := []struct {
		in, fg, bg string
	}{
		{"black", "30", "40"},
		{"magenta", "35", "45"},
		{"Magenta", "35", "45"},
		{"  white ", "37", "47"},
		{"default", "39", "49"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			c, err := ParseColor(tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.fg, c.fg)
			assert.Equal(t, tt.bg, c.bg)
		})
	}
}

// the gocui 8-color mode can't draw these, so they must be rejected rather than rendered as garbage
func TestParseColor_invalid(t *testing.T) {
	for _, in := range []string{"", "purple", "bright-white", "9", "200", "#89b4fa", "#fff"} {
		t.Run(in, func(t *testing.T) {
			_, err := ParseColor(in)
			assert.Error(t, err)
		})
	}
}

func withColor(t *testing.T, enabled bool) {
	t.Helper()
	prev := color.NoColor
	color.NoColor = !enabled
	t.Cleanup(func() {
		color.NoColor = prev
		ApplyTheme(DefaultTheme())
	})
}

func mustParse(t *testing.T, s string) Color {
	t.Helper()
	c, err := ParseColor(s)
	require.NoError(t, err)
	return c
}

func TestApplyTheme_defaultMatchesOriginalStyles(t *testing.T) {
	withColor(t, true)
	ApplyTheme(DefaultTheme())

	// the escape codes dive has always emitted for these styles
	assert.Equal(t, "\x1b[37;45mhelp\x1b[0m", StatusSelected("help"))
	assert.Equal(t, "\x1b[37;45;1mhelp\x1b[0m", StatusControlSelected("help"))
	assert.Equal(t, "\x1b[45mtop\x1b[0m", CompareTop("top"))
	assert.Equal(t, "\x1b[42mbottom\x1b[0m", CompareBottom("bottom"))
}

func TestApplyTheme_customColors(t *testing.T) {
	withColor(t, true)
	theme := DefaultTheme()
	theme.StatusSelectedFg = mustParse(t, "black")
	theme.StatusSelectedBg = mustParse(t, "blue")
	theme.CompareBottomBg = mustParse(t, "yellow")
	ApplyTheme(theme)

	assert.Equal(t, "\x1b[30;44mhelp\x1b[0m", StatusSelected("help"))
	assert.Equal(t, "\x1b[30;44;1mhelp\x1b[0m", StatusControlSelected("help"))
	assert.Equal(t, "\x1b[43mbottom\x1b[0m", CompareBottom("bottom"))
}

func TestApplyTheme_unsetRolesKeepDefaults(t *testing.T) {
	withColor(t, true)
	ApplyTheme(Theme{}) // e.g. preferences built without a theme

	assert.Equal(t, "\x1b[37;45mhelp\x1b[0m", StatusSelected("help"))
	assert.Equal(t, "\x1b[42mbottom\x1b[0m", CompareBottom("bottom"))
}

func TestApplyTheme_noColorIsPlain(t *testing.T) {
	withColor(t, false)
	ApplyTheme(DefaultTheme())

	assert.Equal(t, "help", StatusSelected("help"))
	assert.Equal(t, "top", CompareTop("top"))
}
