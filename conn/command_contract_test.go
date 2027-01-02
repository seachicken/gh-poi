//go:build contract

package conn

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// $ git log --all --graph --pretty=oneline
// * a97e9630426df5d34ca9ee77ae1159bdfd5ff8f0 (issue1) 1-1
// * 6ebe3d30d23531af56bd23b5a098d3ccae2a534a (HEAD -> main) Initial commit
func TestContract_RepoBasic(t *testing.T) {
	setGitDir("repo_basic", t)
	conn := &Connection{}
	stub := &Stub{nil, t}

	t.Run("GetRemoteNames", func(t *testing.T) {
		actual, _ := conn.GetRemoteNames(context.Background())
		assert.Equal(t,
			stub.ReadFile("git", "remote", "origin"),
			actual,
		)
	})

	t.Run("GetBranchNames", func(t *testing.T) {
		actual, _ := conn.GetBranchNames(context.Background())
		assert.Equal(t,
			stub.ReadFile("git", "branch", "@main_issue1"),
			actual,
		)
	})

	t.Run("GetLog", func(t *testing.T) {

		t.Run("main", func(t *testing.T) {
			actual, _ := conn.GetLog(context.Background(), "main")
			assert.Equal(t,
				stub.ReadFile("git", "log", "main"),
				actual,
			)
		})

		t.Run("issue1", func(t *testing.T) {
			actual, _ := conn.GetLog(context.Background(), "issue1")
			assert.Equal(t,
				stub.ReadFile("git", "log", "issue1"),
				actual,
			)
		})
	})

	t.Run("GetAssociatedRefNames", func(t *testing.T) {

		t.Run("issue1", func(t *testing.T) {
			actual, _ := conn.GetAssociatedRefNames(context.Background(), "a97e9630426df5d34ca9ee77ae1159bdfd5ff8f0")
			assert.Equal(t,
				stub.ReadFile("git", "abranch", "issue1"),
				actual,
			)
		})

		t.Run("main_issue1", func(t *testing.T) {
			actual, _ := conn.GetAssociatedRefNames(context.Background(), "6ebe3d30d23531af56bd23b5a098d3ccae2a534a")
			assert.Equal(t,
				stub.ReadFile("git", "abranch", "main_issue1"),
				actual,
			)
		})
	})

	t.Run("GetUncommittedChanges", func(t *testing.T) {
		actual, _ := conn.GetUncommittedChanges(context.Background())
		assert.Equal(t, "A  README.md\n", actual)
	})

	t.Run("GetConfig", func(t *testing.T) {
		actual, _ := conn.GetConfig(context.Background(), "branch.main.merge")
		assert.Equal(t,
			stub.ReadFile("git", "config", "mergeMain"),
			actual,
		)
	})

	t.Run("AddConfig", func(t *testing.T) {
		conn.AddConfig(context.Background(), "branch.issue2.gh-poi-locked", "true")
		actual, _ := conn.GetConfig(context.Background(), "branch.issue2.gh-poi-locked")
		assert.Equal(t,
			stub.ReadFile("git", "config", "locked"),
			actual,
		)
		conn.RemoveConfig(context.Background(), "branch.issue2.gh-poi-locked")
	})

	t.Run("AddAndRemoveConfig", func(t *testing.T) {
		conn.AddConfig(context.Background(), "branch.issue2.gh-poi-locked", "true")
		conn.RemoveConfig(context.Background(), "branch.issue2.gh-poi-locked")
		actual, _ := conn.GetConfig(context.Background(), "branch.issue2.gh-poi-locked")
		assert.Equal(t,
			stub.ReadFile("git", "config", "empty"),
			actual,
		)
	})
}

func TestContract_RepoWorkspace(t *testing.T) {
	setGitDir("repo_worktree_main", t)
	conn := &Connection{}
	stub := &Stub{nil, t}

	t.Run("GetWorktrees", func(t *testing.T) {
		actual, _ := conn.GetWorktrees(context.Background())
		assert.Equal(t,
			stub.ReadFile("git", "worktree", "@main_+linkedIssue1"),
			actual,
		)
	})
}

func TestContract_OutsideGitRepo(t *testing.T) {
	unsetEnvForTest(t, "GIT_DIR")
	unsetEnvForTest(t, "GIT_WORK_TREE")
	t.Setenv("LC_ALL", "C")

	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Chdir(dir)

	conn := &Connection{}
	_, err := conn.GetRemoteNames(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to run external command: git, args: [remote -v]")
	assert.Contains(t, err.Error(), "not a git repository")
	var exitErr *exec.ExitError
	assert.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 128, exitErr.ExitCode())
}

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	val, ok := os.LookupEnv(key)
	require.NoError(t, os.Unsetenv(key))
	if ok {
		t.Cleanup(func() {
			os.Setenv(key, val)
		})
	}
}

func setGitDir(repoName string, t *testing.T) {
	gitDirOrg := os.Getenv("GIT_DIR")
	gitWorkTreeOrg := os.Getenv("GIT_WORK_TREE")

	os.Setenv("GIT_DIR", filepath.Join(fixturePath, repoName, ".git"))
	os.Setenv("GIT_WORK_TREE", filepath.Join(fixturePath, repoName))

	t.Cleanup(func() {
		os.Setenv("GIT_DIR", gitDirOrg)
		os.Setenv("GIT_WORK_TREE", gitWorkTreeOrg)
	})
}
