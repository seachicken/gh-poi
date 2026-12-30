//go:build e2e

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_DeletingBranchesWhenDryRunOptionIsFalse(t *testing.T) {
	onlyCI(t)

	results := captureOutput(func() { runMain(Merged, Quick, false, false) })

	expected := fmt.Sprintf("%s %s", green("✔"), "Deleting branches...")
	assert.Contains(t, results, expected)
}

func TestE2E_DoNotDeleteBranchesWhenDryRunOptionIsTrue(t *testing.T) {
	onlyCI(t)

	results := captureOutput(func() { runMain(Merged, Quick, true, false) })

	expected := fmt.Sprintf("%s %s", hiBlack("-"), "Deleting branches...")
	assert.Contains(t, results, expected)
}

func TestE2E_LockAndUnlock(t *testing.T) {
	onlyCI(t)

	runLock([]string{"main"}, false)
	lockResults := captureOutput(func() { runMain(Merged, Quick, true, false) })
	expected := fmt.Sprintf("main %s", hiBlack("[locked]"))
	assert.Contains(t, lockResults, expected)

	runUnlock([]string{"main"}, false)
	unlockResults := captureOutput(func() { runMain(Merged, Quick, true, false) })
	assert.NotContains(t, unlockResults, expected)
}

func TestE2E_ReportsDeletionsWhenPruneFails(t *testing.T) {
	onlyCI(t)

	worktree := filepath.Join(t.TempDir(), "tuna-worktree")
	require.NoError(t, exec.Command("git", "worktree", "add", "-B", "tuna", worktree, "origin/tuna").Run())

	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.proxy")
	t.Setenv("GIT_CONFIG_VALUE_0", "http://127.0.0.1:1")

	var err error
	output := captureOutput(func() { err = runMain(Merged, Quick, false, false) })
	require.ErrorContains(t, err, "remote branch pruning failed")
	assert.Regexp(t, `Deleted branches\n  tuna \(worktree: .*tuna-worktree\)`, output)
}

func onlyCI(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("skipping test in local")
	}

	t.Chdir("ci-test")
}

func captureOutput(f func()) string {
	org := os.Stdout
	defer func() {
		os.Stdout = org
	}()

	r, w, _ := os.Pipe()
	os.Stdout = w
	color.Output = w

	f()

	w.Close()
	var buf bytes.Buffer
	io.Copy(&buf, r)

	return buf.String()
}
