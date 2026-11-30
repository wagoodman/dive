package view

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/viewmodel"
	"github.com/wagoodman/dive/dive"
)

func TestLayerDetails_RenderFoldsCarriageReturns(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("layerDetailsHeader", 0, 0, 60, 3, 0)
	body, _ := g.SetView("layerDetails", 0, 2, 60, 12, 0)

	v := &LayerDetails{
		gui:          g,
		header:       header,
		body:         body,
		CurrentLayer: viewmodel.NewLayers([]dive.Layer{{Command: "RUN echo hello\rbye\r\nnext\nlast"}})[0],
	}
	require.NoError(t, v.Render())

	// every line break, CR or not, starts a new row and nothing gets overwritten
	require.Subset(t, body.BufferLines(), []string{"RUN echo hello", "bye", "next", "last"})
}

func TestLayerDetails_RenderEscapesControlCharacters(t *testing.T) {
	g := newTestGui(t)
	header, _ := g.SetView("layerDetailsHeader", 0, 0, 80, 3, 0)
	body, _ := g.SetView("layerDetails", 0, 2, 80, 12, 0)

	layer := viewmodel.NewLayers([]dive.Layer{{Command: "RUN a\x1b]0;pwned\x07b\bc\x1b[31mred\nnext\n\tindented"}})[0]
	layer.Names = []string{"tag\x1b[31m\a"}
	v := &LayerDetails{gui: g, header: header, body: body, CurrentLayer: layer}
	require.NoError(t, v.Render())

	// an OSC title, a bell, a backspace and a color all show as text, the newline still starts a row
	lines := body.BufferLines()
	require.Contains(t, lines, `RUN a\x1b]0;pwned\ab\bc\x1b[31mred`)
	require.Contains(t, lines, "next")
	// tabs indent heredocs and are left for gocui to expand
	require.NotContains(t, strings.Join(lines, "\n"), `\t`)
	require.Contains(t, strings.Join(lines, "\n"), "indented")
	require.Contains(t, lines, `Tags:   tag\x1b[31m\a`)
}
