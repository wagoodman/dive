package app

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/awesome-gocui/gocui"
	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/cmd/dive/cli/internal/options"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui"
	"github.com/wagoodman/dive/dive"
	"github.com/wagoodman/dive/internal/imagefixture"
)

// newTestApp lays out the app on a simulated screen without running the main loop
func newTestApp(t *testing.T, prefs ...func(*tui.Preferences)) *app {
	analysis, err := dive.Analyze(context.Background(), "test-docker-image", imagefixture.Load(t, "test-docker-image"))
	require.NoError(t, err)

	opts := options.DefaultApplication()
	require.NoError(t, opts.UI.Keybinding.PostLoad())
	p := opts.TUIPreferences()
	for _, fn := range prefs {
		fn(&p)
	}

	g, err := gocui.NewGui(gocui.OutputSimulator, true)
	require.NoError(t, err)
	t.Cleanup(g.Close)

	a, err := newApp(g, tui.Config{Analysis: analysis, Preferences: p})
	require.NoError(t, err)
	require.NoError(t, a.layout.Layout(g))
	return a
}

func TestController_filterFocus(t *testing.T) {
	a := newTestApp(t)
	c := a.controller

	// focus the tree, then open the filter from there
	require.NoError(t, c.ToggleView())
	require.Equal(t, c.views.Tree.Name(), a.gui.CurrentView().Name())

	require.NoError(t, c.ToggleFilterView())
	require.Equal(t, c.views.Filter.Name(), a.gui.CurrentView().Name())
	require.Same(t, c.views.Filter, c.views.Status.CurrentView())

	// closing goes back to the tree, not the layer view
	require.NoError(t, c.CloseFilterView())
	require.Equal(t, c.views.Tree.Name(), a.gui.CurrentView().Name())
	require.Same(t, c.views.Tree, c.views.Status.CurrentView())
}

func TestController_toggleViewFromFilter(t *testing.T) {
	a := newTestApp(t)
	c := a.controller

	// tab while typing a filter goes to the tree it filters
	require.NoError(t, c.ToggleFilterView())
	require.Equal(t, c.views.Filter.Name(), a.gui.CurrentView().Name())
	require.NoError(t, c.ToggleView())
	require.Equal(t, c.views.Tree.Name(), a.gui.CurrentView().Name())
	require.Same(t, c.views.Tree, c.views.Status.CurrentView())
}

func TestController_toggleView(t *testing.T) {
	a := newTestApp(t)
	c := a.controller

	// any pane in the left column goes to the tree
	for _, name := range []string{c.views.Layer.Name(), c.views.LayerDetails.Name(), c.views.ImageDetails.Name()} {
		_, err := a.gui.SetCurrentView(name)
		require.NoError(t, err)
		require.NoError(t, c.ToggleView())
		require.Equal(t, c.views.Tree.Name(), a.gui.CurrentView().Name(), "from %s", name)
	}

	// and the tree goes back to the layer pane
	require.NoError(t, c.ToggleView())
	require.Equal(t, c.views.Layer.Name(), a.gui.CurrentView().Name())
}

func TestController_extractNoticeStaysOnOneRow(t *testing.T) {
	a := newTestApp(t)
	c := a.controller

	// a missing path fails the extract, the notice still names it
	require.NoError(t, c.onFileTreeViewExtract("/no\nsuch"))

	status, err := a.gui.View(c.views.Status.Name())
	require.NoError(t, err)
	require.Contains(t, status.BufferLines()[0], `extract of /no\nsuch failed`)
}

func TestController_extractNoticeEscapesPath(t *testing.T) {
	a := newTestApp(t)
	c := a.controller

	require.NoError(t, c.onFileTreeViewExtract("/a\x1b]0;pwned\a\x1b[31mred"))

	status, err := a.gui.View(c.views.Status.Name())
	require.NoError(t, err)
	require.Contains(t, status.BufferLines()[0], `extract of /a\x1b]0;pwned\a\x1b[31mred failed`)
}

func TestController_extractSuccessNotice(t *testing.T) {
	a := newTestApp(t)
	c := a.controller
	dst := t.TempDir()
	t.Chdir(dst)

	require.NoError(t, c.onFileTreeViewExtract("/etc/passwd"))

	status, err := a.gui.View(c.views.Status.Name())
	require.NoError(t, err)
	require.Contains(t, status.BufferLines()[0], "extracted /etc/passwd to "+dst)
}

func TestLayout_treeEndsAboveFooter(t *testing.T) {
	cases := []struct {
		width, height int
		filter        bool
	}{
		{width: 80, height: 25},
		// the layer column ends at 3*(rows/3), so here it ends above the tree
		{width: 120, height: 24},
		{width: 80, height: 25, filter: true},
		{width: 120, height: 25, filter: true},
	}
	for _, tc := range cases {
		for _, attrs := range []bool{true, false} {
			t.Run(fmt.Sprintf("%dx%d/filter=%v/attributes=%v", tc.width, tc.height, tc.filter, attrs), func(t *testing.T) {
				a := newTestApp(t, func(p *tui.Preferences) { p.ShowFiletreeAttributes = attrs })
				c := a.controller
				resize(t, a.gui, tc.width, tc.height)
				footer := c.views.Status.Name()
				if tc.filter {
					require.NoError(t, c.ToggleFilterView())
					footer = c.views.Filter.Name()
				}
				require.NoError(t, a.layout.Layout(a.gui))

				tree, err := a.gui.View(c.views.Tree.Name())
				require.NoError(t, err)
				top, err := a.gui.View(footer)
				require.NoError(t, err)

				// the tree's (invisible) bottom border is the footer's first row, so its last row is right above it
				_, _, _, treeBottom := tree.Dimensions()
				_, footerTop, footerRight, _ := top.Dimensions()
				require.Equal(t, footerTop+1, treeBottom)
				require.Equal(t, tc.width, footerRight, "laid out at the wrong size")

				// the tree fills the pane, but no further
				_, rows := tree.Size()
				require.Equal(t, rows, nonEmptyLines(tree))
			})
		}
	}
}

// resize changes the size gocui reports for the simulated screen (always 80x25). gocui has no setter, only the
// main loop refreshes the size from the screen.
func resize(t *testing.T, g *gocui.Gui, width, height int) {
	t.Helper()
	gui := reflect.ValueOf(g).Elem()
	for name, n := range map[string]int{"maxX": width, "maxY": height} {
		f := gui.FieldByName(name)
		require.True(t, f.IsValid(), "gocui.Gui has no %s field", name)
		reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().SetInt(int64(n))
	}
}

// nonEmptyLines counts the rows of v that show something
func nonEmptyLines(v *gocui.View) int {
	var lines int
	for _, l := range v.BufferLines() {
		if strings.TrimSpace(l) != "" {
			lines++
		}
	}
	return lines
}

func TestLayout_treeFillsNarrowScreen(t *testing.T) {
	a := newTestApp(t)
	c := a.controller
	resize(t, a.gui, 80, 25)
	require.NoError(t, a.layout.Layout(a.gui))

	// under 89 columns the tree takes the rest of the screen, nothing is left blank on the right
	tree, err := a.gui.View(c.views.Tree.Name())
	require.NoError(t, err)
	_, _, treeRight, _ := tree.Dimensions()
	require.Equal(t, 80, treeRight)
}
