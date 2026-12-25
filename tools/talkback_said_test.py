#!/usr/bin/env python3
"""The Android driver's reading of what TalkBack says as the phone goes dark with the menu open:
the item it was on, once more at most, in however many parts this Android says it. The menu's
name again, or anything of the page behind, fails.

    python3 tools/talkback_said_test.py
"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import drive_android  # noqa: E402

# The menu as it opens, as heard on Android 16 and on Android 14.
PARTS = ["Menu", "Back", "Button. disabled"]
WHOLE = ["Menu", "Back. Button. disabled"]


class SaidOnceMore(unittest.TestCase):
    def passes(self, before, heard):
        self.assertTrue(drive_android.said_once_more(before, heard), "%s, before that %s" % (heard, before))

    def fails(self, before, heard):
        self.assertFalse(drive_android.said_once_more(before, heard), "%s, before that %s" % (heard, before))

    def test_the_item_once_more(self):
        self.passes(PARTS, ["Back", "Button. disabled", "Project B"])
        self.passes(WHOLE, ["Back. Button. disabled", "Project B"])

    def test_nothing_said(self):
        self.passes(PARTS, [])
        self.passes(PARTS, ["Project B"])

    def test_the_menu_said_again(self):
        self.fails(PARTS, PARTS)
        self.fails(WHOLE, WHOLE)
        self.fails(PARTS, ["Menu"])
        self.fails(["Menu"], ["Menu"])

    def test_the_page_behind(self):
        self.fails(PARTS, ["Asks video", "Webview"])
        self.fails(PARTS, ["Back", "Button. disabled", "Asks video", "Webview"])
        self.fails(WHOLE, ["Asks video. Webview"])
        self.fails(PARTS, ["ask", "Button"])

    def test_the_page_behind_where_it_already_was(self):
        self.fails(PARTS + ["Asks video", "Webview"], ["Webview"])
        self.fails(WHOLE + ["Asks video. Webview"], ["Asks video. Webview"])
        self.fails(PARTS + ["ask", "Button"], ["ask", "Button"])

    def test_the_item_twice_or_another(self):
        self.fails(PARTS, ["Back", "Button. disabled", "Back", "Button. disabled"])
        self.fails(PARTS, ["Settings"])


if __name__ == "__main__":
    unittest.main()
