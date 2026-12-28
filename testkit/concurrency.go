package testkit

import (
	"database/sql"
	"sync"
	"testing"
	"time"
)

// AtOnce sends count requests at the same time and returns their answers. The
// function gets the number of the request, from 0.
func AtOnce(count int, send func(i int) *Response) []*Response {
	responses := make([]*Response, count)
	var senders sync.WaitGroup
	for i := range count {
		senders.Go(func() { responses[i] = send(i) })
	}
	senders.Wait()
	return responses
}

// WantOneSuccess checks that one of the answers has the status success, and that all
// the others are errors with the status refusal and this code.
func WantOneSuccess(tb testing.TB, responses []*Response, success, refusal int, code string) {
	tb.Helper()
	succeeded := 0
	for _, response := range responses {
		if response.Status == success {
			succeeded++
			continue
		}
		response.WantProblem(tb, refusal, code)
	}
	if succeeded != 1 {
		tb.Errorf("%d requests succeeded, want 1", succeeded)
	}
}

// WaitForLocks waits until PostgreSQL makes count statements wait for a lock in the
// database of the test, among those that name the table, or among all for an empty
// table. It fails the test after some seconds, and may be called from any goroutine.
func WaitForLocks(tb testing.TB, db *sql.DB, count int, table string) {
	tb.Helper()
	const query = `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock' AND strpos(query, $1) > 0`
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := db.QueryRowContext(tb.Context(), query, table).Scan(&waiting); err != nil {
			tb.Errorf("testkit: look for a lock: %v", err)
			return
		}
		if waiting >= count {
			return
		}
	}
	tb.Errorf("testkit: fewer than %d statements on %q wait for a lock", count, table)
}
