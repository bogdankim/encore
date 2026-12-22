import Foundation
import Testing
@testable import encore_bridge

@Test func startWaitsUntilThePositionMoves() {
  var w = StartWatch(before: "OLD", at: 100)
  let reads: [(String, String?, Double, Bool)] = [
    ("playing", "OLD", 100.2, false), ("playing", "OLD", 100.4, false),  // the old track still plays
    ("stopped", nil, 0, false), ("paused", "NEW", 0, false),
    ("playing", "NEW", 0, false), ("playing", "NEW", 0, false),  // playing, but standing still
    ("playing", "NEW", 0.15, true),
  ]
  for (i, r) in reads.enumerated() {
    let heard = w.heard(state: r.0, pid: r.1, position: r.2)
    #expect(heard == r.3, "read \(i)")
  }
}

@Test func startOfTheSameTrackAgain() {
  var w = StartWatch(before: "A", at: 100)
  let reads: [(Double, Bool)] = [(100.2, false), (0, false), (0.1, true)]
  for (position, want) in reads {
    let heard = w.heard(state: "playing", pid: "A", position: position)
    #expect(heard == want)
  }
}

@Test func startWithNothingBefore() {
  var w = StartWatch(before: nil, at: 0)
  let first = w.heard(state: "playing", pid: "A", position: 0.1)
  let second = w.heard(state: "playing", pid: "A", position: 0.25)
  #expect(!first && second)
}

// Right after a seek the position runs on from the new spot, then stands still
// there until the speaker sounds: neither ends the watch.
@Test func seekWaitsPastTheFalseStart() {
  var w = StartWatch(before: nil, at: 0, deafFor: StartWatch.falseAfterSeek)
  let start = DispatchTime.now()
  let reads: [(Int, Double, Bool)] = [
    (40, 130.04, false), (115, 130.115, false), (210, 130, false), (285, 130, false), (450, 130, false),
    (525, 129.98, false), (600, 130.05, true),
  ]
  for (ms, position, want) in reads {
    let heard = w.heard(state: "playing", pid: "A", position: position, now: start + .milliseconds(ms))
    #expect(heard == want, "\(ms) ms")
  }
}
