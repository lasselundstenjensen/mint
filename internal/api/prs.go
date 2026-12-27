package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// diffContext is the number of unchanged lines shown around each change.
// Reviewers can comment on these lines too, as on GitHub.
const diffContext = 3

// ActOnPR closes, reopens, readies or drafts a PR (R-PR-03). action is one
// of close, reopen, ready or draft; core.Transitions lists where each is
// allowed.
func (s *Service) ActOnPR(ctx context.Context, pr, action, agent string) (*PR, error) {
	return s.changePR(ctx, pr, agent, func(p *core.PR, id string, who core.Actor) (core.Record, error) {
		return p.Act(id, s.now(), who, core.Action(action))
	})
}

// AmendReview edits the body of, or retracts, one of the caller's reviews
// (R-REV-04). The original review record stays.
func (s *Service) AmendReview(ctx context.Context, in AmendInput) (*PR, error) {
	return s.changePR(ctx, in.PR, in.AgentName, func(p *core.PR, id string, who core.Actor) (core.Record, error) {
		return p.AmendReview(id, s.now(), who, in.Review, in.Body, in.Retract)
	})
}

// ChangeThread replies to a line comment, or resolves or reopens its thread
// (R-ARCH-04).
func (s *Service) ChangeThread(ctx context.Context, in ThreadInput) (*PR, error) {
	return s.changePR(ctx, in.PR, in.AgentName, func(p *core.PR, id string, who core.Actor) (core.Record, error) {
		if in.Action != "reply" && in.Body != "" {
			return core.Record{}, fmt.Errorf("%w: only a reply has a body", ErrRule)
		}
		switch in.Action {
		case "reply":
			return p.Reply(id, s.now(), who, in.Review, in.Comment, in.Body)
		case "resolve":
			return p.ResolveThread(id, s.now(), who, in.Review, in.Comment)
		case "reopen":
			return p.ReopenThread(id, s.now(), who, in.Review, in.Comment)
		}
		return core.Record{}, fmt.Errorf("%w: unknown action %q: use reply, resolve or reopen", ErrRule, in.Action)
	})
}

func (s *Service) changePR(ctx context.Context, pr, agent string,
	change func(p *core.PR, id string, who core.Actor) (core.Record, error)) (*PR, error) {
	full, err := s.resolveID(ctx, pr)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	who, err := s.actor(ctx, agent)
	if err != nil {
		return nil, err
	}
	id, err := core.NewID(s.now())
	if err != nil {
		return nil, err
	}
	rec, err := change(p, id, who)
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

// Diff returns the diff of one revision, from its merge base to its head
// (R-PR-05). revision 0 means the current one.
func (s *Service) Diff(ctx context.Context, pr string, revision int) (*Diff, error) {
	p, err := s.loadPR(ctx, pr)
	if err != nil {
		return nil, err
	}
	r, err := pickRevision(p, revision)
	if err != nil {
		return nil, err
	}
	return s.diff(ctx, p.ID, 0, r.Number, r.Base, r.Head)
}

// Interdiff returns the diff between the heads of two revisions (R-PR-05).
func (s *Service) Interdiff(ctx context.Context, pr string, from, to int) (*Diff, error) {
	p, err := s.loadPR(ctx, pr)
	if err != nil {
		return nil, err
	}
	a, err := pickRevision(p, from)
	if err != nil {
		return nil, err
	}
	b, err := pickRevision(p, to)
	if err != nil {
		return nil, err
	}
	return s.diff(ctx, p.ID, a.Number, b.Number, a.Head, b.Head)
}

func (s *Service) diff(ctx context.Context, pr string, fromRev, toRev int, from, to string) (*Diff, error) {
	patch, err := s.repo.Diff(ctx, from, to, diffContext)
	if err != nil {
		return nil, fmt.Errorf("diff %s..%s: %w: fetch the PR's branches so both commits are present", from, to, err)
	}
	files, err := s.repo.DiffFiles(ctx, from, to)
	if err != nil {
		return nil, err
	}
	hunks, err := hunksByPath(patch)
	if err != nil {
		return nil, err
	}
	out := &Diff{PR: pr, FromRevision: fromRev, ToRevision: toRev, From: from, To: to, Patch: patch, Files: []DiffFile{}}
	for _, f := range files {
		out.Files = append(out.Files, DiffFile{Path: f.Path, OldPath: f.OldPath, Status: f.Status, Additions: f.Additions, Deletions: f.Deletions,
			Hunks: append([]DiffHunk{}, hunks[f.Path]...)})
	}
	return out, nil
}

// hunksByPath are the patch's hunks by the file's path, the old one if it
// was deleted. A file that becomes a symlink is in the patch twice, as
// deleted and as added; both parts are under its path.
func hunksByPath(patch string) (map[string][]DiffHunk, error) {
	files, err := core.ParseDiff(patch)
	if err != nil {
		return nil, err
	}
	out := map[string][]DiffHunk{}
	for _, f := range files {
		path := f.NewPath
		if path == "" {
			path = f.OldPath
		}
		for _, h := range f.Hunks {
			hunk := DiffHunk{Lines: []DiffLine{}}
			for _, l := range h.Lines {
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: string(l.Kind), OldLine: l.Old, NewLine: l.New, Text: l.Text, NoNewline: l.NoNewline})
			}
			out[path] = append(out[path], hunk)
		}
	}
	return out, nil
}

func pickRevision(p *core.PR, n int) (core.Revision, error) {
	if n == 0 {
		return p.Current(), nil
	}
	if n < 1 || n > len(p.Revisions) {
		return core.Revision{}, fmt.Errorf("PR %s has revisions 1 to %d, not %d: %w", p.ID, len(p.Revisions), n, core.ErrNotFound)
	}
	return p.Revisions[n-1], nil
}

func (s *Service) loadPR(ctx context.Context, pr string) (*core.PR, error) {
	full, err := s.resolveID(ctx, pr)
	if err != nil {
		return nil, err
	}
	return s.load(ctx, full)
}

// placeComments works out where each anchored comment sits on the current
// revision, or marks it outdated (R-REV-02).
func (s *Service) placeComments(ctx context.Context, p *core.PR, out *PR) error {
	head := p.Current().Head
	diffs := map[string][]core.FileDiff{} // by the comment's commit
	for i := range out.Reviews {
		for j := range out.Reviews[i].Comments {
			c := &out.Reviews[i].Comments[j]
			if c.Commit == head {
				c.CurrentStartLine, c.CurrentEndLine = c.StartLine, c.EndLine
				continue
			}
			fd, ok := diffs[c.Commit]
			if !ok {
				patch, err := s.repo.Diff(ctx, c.Commit, head, 0)
				if err != nil {
					return err
				}
				if fd, err = core.ParseDiff(patch); err != nil {
					return err
				}
				diffs[c.Commit] = fd
			}
			c.CurrentStartLine, c.CurrentEndLine = c.StartLine, c.EndLine // unchanged file
			for _, f := range fd {
				if f.OldPath != c.Path {
					continue
				}
				start, end, ok := f.MapLines(c.StartLine, c.EndLine)
				if !ok || f.NewPath != c.Path {
					c.Outdated, c.CurrentStartLine, c.CurrentEndLine = true, 0, 0
				} else {
					c.CurrentStartLine, c.CurrentEndLine = start, end
				}
			}
		}
	}
	return nil
}

// Sync fetches the remote's records, merges items changed in both clones
// by taking the union of their records, and pushes (R-PR-07). Records that
// differ on both sides are reported as a conflict, never overwritten; all
// other items still sync.
func (s *Service) Sync(ctx context.Context, remote string) (*SyncResult, error) {
	sy, ok := s.store.(core.Syncer)
	if !ok {
		return nil, errors.New("this backend keeps no records in clones, so there is nothing to sync")
	}
	if remote == "" {
		remote = "origin"
	}
	r, err := sy.Sync(ctx, remote)
	if r == nil {
		return nil, err
	}
	out := &SyncResult{Remote: r.Remote, Fetched: r.Fetched, Pushed: r.Pushed,
		Created: nonNil(r.Created), Forwarded: nonNil(r.Forwarded), Merged: nonNil(r.Merged), Conflicts: nonNil(r.Conflicts)}
	return out, err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ErrConflict marks records that differ between two clones.
var ErrConflict = core.ErrConflict
