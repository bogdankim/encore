# health

`health.py` says what went wrong in encore lately: it reads `~/Library/Logs/encore/bridge.log`, the macOS system log and the crash reports, and asks macOS whether an update waits. It takes about 20 seconds and changes nothing.

```sh
python3 tools/health/health.py            # the last 7 days
python3 tools/health/health.py --save     # and remember the numbers for next time
python3 tools/health/health.py --tested   # this macOS build passed the test below
python3 -m unittest discover tools/health
```

Its memory is `~/Library/Logs/encore/health.json`: the last numbers, every kind of log message seen so far, and the last macOS build that was tested.

## End-to-end test after a macOS update

encore leans on private parts of macOS, so every new build gets this once, on the real Music. It plays music out loud and moves it between the Mac and the HomePod, so ask first.

Automatic:

1. `go test ./...` and `swift test` in `bridge/`.
2. `make build`, then the demo UI: `node tools/snap/snap.mjs --cols 140 --rows 42 --script tools/snap/scripts/shell-bar.json -- ./bin/encore --demo`, and the same with `panes-lyrics.json`.

By hand, in `./bin/encore` in a normal terminal, with `tail -f ~/Library/Logs/encore/bridge.log` next to it:

| Try | Works when | Private part |
|---|---|---|
| Start encore | the log says `its own permissions` and `Media & Apple Music: granted` | disclaim, TCC |
| Open Albums and Home | covers and shelves show | iTunesLibrary, Music's cache |
| Play a library album, then next, seek, pause | the bar and the sound agree each time | Apple Events |
| `space s m`, play a catalog song | it starts within 5 s | MediaRemote |
| Play a station from Home | it starts within 5 s | MediaRemote |
| `space l` on a song with word-by-word lyrics | words fill in time with the voice | Music's cache |
| `space a`, Mac → HomePod → Mac → HomePod | the sound moves each time and the bar names the right output | Apple Events |
| With the HomePod playing, lock the Mac for a minute and unlock | still on the HomePod, or the footer says "Reconnected" | CoreAudio |
| Pause on the HomePod for 2 hours or more, then play | the HomePod plays, or the footer says "Reconnected" within a few seconds | CoreAudio |

When all of it passes, run `health.py --tested`.
