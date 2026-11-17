package view

import (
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
