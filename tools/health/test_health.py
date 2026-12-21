"""python3 -m unittest discover tools/health"""
import datetime as dt
import os
import tempfile
import unittest

import health

MAC = "default output X; state playing; selected [MacBook Pro (computer)] → fine"
POD = "default output X; state playing; selected [Living Room (homepod)] → confirming"


def log(text):
    old = health.LOGS
    with tempfile.TemporaryDirectory() as d:
        with open(os.path.join(d, "bridge.log"), "w") as f:
            f.write(text)
        health.LOGS = d
        try:
            return health.bridge_log(dt.datetime(2026, 12, 20))
        finally:
            health.LOGS = old


class Health(unittest.TestCase):
    def test_lines_without_a_time_take_the_one_before(self):
        lines = log("encore: 2026/12/19 10:00:00.000001 old\n[bridge] old too\n"
                    "encore: 2026/12/21 10:00:00.000001 new\n[bridge] new too\n"
                    "[bridge] 2026/12/21 11:00:00.123 newest\n")
        self.assertEqual([t.hour for t, _ in lines], [10, 10, 11])

    def moves(self, *msgs):
        return len(health.silent_moves([(dt.datetime(2026, 12, 21), m) for m in msgs]))

    def test_silent_moves(self):
        self.assertEqual(self.moves(POD, MAC), 1)
        self.assertEqual(self.moves(POD, MAC, MAC), 1)
        self.assertEqual(self.moves(POD, "AirPlay selection changed: " + MAC), 0)
        self.assertEqual(self.moves(POD, "Music dropped Living Room while idle", MAC), 0)
        self.assertEqual(self.moves(MAC, POD), 0)

    def test_shape_ignores_what_varies(self):
        a = "[bridge] 2026/12/21 11:00:00.123 playStore: 2 catalog songs in 958 ms"
        self.assertEqual(health.shape(a), health.shape("[bridge] playStore: 31 catalog songs in 9 ms"))
        self.assertNotEqual(health.shape(a), health.shape("[bridge] playStation: ra.1 in 9 ms"))


if __name__ == "__main__":
    unittest.main()
