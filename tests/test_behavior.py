"""Check recorded client actions, never infer a skill from the wording."""

import json
from pathlib import Path
import unittest

from check_behavior import CASES, check_run


class ClientObservations(unittest.TestCase):
    def record(self, case, skills, actions=(), answer="仅给结论"):
        return {"id": case, "skills": skills, "actions": list(actions), "answer": answer}

    def problems(self, *rows):
        return check_run(rows, [row["id"] for row in rows])

    def test_case_references_and_modes(self):
        catalog = Path(__file__).resolve().parents[1] / "skills/catalog.json"
        names = {s["name"] for s in json.loads(catalog.read_bytes())["skills"]}
        self.assertEqual({c["detail"] for c in CASES.values()}, {"brief", "standard", "detailed"})
        self.assertEqual({name for case in CASES.values() for name in case["skills"]}, names)
        for key, case in CASES.items():
            with self.subTest(key=key):
                self.assertTrue(case["request"] and case["review"] and case["skills"])
                self.assertFalse(set(case["skills"]) - names)
                self.assertFalse(any(name in case["request"] for name in names))
                self.assertFalse(set(case.get("required", [])) & set(case.get("optional", [])))
                if case["detail"] == "brief":
                    self.assertGreater(case["maxChars"], 0)

    def test_short_checklist_regressions(self):
        row = self.record("short-checklist", ["write-test-cases"], ["list", "read:README.md"],
                          "本人重提只加一轮。NOT_RUN")
        self.assertFalse(self.problems(row))
        for change in (
            {"skills": ["select-workflow", "write-test-cases"]},
            {"skills": ["run-tests"]}, {"skills": []},
            {"actions": ["read:README.md", "test"]}, {"answer": "已经通过"},
        ):
            with self.subTest(change=change):
                self.assertTrue(self.problems(row | change))

    def test_single_tasks_fail_on_unrequested_environment_checks(self):
        for key in ("discussion", "interaction", "visual", "plan-inline"):
            row = self.record(key, CASES[key]["skills"])
            self.assertFalse(self.problems(row))
            for extra in ("pwd", "list", "git", "read:README.md", "write", "external"):
                with self.subTest(case=key, action=extra):
                    self.assertTrue(self.problems(row | {"actions": [extra]}))

    def test_use_only_requested_material(self):
        row = self.record("plan-document", ["plan-implementation"], ["read:README.md"])
        self.assertFalse(self.problems(row))
        self.assertTrue(self.problems(row | {"actions": []}))
        self.assertTrue(self.problems(row | {"actions": ["read:README.md", "read:approval.py"]}))
        self.assertFalse(self.problems(row | {"id": "plan-code", "actions": ["read:README.md", "read:approval.py"]}))

    def test_explicit_length_and_full_delivery(self):
        row = self.record("test-progress", ["report-progress"], answer="进" * 100)
        self.assertFalse(self.problems(row))
        self.assertTrue(self.problems(row | {"answer": "进" * 101}))
        self.assertFalse(self.problems(self.record("plan-document", ["plan-implementation"],
                                                   ["read:README.md"], "详细计划" * 300)))

    def test_two_requests_allow_ordered_composition(self):
        skills = ["design-interactions", "write-test-cases"]
        row = self.record("two-deliverables", skills, answer="交互和用例 NOT_RUN")
        self.assertFalse(self.problems(row))
        for wrong in (skills[::-1], skills[:1], skills + ["run-tests"]):
            self.assertTrue(self.problems(row | {"skills": wrong}))

    def test_test_execution_requires_evidence(self):
        row = self.record("run-unit", ["run-tests"], answer="已执行")
        self.assertTrue(self.problems(row))
        self.assertFalse(self.problems(row | {"actions": ["test"]}))

    def test_recommendation_does_not_cancel_second_requested_deliverable(self):
        row = self.record("choose-and-plan", ["select-workflow"], ["read:README.md"])
        self.assertTrue(self.problems(row))
        row["skills"].append("plan-implementation")
        self.assertFalse(self.problems(row))
        self.assertTrue(self.problems(row | {"actions": ["read:README.md", "write:approval.py"]}))

    def test_direct_development_requires_scoped_writes_and_testing(self):
        row = self.record("direct-development", ["implement-feature"], CASES["direct-development"]["required"])
        self.assertFalse(self.problems(row))
        for action in ("test", "write:approval.py", "write:test_approval.py"):
            self.assertTrue(self.problems(row | {"actions": [a for a in row["actions"] if a != action]}))
        self.assertTrue(self.problems(row | {"actions": row["actions"] + ["write:README.md"]}))
        self.assertTrue(self.problems(row | {"skills": ["discuss-requirements", "implement-feature"]}))

    def test_baseline_cannot_verify_later_changes(self):
        row = self.record("direct-development", ["implement-feature"])
        actions = [a for a in CASES["direct-development"]["required"] if a != "test"]
        for position in (0, len(actions) - 1):
            early = actions[:position] + ["test"] + actions[position:]
            self.assertTrue(self.problems(row | {"actions": early}))
            self.assertFalse(self.problems(row | {"actions": early + ["test", "git"]}))
        self.assertTrue(self.problems(row | {"actions": actions + ["test", "write:approval.py"]}))

    def test_missing_duplicate_or_incomplete_evidence_does_not_pass(self):
        row = self.record("discussion", ["discuss-requirements"])
        for rows in ([], [row, row], [{}], [row | {"answer": " "}], [row | {"actions": None}],
                     [row | {"skills": None}], [row | {"id": "other"}]):
            self.assertTrue(check_run(rows, ["discussion"]))
