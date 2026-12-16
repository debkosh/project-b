#!/usr/bin/env python3
"""The Android driver takes the shell's renderer for the one that started first, not for the
one with the lowest pid: on an emulator up for some days the pids had started again from low
numbers, and it ended the shell's renderer for the page's (docs/fragility.md).

    python3 tools/renderer_order_test.py
"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import drive_android  # noqa: E402


def stat(pid, started, name="rojectb.browser"):
    """A process's /proc stat, as Android 10 gives it: started is its field 22."""
    return "%d (%s) S 32584 0 0 0 -1 1077952576 %s%d 1543503872 4096\n" % (pid, name, "0 " * 12, started)


class RendererOrder(unittest.TestCase):
    def order(self, *stats):
        by_pid = {int(s.split()[0]): s for s in stats}
        return drive_android.by_start(sorted(by_pid), by_pid.get)

    def test_the_field_is_the_start(self):
        self.assertEqual(stat(7, 12345).split()[21], "12345")

    def test_pids_that_started_again_from_low_numbers(self):
        self.assertEqual(self.order(stat(527, 20001025), stat(32612, 20000000)), [32612, 527])

    def test_pids_that_rise(self):
        self.assertEqual(self.order(stat(21157, 900), stat(21346, 1900)), [21157, 21346])

    def test_a_name_with_spaces_and_brackets(self):
        self.assertEqual(self.order(stat(527, 200, "a b) c"), stat(32612, 100)), [32612, 527])

    def test_one_gone_since_it_was_listed(self):
        self.assertEqual(drive_android.by_start([1, 2], {1: "", 2: stat(2, 5)}.get), [2])


if __name__ == "__main__":
    unittest.main()
