package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Config(t *testing.T) {
	t.Setenv("DIVE_CONFIG", "./testdata/image-multi-layer-dockerfile/dive-pass.yaml")

	rootCmd := getTestCommand(t, "config --load")
	all := Capture().All().Run(t, func() {
		require.NoError(t, rootCmd.Execute())
	})

	snaps.MatchSnapshot(t, all)
}

// regression for #643: `container-engine` in the config file (not just --source) picks where a reference without a
// scheme is loaded from
func Test_Config_containerEngine(t *testing.T) {
	archive := repoPath(t, ".data/test-docker-image.tar")

	run := func(t *testing.T, engine string) error {
		cfg := filepath.Join(t.TempDir(), "dive.yaml")
		require.NoError(t, os.WriteFile(cfg, []byte("container-engine: "+engine+"\n"), 0o600))
		t.Setenv("DIVE_CONFIG", cfg)

		rootCmd := getTestCommand(t, archive+" --json "+filepath.Join(t.TempDir(), "out.json"))
		var err error
		Capture().WithStdout().WithStderr().Run(t, func() {
			err = rootCmd.Execute()
		})
		return err
	}

	t.Run("docker-archive", func(t *testing.T) {
		require.NoError(t, run(t, "docker-archive"))
	})

	// control: the same reference handed to the docker engine is not a loadable image
	t.Run("docker", func(t *testing.T) {
		assert.ErrorContains(t, run(t, "docker"), "cannot load image")
	})
}

func Test_Config_LegacySource(t *testing.T) {
	t.Setenv("DIVE_CONFIG", "./testdata/config/dive-legacy-source.yaml")

	rootCmd := getTestCommand(t, "config --load")
	all := Capture().All().Run(t, func() {
		require.NoError(t, rootCmd.Execute())
	})

	assert.Contains(t, all, "container-engine: 'podman'")
}

// regression: an explicit docker is not mistaken for the default and replaced by the legacy key
func Test_Config_LegacySource_explicitDocker(t *testing.T) {
	t.Setenv("DIVE_CONFIG", "./testdata/config/dive-legacy-source.yaml")
	t.Setenv("DIVE_CONTAINER_ENGINE", "docker")

	rootCmd := getTestCommand(t, "config --load")
	all := Capture().All().Run(t, func() {
		require.NoError(t, rootCmd.Execute())
	})

	assert.Contains(t, all, "container-engine: 'docker'")
}

// regression: anything that sets the source (flag or container-engine key) beats the legacy key, which only fills in
// when nothing did. The engine picked shows in the load (or build) error, no daemon needed.
func Test_Config_LegacySource_precedence(t *testing.T) {
	const deprecated = "the 'source' config key is deprecated"
	tests := []struct {
		name   string
		config string // config file content, empty for none
		args   string
		want   string // error naming the engine that was picked
	}{
		{name: "flag beats legacy key", config: "source: podman\n", args: "--source docker nope:latest", want: `"nope:latest" from docker`},
		{name: "container-engine beats legacy key", config: "container-engine: docker\nsource: podman\n", args: "nope:latest", want: `"nope:latest" from docker`},
		{name: "legacy key alone", config: "source: podman\n", args: "nope:latest", want: `"nope:latest" from podman`},
		{name: "nothing set", args: "nope:latest", want: `"nope:latest" from docker`},
		{name: "build flag beats legacy key", config: "source: podman\n", args: "build --source docker -- .", want: "docker build failed"},
		{name: "build legacy key alone", config: "source: podman\n", args: "build .", want: "podman build failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DIVE_CONFIG", "-")
			if tt.config != "" {
				cfg := filepath.Join(t.TempDir(), "dive.yaml")
				require.NoError(t, os.WriteFile(cfg, []byte(tt.config), 0o600))
				t.Setenv("DIVE_CONFIG", cfg)
			}
			// unset, not empty: an empty env var overrides the config file too
			t.Setenv("DIVE_CONTAINER_ENGINE", "")
			require.NoError(t, os.Unsetenv("DIVE_CONTAINER_ENGINE"))
			// nothing listens here and no engine is on the PATH, so any load or build fails right away
			dir := t.TempDir()
			t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(dir, "docker.sock"))
			t.Setenv("CONTAINER_HOST", "unix://"+filepath.Join(dir, "podman.sock"))
			t.Setenv("PATH", dir)

			rootCmd := getTestCommand(t, tt.args)
			var err error
			all := Capture().All().Run(t, func() {
				err = rootCmd.Execute()
			})

			require.ErrorContains(t, err, tt.want)
			if strings.Contains(tt.want, "podman") {
				assert.Contains(t, all, deprecated)
			} else {
				assert.NotContains(t, all, deprecated)
			}
		})
	}
}
