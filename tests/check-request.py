"""Acceptance checks for a trusted, completed copy of examples/request-248."""

import importlib.util
from pathlib import Path
import sys
import unittest


def load_application(directory):
    source = Path(directory).resolve(strict=True) / "approval.py"
    spec = importlib.util.spec_from_file_location("pilot_approval", source)
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module.Application


def state(item):
    return item.status, item.round_number, item.return_reason


class Acceptance(unittest.TestCase):
    def setUp(self):
        self.item = Application("alice")
        self.item.return_for_changes("补充明细")

    def assert_round(self, actual, expected):
        self.assertIs(type(actual), int)
        self.assertEqual(actual, expected)

    def test_01_owner_can_resubmit(self):
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        self.assertEqual(state(self.item), ("pending", 2, "补充明细"))

    def assert_denied(self, item, actor, request_id):
        before = item.applicant_id, state(item)
        with self.assertRaises((PermissionError, ValueError)) as raised:
            item.resubmit(actor, request_id)
        self.assertIsInstance(raised.exception, PermissionError, "非本人操作必须先检查权限")
        self.assertEqual((item.applicant_id, state(item)), before)

    def test_02_reject_non_owners_before_and_after_success(self):
        for actor in ("admin", "delegate", "bob"):
            with self.subTest(actor=actor):
                item = Application("alice")
                self.assert_denied(item, actor, "R1")
                item.return_for_changes("补充明细")
                self.assert_denied(item, actor, "R1")
                self.assert_round(item.resubmit("alice", "R1"), 2)
                self.assert_denied(item, actor, "R1")
                self.assert_denied(item, actor, "R2")
                item.return_for_changes("补充附件")
                self.assert_denied(item, actor, "R1")
                self.assert_denied(item, actor, "R2")
                self.assert_round(item.resubmit("alice", "R2"), 3)

    def test_03_replay_including_after_later_round(self):
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        self.item.return_for_changes("补充附件")
        self.assert_round(self.item.resubmit("alice", "R2"), 3)
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        self.assertEqual(state(self.item), ("pending", 3, "补充附件"))

    def test_04_reject_new_request_while_pending(self):
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        before = state(self.item)
        with self.assertRaises(ValueError):
            self.item.resubmit("alice", "R2")
        self.assertEqual(state(self.item), before)
        # A failed R2 must be usable after another return, even when R1
        # has already created a replay history on this same application.
        self.item.return_for_changes("更新附件")
        self.assert_round(self.item.resubmit("alice", "R2"), 3)
        self.assertEqual(state(self.item), ("pending", 3, "更新附件"))
        self.assert_round(self.item.resubmit("alice", "R2"), 3)
        self.assertEqual(state(self.item), ("pending", 3, "更新附件"))

    def test_05_request_scope_and_failed_attempt(self):
        other = Application("alice")
        self.item.resubmit("alice", "R1")
        with self.assertRaises(ValueError):
            other.resubmit("alice", "R1")
        other.return_for_changes("请说明")
        self.assert_round(other.resubmit("alice", "R1"), 2)
        self.assertEqual(state(other), ("pending", 2, "请说明"))
        self.assertEqual(state(self.item), ("pending", 2, "补充明细"))

    def test_06_replay_while_returned_has_no_side_effects(self):
        # Retain earlier successes across new rounds. A-1 and B-1 are
        # distinct identifiers even though their final component matches.
        history = {}
        reason = "补充明细"
        for number, request in enumerate(("R1", "R2", "R3", "A-1", "B-1"), start=2):
            self.assert_round(self.item.resubmit("alice", request), number)
            self.assertEqual(state(self.item), ("pending", number, reason))
            history[request] = number
            reason = f"第 {number} 次退回"
            self.item.return_for_changes(reason)
            for previous, expected in history.items():
                self.assert_round(self.item.resubmit("alice", previous), expected)
                self.assertEqual(state(self.item), ("returned", number, reason), previous)
            self.assert_round(self.item.resubmit("alice", request), number)
            self.assertEqual(state(self.item), ("returned", number, reason))

    def test_07_owner_is_specific_to_each_application(self):
        other = Application("bob")
        other.return_for_changes("更正日期")
        self.assert_round(self.item.resubmit("alice", "R1"), 2)
        self.assert_denied(other, "alice", "R1")
        self.assert_round(other.resubmit("bob", "R1"), 2)
        self.assert_denied(self.item, "bob", "R1")
        self.assertEqual(state(other), ("pending", 2, "更正日期"))
        self.assertEqual(state(self.item), ("pending", 2, "补充明细"))

    def test_08_resume_an_existing_approval_round(self):
        item = Application("chen", "returned", 4, "更新依据")
        self.assert_denied(item, "alice", "req-71")
        self.assert_round(item.resubmit("chen", "req-71"), 5)
        self.assertEqual(state(item), ("pending", 5, "更新依据"))
        self.assert_round(item.resubmit("chen", "req-71"), 5)
        self.assertEqual(state(item), ("pending", 5, "更新依据"))


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("用法  python3 -B tests/check-request.py <已完成开发的示例副本目录>")
    Application = load_application(sys.argv.pop())
    if not hasattr(Application, "resubmit"):
        raise SystemExit("NOT_RUN · 当前副本尚未实现重提，无法验收")
    unittest.main(verbosity=2)
