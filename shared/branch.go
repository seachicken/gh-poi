package shared

import (
	"regexp"
	"slices"
)

type (
	BranchState int

	Branch struct {
		Head              bool
		Name              string
		HeadOid           string
		IsDefault         bool
		IsMerged          bool
		IsLocked          bool
		HasTrackedChanges bool
		HasUntrackedFiles bool
		HasIgnoredFiles   bool
		Commits           []string
		PullRequests      []PullRequest
		State             BranchState
		Worktree          *Worktree
	}

	UncommittedChange struct {
		X    string
		Y    string
		Path string
	}
)

const (
	Unknown BranchState = iota
	NotDeletable
	Deletable
	Deleted
)

var detachedBranchNameRegex = regexp.MustCompile(`^\(.+\)`)

func (b Branch) IsDetached() bool {
	return detachedBranchNameRegex.MatchString(b.Name)
}

func (b Branch) MatchesPreviousPRHead(pr PullRequest) bool {
	return b.HeadOid != "" && slices.Contains(pr.PreviousHeadOids, b.HeadOid)
}

func (uc *UncommittedChange) IsUntracked() bool {
	return uc.Y == "?"
}

func (uc *UncommittedChange) IsIgnored() bool {
	return uc.Y == "!"
}
