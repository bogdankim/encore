package player

import (
	"testing"
	"time"

	"github.com/bogdankim/encore/internal/bridge"
)

// Music reports a new track before it can be heard: paused, then playing with
// the position standing still. The clock waits, so it never has to jump back.
func TestClockWaitsUntilTheTrackIsHeard(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(3)
	still := func(when string) {
		t.Helper()
		r.clock.Advance(700 * time.Millisecond)
		if s := r.p.State(); s.Position != 0 || !s.Starting || s.NowPlaying.State != bridge.Playing {
			t.Fatalf("%s: position=%v starting=%v state=%v", when, s.Position, s.Starting, s.NowPlaying.State)
		}
	}
	heard := func(pid string) {
		t.Helper()
		r.playing(pid, 0.2)
		r.clock.Advance(500 * time.Millisecond)
		if s := r.p.State(); s.Position != 700*time.Millisecond || s.Starting {
			t.Fatalf("heard: position=%v starting=%v", s.Position, s.Starting)
		}
	}
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.flush()
	still("play sent")
	r.p.Observe(bridge.PlayerEvent{NowPlaying: r.nowPlaying(ts[0].PID, bridge.Paused, 0)})
	still("paused while it loads")
	r.playing(ts[0].PID, 0)
	still("playing, not moving")
	r.playing(ts[0].PID, 0)
	still("still not moving")
	heard(ts[0].PID)

	r.p.Next()
	r.flush()
	r.playing(ts[0].PID, 1) // the old track, a last time
	still("next sent")
	r.playing(ts[1].PID, 0)
	still("next, not moving")
	heard(ts[1].PID)
}

// Music moving on by itself has nothing to wait for.
func TestClockRunsOnAcrossTracks(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(2)
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.played(ts[0].PID)
	r.playing(ts[0].PID, 199)
	r.playing(ts[1].PID, 0)
	r.clock.Advance(300 * time.Millisecond)
	if s := r.p.State(); s.Position != 300*time.Millisecond || s.Starting {
		t.Fatalf("position=%v starting=%v", s.Position, s.Starting)
	}
}

// After a seek while a track starts, old positions don't count as movement.
func TestSeekWhileStarting(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(1)
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.played(ts[0].PID)
	r.p.Seek(30 * time.Second)
	r.clock.Advance(holdFor)
	r.playing(ts[0].PID, 30)
	r.clock.Advance(500 * time.Millisecond)
	if s := r.p.State(); s.Position != 30*time.Second || !s.Starting {
		t.Fatalf("position=%v starting=%v", s.Position, s.Starting)
	}
	r.playing(ts[0].PID, 30.2)
	if s := r.p.State(); s.Position != 30200*time.Millisecond || s.Starting {
		t.Fatalf("position=%v starting=%v", s.Position, s.Starting)
	}
}

// A report read as the track changed has the new track at the old one's end.
func TestReportAcrossTheTrackChange(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(2)
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.played(ts[0].PID)
	r.playing(ts[0].PID, 199.1)
	r.playing(ts[1].PID, 200)
	if s := r.p.State(); s.Position != 0 || s.Track != ts[1] {
		t.Fatalf("position=%v track=%v", s.Position, s.Track)
	}
}
