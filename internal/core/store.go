package core

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a PR or issue does not exist.
var ErrNotFound = errors.New("not found")

// Store is the state backend contract (R-ARCH-01, R-ARCH-06). Every backend
// implements it; the core and service API know nothing else about storage.
type Store interface {
	// Append adds records to an item's history, creating the item when the
	// first record creates it (Record.Creates). Records are never changed or
	// removed.
	Append(ctx context.Context, kind Kind, id string, recs ...Record) error
	// Records returns all records of an item, or ErrNotFound.
	Records(ctx context.Context, kind Kind, id string) ([]Record, error)
	// List returns the IDs of all items of a kind, oldest first.
	List(ctx context.Context, kind Kind) ([]string, error)
	// RecordsOfAll returns the records of every item of a kind, by ID, in
	// a few reads however many items there are (R-NF-01).
	RecordsOfAll(ctx context.Context, kind Kind) (map[string][]Record, error)
	// Versions returns a token per item that changes whenever records are
	// added to it, in one cheap read, to notice changes by anyone.
	Versions(ctx context.Context) (map[Item]string, error)
}

// Item names one PR or issue.
type Item struct {
	Kind Kind
	ID   string
}

// Repo answers questions about the code repository the PRs are about.
type Repo interface {
	// Resolve returns the commit SHA a branch or revision points at.
	Resolve(ctx context.Context, rev string) (string, error)
	// Message returns the full commit message.
	Message(ctx context.Context, commit string) (string, error)
	// Log returns the commits reachable from one commit but not from
	// another, oldest first; all of them when from is empty.
	Log(ctx context.Context, from, to string) ([]Commit, error)
	// MergeBase returns the best common ancestor of two commits.
	MergeBase(ctx context.Context, a, b string) (string, error)
	// CurrentBranch returns the checked-out branch name.
	CurrentBranch(ctx context.Context) (string, error)
	// CheckedOutIn returns the directory of the working tree that has the
	// branch checked out, here or in another worktree; empty when none has.
	CheckedOutIn(ctx context.Context, branch string) (string, error)
	// Identity returns the configured user.
	Identity(ctx context.Context) (name, email string, err error)
	// Diff returns the unified diff from one commit to another with the
	// given lines of context, exactly as git diff prints it (R-PR-05).
	Diff(ctx context.Context, from, to string, context int) (string, error)
	// DiffFiles lists the files changed from one commit to another.
	DiffFiles(ctx context.Context, from, to string) ([]FileChange, error)
	// ReadFile returns a file's content at a commit, or ErrNotFound when the
	// commit has no such file.
	ReadFile(ctx context.Context, rev, path string) ([]byte, error)
	// PatchIDs returns the stable git patch-id of each commit in
	// base..head, oldest first; "" for a commit with no changes.
	PatchIDs(ctx context.Context, base, head string) ([]string, error)
	// CombinedPatchID returns the stable git patch-id of the whole diff
	// from one commit to another, or "" when nothing changed.
	CombinedPatchID(ctx context.Context, from, to string) (string, error)
	// Rebase replays the commits in Base..Head onto Onto without touching
	// the working tree, and returns the new commits, oldest first. It wraps
	// ErrConflict, naming the commit and files, when a commit does not
	// apply cleanly; nothing is resolved (R-MRG-08).
	Rebase(ctx context.Context, r Rebase) ([]string, error)
	// Squash writes the whole change of Base..Head as one commit on Onto
	// without touching the working tree, for squash-rebase (R-MRG-03). It
	// wraps ErrConflict like Rebase.
	Squash(ctx context.Context, s Squash) (string, error)
	// Lock takes the landing lock of a target branch, waiting while
	// another lander holds it and breaking it after staleAfter; it returns
	// the release (ADR 0010).
	Lock(ctx context.Context, branch, holder string, staleAfter time.Duration) (func(context.Context) error, error)
	// UpdateBranch moves a branch from old to new only if it still points
	// at old (compare-and-swap), so a landing never overwrites another.
	// Where the branch is checked out, its files move along; that wraps
	// ErrRule and moves nothing if it would overwrite local edits or
	// untracked files (ADR 0010).
	UpdateBranch(ctx context.Context, branch, new, old string) error
	// Worktree checks a commit out in a new temporary directory, apart
	// from the repository's working tree, and returns the directory with
	// a function that removes it.
	Worktree(ctx context.Context, commit string) (string, func(context.Context) error, error)
	// AgentClone checks a commit out in a new temporary clone for an agent
	// to work in, and returns its directory with a function that removes
	// it. Commits made there are the agent's. The clone has no remote and
	// none of mint's records, so git in it cannot change the repository
	// (R-AGT-02, ADR 0012).
	AgentClone(ctx context.Context, commit string, agent Actor) (string, func() error, error)
	// TakeCommits copies the commits made in an agent's clone into the
	// repository, without moving a branch, and returns the last one.
	TakeCommits(ctx context.Context, dir string) (string, error)
	// KeepRebased keeps a rebased result that became a new revision of a
	// PR (R-MRG-06) on refs/mint/rebased/<pr>/<revision>, so it is shared
	// like the records, and returns the ref. The ref is written once.
	KeepRebased(ctx context.Context, pr string, revision int, head string) (string, error)
}

// Commit is one commit as Repo.Log reads it.
type Commit struct {
	SHA       string
	Committer string // email
	Message   string
}

// Squash says what to squash and how to commit it (ADR 0010).
type Squash struct {
	Base, Head string // the reviewed revision
	Onto       string // the target tip
	Author     Actor  // the PR's author (R-MRG-09)
	Committer  Actor  // mint
	Message    string // the PR summary as a Conventional Commit, with trailers
}

// Rebase says what to replay and how to commit it (ADR 0010).
type Rebase struct {
	Base, Head string // the reviewed revision
	Onto       string // the target tip
	Committer  Actor  // mint; each commit keeps its author (R-MRG-09)
	// Message builds each new commit message from the original and the
	// email of its author, for example by adding trailers.
	Message func(original, author string) string
}

// FileChange is one changed file in a diff.
type FileChange struct {
	Path      string // the new path; the old one for a deletion
	OldPath   string // set for renames
	Status    string // added, modified, deleted or renamed
	Additions int    // -1 for binary files
	Deletions int    // -1 for binary files
}

// Syncer is implemented by backends whose records live in clones that must
// be synced, such as the local backend (R-PR-07).
type Syncer interface {
	// Sync fetches the remote's records, merges diverged items by taking
	// the union of their records, and pushes the result.
	Sync(ctx context.Context, remote string) (*SyncResult, error)
	// SyncRemote names the remote to sync with unasked: origin, or the only
	// one. It is empty when there is none, or several without an origin.
	SyncRemote(ctx context.Context) (string, error)
	// LastSync is when records were last pushed to a remote; zero if never.
	LastSync(ctx context.Context) (time.Time, error)
}

// ErrRunning is returned when another run is going on in this repository.
var ErrRunning = errors.New("another mint run is going on")

// RunLocker is implemented by backends where two runs could be started in
// the same place, such as the local backend (R-FAC-03).
type RunLocker interface {
	// StartRun claims the repository for one run and returns the function
	// that ends it, or ErrRunning. A run that crashed holds no claim.
	StartRun(ctx context.Context) (end func() error, err error)
	// WorkingOn notes the issue the run has started on.
	WorkingOn(ctx context.Context, issue string) error
	// Running reports whether a run is going on, and on which issue: empty
	// while it is between issues.
	Running(ctx context.Context) (running bool, issue string, err error)
}

// RunLogger is implemented by backends that keep the logs of agent runs.
type RunLogger interface {
	// LogRun keeps the log of an agent's run.
	LogRun(ctx context.Context, run string, log []byte) error
}

// SyncResult reports what a sync did.
type SyncResult struct {
	Remote    string
	Fetched   int      // items on the remote
	Created   []string // items new to this clone, as kind/id
	Forwarded []string // items fast-forwarded
	Merged    []string // diverged items merged by union of records
	Conflicts []string // items not merged: the same record differs
	Pushed    bool
}

// ErrConflict is wrapped when a sync finds records that cannot be merged.
var ErrConflict = errors.New("conflict")

// ErrNotApplicable is wrapped when a commit of a PR cannot be rebased onto
// the target. It is an ErrConflict that someone has to resolve in the code.
var ErrNotApplicable = fmt.Errorf("rebase %w", ErrConflict)
