package dive

import (
	"context"
	"strings"
	"testing"

	"github.com/wagoodman/dive/internal/imagefixture"
)

func TestAnalyze_NegativeLayerSizeClampedToZero(t *testing.T) {
	img := imagefixture.LoadSpec(t, imagefixture.Spec{
		Format: imagefixture.OCISave,
		Layers: [][]imagefixture.Entry{
			{{Name: "data", Content: strings.Repeat("a", 1000)}},
			{{Name: "data", Content: strings.Repeat("b", 1000)}},
		},
	})
	img.Layers[1].Metadata.Size = -1

	analysis, err := Analyze(context.Background(), "neg-size", img)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if analysis.Layers[1].Size != 0 {
		t.Fatalf("expected negative LayerMetadata.Size to be clamped to 0, got %d", analysis.Layers[1].Size)
	}
	if analysis.SizeBytes != analysis.Layers[0].Size {
		t.Fatalf("expected total SizeBytes=%d to match non-negative layer size %d", analysis.SizeBytes, analysis.Layers[0].Size)
	}
}
