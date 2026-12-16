package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lunixbochs/vtclean"
	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/format"
	"github.com/wagoodman/dive/dive"
)

func TestImageDetails_RenderWritesBodyOnce(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("imageDetailsHeader", 0, 0, 60, 3, 0)
	body, _ := g.SetView("imageDetails", 0, 2, 60, 8, 0)
	body.Wrap = true

	inefficiencies := make([]dive.Inefficiency, 20)
	for i := range inefficiencies {
		inefficiencies[i] = dive.Inefficiency{Path: fmt.Sprintf("/file-%d", i), Count: 2, SizeBytes: 1000}
	}
	v := &ImageDetails{gui: g, body: body, header: header, imageName: "img", inefficiencies: inefficiencies}

	require.NoError(t, v.Render())
	lines := body.BufferLines()
	require.Contains(t, lines, "    2        1.0 kB  /file-19")
	require.Contains(t, body.Buffer(), "Potential wasted space: 20 kB")

	require.NoError(t, CursorStep(g, body, 12))
	_, oy := body.Origin()
	_, cy := body.Cursor()

	// moving between layers re-renders every pane, which must not rebuild the report or lose the scroll position
	require.NoError(t, v.Render())
	require.Equal(t, lines, body.BufferLines())
	_, oy2 := body.Origin()
	_, cy2 := body.Cursor()
	require.Equal(t, oy, oy2)
	require.Equal(t, cy, cy2)
}

func TestImageDetails_RenderEscapesPaths(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("imageDetailsHeader", 0, 0, 60, 3, 0)
	body, _ := g.SetView("imageDetails", 0, 2, 60, 12, 0)

	inefficiencies := []dive.Inefficiency{{Path: "/a\x1b]0;pwned\x07\b", Count: 2, SizeBytes: 1000}}
	v := &ImageDetails{gui: g, body: body, header: header, imageName: "img", inefficiencies: inefficiencies}

	require.NoError(t, v.Render())
	require.Contains(t, body.BufferLines(), `    2        1.0 kB  /a\x1b]0;pwned\a\b`)
}

func TestImageDetails_RenderUpdatesHeaderOnFocusAndResize(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("imageDetailsHeader", 0, 0, 60, 3, 0)
	body, _ := g.SetView("imageDetails", 0, 2, 60, 8, 0)
	v := &ImageDetails{gui: g, body: body, header: header, imageName: "img"}

	require.NoError(t, v.Render())
	unselected := header.BufferLines()[0]

	_, err := g.SetCurrentView(v.Name())
	require.NoError(t, err)
	require.NoError(t, v.Render())
	require.NotEqual(t, unselected, header.BufferLines()[0])

	_, err = g.SetView(header.Name(), 0, 0, 42, 3, 0)
	require.NoError(t, err)
	_, err = g.SetView(v.Name(), 0, 2, 42, 8, 0)
	require.NoError(t, err)
	require.NoError(t, v.Render())
	width, _ := body.Size()
	want := vtclean.Clean(strings.TrimSuffix(format.RenderHeader("Image Details", width, true), "\n"), false)
	require.Equal(t, want, header.BufferLines()[0])
}
