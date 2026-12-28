package local

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/git"
)

// AgentClone implements core.Repo with a shared clone: it borrows the
// repository's objects, so it is quick to make, but has refs of its own.
//
//	repository                 clone
//	objects             ◄────  reads them, writes its own
//	refs/mint/*, remotes       has none
//	branches                   copies
func (s *Store) AgentClone(ctx context.Context, commit string, agent core.Actor) (string, func() error, error) {
	dir, err := os.MkdirTemp("", "mint-agent-")
	if err != nil {
		return "", nil, err
	}
	remove := func() error { return os.RemoveAll(dir) }
	if _, err := s.git.Run(ctx, "", "clone", "--quiet", "--shared", "--no-checkout", s.git.Dir, dir); err != nil {
		return "", nil, errors.Join(err, remove())
	}
	clone := &git.Git{Dir: dir, Env: s.git.Env}
	for _, args := range [][]string{
		{"remote", "remove", "origin"}, // the repository itself
		{"config", "user.name", agent.Name},
		{"config", "user.email", agent.Email},
		{"config", "commit.gpgSign", "false"}, // the key is the person's, not the agent's
		{"checkout", "--quiet", "--detach", commit},
	} {
		if _, err := clone.Run(ctx, "", args...); err != nil {
			return "", nil, errors.Join(err, remove())
		}
	}
	return dir, remove, nil
}

// TakeCommits implements core.Repo with a fetch. It reads the clone the way
// git reads any remote, so nothing an agent left in its config or hooks
// runs, and leaves FETCH_HEAD to the person's own fetches.
func (s *Store) TakeCommits(ctx context.Context, dir string) (string, error) {
	out, err := s.git.Run(ctx, "", "ls-remote", dir, "HEAD")
	if err != nil {
		return "", err
	}
	head, _, _ := strings.Cut(out, "\t")
	_, err = s.git.Run(ctx, "", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", dir, head)
	return head, err
}
