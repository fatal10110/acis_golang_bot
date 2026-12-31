package project

import (
	"testing"
	"time"
)

// BenchmarkBoardViewBuild is the registry's build of a view of the bench board after a claim moved
// it: what the view's index of the wants adds to a build (#1613).
func BenchmarkBoardViewBuild(b *testing.B) {
	r := newRig(b, nil, noProject, adena(5000))
	reg := benchBoard(r)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if i%2 == 0 {
			reg.ClaimWant(0x60000, scMid, true, 24*time.Hour, t0)
		} else {
			reg.ReleaseWant(0x60000, scMid)
		}
		reg.Snapshot(0, t0)
	}
}
