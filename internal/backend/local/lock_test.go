package local

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestLockSerialisesLanders: landers on one target take turns; a lander
// on another target does not wait (ADR 0010, R-MRG-07).
//
//	lander 1 ──[ lock main ]─────────────── unlock
//	lander 2 ────── waits ──────────────────[ lock main ]── unlock
//	lander 3 ──[ lock release/1 ]── unlock          (no wait)
func TestLockSerialisesLanders(t *testing.T) {
	eval.Rule(t, "E-MRG-06")
	s, _ := newRepo(t)
	ctx := context.Background()
	const landers = 8
	var mu sync.Mutex
	inside, most := 0, 0
	var wg sync.WaitGroup
	for i := 0; i < landers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := s.Lock(ctx, "main", "lander", time.Minute)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			inside++
			most = max(most, inside)
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			inside--
			mu.Unlock()
			if err := unlock(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	unlock, err := s.Lock(ctx, "release/1", "other", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := unlock(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if most != 1 {
		t.Errorf("%d landers held the main lock at once, want 1", most)
	}
	if _, err := s.git.Run(ctx, "", "rev-parse", "--verify", "-q", LockPrefix+"main"); err == nil {
		t.Error("lock ref left behind after the last unlock")
	}
}

// TestStaleLock: a lock older than staleAfter is broken; its old holder
// can no longer unlock, so it cannot release the new holder's lock. Taking
// a free lock logs nothing; breaking one and failing to release are
// logged as warnings.
func TestStaleLock(t *testing.T) {
	eval.Rule(t, "E-MRG-06")
	s, _ := newRepo(t)
	var logs bytes.Buffer
	ctx := zerolog.New(&logs).Level(zerolog.InfoLevel).WithContext(context.Background())
	crashed, err := s.Lock(ctx, "main", "crashed", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Errorf("taking a free lock logged: %s", logs.String())
	}

	waiting, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := s.Lock(waiting, "main", "patient", time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("fresh lock taken: %v, want to wait until the context ends", err)
	}

	time.Sleep(20 * time.Millisecond)
	unlock, err := s.Lock(ctx, "main", "next", 10*time.Millisecond)
	if err != nil {
		t.Fatalf("stale lock not broken: %v", err)
	}
	if err := crashed(ctx); err == nil {
		t.Error("old holder released a lock it no longer holds")
	}
	if err := unlock(ctx); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"level":"warn","branch":"main","holder":"patient","waited"`, "gave up waiting",
		`"holder":"next"`, "broke a stale landing lock", "could not release the landing lock"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, logs.String())
		}
	}
}
