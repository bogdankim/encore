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

// A speaker takes a moment to sound again after a pause, a HomePod up to 1.5 s.
// The clock stands still until Music's position moves, and never goes back.
func TestClockWaitsOnResume(t *testing.T) {
	for _, tc := range []struct {
		name   string
		resume func(r *rig)
	}{
		{"from encore", func(r *rig) { r.p.Toggle(); r.flush() }},
		{"from outside", func(r *rig) {}}, // a media key: only Music's reports tell
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			ts := r.tracks(1)
			r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
			r.played(ts[0].PID)
			r.playing(ts[0].PID, 0.1)
			r.clock.Advance(holdFor)
			r.p.Observe(bridge.PlayerEvent{NowPlaying: r.nowPlaying(ts[0].PID, bridge.Paused, 30)})
			r.clock.Advance(time.Minute)

			tc.resume(r)
			for i := range 20 { // 2 s of reports that stand still
				r.playing(ts[0].PID, 30)
				r.clock.Advance(100 * time.Millisecond)
				if s := r.p.State(); s.Position != 30*time.Second || !s.Resuming || s.Starting || s.NowPlaying.State != bridge.Playing {
					t.Fatalf("report %d: position=%v resuming=%v starting=%v state=%v", i, s.Position, s.Resuming, s.Starting, s.NowPlaying.State)
				}
			}
			r.playing(ts[0].PID, 30.05)
			r.clock.Advance(500 * time.Millisecond)
			if s := r.p.State(); s.Position != 30550*time.Millisecond || s.Resuming {
				t.Fatalf("heard: position=%v resuming=%v", s.Position, s.Resuming)
			}
		})
	}
}

// Pausing again before the music is back leaves nothing to wait for.
func TestPauseWhileResuming(t *testing.T) {
	r := newRig(t)
	ts := r.tracks(1)
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.played(ts[0].PID)
	r.playing(ts[0].PID, 0.1)
	r.clock.Advance(holdFor)
	r.p.Observe(bridge.PlayerEvent{NowPlaying: r.nowPlaying(ts[0].PID, bridge.Paused, 30)})
	r.p.Toggle()
	r.p.Toggle()
	if s := r.p.State(); s.Resuming || s.Position != 30*time.Second || s.NowPlaying.State != bridge.Paused {
		t.Fatalf("resuming=%v position=%v state=%v", s.Resuming, s.Position, s.NowPlaying.State)
	}
}
