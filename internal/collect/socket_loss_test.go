package collect

import "testing"

func TestSocketDropCounterCumulativeAndWrap(t *testing.T) {
	r := &socketLossReader{}
	r.record(12)
	r.record(12)
	r.record(19)
	if r.dropped.Load() != 19 {
		t.Fatal("cumulative counters double counted")
	}
	r.last = ^uint32(0) - 2
	r.dropped.Store(0)
	r.record(2)
	if r.dropped.Load() != 5 {
		t.Fatal("32 bit wrap lost drops")
	}
}
