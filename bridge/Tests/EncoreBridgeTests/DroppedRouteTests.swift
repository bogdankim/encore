import Testing
@testable import encore_bridge

private typealias Detector = DroppedRouteDetector

private let homePod = Detector.Device(pid: "A4D1", name: "Living Room", kind: "homepod")
private let kitchen = Detector.Device(pid: "C0FF", name: "Kitchen", kind: "speaker")
private let mac = Detector.Device(pid: "6F2C", name: "MacBook Pro", kind: "computer")

/// Playing on this Mac at `now`, on its speakers unless told otherwise.
private func onMac(_ d: inout Detector, _ now: Double, _ selected: [Detector.Device] = [mac], speakers: Bool = true) -> Detector.Verdict {
  d.playsLocally(selected: selected, onSpeakers: speakers, at: now)
}

@Test func `a HomePod dropped while idle comes back`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  d.streaming(at: 100)
  #expect(onMac(&d, 100 + Detector.idle) == .restore([homePod]))
}

@Test func `a group comes back whole`() {
  var d = Detector()
  d.chose([homePod, kitchen], at: 0)
  #expect(onMac(&d, Detector.idle) == .restore([homePod, kitchen]))
}

@Test func `restores once per drop`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  #expect(onMac(&d, Detector.idle) == .restore([homePod]))
  #expect(onMac(&d, Detector.idle + 30) == .fine("this computer is selected"))
  #expect(onMac(&d, 3 * Detector.idle) == .fine("this computer is selected"))
}

@Test func `picking this Mac in Music during playback is left alone for good`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  d.streaming(at: 5000)
  #expect(onMac(&d, 5030) == .fine("the output was changed while in use"))
  #expect(onMac(&d, 5030 + 2 * Detector.idle) == .fine("this computer is selected"))
}

@Test func `picking this Mac in encore is left alone`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  d.chose([mac], at: 10)
  #expect(onMac(&d, 10 + 2 * Detector.idle) == .fine("this computer is selected"))
}

@Test func `never moves sound off headphones`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  #expect(onMac(&d, Detector.idle, speakers: false) == .fine("not on the built-in speakers"))
  // Unplugging them later doesn't bring the HomePod back either.
  #expect(onMac(&d, 2 * Detector.idle) == .fine("this computer is selected"))
}

@Test func `this Mac together with a HomePod is a choice`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  #expect(onMac(&d, Detector.idle, [mac, homePod]) == .fine("the outputs were changed"))
}

@Test func `a stale route keeps the devices`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  #expect(onMac(&d, Detector.idle, [homePod]) == .fine("AirPlay is selected"))
  #expect(d.wanted == [homePod])
}

@Test func `seeing the same selection again doesn't count as use`() {
  var d = Detector()
  d.saw([homePod], at: 0)
  d.saw([homePod], at: Detector.idle - 1)
  #expect(onMac(&d, Detector.idle) == .restore([homePod]))
}
