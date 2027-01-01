package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeGit = `#!/bin/sh
case "$*" in
"remote -v")
	echo "origin	https://github.com/owner/repo.git (fetch)" ;;
"branch -v "*)
	echo "*:main:aaa"
	[ -e "$FAKE_DIR/deleted" ] || echo " :issue1:bbb" ;;
"branch --merged "*)
	echo "* main" ;;
"log "*" issue1 --")
	echo bbb ;;
"branch --all "*)
	echo "refs/heads/issue1" ;;
"branch -D issue1")
	sleep 0.3
	touch "$FAKE_DIR/deleted" ;;
"remote prune origin")
	printf '<prune>' >> "$FAKE_DIR/output"
	sleep 0.3
	printf '</prune>' >> "$FAKE_DIR/output" ;;
esac
`

const fakeGh = `#!/bin/sh
case "$1" in
repo)
	echo '{"defaultBranchRef":{"name":"main"},"name":"repo","owner":{"login":"owner"},"parent":null}' ;;
api)
	echo '{"data":{"search":{"issueCount":1,"edges":[{"node":{"number":1,"url":"https://github.com/owner/repo/pull/1","state":"MERGED","headRefName":"issue1","commits":{"nodes":[{"commit":{"oid":"bbb"}}]},"author":{"login":"owner"}}}]}}}' ;;
esac
`

func TestRunMain_StopsSpinnerBeforePruningRemote(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires a pseudo-terminal at /dev/ptmx that reports itself as a terminal")
	}

	dir := t.TempDir()
	for name, script := range map[string]string{"git": fakeGit, "gh": fakeGh, "ssh": "#!/bin/sh\nexit 1\n"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
	}
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// The spinner only runs when stdout is a terminal, but it writes to
	// color.Output. Sharing that file with the fake git shows their ordering.
	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	require.NoError(t, err)
	defer tty.Close()
	outputPath := filepath.Join(dir, "output")
	output, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	require.NoError(t, err)
	defer output.Close()

	orgStdout, orgOutput := os.Stdout, color.Output
	defer func() { os.Stdout, color.Output = orgStdout, orgOutput }()
	os.Stdout, color.Output = tty, output

	require.NoError(t, runMain(Merged, Quick, false, false))

	content, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	beforePrune, rest, found := strings.Cut(string(content), "<prune>")
	require.True(t, found)
	duringPrune, afterPrune, found := strings.Cut(rest, "</prune>")
	require.True(t, found)

	assert.Contains(t, beforePrune, " Deleting branches...")
	assert.Empty(t, duringPrune)
	assert.True(t, strings.HasPrefix(afterPrune, green("✔")+" Deleting branches...\n"), afterPrune)
	assert.Contains(t, afterPrune, bold("Deleted branches")+"\n  issue1\n")
}
