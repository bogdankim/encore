package player

import (
	"testing"
	"time"

	"github.com/bogdankim/encore/internal/bridge"
)

// Music that stops answering must not look like music that plays on.
func TestNoReportsStopsTheClock(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(1)
	r.p.PlayContext(Source{Kind: KindSongs}, ts, 0)
	r.played(ts[0].PID)
	r.playing(ts[0].PID, 0.001) // it moves
	r.clock.Advance(silentAfter - time.Second)
	if s := r.p.State(); s.NoReports || s.Position != 9*time.Second+time.Millisecond {
		t.Fatalf("a short gap: NoReports=%v position=%v", s.NoReports, s.Position)
	}
	r.clock.Advance(time.Minute)
	if s := r.p.State(); !s.NoReports || s.Position != silentAfter+time.Millisecond {
		t.Fatalf("a long gap: NoReports=%v position=%v, want true at %v", s.NoReports, s.Position, silentAfter)
	}
	r.playing(ts[0].PID, 80)
	r.clock.Advance(time.Second)
	if s := r.p.State(); s.NoReports || s.Position != 81*time.Second {
		t.Fatalf("after a report: NoReports=%v position=%v", s.NoReports, s.Position)
	}
}

// The bridge reports nothing while paused, however long, and that is fine.
func TestResumeAfterLongPauseIsNotNoReports(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(1)
	r.p.PlayContext(Source{Kind: KindSongs}, ts, 0)
	r.played(ts[0].PID)
	r.p.Observe(bridge.PlayerEvent{NowPlaying: r.nowPlaying(ts[0].PID, bridge.Paused, 30)})
	r.clock.Advance(time.Hour)
	if r.p.State().NoReports {
		t.Fatal("NoReports while paused")
	}
	r.p.Toggle()
	if s := r.p.State(); s.NoReports || s.NowPlaying.State != bridge.Playing {
		t.Fatalf("right after resuming: NoReports=%v state=%v", s.NoReports, s.NowPlaying.State)
	}
}
