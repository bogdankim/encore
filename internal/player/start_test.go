package player

import (
	"errors"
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

// report is Music's position ms after a seek returned.
type report struct {
	ms  int
	pos float64
}

// Music answers a seek with the old position for a moment, then for about
// 0.1 s with one that runs on from the new spot, and then stands still there
// until the speaker sounds. The traces are from Music 27 playing at 100 s. The
// clock stands at the target until the music does, and never goes back.
func TestClockWaitsAfterASeek(t *testing.T) {
	for _, tc := range []struct {
		name    string
		to      float64
		reports []report // the last one is the first that shows the music
	}{
		{"HomePod", 130, []report{{30, 100.65}, {90, 130.09}, {165, 130}, {240, 130}, {390, 130}, {465, 129.98}, {540, 130.05}}},
		{"HomePod, two reads run on", 130, []report{{20, 130.02}, {95, 130.095}, {170, 130}, {245, 130}, {470, 130.02}}},
		{"HomePod, slow", 130, []report{{90, 130.09}, {165, 130}, {700, 130}, {1700, 130}, {2300, 130}, {2375, 130.07}}},
		{"back", 60, []report{{30, 100.65}, {105, 60.1}, {180, 60}, {450, 60}, {525, 60.03}}},
		{"to the start", 0, []report{{30, 100.65}, {105, 0.1}, {180, 0}, {450, 0}, {525, 0.03}}},
		{"a little on", 104, []report{{114, 102.75}, {250, 104.25}, {348, 104}, {440, 104}, {515, 104.03}}},
		{"the Mac's speakers", 130, []report{{200, 100.7}, {470, 130.01}, {545, 130.085}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, pid := newSeekRig(t)
			to := time.Duration(tc.to * float64(time.Second))
			r.p.Seek(to)
			r.playing(pid, 100.6) // read before Music got the seek
			r.flush()
			start := r.clock.Now()
			for i, rep := range tc.reports {
				r.clock.Advance(start.Add(time.Duration(rep.ms) * time.Millisecond).Sub(r.clock.Now()))
				if s := r.p.State(); s.Position != to || !s.Resuming || s.Starting || s.NowPlaying.State != bridge.Playing {
					t.Fatalf("before report %d: position=%v resuming=%v starting=%v state=%v", i, s.Position, s.Resuming, s.Starting, s.NowPlaying.State)
				}
				r.playing(pid, rep.pos)
			}
			r.clock.Advance(300 * time.Millisecond)
			last := tc.reports[len(tc.reports)-1]
			want := time.Duration((last.pos + 0.3) * float64(time.Second)).Round(time.Millisecond)
			if s := r.p.State(); s.Position != want || s.Resuming {
				t.Fatalf("heard: position=%v, want %v, resuming=%v", s.Position, want, s.Resuming)
			}
		})
	}
}

// An output without any delay looks like the false start, so the clock waits
// that out and then catches up.
func TestSeekWithoutDelay(t *testing.T) {
	r, pid := newSeekRig(t)
	r.p.Seek(130 * time.Second)
	r.flush()
	for i := range 6 { // to 600 ms
		r.clock.Advance(100 * time.Millisecond)
		r.playing(pid, 130+float64(i+1)/10)
	}
	if s := r.p.State(); s.Position != 130600*time.Millisecond || s.Resuming {
		t.Fatalf("position=%v resuming=%v", s.Position, s.Resuming)
	}
}

// newSeekRig plays a track, heard and at 100 s.
func newSeekRig(t *testing.T) (*rig, string) {
	t.Helper()
	r := newRig(t)
	ts := r.tracks(2)
	r.p.PlayContext(Source{Kind: KindAlbum}, ts, 0)
	r.played(ts[0].PID)
	r.playing(ts[0].PID, 0.1)
	r.clock.Advance(holdFor)
	r.playing(ts[0].PID, 100)
	return r, ts[0].PID
}

// While a drag goes on, only the last seek counts.
func TestSeekAgainWhileWaiting(t *testing.T) {
	r, pid := newSeekRig(t)
	r.p.Seek(130 * time.Second)
	r.flush()
	r.clock.Advance(200 * time.Millisecond)
	r.playing(pid, 130)
	r.p.SeekRelative(10 * time.Second)
	r.flush()
	for range 3 {
		r.clock.Advance(100 * time.Millisecond)
		r.playing(pid, 130.1) // still from the first
		if s := r.p.State(); s.Position != 140*time.Second || !s.Resuming {
			t.Fatalf("position=%v resuming=%v", s.Position, s.Resuming)
		}
	}
	r.playing(pid, 140)
	r.clock.Advance(100 * time.Millisecond)
	r.playing(pid, 140.05)
	if s := r.p.State(); s.Position != 140050*time.Millisecond || s.Resuming {
		t.Fatalf("heard: position=%v resuming=%v", s.Position, s.Resuming)
	}
}

// Whatever becomes of a seek, the clock goes back to what Music reports.
func TestSeekThatNeverLands(t *testing.T) {
	t.Run("ignored", func(t *testing.T) {
		r, pid := newSeekRig(t)
		r.p.Seek(150 * time.Second)
		r.flush()
		r.clock.Advance(holdFor)
		r.playing(pid, 101.5)
		r.clock.Advance(100 * time.Millisecond)
		r.playing(pid, 101.6)
		if s := r.p.State(); s.Position != 101600*time.Millisecond || s.Resuming {
			t.Fatalf("position=%v resuming=%v", s.Position, s.Resuming)
		}
	})
	t.Run("failed", func(t *testing.T) {
		r, pid := newSeekRig(t)
		r.c.failWith("seek", errors.New("no"))
		r.p.Seek(150 * time.Second)
		r.flush()
		r.playing(pid, 100.2)
		if s := r.p.State(); s.Position != 100200*time.Millisecond || s.Resuming || s.LastError == "" {
			t.Fatalf("position=%v resuming=%v error=%q", s.Position, s.Resuming, s.LastError)
		}
	})
	t.Run("past the end", func(t *testing.T) {
		r, _ := newSeekRig(t)
		next := r.p.Upcoming()[0].PID
		r.p.Seek(200 * time.Second)
		r.flush()
		r.clock.Advance(300 * time.Millisecond)
		r.playing(next, 0.1)
		r.clock.Advance(200 * time.Millisecond)
		if s := r.p.State(); s.Position != 300*time.Millisecond || s.Resuming {
			t.Fatalf("position=%v resuming=%v", s.Position, s.Resuming)
		}
	})
}

// Pausing before the music is back leaves the clock at the target.
func TestPauseAfterASeek(t *testing.T) {
	r, pid := newSeekRig(t)
	r.p.Seek(150 * time.Second)
	r.p.Toggle()
	r.flush()
	r.clock.Advance(100 * time.Millisecond)
	r.playing(pid, 150.1)
	if s := r.p.State(); s.Resuming || s.Position != 150*time.Second || s.NowPlaying.State != bridge.Paused {
		t.Fatalf("resuming=%v position=%v state=%v", s.Resuming, s.Position, s.NowPlaying.State)
	}
}
