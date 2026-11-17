package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/anchore/clio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wagoodman/dive/internal/source"
)

// regression: clio calls os.Exit on a command error, the exit code hook has to clean up the temp dir of a load still
// in flight. The exit can't be caught in process, so the test binary re-runs itself as dive.
func Test_ErrorExit_cleansUpLoad(t *testing.T) {
	if os.Getenv("DIVE_TEST_ERROR_EXIT") == "1" {
		errorExitChild()
		return
	}

	tmp := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^Test_ErrorExit_cleansUpLoad$")
	cmd.Env = append(os.Environ(),
		"DIVE_TEST_ERROR_EXIT=1",
		"TMPDIR="+tmp, // unix
		"TMP="+tmp,    // windows
		"DOCKER_CONFIG="+t.TempDir(),
	)
	out, err := cmd.CombinedOutput()

	var exitErr *exec.ExitError
	require.True(t, errors.As(err, &exitErr), "dive did not exit with an error: %v\n%s", err, out)
	assert.Equal(t, 1, exitErr.ExitCode(), string(out))
	assert.Contains(t, string(out), "not-a-dive-flag")

	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries, "temp dirs left behind\n%s", out)
}

// errorExitChild starts a load that never finishes, then runs dive with a bad flag, which exits through clio
func errorExitChild() {
	// a registry that never answers, so the pull blocks with its temp dir already made
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	go func() {
		_, _ = source.Load(context.Background(), "registry://"+srv.Listener.Addr().String()+"/stuck:latest", source.Config{})
	}()
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), "dive-*", "*")); len(dirs) > 0 {
			break
		}
		if time.Since(start) > 10*time.Second {
			// exit 2, not 1: the parent then fails on the exit code instead of passing on an empty TMPDIR
			os.Exit(2)
		}
	}

	os.Args = []string{"dive", "--not-a-dive-flag"}
	Application(clio.Identification{Name: "dive", Version: "testing"}).Run()
	os.Exit(3) // unreachable unless clio stops exiting on an error
}
