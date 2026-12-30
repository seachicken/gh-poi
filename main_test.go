package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCLI(t *testing.T) {
	if os.Getenv("GH_POI_TEST_CLI") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("missing CLI arguments")
	}

	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"git failure", []string{"--dry-run"}, 1},
		{"lock failure", []string{"lock", "main"}, 1},
		{"unlock failure", []string{"unlock", "main"}, 1},
		{"invalid command", []string{"unknown"}, 1},
		{"invalid flag", []string{"--unknown"}, 2},
		{"help", []string{"--help"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runTestCLI(t, dir, tc.code, tc.args...)
		})
	}
}

func TestCLIReportsDeletionsWhenPruneFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script for the gh stub and Git hook")
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	repo := filepath.Join(dir, "repo")
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.Mkdir(bin, 0755))

	gitTest := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
		return strings.TrimSpace(string(output))
	}

	gitTest(dir, "init", "--bare", "--initial-branch=main", remote)
	gitTest(dir, "clone", remote, repo)
	gitTest(repo, "config", "user.name", "gh-poi test")
	gitTest(repo, "config", "user.email", "test@example.com")
	gitTest(repo, "config", "commit.gpgsign", "false")
	gitTest(repo, "commit", "--allow-empty", "-m", "initial")
	gitTest(repo, "push", "origin", "main")
	gitTest(repo, "checkout", "-b", "feature")
	gitTest(repo, "commit", "--allow-empty", "-m", "feature")
	head := gitTest(repo, "rev-parse", "HEAD")
	gitTest(repo, "checkout", "main")
	gitTest(repo, "merge", "--ff-only", "feature")
	gitTest(repo, "push", "origin", "main")
	worktree := filepath.Join(dir, "feature-worktree")
	gitTest(repo, "worktree", "add", worktree, "feature")
	gitTest(repo, "update-ref", "refs/remotes/origin/stale", head)

	// Reject only the stale remote ref so local deletion can complete first.
	hook := "#!/bin/sh\n[ \"$1\" = prepared ] || exit 0\nwhile read old new ref; do\n  [ \"$ref\" != refs/remotes/origin/stale ] || exit 1\ndone\nexit 0\n"
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "hooks", "reference-transaction"), []byte(hook), 0755))

	gh := `#!/bin/sh
case "$1" in
repo) echo '{"name":"repo","owner":{"login":"owner"},"defaultBranchRef":{"name":"main"}}' ;;
api) echo '{"data":{"search":{"issueCount":1,"edges":[{"node":{"number":1,"state":"MERGED","headRefName":"feature","commits":{"nodes":[{"commit":{"oid":"` + head + `"}}]}}}]}}}' ;;
*) exit 1 ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_HOST", "github.com")

	dryRunOutput := runTestCLI(t, repo, 0, "--dry-run")
	require.Contains(t, dryRunOutput, "Deleted branches\n  feature")
	require.DirExists(t, worktree)

	output := runTestCLI(t, repo, 1)
	require.Contains(t, output, "✔ Deleting branches...")
	require.Contains(t, output, "✕ Pruning remote branches...")
	require.Contains(t, output, "Pruning worktrees... (skipped)")
	require.Contains(t, output, "Deleted branches\n  feature")
	require.NotContains(t, gitTest(repo, "branch", "--list"), "feature")
	require.NoDirExists(t, worktree)
	require.Equal(t, head, gitTest(repo, "rev-parse", "refs/remotes/origin/stale"))

	require.NoError(t, os.Remove(filepath.Join(repo, ".git", "hooks", "reference-transaction")))
	output = runTestCLI(t, repo, 0)
	require.Contains(t, output, "✔ Pruning remote branches...")
	require.Contains(t, output, "✔ Pruning worktrees...")
}

func runTestCLI(t *testing.T, dir string, code int, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLI$", "--"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GH_POI_TEST_CLI=1", "NO_COLOR=1")
	output, err := cmd.CombinedOutput()
	if code == 0 {
		require.NoError(t, err, "%s", output)
	} else {
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr, "%s", output)
		require.Equal(t, code, exitErr.ExitCode(), "%s", output)
	}
	return string(output)
}
