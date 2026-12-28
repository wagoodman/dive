package dive

import (
	"archive/tar"
	"context"
	"strings"
	"testing"

	"github.com/anchore/stereoscope/pkg/filetree"
	"github.com/anchore/stereoscope/pkg/image"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/internal/imagefixture"
)

func TestAnalyze_IncompleteLayer(t *testing.T) {
	tree := filetree.New()
	tests := []struct {
		name  string
		layer *image.Layer
		want  string
	}{
		{name: "missing layer", want: "layer 1 is nil"},
		{name: "missing diff tree", layer: &image.Layer{SquashedTree: tree}, want: "layer 1 has no diff tree"},
		{name: "missing squashed tree", layer: &image.Layer{Tree: tree}, want: "layer 1 has no squashed tree"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := &image.Image{
				Layers: []*image.Layer{
					{Tree: tree, SquashedTree: tree},
					tt.layer,
				},
			}
			analysis, err := Analyze(context.Background(), "incomplete", img)
			require.EqualError(t, err, tt.want)
			assert.Nil(t, analysis)
		})
	}
}

func TestAnalyze_Efficiency(t *testing.T) {
	tests := []struct {
		fixture        string
		efficiency     float64
		inefficiencies []Inefficiency
	}{
		{
			// every copy but the one left in the image is waste, all of big.bin since it ends up removed, and
			// equal sizes are ordered by path
			fixture:    "duplicate-files-across-layers",
			efficiency: 4000.0 / 38000.0,
			inefficiencies: []Inefficiency{
				{Path: "/var/cache/big.bin", Count: 4, SizeBytes: 30000},
				{Path: "/var/cache/medium.bin", Count: 2, SizeBytes: 3000},
				{Path: "/var/cache/tie-a", Count: 2, SizeBytes: 500},
				{Path: "/var/cache/tie-b", Count: 2, SizeBytes: 500},
			},
		},
		{
			// a removed file is wasted at its original size, and so is every file under a removed dir, even when
			// the dir is made again later
			fixture:    "file-and-dir-whiteouts",
			efficiency: 75.0 / 1575.0,
			inefficiencies: []Inefficiency{
				{Path: "/data/olddir/nested/y", Count: 2, SizeBytes: 600},
				{Path: "/data/olddir/x", Count: 2, SizeBytes: 500},
				{Path: "/data/remove.txt", Count: 2, SizeBytes: 400},
			},
		},
		{
			// an opaque dir removes the lower files it hides
			fixture:    "opaque-whiteout-dir",
			efficiency: 55.0 / 655.0,
			inefficiencies: []Inefficiency{
				{Path: "/etc/app/sub/c.conf", Count: 2, SizeBytes: 300},
				{Path: "/etc/app/b.conf", Count: 2, SizeBytes: 200},
				{Path: "/etc/app/a.conf", Count: 2, SizeBytes: 100},
			},
		},
		{
			// a whiteout of a path no lower layer has is skipped, the rest of the layer still counts
			fixture:    "whiteout-missing-target",
			efficiency: 200.0 / 300.0,
			inefficiencies: []Inefficiency{
				{Path: "/opt/a", Count: 2, SizeBytes: 100},
			},
		},
		{
			// hardlinks are 0 bytes, as in the tar header, and a file over a symlink leaves no bytes behind
			fixture:    "hardlink-and-symlink",
			efficiency: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			analysis, err := Analyze(context.Background(), tt.fixture, imagefixture.Load(t, tt.fixture))
			require.NoError(t, err)

			assert.InDelta(t, tt.efficiency, analysis.Efficiency, 1e-12)
			assert.Equal(t, tt.inefficiencies, analysis.Inefficiencies)

			var wasted uint64
			for _, ineff := range tt.inefficiencies {
				wasted += ineff.SizeBytes
			}
			assert.Equal(t, wasted, analysis.WastedBytes)
		})
	}
}

func TestAnalyze_WasteIsWhatTheFinalImageCannotReach(t *testing.T) {
	data := func(content string) []imagefixture.Entry {
		return []imagefixture.Entry{{Name: "data", Content: content}}
	}
	tests := []struct {
		name          string
		layers        [][]imagefixture.Entry
		wasted        uint64
		efficiency    float64
		wastedPercent float64
	}{
		{
			name:          "rewritten unchanged",
			layers:        [][]imagefixture.Entry{data(strings.Repeat("a", 1000)), data(strings.Repeat("a", 1000))},
			wasted:        1000,
			efficiency:    0.5,
			wastedPercent: 1,
		},
		{
			name:          "grown",
			layers:        [][]imagefixture.Entry{data(strings.Repeat("a", 10)), data(strings.Repeat("a", 100))},
			wasted:        10,
			efficiency:    100.0 / 110.0,
			wastedPercent: 0.1,
		},
		{
			name: "removed then added back",
			layers: [][]imagefixture.Entry{
				data(strings.Repeat("a", 1000)),
				{{Name: ".wh.data"}},
				data(strings.Repeat("b", 1000)),
			},
			wasted:        1000,
			efficiency:    0.5,
			wastedPercent: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := imagefixture.LoadSpec(t, imagefixture.Spec{Format: imagefixture.OCISave, Layers: tt.layers})
			analysis, err := Analyze(context.Background(), "spec", img)
			require.NoError(t, err)

			require.Len(t, analysis.Inefficiencies, 1)
			assert.Equal(t, tt.wasted, analysis.Inefficiencies[0].SizeBytes)
			assert.Equal(t, tt.wasted, analysis.WastedBytes)
			assert.InDelta(t, tt.efficiency, analysis.Efficiency, 1e-12)
			assert.InDelta(t, tt.wastedPercent, analysis.WastedUserPercent, 1e-12)
		})
	}
}

func TestAnalyze_EmptyPathsAreNotWaste(t *testing.T) {
	// empty files and dirs repeated in every layer have no bytes to waste
	layer := []imagefixture.Entry{
		{Name: "etc/", Type: tar.TypeDir},
		{Name: "etc/empty.conf"},
		{Name: "var/empty/", Type: tar.TypeDir},
	}
	img := imagefixture.LoadSpec(t, imagefixture.Spec{
		Format: imagefixture.OCISave,
		Layers: [][]imagefixture.Entry{layer, layer, layer},
	})
	analysis, err := Analyze(context.Background(), "spec", img)
	require.NoError(t, err)
	assert.Empty(t, analysis.Inefficiencies)
	assert.Zero(t, analysis.WastedBytes)
	assert.Equal(t, 1.0, analysis.Efficiency)
}

func TestAnalyze_RemovedDirs(t *testing.T) {
	base := []imagefixture.Entry{
		{Name: "data/", Type: tar.TypeDir},
		{Name: "data/tmp/", Type: tar.TypeDir},
		{Name: "data/tmp/a", Content: strings.Repeat("a", 1000)},
		{Name: "data/tmp/b", Content: strings.Repeat("b", 1000)},
	}
	tests := []struct {
		name  string
		upper []imagefixture.Entry
		// wasted maps each removed path to its wasted bytes
		wasted map[string]uint64
	}{
		{
			name:   "dir whiteout",
			upper:  []imagefixture.Entry{{Name: "data/", Type: tar.TypeDir}, {Name: "data/.wh.tmp"}},
			wasted: map[string]uint64{"/data/tmp/a": 1000, "/data/tmp/b": 1000},
		},
		{
			name: "opaque dir keeps what the layer adds back",
			upper: []imagefixture.Entry{
				{Name: "data/", Type: tar.TypeDir},
				{Name: "data/tmp/", Type: tar.TypeDir},
				{Name: "data/tmp/.wh..wh..opq"},
				{Name: "data/tmp/a", Content: "A"},
			},
			wasted: map[string]uint64{"/data/tmp/a": 1000, "/data/tmp/b": 1000},
		},
		{
			name: "dir replaced by a symlink",
			upper: []imagefixture.Entry{
				{Name: "data/", Type: tar.TypeDir},
				{Name: "data/tmp", Type: tar.TypeSymlink, Linkname: "/tmp"},
			},
			wasted: map[string]uint64{"/data/tmp/a": 1000, "/data/tmp/b": 1000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := imagefixture.LoadSpec(t, imagefixture.Spec{
				Format: imagefixture.OCISave,
				Layers: [][]imagefixture.Entry{base, tt.upper},
			})
			analysis, err := Analyze(context.Background(), "spec", img)
			require.NoError(t, err)

			got := map[string]uint64{}
			for _, ineff := range analysis.Inefficiencies {
				got[ineff.Path] = ineff.SizeBytes
			}
			assert.Equal(t, tt.wasted, got)
			assert.Less(t, analysis.Efficiency, 1.0)
		})
	}
}

func TestAnalyze_FileReplacedByDir(t *testing.T) {
	base := []imagefixture.Entry{{Name: "a", Content: strings.Repeat("x", 1000)}}
	// the file the dir replaced is wasted at its full size, whatever the dir holds
	replaced := []Inefficiency{{Path: "/a", Count: 2, SizeBytes: 1000}}
	tests := []struct {
		name           string
		layers         [][]imagefixture.Entry
		inefficiencies []Inefficiency
	}{
		{
			name:           "empty dir",
			layers:         [][]imagefixture.Entry{base, {{Name: "a/", Type: tar.TypeDir}}},
			inefficiencies: replaced,
		},
		{
			name:           "dir with children",
			layers:         [][]imagefixture.Entry{base, {{Name: "a/", Type: tar.TypeDir}, {Name: "a/b", Content: "y"}}},
			inefficiencies: replaced,
		},
		{
			name: "opaque dir",
			layers: [][]imagefixture.Entry{base, {
				{Name: "a/", Type: tar.TypeDir},
				{Name: "a/.wh..wh..opq"},
				{Name: "a/b", Content: "y"},
			}},
			inefficiencies: replaced,
		},
		{
			name:           "implicit parent dir",
			layers:         [][]imagefixture.Entry{base, {{Name: "a/b", Content: "y"}}},
			inefficiencies: replaced,
		},
		{
			name: "nested file replaced by deeper tree",
			layers: [][]imagefixture.Entry{
				{{Name: "a/", Type: tar.TypeDir}, {Name: "a/b", Content: strings.Repeat("x", 1000)}},
				{
					{Name: "a/", Type: tar.TypeDir},
					{Name: "a/b/", Type: tar.TypeDir},
					{Name: "a/b/c/", Type: tar.TypeDir},
					{Name: "a/b/c/d", Content: "y"},
				},
			},
			inefficiencies: []Inefficiency{{Path: "/a/b", Count: 2, SizeBytes: 1000}},
		},
		{
			name: "file then dir then dir again",
			layers: [][]imagefixture.Entry{
				base,
				{{Name: "a/", Type: tar.TypeDir}, {Name: "a/b", Content: "y"}},
				{{Name: "a/", Type: tar.TypeDir}, {Name: "a/c", Content: "z"}},
			},
			inefficiencies: replaced,
		},
		{
			name: "file then dir then file",
			layers: [][]imagefixture.Entry{
				base,
				{{Name: "a/", Type: tar.TypeDir}, {Name: "a/b", Content: "y"}},
				{{Name: "a", Content: "z"}},
			},
			inefficiencies: []Inefficiency{
				{Path: "/a", Count: 3, SizeBytes: 1000},
				{Path: "/a/b", Count: 2, SizeBytes: 1},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := imagefixture.LoadSpec(t, imagefixture.Spec{
				Format: imagefixture.OCISave,
				Layers: tt.layers,
			})
			analysis, err := Analyze(context.Background(), "spec", img)
			require.NoError(t, err)

			assert.Equal(t, tt.inefficiencies, analysis.Inefficiencies)
			var wasted uint64
			for _, ineff := range tt.inefficiencies {
				wasted += ineff.SizeBytes
			}
			assert.Equal(t, wasted, analysis.WastedBytes)
		})
	}
}

func TestAnalyze_HardlinkGroups(t *testing.T) {
	// a and b are one inode, tar charges its bytes to a and writes b as a 0 byte link
	base := []imagefixture.Entry{
		{Name: "a", Content: strings.Repeat("x", 1000)},
		{Name: "b", Type: tar.TypeLink, Linkname: "a"},
	}
	// a, b and c are one inode
	three := append(base, imagefixture.Entry{Name: "c", Type: tar.TypeLink, Linkname: "a"})
	tests := []struct {
		name string
		// base replaces the default first layer when set
		base           []imagefixture.Entry
		upper          [][]imagefixture.Entry
		inefficiencies []Inefficiency
	}{
		{
			name:  "first name removed",
			upper: [][]imagefixture.Entry{{{Name: ".wh.a"}}},
		},
		{
			name:  "first name overwritten",
			upper: [][]imagefixture.Entry{{{Name: "a", Content: strings.Repeat("y", 1000)}}},
		},
		{
			name:  "link removed",
			upper: [][]imagefixture.Entry{{{Name: ".wh.b"}}},
		},
		{
			name:           "every name removed",
			upper:          [][]imagefixture.Entry{{{Name: ".wh.a"}}, {{Name: ".wh.b"}}},
			inefficiencies: []Inefficiency{{Path: "/a", Count: 2, SizeBytes: 1000}},
		},
		{
			name:           "first name removed then link overwritten",
			upper:          [][]imagefixture.Entry{{{Name: ".wh.a"}}, {{Name: "b", Content: "z"}}},
			inefficiencies: []Inefficiency{{Path: "/a", Count: 2, SizeBytes: 1000}},
		},
		{
			name:  "three names, first two removed",
			base:  three,
			upper: [][]imagefixture.Entry{{{Name: ".wh.a"}, {Name: ".wh.b"}}},
		},
		{
			name:           "three names, every name removed in separate layers",
			base:           three,
			upper:          [][]imagefixture.Entry{{{Name: ".wh.a"}}, {{Name: ".wh.b"}}, {{Name: ".wh.c"}}},
			inefficiencies: []Inefficiency{{Path: "/a", Count: 2, SizeBytes: 1000}},
		},
		{
			name: "group added again then first name removed",
			upper: [][]imagefixture.Entry{
				{{Name: "a", Content: strings.Repeat("y", 1000)}, {Name: "b", Type: tar.TypeLink, Linkname: "a"}},
				{{Name: ".wh.a"}},
			},
			// only the first group's bytes are stuck, the new link still holds the second copy
			inefficiencies: []Inefficiency{{Path: "/a", Count: 3, SizeBytes: 1000}},
		},
		{
			name: "first name removed through its parent dir",
			base: []imagefixture.Entry{
				{Name: "d/", Type: tar.TypeDir},
				{Name: "d/a", Content: strings.Repeat("x", 1000)},
				{Name: "b", Type: tar.TypeLink, Linkname: "d/a"},
			},
			upper: [][]imagefixture.Entry{{{Name: ".wh.d"}}},
		},
		{
			name:           "first name overwritten and link removed in one layer",
			upper:          [][]imagefixture.Entry{{{Name: "a", Content: strings.Repeat("y", 1000)}, {Name: ".wh.b"}}},
			inefficiencies: []Inefficiency{{Path: "/a", Count: 2, SizeBytes: 1000}},
		},
		{
			name:  "first name replaced by a non-empty dir",
			upper: [][]imagefixture.Entry{{{Name: "a/", Type: tar.TypeDir}, {Name: "a/c", Content: "y"}}},
		},
		{
			// hand-built tars can point a link at another link, docker and go tar writers always name the first
			name: "chained links, first two removed",
			base: []imagefixture.Entry{
				{Name: "a", Content: strings.Repeat("x", 1000)},
				{Name: "b", Type: tar.TypeLink, Linkname: "a"},
				{Name: "c", Type: tar.TypeLink, Linkname: "b"},
			},
			upper: [][]imagefixture.Entry{{{Name: ".wh.a"}, {Name: ".wh.b"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := base
			if tt.base != nil {
				first = tt.base
			}
			img := imagefixture.LoadSpec(t, imagefixture.Spec{
				Format: imagefixture.OCISave,
				Layers: append([][]imagefixture.Entry{first}, tt.upper...),
			})
			analysis, err := Analyze(context.Background(), "spec", img)
			require.NoError(t, err)

			assert.Equal(t, tt.inefficiencies, analysis.Inefficiencies)
			var wasted uint64
			for _, ineff := range tt.inefficiencies {
				wasted += ineff.SizeBytes
			}
			assert.Equal(t, wasted, analysis.WastedBytes)
		})
	}
}

func TestAnalyze_SingleLayer(t *testing.T) {
	// the only layer is the base, so there are no user bytes to be wasted
	analysis, err := Analyze(context.Background(), "oci-archive-gzip", imagefixture.Load(t, "oci-archive-gzip"))
	require.NoError(t, err)
	require.Len(t, analysis.Layers, 1)
	assert.Zero(t, analysis.UserSizeBytes)
	assert.Zero(t, analysis.WastedUserPercent)
}

func TestAnalyze_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Analyze(ctx, "legacy-save", imagefixture.Load(t, "legacy-save"))
	assert.ErrorIs(t, err, context.Canceled)
}
