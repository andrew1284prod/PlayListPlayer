#!/usr/bin/env python3
"""Smoke tests for build-2 pure logic (stdlib unittest, no network/tty)."""
import importlib.util
import json
import math
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.realpath(__file__))
APP = os.path.join(HERE, "..", "plp_tui.py")
spec = importlib.util.spec_from_file_location("plp_tui", APP)
plp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(plp)


class ConfigTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp()
        self.old = os.environ.get("XDG_CONFIG_HOME")
        os.environ["XDG_CONFIG_HOME"] = self.tmp
        # module constants were bound at import; point them at the temp dir
        self.old_cfg = plp.CONFIG_PATH
        plp.CONFIG_PATH = os.path.join(self.tmp, "playlistplayer", "config.json")

    def tearDown(self):
        plp.CONFIG_PATH = self.old_cfg
        if self.old is None:
            os.environ.pop("XDG_CONFIG_HOME", None)
        else:
            os.environ["XDG_CONFIG_HOME"] = self.old

    def test_defaults_fix_403(self):
        conf = plp.load_config()
        self.assertFalse(conf["prefetch"])
        self.assertFalse(conf["gapless"])
        self.assertTrue(conf["shuffle"])
        self.assertEqual(conf["volume"], 70)

    def test_bad_json_falls_back(self):
        os.makedirs(os.path.dirname(plp.CONFIG_PATH), exist_ok=True)
        with open(plp.CONFIG_PATH, "w") as f:
            f.write("{not json")
        conf = plp.load_config()
        self.assertEqual(conf["ytdl_format"], "bestaudio")

    def test_roundtrip_and_normalize(self):
        conf = plp.load_config()
        conf["playlist_url"] = plp.normalize_url("https://youtu.be/x?list=PLabc-123_X")
        conf["volume"] = 55
        plp.save_config(conf)
        again = plp.load_config()
        self.assertEqual(again["playlist_url"], "https://www.youtube.com/playlist?list=PLabc-123_X")
        self.assertEqual(again["volume"], 55)


class RecordTests(unittest.TestCase):
    def test_rotation_changes_frame(self):
        a = plp.render_record(40, 20, 0.0)
        b = plp.render_record(40, 20, 1.2)
        self.assertNotEqual(a, b)
        self.assertEqual(len(a), 20)
        self.assertTrue(len(a[0]) == 40)

    def test_same_angle_same_frame(self):
        self.assertEqual(plp.render_record(30, 15, 0.5), plp.render_record(30, 15, 0.5))

    def test_angle_delta_wraps(self):
        self.assertAlmostEqual(plp.angle_delta(0.1, 0.3), 0.2)
        self.assertAlmostEqual(plp.angle_delta(6.0, 0.3), 0.3 - 6.0 + 2 * math.pi, places=6)
        self.assertAlmostEqual(plp.angle_delta(0.3, 6.0), 6.0 - 0.3 - 2 * math.pi, places=6)


class VizTests(unittest.TestCase):
    def test_compute_bands_shape(self):
        levels = plp.compute_bands([0.0] * plp.CHUNK)
        self.assertEqual(len(levels), plp.NBANDS)
        self.assertTrue(all(0.0 <= v <= 1.0 for v in levels))

    def test_demo_levels_move(self):
        viz = plp.Visualizer()
        a, src = viz.get_levels(True)
        b, _ = viz.get_levels(True)
        self.assertEqual(src, "demo")
        self.assertNotEqual(a, b)


class EngineRetryTests(unittest.TestCase):
    def make_engine(self):
        conf = dict(plp.DEFAULT_CONFIG)
        e = plp.MpvEngine(conf)
        e.started = True
        e.state.paused = False
        e.state.file_loaded = True
        e.state.idle = False
        return e

    def test_instant_end_needs_retry(self):
        e = self.make_engine()
        e.state.duration = 120.0
        e.state.eof = True
        e.eof_at = 1.0
        e.max_pos = 0.5
        e.file_loaded_at = 0.0
        self.assertEqual(e.retry_reason(now=2.0), "instant end")

    def test_normal_end_no_retry(self):
        e = self.make_engine()
        e.state.duration = 120.0
        e.state.eof = True
        e.eof_at = 1.0
        e.max_pos = 119.0
        e.file_loaded_at = 0.0
        self.assertIsNone(e.retry_reason(now=2.0))

    def test_paused_no_retry(self):
        e = self.make_engine()
        e.state.paused = True
        e.load_at = 0.0
        self.assertIsNone(e.retry_reason(now=100.0))


if __name__ == "__main__":
    unittest.main(verbosity=2)
