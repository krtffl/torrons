package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestVoteSeriesExistAtStart(t *testing.T) {
	if n := testutil.CollectAndCount(Votes, "torro_votes_total"); n != 2 {
		t.Fatalf("torro_votes_total series at start = %d, want 2 (arena=false/true)", n)
	}
}
