package options

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalysis_PostLoad(t *testing.T) {
	tests := []struct {
		image, engine string
		wantEngine    string
	}{
		{image: "alpine", engine: "docker", wantEngine: "docker"},
		{image: "podman://alpine", engine: "docker", wantEngine: "docker"},
		{image: "img.tar", engine: "docker-tar", wantEngine: "docker-tar"},
		{image: "alpine", engine: "registry", wantEngine: "registry"},
		{image: "alpine", engine: "auto", wantEngine: "auto"},
	}
	for _, tt := range tests {
		t.Run(tt.image+" "+tt.engine, func(t *testing.T) {
			a := DefaultAnalysis()
			a.Image = tt.image
			a.Source = tt.engine
			require.NoError(t, a.PostLoad())
			// the reference is kept exactly as given, source.Parse splits it later
			assert.Equal(t, tt.image, a.Image)
			assert.Equal(t, tt.wantEngine, a.Source)
		})
	}
}

func TestAnalysis_PostLoad_legacySource(t *testing.T) {
	a := DefaultAnalysis()
	a.LegacySource = "podman"
	require.NoError(t, a.PostLoad())
	assert.Equal(t, "podman", a.Source)

	// container-engine wins over the legacy key
	a = DefaultAnalysis()
	a.Source = "docker-archive"
	a.LegacySource = "podman"
	require.NoError(t, a.PostLoad())
	assert.Equal(t, "docker-archive", a.Source)

	// regression: an explicit docker (flag, env or container-engine key) is not mistaken for the default
	a = DefaultAnalysis()
	a.Source = "docker"
	a.LegacySource = "podman"
	require.NoError(t, a.PostLoad())
	assert.Equal(t, "docker", a.Source)

	// nothing set at all falls back to docker
	a = DefaultAnalysis()
	require.NoError(t, a.PostLoad())
	assert.Equal(t, "docker", a.Source)

	// the legacy value is validated like any other
	a = DefaultAnalysis()
	a.LegacySource = "nope"
	require.ErrorContains(t, a.PostLoad(), "invalid image source")
}

func TestAnalysis_PostLoad_invalidSource(t *testing.T) {
	a := DefaultAnalysis()
	a.Source = "nope"
	// caught before any image is loaded instead of falling back to docker
	require.ErrorContains(t, a.PostLoad(), `invalid image source "nope"`)
}

func TestAnalysis_PostLoad_platform(t *testing.T) {
	a := DefaultAnalysis()
	a.Platform = "linux/arm64"
	require.NoError(t, a.PostLoad())

	// caught before any image is loaded
	a.Platform = "a/b/c/d"
	require.ErrorContains(t, a.PostLoad(), "invalid platform")
}
