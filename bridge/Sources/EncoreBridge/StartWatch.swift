import Foundation

/// Says when a track that was just started can be heard. Music reports a new
/// track before that: stopped, then paused, then playing with the position
/// standing still. encore holds its clock and the lyrics until the position
/// moves, so right after a start the player is read every `every` ms rather
/// than once a second. The same goes for a track that plays on after a pause or
/// a seek: a HomePod takes 0.1 to 1.5 s to sound again.
struct StartWatch {
  static let every = 150
  static let giveUp: TimeInterval = 12
  /// After a pause the wait is short, and each read late is lyrics late.
  static let everyOnResume = 75
  static let giveUpOnResume: TimeInterval = 5
  /// For a moment after a seek Music's position runs on from the new spot, before
  /// it stands still there. Reads this soon after one don't count.
  static let falseAfterSeek: TimeInterval = 0.5

  /// What played before the start: Music goes on reporting it for a while.
  let before: String?
  let beforeAt: Double
  /// Reads before this don't count.
  let from: DispatchTime
  private var last: (pid: String, position: Double)?

  init(before: String?, at position: Double, deafFor: TimeInterval = 0) {
    self.before = before
    beforeAt = position
    from = .now() + deafFor
  }

  /// Takes a read; true once the new track's position has moved.
  mutating func heard(state: String, pid: String?, position: Double, now: DispatchTime = .now()) -> Bool {
    guard now >= from, state == "playing", let pid, pid != before || position < beforeAt else {
      last = nil
      return false
    }
    defer { last = (pid, position) }
    guard let last, last.pid == pid else { return false }
    return position > last.position
  }
}
