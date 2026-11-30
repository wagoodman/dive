package view

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/cmd/dive/cli/internal/options"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui"
	"github.com/wagoodman/dive/dive"
	"github.com/wagoodman/dive/internal/imagefixture"
)

func TestFileTree_RequestedSizeUsesPaneWidth(t *testing.T) {
	v := &FileTree{requestedWidthRatio: 0.7}

	width := v.RequestedSize(200)
	require.NotNil(t, width)
	require.Equal(t, 140, *width)
}

func TestFileTree_toggleAttributesKeepsRowsInPane(t *testing.T) {
	// go test has no terminal, color would otherwise be off and the selected row looks like any other
	noColor := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = noColor })

	analysis, err := dive.Analyze(context.Background(), "test-docker-image", imagefixture.Load(t, "test-docker-image"))
	require.NoError(t, err)

	for _, attrs := range []bool{true, false} {
		t.Run(fmt.Sprintf("attributes=%v", attrs), func(t *testing.T) {
			opts := options.DefaultApplication()
			require.NoError(t, opts.UI.Keybinding.PostLoad())
			prefs := opts.TUIPreferences()
			prefs.ShowFiletreeAttributes = attrs
			g := newTestGui(t)
			v, err := newFileTreeView(g, tui.Config{Analysis: analysis, Preferences: prefs}, 0)
			require.NoError(t, err)

			// the tree column as the layout manager places it on an 80x25 screen
			layout := func() { require.NoError(t, v.Layout(g, 7, -1, 80, 24)) }
			layout()
			require.NoError(t, v.OnLayoutChange())

			// toggling renders right away, the next layout only moves the header and the tree top (the column area is
			// unchanged, so there is no OnLayoutChange)
			require.NoError(t, v.toggleAttributes())
			layout()

			_, rows := v.view.Size()
			var lines int
			for _, l := range v.view.BufferLines() {
				if strings.TrimSpace(l) != "" {
					lines++
				}
			}
			require.Equal(t, rows, lines, "the tree should fill the pane, but no further")

			// the cursor's last reachable row is one you can see (the selected row is the reverse video one)
			for v.vm.CursorDown() {
			}
			require.NoError(t, v.vm.Render())
			selected := slices.IndexFunc(strings.Split(v.vm.Buffer.String(), "\n"), func(l string) bool {
				return strings.Contains(l, "\x1b[7;1m")
			})
			require.NotEqual(t, -1, selected, "no selected row")
			require.Less(t, selected, rows)
		})
	}
}
