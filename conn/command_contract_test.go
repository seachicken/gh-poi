//go:build contract

package conn

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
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

func TestContract_IgnoredFilesInOtherWorktree(t *testing.T) {
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE"} {
		// Setenv restores the variable after the test.
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		assert.NoError(t, err, string(output))
	}
	write := func(name string, content string) {
		t.Helper()
		file := filepath.Join(dir, name)
		assert.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
		assert.NoError(t, os.WriteFile(file, []byte(content), 0644))
	}
	git("init")
	git("config", "status.showUntrackedFiles", "no")
	write(".gitignore", ".env\nnode_modules/\n")
	git("add", ".gitignore")
	write("app/.env", "")
	write("app/node_modules/a.js", "")
	write("new.txt", "")
	conn := &Connection{}

	actual, err := conn.GetUncommittedChanges(context.Background(), "-C", dir)

	assert.NoError(t, err)
	assert.Equal(t, "A  .gitignore\n?? new.txt\n!! app/.env\n!! app/node_modules/\n", actual)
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
