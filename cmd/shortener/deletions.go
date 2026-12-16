package main

import (
	"sync"
	"time"

	"github.com/mordvinx/go-shortener/internal/handler"
)

func runDeletions(requests <-chan handler.Deletion, ticks <-chan time.Time, batchSize int, deleteBatch func(handler.Deletion)) {
	jobs := make(chan handler.Deletion)
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			for job := range jobs {
				deleteBatch(job)
			}
		})
	}
	defer func() {
		close(jobs)
		workers.Wait()
	}()

	batches := make(map[string][]string)
	pending := 0
	flush := func() {
		for userID, ids := range batches {
			jobs <- handler.Deletion{UserID: userID, IDs: ids}
		}
		clear(batches)
		pending = 0
	}

	for {
		select {
		case deletion, ok := <-requests:
			if !ok {
				flush()
				return
			}
			batches[deletion.UserID] = append(batches[deletion.UserID], deletion.IDs...)
			pending += len(deletion.IDs)
			if pending >= batchSize {
				flush()
			}
		case <-ticks:
			flush()
		}
	}
}
