package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type fakePurger struct{ calls chan [3]time.Time }

func (f fakePurger) PurgeOldRecords(_ context.Context, publicationsBefore, importsBefore, deletedAdsBefore time.Time) error {
	f.calls <- [3]time.Time{publicationsBefore, importsBefore, deletedAdsBefore}

	return nil
}

func TestRunPurge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := fakePurger{calls: make(chan [3]time.Time, 10)}
	done := make(chan struct{})

	go func() {
		runPurge(ctx, p, 10*time.Millisecond, 24*time.Hour, 7*24*time.Hour, 30*24*time.Hour)
		close(done)
	}()

	select {
	case got := <-p.calls:
		assert.WithinDuration(t, time.Now().Add(-25*time.Hour), got[0], time.Minute)
		assert.WithinDuration(t, time.Now().Add(-7*24*time.Hour), got[1], time.Minute)
		assert.WithinDuration(t, time.Now().Add(-30*24*time.Hour), got[2], time.Minute)
	case <-time.After(2 * time.Second):
		t.Fatal("the purge never ran")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the purge did not stop with its context")
	}
}

type failingPurger struct{ calls chan struct{} }

func (f failingPurger) PurgeOldRecords(context.Context, time.Time, time.Time, time.Time) error {
	f.calls <- struct{}{}

	return errors.New("db down")
}

func TestRunPurgeKeepsGoingAfterAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := failingPurger{calls: make(chan struct{}, 10)}

	go runPurge(ctx, p, 10*time.Millisecond, time.Hour, time.Hour, time.Hour)

	for range 2 {
		select {
		case <-p.calls:
		case <-time.After(2 * time.Second):
			t.Fatal("a failed purge must not stop the job")
		}
	}
}

func TestRunFailsFastWhenTheDatabaseIsUnreachable(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://ads:ads@127.0.0.1:1/ads?sslmode=disable&connect_timeout=1")

	assert.ErrorContains(t, run(), "unable to reach database")
}
