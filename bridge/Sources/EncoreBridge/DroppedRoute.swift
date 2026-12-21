import Foundation

/// Decides when Music has quietly let go of an AirPlay device and should get it back.
///
/// The second way a HomePod goes away (`StaleRouteDetector` has the first):
/// Music sits paused or stopped for a while, the connection to the HomePod
/// breaks, and Music drops the device from its outputs and selects this
/// computer. Nothing says so. The next play comes out of the Mac's speakers.
/// Seen on 2026-12-21: idle since 13:51, the connection failed at 15:28:15, the
/// HomePod was deselected a second later, and playback at 17:13 was on the Mac.
///
/// The end result looks the same as someone picking this computer in Music. What
/// differs is when it happens, so a drop is only assumed when Music hasn't
/// played to the devices for `idle`. A change sooner than that is taken as the
/// user's. Sound is never moved off headphones or any output other than the
/// built-in speakers.
///
/// Pure value type with no clock of its own, like `StaleRouteDetector`.
struct DroppedRouteDetector {
  typealias Device = StaleRouteDetector.Device

  /// How long Music must not have played to the devices.
  static let idle: TimeInterval = 600

  enum Verdict: Equatable {
    /// Nothing to do; the reason is for the log.
    case fine(String)
    /// Select these devices again.
    case restore([Device])
  }

  /// The AirPlay devices that should be playing, empty when this computer should.
  private(set) var wanted: [Device] = []
  /// When Music last played to them, or when they were selected.
  private var usedAt: TimeInterval = 0

  /// encore selected `devices`.
  mutating func chose(_ devices: [Device], at now: TimeInterval) {
    wanted = Self.remote(devices) ? devices : []
    usedAt = now
  }

  /// Music's list shows `devices` selected. Only AirPlay devices are news here:
  /// this computer showing up may be the drop itself, which `playsLocally` judges.
  mutating func saw(_ devices: [Device], at now: TimeInterval) {
    guard Self.remote(devices), devices != wanted else { return }
    wanted = devices
    usedAt = now
  }

  /// Music is playing with no local output, so it plays to AirPlay.
  mutating func streaming(at now: TimeInterval) {
    usedAt = now
  }

  /// Music is playing through this Mac with `selected` as its outputs. Asks for a
  /// restore at most once per drop: `wanted` is empty until devices are selected again.
  mutating func playsLocally(selected: [Device], onSpeakers: Bool, at now: TimeInterval) -> Verdict {
    // AirPlay devices still selected: healthy, or stale, which is the other detector's.
    guard selected.contains(where: { $0.kind == "computer" }) else { return .fine("AirPlay is selected") }
    guard !wanted.isEmpty else { return .fine("this computer is selected") }
    let devices = wanted
    wanted = []
    guard selected.count == 1 else { return .fine("the outputs were changed") }
    guard now - usedAt >= Self.idle else { return .fine("the output was changed while in use") }
    guard onSpeakers else { return .fine("not on the built-in speakers") }
    return .restore(devices)
  }

  private static func remote(_ devices: [Device]) -> Bool {
    !devices.isEmpty && !devices.contains { $0.kind == "computer" }
  }
}
