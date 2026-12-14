package main

import (
	"slices"
	"testing"
	"time"

	"github.com/mordvinx/go-shortener/internal/handler"
)

func TestRunDeletions(t *testing.T) {
	requests := make(chan handler.Deletion)
	ticks := make(chan time.Time)
	started := make(chan handler.Deletion, 3)
	release := make(chan struct{})
	defer close(release)
	defer close(requests)
	go runDeletions(requests, ticks, 3, func(job handler.Deletion) {
		started <- job
		<-release
	})

	submit := func(userID, id string) {
		t.Helper()
		select {
		case requests <- handler.Deletion{UserID: userID, IDs: []string{id}}:
		case <-time.After(time.Second):
			t.Fatal("collector did not accept the deletion")
		}
	}
	next := func() handler.Deletion {
		t.Helper()
		select {
		case job := <-started:
			return job
		case <-time.After(time.Second):
			t.Fatal("worker did not start the deletion")
			return handler.Deletion{}
		}
	}

	submit("timer-user", "timer-id")
	select {
	case ticks <- time.Now():
	case <-time.After(time.Second):
		t.Fatal("collector did not receive the tick")
	}
	if job := next(); job.UserID != "timer-user" || !slices.Equal(job.IDs, []string{"timer-id"}) {
		t.Fatalf("timer flushed %+v", job)
	}
	release <- struct{}{}

	submit("first-user", "first-id")
	submit("second-user", "second-id")
	submit("first-user", "third-id")
	got := make(map[string][]string)
	for range 2 {
		job := next()
		got[job.UserID] = job.IDs
	}
	if !slices.Equal(got["first-user"], []string{"first-id", "third-id"}) ||
		!slices.Equal(got["second-user"], []string{"second-id"}) {
		t.Fatalf("size threshold flushed %v", got)
	}
}
