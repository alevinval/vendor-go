package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMissingSpecExitStatus(t *testing.T) {
	if os.Getenv("VENDING_TEST_MAIN") == "1" {
		os.Args = []string{"vending", "filters", "list"}
		main()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestMissingSpecExitStatus$")
	cmd.Env = append(os.Environ(), "VENDING_TEST_MAIN=1")
	cmd.Dir = t.TempDir()
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Contains(t, string(output), ".vendor.yml")
}
