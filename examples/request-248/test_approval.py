import unittest

from approval import Application


class ExistingBehavior(unittest.TestCase):
    def test_return_preserves_round(self):
        item = Application("alice")
        item.return_for_changes("补充明细")
        self.assertEqual((item.status, item.round_number, item.return_reason), ("returned", 1, "补充明细"))

    def test_invalid_return_keeps_state(self):
        item = Application("alice")
        with self.assertRaises(ValueError):
            item.return_for_changes(" ")
        self.assertEqual(item.status, "pending")
        item.return_for_changes("缺少附件")
        with self.assertRaises(ValueError):
            item.return_for_changes("其他原因")
        self.assertEqual(item.return_reason, "缺少附件")
