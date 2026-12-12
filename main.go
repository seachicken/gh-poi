package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"time"

	"github.com/briandowns/spinner"
	"github.com/fatih/color"
	"github.com/seachicken/gh-poi/cmd"
	"github.com/seachicken/gh-poi/cmd/lock"
	"github.com/seachicken/gh-poi/conn"
	"github.com/seachicken/gh-poi/shared"
)

var (
	bold    = color.New(color.Bold).SprintFunc()
	hiBlack = color.New(color.FgHiBlack).SprintFunc()
	green   = color.New(color.FgGreen).SprintFunc()
	red     = color.New(color.FgRed).SprintFunc()
	osExit  = os.Exit
)

type StateFlag string

const (
	Closed StateFlag = "closed"
	Merged StateFlag = "merged"
)

func (s *StateFlag) String() string {
	return string(*s)
}

func (s *StateFlag) Set(value string) error {
	for _, state := range []StateFlag{Closed, Merged} {
		if value == string(state) {
			*s = StateFlag(value)
			return nil
		}
	}
	return errors.New("invalid state")
}

func (s StateFlag) toModel() shared.PullRequestState {
	switch s {
	case Closed:
		return shared.Closed
	default:
		return shared.Merged
	}
}

type ScanFlag string

const (
	Quick ScanFlag = "quick"
	Deep  ScanFlag = "deep"
)

func (s *ScanFlag) String() string {
	return string(*s)
}

func (s *ScanFlag) Set(value string) error {
	for _, mode := range []ScanFlag{Quick, Deep} {
		if value == string(mode) {
			*s = ScanFlag(value)
			return nil
		}
	}
	return errors.New("invalid scan mode")
}

func (s ScanFlag) toModel() shared.ScanMode {
	switch s {
	case Deep:
		return shared.Deep
	default:
		return shared.Quick
	}
}

func main() {
	state := Merged
	scan := Quick
	var dryRun bool
	var debug bool
	flag.Var(&state, "state", "Specify the PR state to delete by {closed|merged}")
	flag.Var(&scan, "scan", "Specify the scan mode by {quick|deep}")
	flag.BoolVar(&dryRun, "dry-run", false, "Show branches to delete without actually deleting them (fetches the remote default branch reference if missing)")
	flag.BoolVar(&debug, "debug", false, "Enable debug logs")
	flag.Usage = func() {
		fmt.Fprintf(color.Output, "%s\n\n", "Delete the merged local branches.")
		fmt.Fprintf(color.Output, "%s\n", bold("USAGE"))
		fmt.Fprintf(color.Output, "  %s\n\n", "gh poi <command> [flags]")
		fmt.Fprintf(color.Output, "%s", bold("COMMANDS"))
		fmt.Fprintf(color.Output, "%s\n", `
  lock:      Lock branches to prevent them from being deleted
  unlock:    Unlock branches to allow them to be deleted
  protect:   (Deprecated) use 'lock' instead
  unprotect: (Deprecated) use 'unlock' instead
  `)
		fmt.Fprintf(color.Output, "%s\n", bold("FLAGS"))
		maxLen := 0
		flag.VisitAll(func(f *flag.Flag) {
			if len(f.Name) > maxLen {
				maxLen = len(f.Name)
			}
		})
		flag.VisitAll(func(f *flag.Flag) {
			fmt.Fprintf(color.Output, "  --%-*s %s\n", maxLen+2, f.Name, f.Usage)
		})
		fmt.Println()
	}
	flag.Parse()
	args := flag.Args()

	if len(args) == 0 {
		runMain(state, scan, dryRun, debug)
	} else {
		subcmd, args := args[0], args[1:]
		switch subcmd {
		case "lock", "protect":
			lockCmd := flag.NewFlagSet("lock", flag.ExitOnError)
			lockCmd.Usage = func() {
				fmt.Fprintf(color.Output, "%s\n\n", "Lock branches to prevent them from being deleted")
				fmt.Fprintf(color.Output, "%s\n", bold("USAGE"))
				fmt.Fprintf(color.Output, "  %s\n\n", "gh poi lock <branchname>...")
			}
			lockCmd.Parse(args)

			// TODO: Remove after deprecated commands are removed
			if subcmd == "protect" {
				fmt.Fprintln(os.Stderr, "warning: 'protect' is deprecated, please use 'lock' instead")
			}
			runLock(args, debug)
		case "unlock", "unprotect":
			unlockCmd := flag.NewFlagSet("unlock", flag.ExitOnError)
			unlockCmd.Usage = func() {
				fmt.Fprintf(color.Output, "%s\n\n", "Unlock branches to allow them to be deleted")
				fmt.Fprintf(color.Output, "%s\n", bold("USAGE"))
				fmt.Fprintf(color.Output, "  %s\n\n", "gh poi unlock <branchname>...")
			}
			unlockCmd.Parse(args)

			// TODO: Remove after deprecated commands are removed
			if subcmd == "unprotect" {
				fmt.Fprintln(os.Stderr, "warning: 'unprotect' is deprecated, please use 'unlock' instead")
			}
			runUnlock(args, debug)
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q for poi\n", subcmd)
		}
	}
}

func runMain(state StateFlag, scan ScanFlag, dryRun bool, debug bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if dryRun {
		fmt.Fprintf(color.Output, "%s\n", bold("== DRY RUN =="))
	}

	connection := &conn.Connection{Debug: debug}
	_ = connection.CacheConfig(ctx)
	sp := spinner.New(spinner.CharSets[14], 40*time.Millisecond)
	defer sp.Stop()

	fetchingMsg := " Fetching pull requests..."
	sp.Suffix = fetchingMsg
	if !debug {
		sp.Start()
	}
	var fetchingErr error

	remotes, err := cmd.GetPreferredRemotes(ctx, connection, scan.toModel())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		osExit(1)
		return
	}

	branches, fetchingErr := cmd.GetBranches(ctx, remotes, connection, state.toModel(), scan.toModel(), dryRun)

	sp.Stop()

	if fetchingErr == nil {
		fmt.Fprintf(color.Output, "%s%s\n", green("✔"), fetchingMsg)
	} else {
		fmt.Fprintf(color.Output, "%s%s\n", red("✕"), fetchingMsg)
		fmt.Fprintln(os.Stderr, fetchingErr)
		osExit(1)
		return
	}

	deletingMsg := " Deleting branches..."

	if dryRun {
		fmt.Fprintf(color.Output, "%s%s\n", hiBlack("-"), deletingMsg)
	} else {
		sp.Suffix = deletingMsg
		if !debug {
			sp.Restart()
		}

		var deletingErr error
		branches, deletingErr = cmd.DeleteBranches(ctx, branches, connection)

		if deletingErr == nil {
			if _, err := connection.PruneRemoteBranches(ctx, remotes[0].Name); err != nil {
				deletingErr = err
			}
		}
		if deletingErr == nil {
			if _, err := connection.PruneWorktrees(ctx); err != nil {
				deletingErr = err
			}
		}

		sp.Stop()

		if deletingErr == nil {
			fmt.Fprintf(color.Output, "%s%s\n", green("✔"), deletingMsg)
		} else {
			fmt.Fprintf(color.Output, "%s%s\n", red("✕"), deletingMsg)
			fmt.Fprintln(os.Stderr, deletingErr)
			osExit(1)
			return
		}
	}

	fmt.Println()

	var deletedStates []shared.BranchState
	var notDeletedStates []shared.BranchState
	if dryRun {
		deletedStates = []shared.BranchState{shared.Deletable}
		notDeletedStates = []shared.BranchState{shared.NotDeletable}
	} else {
		deletedStates = []shared.BranchState{shared.Deleted}
		notDeletedStates = []shared.BranchState{shared.Deletable, shared.NotDeletable}
	}

	fmt.Fprintf(color.Output, "%s\n", bold("Deleted branches"))
	printBranches(getBranches(branches, deletedStates))
	fmt.Println()

	fmt.Fprintf(color.Output, "%s\n", bold("Branches not deleted"))
	printBranches(getBranches(branches, notDeletedStates))
	fmt.Println()
}

func runLock(branchNames []string, debug bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	connection := &conn.Connection{Debug: debug}

	err := lock.LockBranches(ctx, branchNames, connection)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
}

func runUnlock(branchNames []string, debug bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	connection := &conn.Connection{Debug: debug}

	err := lock.UnlockBranches(ctx, branchNames, connection)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
}

func printBranches(branches []shared.Branch) {
	if len(branches) == 0 {
		fmt.Fprintf(color.Output, "%s\n",
			hiBlack("  There are no branches in the current directory"))
	}

	for _, branch := range branches {
		if branch.Head {
			fmt.Fprintf(color.Output, "* %s", green(branch.Name))
		} else {
			fmt.Fprintf(color.Output, "  %s", branch.Name)
		}

		// Show worktree info for any branch with an associated worktree
		if branch.Worktree != nil && !branch.Worktree.IsMain {
			fmt.Fprintf(color.Output, " %s", hiBlack("(worktree: "+branch.Worktree.Path+")"))
		}

		reason := ""
		if branch.State == shared.NotDeletable {
			if branch.IsLocked {
				reason = "locked"
			} else if branch.Worktree != nil && branch.Worktree.IsLocked {
				reason = "worktree locked"
			} else if branch.Worktree != nil && branch.Worktree.IsMain && !branch.Head {
				reason = "main worktree"
			} else if branch.Worktree != nil && !branch.Worktree.IsMain && branch.Head {
				reason = "worktree here"
			} else if branch.Worktree != nil && branch.HasUntrackedFiles {
				reason = "untracked files"
			} else if !branch.IsDefault && len(branch.PullRequests) > 0 && branch.HasTrackedChanges {
				reason = "uncommitted changes"
			} else if slices.ContainsFunc(branch.PullRequests, branch.MatchesPreviousPRHead) {
				reason = "PR head force-pushed"
			}
		}
		if reason == "" {
			fmt.Fprintln(color.Output, "")
		} else {
			fmt.Fprintf(color.Output, " %s\n", hiBlack("["+reason+"]"))
		}

		for i, pr := range branch.PullRequests {
			number := fmt.Sprintf("#%v", pr.Number)
			issueNoColor := getIssueNoColor(pr.State, pr.IsDraft)
			var line string
			if i == len(branch.PullRequests)-1 {
				line = "└─"
			} else {
				line = "├─"
			}

			fmt.Fprintf(color.Output, "    %s %s  %s %s\n",
				line,
				color.New(issueNoColor).SprintFunc()(number),
				pr.Url,
				hiBlack(pr.Author),
			)
		}
	}
}

func getIssueNoColor(state shared.PullRequestState, isDraft bool) color.Attribute {
	switch state {
	case shared.Open:
		if isDraft {
			return color.FgHiBlack
		} else {
			return color.FgGreen
		}
	case shared.Merged:
		return color.FgMagenta
	case shared.Closed:
		return color.FgRed
	default:
		return color.FgHiBlack
	}
}

func getBranches(branches []shared.Branch, states []shared.BranchState) []shared.Branch {
	results := []shared.Branch{}
	for _, branch := range branches {
		if slices.Contains(states, branch.State) {
			results = append(results, branch)
		}
	}
	return results
}
