// Package local is the git backend: it keeps every PR as its own ref,
// refs/mint/pr/<id>, pointing at an append-only chain of commits whose
// trees hold one JSON file per record (R-PR-06, ADR 0002).
package local

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/git"
)

// RefPrefix is where PR refs live.
const RefPrefix = "refs/mint/pr/"

// refPrefix is where items of a kind live: refs/mint/pr/, refs/mint/issue/.
func refPrefix(kind core.Kind) string { return "refs/mint/" + string(kind) + "/" }

// noLocks is a negative refspec that keeps landing locks
// (refs/mint/lock/<branch>, ADR 0010) out of every fetch and push: a lock
// belongs to the clone that lands.
const noLocks = "^refs/mint/lock/*"

// Store implements core.Store and core.Repo on a git repository.
type Store struct{ git *git.Git }

// Open returns a store for the repository at dir.
func Open(ctx context.Context, dir string) (*Store, error) {
	g := &git.Git{Dir: dir}
	if _, err := g.Run(ctx, "", "rev-parse", "--git-dir"); err != nil {
		return nil, fmt.Errorf("%s is not a git repository: run mint inside a git repository", dir)
	}
	return &Store{git: g}, nil
}

var (
	_ core.Store = (*Store)(nil)
	_ core.Repo  = (*Store)(nil)
)

// Append writes records as new files on top of the PR's ref, one commit per
// call. The ref is moved with a compare-and-swap, so a concurrent writer is
// never overwritten: on a race we rebuild on the new tip and retry. Records
// have unique file names, so two writers never touch the same file.
func (s *Store) Append(ctx context.Context, kind core.Kind, id string, recs ...core.Record) error {
	if !core.ValidID(id) {
		return fmt.Errorf("invalid %s id %q", kind, id)
	}
	if len(recs) == 0 {
		return fmt.Errorf("%s %s: no records to append", kind, id)
	}
	for _, r := range recs {
		if r.Kind() != kind || r.Item() != id {
			return fmt.Errorf("record %s belongs to %s %s, not %s %s", r.ID, r.Kind(), r.Item(), kind, id)
		}
	}
	ref := refPrefix(kind) + id
	name := map[core.Kind]string{core.KindPR: "PR", core.KindIssue: "issue"}[kind]
	for attempt := 0; attempt < 20; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*attempt) * time.Millisecond)
		}
		parent, err := s.tip(ctx, ref)
		if err != nil {
			return err
		}
		if parent != "" && recs[0].Creates() {
			return fmt.Errorf("%w: %s %s already exists", core.ErrRule, name, id)
		}
		if parent == "" && !recs[0].Creates() {
			return fmt.Errorf("%s %s: %w", name, id, core.ErrNotFound)
		}
		commit, err := s.commit(ctx, parent, recs)
		if err != nil {
			return err
		}
		old := parent
		if old == "" {
			old = strings.Repeat("0", 40) // ref must not exist yet
		}
		if _, err := s.git.Run(ctx, "", "update-ref", ref, commit, old); err == nil {
			return nil
		} else if parent == "" {
			return fmt.Errorf("%s %s already exists: %w", name, id, err)
		}
	}
	return fmt.Errorf("%s %s: gave up after repeated concurrent updates; try again", name, id)
}

func (s *Store) tip(ctx context.Context, ref string) (string, error) {
	out, err := s.git.Run(ctx, "", "for-each-ref", "--format=%(objectname)", ref)
	if err != nil {
		return "", err
	}
	return out, nil
}

// commit builds a tree of parent's files plus recs, then a commit on parent.
func (s *Store) commit(ctx context.Context, parent string, recs []core.Record) (string, error) {
	idx, err := os.CreateTemp("", "mint-index-*")
	if err != nil {
		return "", err
	}
	idx.Close()
	os.Remove(idx.Name()) // git wants to create it itself
	defer os.Remove(idx.Name())
	env := []string{"GIT_INDEX_FILE=" + idx.Name()}

	if parent != "" {
		if _, err := s.git.RunEnv(ctx, env, "", "read-tree", parent+"^{tree}"); err != nil {
			return "", err
		}
	} else if _, err := s.git.RunEnv(ctx, env, "", "read-tree", "--empty"); err != nil {
		return "", err
	}
	for _, r := range recs {
		data, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return "", err
		}
		blob, err := s.git.Run(ctx, string(data)+"\n", "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		path := fmt.Sprintf("records/%s.json", r.ID)
		if _, err := s.git.RunEnv(ctx, env, "", "update-index", "--add", "--cacheinfo", "100644,"+blob+","+path); err != nil {
			return "", err
		}
	}
	tree, err := s.git.RunEnv(ctx, env, "", "write-tree")
	if err != nil {
		return "", err
	}
	args := []string{"commit-tree", tree}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	a := recs[0].Actor
	author := []string{"GIT_AUTHOR_NAME=" + a.Name, "GIT_AUTHOR_EMAIL=" + a.Email,
		"GIT_AUTHOR_DATE=" + recs[0].At.Format("2006-01-02T15:04:05Z07:00")}
	return s.git.RunEnv(ctx, author, commitMessage(recs), args...)
}

// commitMessage describes the records as a Conventional Commit (R-CORE-06).
func commitMessage(recs []core.Record) string {
	r := recs[0]
	switch r.Type {
	case core.RecordOpened:
		return fmt.Sprintf("chore(pr): open %s\n\n%s\n", r.PR, r.Opened.Title)
	case core.RecordRevised:
		return fmt.Sprintf("chore(pr): add revision %d to %s\n\nHead: %s\n", r.Revision.Number, r.PR, r.Revision.Head)
	case core.RecordReviewed:
		return fmt.Sprintf("chore(review): %s revision %d of %s\n", r.Review.Verdict, r.Review.Revision, r.PR)
	case core.RecordIssueOpened:
		return fmt.Sprintf("chore(issue): open %s\n\n%s\n", r.Issue, r.IssueOpened.Title)
	}
	if r.Kind() == core.KindIssue {
		verb := strings.TrimPrefix(string(r.Type), "issue.")
		return fmt.Sprintf("chore(issue): record %s on %s\n", verb, r.Issue)
	}
	return fmt.Sprintf("chore(pr): update %s\n", r.PR)
}

// Records reads every record file on the item's ref.
func (s *Store) Records(ctx context.Context, kind core.Kind, id string) ([]core.Record, error) {
	ref := refPrefix(kind) + id
	tip, err := s.tip(ctx, ref)
	if err != nil {
		return nil, err
	}
	if tip == "" {
		return nil, fmt.Errorf("%s %s: %w", kind, id, core.ErrNotFound)
	}
	names, err := s.git.Run(ctx, "", "ls-tree", "--name-only", tip, "records/")
	if err != nil {
		return nil, err
	}
	var specs []string
	for _, n := range strings.Split(names, "\n") {
		if n != "" {
			specs = append(specs, tip+":"+n)
		}
	}
	// One cat-file process for all records.
	out, err := s.git.RunRaw(ctx, nil, strings.Join(specs, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return parseBatch(out, len(specs))
}

func parseBatch(out string, n int) ([]core.Record, error) {
	objects, err := splitBatch(out, n)
	if err != nil {
		return nil, err
	}
	var recs []core.Record
	for _, o := range objects {
		var r core.Record
		if err := json.Unmarshal([]byte(o.body), &r); err != nil {
			return nil, fmt.Errorf("record %s: %w", o.sha, err)
		}
		recs = append(recs, r)
	}
	return recs, nil
}

type object struct{ sha, body string }

// splitBatch splits git cat-file --batch output into its n objects.
func splitBatch(out string, n int) ([]object, error) {
	var objects []object
	rest := out
	for i := 0; i < n; i++ {
		header, body, ok := strings.Cut(rest, "\n")
		if !ok {
			return nil, errors.New("truncated cat-file output")
		}
		var sha, typ string
		var size int
		if _, err := fmt.Sscanf(header, "%s %s %d", &sha, &typ, &size); err != nil {
			return nil, fmt.Errorf("cat-file header %q: %w", header, err)
		}
		if size+1 > len(body) {
			return nil, errors.New("truncated cat-file output")
		}
		objects = append(objects, object{sha, body[:size]})
		rest = body[size+1:] // each object is followed by a newline
	}
	return objects, nil
}

// RecordsOfAll reads the records of every item of a kind with three git
// processes, however many items there are: one lists the refs, one reads
// each item's records tree, one reads every record (R-NF-01).
func (s *Store) RecordsOfAll(ctx context.Context, kind core.Kind) (map[string][]core.Record, error) {
	prefix := refPrefix(kind)
	refs, err := s.git.Run(ctx, "", "for-each-ref", "--format=%(objectname) %(refname)", prefix)
	if err != nil {
		return nil, err
	}
	var ids, trees []string
	for _, l := range strings.Split(refs, "\n") {
		if tip, ref, ok := strings.Cut(l, " "); ok {
			ids = append(ids, strings.TrimPrefix(ref, prefix))
			trees = append(trees, tip+":records")
		}
	}
	all := map[string][]core.Record{}
	if len(ids) == 0 {
		return all, nil
	}
	out, err := s.git.RunRaw(ctx, nil, strings.Join(trees, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	treeObjects, err := splitBatch(out, len(ids))
	if err != nil {
		return nil, err
	}
	var blobs []string
	count := map[string]int{}
	for i, t := range treeObjects {
		shas, err := treeEntries(t.body, len(t.sha)/2)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", kind, ids[i], err)
		}
		blobs = append(blobs, shas...)
		count[ids[i]] = len(shas)
	}
	out, err = s.git.RunRaw(ctx, nil, strings.Join(blobs, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	recs, err := parseBatch(out, len(blobs))
	if err != nil {
		return nil, err
	}
	for _, id := range ids { // blobs are in ids order
		all[id], recs = recs[:count[id]:count[id]], recs[count[id]:]
	}
	return all, nil
}

// treeEntries returns the object IDs in a raw tree object, in name order.
// Each entry is "<mode> <name>\0" followed by the binary object ID.
func treeEntries(tree string, hashLen int) ([]string, error) {
	var shas []string
	for rest := tree; rest != ""; {
		nul := strings.IndexByte(rest, 0)
		if nul < 0 || nul+1+hashLen > len(rest) {
			return nil, errors.New("malformed tree object")
		}
		shas = append(shas, hex.EncodeToString([]byte(rest[nul+1:nul+1+hashLen])))
		rest = rest[nul+1+hashLen:]
	}
	return shas, nil
}

// List returns all IDs of a kind, oldest first.
func (s *Store) List(ctx context.Context, kind core.Kind) ([]string, error) {
	prefix := refPrefix(kind)
	out, err := s.git.Run(ctx, "", "for-each-ref", "--sort=refname", "--format=%(refname)", prefix)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range strings.Split(out, "\n") {
		if id := strings.TrimPrefix(l, prefix); id != "" && id != l {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// Versions implements core.Store: an item's version is its ref's tip.
func (s *Store) Versions(ctx context.Context) (map[core.Item]string, error) {
	kinds := []core.Kind{core.KindPR, core.KindIssue}
	args := []string{"for-each-ref", "--format=%(objectname) %(refname)"}
	for _, kind := range kinds {
		args = append(args, refPrefix(kind))
	}
	out, err := s.git.Run(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	versions := map[core.Item]string{}
	for _, line := range strings.Split(out, "\n") {
		tip, ref, _ := strings.Cut(line, " ")
		for _, kind := range kinds {
			if id, ok := strings.CutPrefix(ref, refPrefix(kind)); ok {
				versions[core.Item{Kind: kind, ID: id}] = tip
			}
		}
	}
	return versions, nil
}

// Resolve implements core.Repo.
func (s *Store) Resolve(ctx context.Context, rev string) (string, error) {
	out, err := s.git.Run(ctx, "", "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil || out == "" {
		return "", fmt.Errorf("cannot resolve %q to a commit: check the branch name", rev)
	}
	return out, nil
}

// Message implements core.Repo.
func (s *Store) Message(ctx context.Context, commit string) (string, error) {
	return s.git.Run(ctx, "", "show", "--no-patch", "--format=%B", commit)
}

// Log implements core.Repo.
func (s *Store) Log(ctx context.Context, from, to string) ([]core.Commit, error) {
	commits := to
	if from != "" {
		commits = from + ".." + to
	}
	out, err := s.git.RunRaw(ctx, nil, "", "log", "-z", "--reverse", "--topo-order", "--format=%H%n%ce%n%B", commits)
	if err != nil {
		return nil, err
	}
	var log []core.Commit
	for _, entry := range strings.Split(strings.TrimRight(out, "\x00"), "\x00") {
		if entry == "" {
			continue
		}
		f := strings.SplitN(entry, "\n", 3)
		log = append(log, core.Commit{SHA: f[0], Committer: f[1], Message: strings.TrimRight(f[2], "\n")})
	}
	return log, nil
}

// MergeBase implements core.Repo.
func (s *Store) MergeBase(ctx context.Context, a, b string) (string, error) {
	out, err := s.git.Run(ctx, "", "merge-base", a, b)
	if err != nil {
		return "", fmt.Errorf("%s and %s share no history", a, b)
	}
	return out, nil
}

// CurrentBranch implements core.Repo.
func (s *Store) CurrentBranch(ctx context.Context) (string, error) {
	out, err := s.git.Run(ctx, "", "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", errors.New("HEAD is detached: check out a branch or pass --source")
	}
	return out, nil
}

// Identity implements core.Repo.
func (s *Store) Identity(ctx context.Context) (string, string, error) {
	name, _ := s.git.Run(ctx, "", "config", "user.name")
	email, _ := s.git.Run(ctx, "", "config", "user.email")
	if name == "" || email == "" {
		return "", "", errors.New("git user.name and user.email are not set: run git config user.name and git config user.email")
	}
	return name, email, nil
}

// Init adds fetch and push refspecs for refs/mint/* to every remote, so
// records travel with plain git fetch and push (R-PR-06).
func (s *Store) Init(ctx context.Context) ([]string, error) {
	out, err := s.git.Run(ctx, "", "remote")
	if err != nil {
		return nil, err
	}
	// No leading "+": record refs are append-only, so a non-fast-forward
	// update is refused rather than forced (R-CORE-04, R-PR-07).
	const spec = "refs/mint/*:refs/mint/*"
	var configured []string
	for _, remote := range strings.Fields(out) {
		for _, key := range []string{"fetch", "push"} {
			k := "remote." + remote + "." + key
			existing, _ := s.git.Run(ctx, "", "config", "--get-all", k)
			if key == "push" && existing == "" {
				// An explicit push refspec replaces the default; keep pushing
				// the current branch as git does without one.
				if _, err := s.git.Run(ctx, "", "config", "--add", k, "HEAD"); err != nil {
					return nil, err
				}
			}
			for _, sp := range []string{spec, noLocks} {
				if strings.Contains(existing, sp) {
					continue
				}
				if _, err := s.git.Run(ctx, "", "config", "--add", k, sp); err != nil {
					return nil, err
				}
			}
		}
		configured = append(configured, remote)
	}
	return configured, nil
}

// Diff implements core.Repo.
func (s *Store) Diff(ctx context.Context, from, to string, context int) (string, error) {
	return s.git.RunRaw(ctx, nil, "", "diff", "--no-color", "--no-ext-diff", "--find-renames",
		"--src-prefix=a/", "--dst-prefix=b/", fmt.Sprintf("-U%d", context), from, to, "--")
}

// ReadFile implements core.Repo.
func (s *Store) ReadFile(ctx context.Context, rev, path string) ([]byte, error) {
	obj := rev + ":" + path
	if _, err := s.git.Run(ctx, "", "cat-file", "-e", obj); err != nil {
		return nil, fmt.Errorf("%s at %s: %w", path, rev, core.ErrNotFound)
	}
	out, err := s.git.RunRaw(ctx, nil, "", "cat-file", "blob", obj)
	return []byte(out), err
}

// PatchIDs implements core.Repo.
func (s *Store) PatchIDs(ctx context.Context, base, head string) ([]string, error) {
	commits, err := s.git.Run(ctx, "", "rev-list", "--reverse", base+".."+head)
	if err != nil || commits == "" {
		return nil, err
	}
	patches, err := s.git.RunRaw(ctx, nil, "", "log", "--no-color", "--no-ext-diff", "-p",
		"--format=commit %H", base+".."+head)
	if err != nil {
		return nil, err
	}
	byCommit, err := s.patchIDs(ctx, patches)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range strings.Split(commits, "\n") {
		out = append(out, byCommit[c])
	}
	return out, nil
}

// CombinedPatchID implements core.Repo.
func (s *Store) CombinedPatchID(ctx context.Context, from, to string) (string, error) {
	diff, err := s.git.RunRaw(ctx, nil, "", "diff", "--no-color", "--no-ext-diff", from, to, "--")
	if err != nil {
		return "", err
	}
	out, err := s.git.Run(ctx, diff, "patch-id", "--stable")
	if err != nil {
		return "", err
	}
	id, _, _ := strings.Cut(out, " ") // "<patch-id> <zero commit ID>", or "" for no changes
	return id, nil
}

// patchIDs runs git patch-id --stable on commit patches and maps each
// commit to its patch-id. Commits without changes
// are left out, as git patch-id prints nothing for them.
func (s *Store) patchIDs(ctx context.Context, patches string) (map[string]string, error) {
	out, err := s.git.Run(ctx, patches, "patch-id", "--stable")
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if id, commit, ok := strings.Cut(line, " "); ok {
			ids[commit] = id
		}
	}
	return ids, nil
}

// DiffFiles implements core.Repo.
func (s *Store) DiffFiles(ctx context.Context, from, to string) ([]core.FileChange, error) {
	status, err := s.git.RunRaw(ctx, nil, "", "diff", "--no-ext-diff", "--find-renames", "--name-status", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	nums, err := s.git.RunRaw(ctx, nil, "", "diff", "--no-ext-diff", "--find-renames", "--numstat", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	var out []core.FileChange
	f := strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	for i := 0; i < len(f) && f[i] != ""; {
		c := core.FileChange{}
		code := f[i]
		switch code[0] {
		case 'R', 'C':
			c.Status, c.OldPath, c.Path = "renamed", f[i+1], f[i+2]
			i += 3
		default:
			c.Path = f[i+1]
			c.Status = map[byte]string{'A': "added", 'D': "deleted", 'M': "modified", 'T': "modified"}[code[0]]
			if c.Status == "" {
				c.Status = "modified"
			}
			i += 2
		}
		out = append(out, c)
	}
	// numstat -z: "add\tdel\tpath\0", or "add\tdel\t\0old\0new\0" for renames.
	n := strings.Split(strings.TrimSuffix(nums, "\x00"), "\x00")
	for i, k := 0, 0; i < len(n) && k < len(out); k++ {
		parts := strings.SplitN(n[i], "\t", 3)
		if len(parts) < 3 {
			return nil, fmt.Errorf("unexpected numstat output %q", n[i])
		}
		out[k].Additions, out[k].Deletions = count(parts[0]), count(parts[1])
		if parts[2] == "" {
			i += 3
		} else {
			i++
		}
	}
	return out, nil
}

func count(s string) int {
	if s == "-" {
		return -1
	}
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}
