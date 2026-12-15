package options

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUIColors_PostLoad_resetsInvalidValues(t *testing.T) {
	c := DefaultUIColors()
	c.StatusSelectedBg = "blue"
	c.StatusSelectedFg = "not-a-color"
	c.CompareBottomBg = "bright-white"
	require.NoError(t, c.PostLoad())

	// valid values are kept, invalid ones fall back to the defaults
	assert.Equal(t, "blue", c.StatusSelectedBg)
	assert.Equal(t, DefaultUIColors().StatusSelectedFg, c.StatusSelectedFg)
	assert.Equal(t, DefaultUIColors().CompareBottomBg, c.CompareBottomBg)
}

func TestApplication_TUIPreferences_theme(t *testing.T) {
	a := DefaultApplication()
	a.UI.Colors.StatusSelectedBg = "blue"
	require.NoError(t, a.UI.Colors.PostLoad())

	theme := a.TUIPreferences().Theme
	assert.Equal(t, "blue", theme.StatusSelectedBg.String())
	assert.Equal(t, "magenta", DefaultApplication().TUIPreferences().Theme.StatusSelectedBg.String())
}
