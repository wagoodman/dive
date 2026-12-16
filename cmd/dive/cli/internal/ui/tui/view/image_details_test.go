package view

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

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

func TestImageDetails_FirstRenderAllocationScaling(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("imageDetailsHeader", 0, 0, 60, 3, 0)
	body, _ := g.SetView("imageDetails", 0, 2, 60, 12, 0)

	bytesPerRender := func(rows int) int64 {
		inefficiencies := make([]dive.Inefficiency, rows)
		for i := range inefficiencies {
			inefficiencies[i] = dive.Inefficiency{
				Path: fmt.Sprintf("/usr/share/test-image/file-%05d", i), Count: 2, SizeBytes: 1000,
			}
		}
		v := &ImageDetails{gui: g, body: body, header: header, imageName: "img", inefficiencies: inefficiencies}

		return testing.Benchmark(func(b *testing.B) {
			for b.Loop() {
				body.Clear() // Exercise body generation on each render.
				if err := v.Render(); err != nil {
					b.Fatal(err)
				}
			}
		}).AllocedBytesPerOp()
	}

	// Four times as many rows should allocate far less than the 16x growth
	// from copying the report for each added row. Measure bytes to avoid timing noise.
	small, large := bytesPerRender(256), bytesPerRender(1024)
	require.Less(t, large, 8*small, "bytes per render grew from %d to %d", small, large)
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
