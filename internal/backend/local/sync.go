package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/git"
)

var _ core.Syncer = (*Store)(nil)

// syncPrefix holds the last fetched remote records, like remote-tracking
// branches: refs/mint-sync/<remote>/<kind>/<id>. It is outside refs/mint/,
// so it is never pushed.
func syncPrefix(remote string) string { return "refs/mint-sync/" + remote + "/" }

// noPrompt makes git and ssh fail where they would ask for a password: they
// get "false" as the program to ask with (ADR 0009). Stored credentials and
// ssh agents still work.
var noPrompt = []string{"GIT_ASKPASS=false", "SSH_ASKPASS=false", "SSH_ASKPASS_REQUIRE=force", "GCM_INTERACTIVE=never"}

// Sync implements core.Syncer (R-PR-07, ADR 0002). Two clones that both
// appended to one item hold two commit chains; every record is its own
// file with a unique name, so the merge is the union of both trees, in a
// merge commit with both tips as parents. A record that exists on both
// sides with different content cannot be merged: that item is left as it
// is on both sides and reported as a conflict, while the others still sync
// (ADR 0009). A push rejected because the remote moved meanwhile is tried
// three times in all.
func (s *Store) Sync(ctx context.Context, remote string) (*core.SyncResult, error) {
	if remote == "" || strings.ContainsAny(remote, " /:") {
		return nil, fmt.Errorf("invalid remote name %q: give a remote from git remote", remote)
	}
	var res *core.SyncResult
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		res, err = s.syncOnce(ctx, remote)
		if !errors.Is(err, errRejected) {
			break
		}
	}
	if err == nil && len(res.Conflicts) > 0 {
		err = fmt.Errorf("%w: %s hold records that differ between this clone and %s; they were not synced: compare the records with git diff refs/mint/<kind>/<id> %s<kind>/<id>",
			core.ErrConflict, strings.Join(res.Conflicts, ", "), remote, syncPrefix(remote))
	}
	return res, err
}

// errRejected marks a push the remote refused, for example because it moved
// after the fetch.
var errRejected = errors.New("the remote refused the push")

func (s *Store) syncOnce(ctx context.Context, remote string) (*core.SyncResult, error) {
	res := &core.SyncResult{Remote: remote}
	prefix := syncPrefix(remote)
	// --refmap= stops git from also updating refs/mint/* through the
	// configured refspec, which fails for diverged items.
	if _, err := s.git.RunEnv(ctx, noPrompt, "", "fetch", "--quiet", "--no-tags", "--prune", "--refmap=", remote, "+refs/mint/*:"+prefix+"*", noLocks); err != nil {
		return nil, fmt.Errorf("fetching mint records from %s failed: %s", remote, gitSaid(err))
	}
	out, err := s.git.Run(ctx, "", "for-each-ref", "--format=%(refname) %(objectname)", prefix)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		ref, theirs, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		item := strings.TrimPrefix(ref, prefix) // <kind>/<id>
		local := "refs/mint/" + item
		res.Fetched++
		ours, err := s.tip(ctx, local)
		if err != nil {
			return nil, err
		}
		switch {
		case ours == "":
			if _, err := s.git.Run(ctx, "", "update-ref", local, theirs, strings.Repeat("0", len(theirs))); err != nil {
				return nil, err
			}
			res.Created = append(res.Created, item)
		case ours == theirs || s.isAncestor(ctx, theirs, ours):
		case s.isAncestor(ctx, ours, theirs):
			if _, err := s.git.Run(ctx, "", "update-ref", local, theirs, ours); err != nil {
				return nil, err
			}
			res.Forwarded = append(res.Forwarded, item)
		default:
			merged, conflict, err := s.union(ctx, item, ours, theirs, remote)
			if err != nil {
				return nil, err
			}
			if conflict {
				res.Conflicts = append(res.Conflicts, item)
				continue
			}
			if _, err := s.git.Run(ctx, "", "update-ref", local, merged, ours); err != nil {
				return nil, err
			}
			res.Merged = append(res.Merged, item)
		}
	}
	shared, err := s.git.Run(ctx, "", "for-each-ref", "--exclude=refs/mint/lock/", "--format=%(refname)", "refs/mint/")
	if err != nil {
		return nil, err
	}
	if len(strings.Fields(shared)) == len(res.Conflicts) {
		// Nothing to push, which git push calls a failure.
		return res, s.saveLastSync(ctx, time.Now())
	}
	// No "+": the remote only ever moves forward (R-CORE-04).
	push := []string{"push", "--quiet", "--porcelain", remote, "refs/mint/*:refs/mint/*", noLocks}
	for _, item := range res.Conflicts {
		push = append(push, "^refs/mint/"+item)
	}
	if _, err := s.git.RunEnv(ctx, noPrompt, "", push...); err != nil {
		var ge *git.GitError
		if errors.As(err, &ge) && (strings.Contains(ge.Stderr, "rejected") || strings.Contains(ge.Stderr, "failed to push")) {
			return nil, fmt.Errorf("pushing mint records to %s failed: %w: %s", remote, errRejected, ge.Stderr)
		}
		return nil, fmt.Errorf("pushing mint records to %s failed: %s", remote, gitSaid(err))
	}
	res.Pushed = true
	return res, s.saveLastSync(ctx, time.Now())
}

// gitSaid is git's own message, without the long command mint ran: people
// read it in mint status and at the bottom of each page.
func gitSaid(err error) string {
	var ge *git.GitError
	if errors.As(err, &ge) && ge.Stderr != "" {
		return ge.Stderr
	}
	return err.Error()
}

func (s *Store) isAncestor(ctx context.Context, a, b string) bool {
	_, err := s.git.Run(ctx, "", "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// union builds a merge commit whose tree holds the records of both tips.
func (s *Store) union(ctx context.Context, item, ours, theirs, remote string) (string, bool, error) {
	a, err := s.files(ctx, ours)
	if err != nil {
		return "", false, err
	}
	b, err := s.files(ctx, theirs)
	if err != nil {
		return "", false, err
	}
	var add []string
	for path, blob := range b {
		if mine, ok := a[path]; ok {
			if mine != blob {
				return "", true, nil
			}
			continue
		}
		add = append(add, path)
	}
	sort.Strings(add)

	idx, err := os.CreateTemp("", "mint-index-*")
	if err != nil {
		return "", false, err
	}
	idx.Close()
	os.Remove(idx.Name())
	defer os.Remove(idx.Name())
	env := []string{"GIT_INDEX_FILE=" + idx.Name()}
	if _, err := s.git.RunEnv(ctx, env, "", "read-tree", ours+"^{tree}"); err != nil {
		return "", false, err
	}
	for _, path := range add {
		if _, err := s.git.RunEnv(ctx, env, "", "update-index", "--add", "--cacheinfo", "100644,"+b[path]+","+path); err != nil {
			return "", false, err
		}
	}
	tree, err := s.git.RunEnv(ctx, env, "", "write-tree")
	if err != nil {
		return "", false, err
	}
	kind, id, _ := strings.Cut(item, "/")
	msg := fmt.Sprintf("chore(sync): merge diverged records of %s %s\n\nMerged %d record(s) from %s.\n", kind, id, len(add), remote)
	commit, err := s.git.Run(ctx, msg, "commit-tree", tree, "-p", ours, "-p", theirs)
	return commit, false, err
}

// files maps each record path in a commit's tree to its blob.
func (s *Store) files(ctx context.Context, commit string) (map[string]string, error) {
	out, err := s.git.Run(ctx, "", "ls-tree", "-r", "--format=%(objectname) %(path)", commit)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if blob, path, ok := strings.Cut(l, " "); ok {
			m[path] = blob
		}
	}
	return m, nil
}
