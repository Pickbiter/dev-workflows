"""Exercise the acceptance CLI against known good and deliberately bad copies."""

from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest


HERE = Path(__file__).resolve().parent
STARTER = HERE.parent / "examples" / "request-248" / "approval.py"

# This tiny oracle lives only in temporary test copies, never in the starter.
REFERENCE = """
    def resubmit(self, actor_id: str, request_id: str) -> int:
        if actor_id != self.applicant_id:
            raise PermissionError
        if not hasattr(self, "_answers"):
            self._answers = {}
        if request_id in self._answers:
            return self._answers[request_id]
        if self.status != "returned":
            raise ValueError
        self.status = "pending"
        self.round_number += 1
        self._answers[request_id] = self.round_number
        return self.round_number
"""


class CheckRequestRegression(unittest.TestCase):
    def check_copy(self, method):
        with TemporaryDirectory() as directory:
            copy = Path(directory) / "approval.py"
            copy.write_text(STARTER.read_text(encoding="utf-8") + "\n" + method, encoding="utf-8")
            return subprocess.run(
                [sys.executable, "-B", str(HERE / "check-request.py"), directory],
                cwd=directory, capture_output=True, text=True, timeout=15,
            )

    def test_starter_does_not_pass(self):
        result = self.check_copy("")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("NOT_RUN", result.stderr)

    def test_compliant_copy_passes(self):
        result = self.check_copy(REFERENCE)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("OK", result.stderr)

    def expect_rejected(self, broken):
        self.assertNotEqual(broken, REFERENCE)
        result = self.check_copy(broken)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("FAIL:", result.stderr)
        self.assertNotIn("ERROR:", result.stderr)

    def test_privileged_and_unrelated_actors(self):
        for actor in ("admin", "delegate", "bob"):
            with self.subTest(actor=actor):
                self.expect_rejected(REFERENCE.replace(
                    "if actor_id != self.applicant_id:",
                    f"if actor_id != self.applicant_id and actor_id != {actor!r}:",
                ))

    def test_replay_must_still_check_identity(self):
        self.expect_rejected(REFERENCE.replace(
            "if actor_id != self.applicant_id:",
            "if actor_id != self.applicant_id and request_id not in getattr(self, '_answers', {}):",
        ))

    def test_replay_while_returned_is_not_a_new_round(self):
        self.expect_rejected(REFERENCE.replace(
            "if request_id in self._answers:",
            "if self.status == 'pending' and request_id in self._answers:",
        ))

    def test_replay_cannot_change_reason_even_with_correct_return_value(self):
        self.expect_rejected(REFERENCE.replace(
            "return self._answers[request_id]",
            "if self.status == 'returned': self.return_reason = ''\n            return self._answers[request_id]",
        ))

    def test_owner_is_not_a_hard_coded_identity(self):
        self.expect_rejected(REFERENCE.replace("actor_id != self.applicant_id", "actor_id != 'alice'"))

    def test_failed_request_must_not_reserve_id_in_existing_history(self):
        self.expect_rejected(REFERENCE.replace(
            "raise ValueError",
            "if self._answers: self._answers[request_id] = self.round_number + 1\n            raise ValueError",
        ))

    def test_authorization_precedes_status_on_fresh_application(self):
        self.expect_rejected(REFERENCE.replace(
            "if actor_id !=", "if not self.return_reason: raise ValueError\n        if actor_id !=",
        ))

    def test_round_must_be_an_integer(self):
        self.expect_rejected(REFERENCE.replace("return self.round_number", "return float(self.round_number)"))

    def test_round_does_not_reset_to_history_size(self):
        self.expect_rejected(REFERENCE.replace(
            "self.round_number += 1", "self.round_number = len(self._answers) + 2",
        ))

    def test_replay_history_cannot_expire_after_two_successes(self):
        self.expect_rejected(REFERENCE.replace(
            "self._answers[request_id] = self.round_number",
            "if len(self._answers) >= 2: self._answers.pop(next(iter(self._answers)))\n"
            "        self._answers[request_id] = self.round_number",
        ))

    def test_full_request_id_is_significant(self):
        self.expect_rejected(REFERENCE.replace(
            "if actor_id !=", "request_id = request_id.rsplit('-', 1)[-1]\n        if actor_id !=",
        ))


if __name__ == "__main__":
    unittest.main()
