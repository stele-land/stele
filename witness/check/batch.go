package check

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/stele-land/stele/witness/chain"
)

// RunBatch dispatches captures in order of earliest open work and waits for
// all workers. The input is a single poll with distinct capture IDs. Runner
// callbacks may run concurrently for different captures.
func (r *Runner) RunBatch(ctx context.Context, captures []chain.Capture, workers int) error {
	if workers <= 0 || r.Planner == nil || r.Planner.Window <= 0 || r.Journal == nil {
		return fmt.Errorf("invalid witness batch configuration")
	}
	now := time.Now().Unix()
	current := now / r.Planner.Window * r.Planner.Window
	if err := r.Journal.Prune(current - 2*r.Planner.Window); err != nil {
		return fmt.Errorf("prune receipt journal: %w", err)
	}

	type job struct {
		capture chain.Capture
		window  int64
	}
	var jobs []job
	var failures []error
	for _, capture := range captures {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		check, due, err := r.Planner.Due(capture, now)
		if err != nil {
			failures = append(failures, fmt.Errorf("capture %d: %w", capture.ID, err))
		}
		var earliest int64
		if due {
			earliest = check.Window
		}
		if _, dissent, err := r.dissentDue(capture); err != nil || dissent {
			if earliest == 0 || capture.LastWindow < earliest {
				earliest = capture.LastWindow
			}
		}
		for _, window := range []int64{current - r.Planner.Window, current} {
			if window <= max(capture.LastWindow, r.completed[capture.ID]) || (earliest != 0 && window >= earliest) {
				continue
			}
			_, found, err := r.Journal.load(capture.ID, window)
			if err != nil || found {
				earliest = window
				break
			}
		}
		if earliest != 0 {
			jobs = append(jobs, job{capture, earliest})
		}
	}
	slices.SortStableFunc(jobs, func(a, b job) int {
		return cmp.Compare(a.window, b.window)
	})
	queue := make(chan int)
	results := make([]error, len(jobs))
	var group sync.WaitGroup
	for range min(workers, len(jobs)) {
		group.Go(func() {
			for i := range queue {
				if ctx.Err() != nil {
					return
				}
				results[i] = r.Run(ctx, jobs[i].capture, time.Now().Unix())
				if results[i] != nil {
					results[i] = fmt.Errorf("capture %d: %w", jobs[i].capture.ID, results[i])
				}
			}
		})
	}
dispatch:
	for i := range jobs {
		select {
		case queue <- i:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(queue)
	group.Wait()
	return errors.Join(append(failures, results...)...)
}
