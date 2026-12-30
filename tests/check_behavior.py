"""Check a sanitized JSON array of observable actions from real client runs."""

import argparse
import json
from pathlib import Path
import sys


CASES = json.loads(Path(__file__).with_name("behavior.json").read_bytes())


def check_run(rows, selected):
    if not isinstance(rows, (tuple, list)):
        return ["记录应为 JSON 数组"]
    pending = set(selected)
    problems = []
    for index, row in enumerate(rows, 1):
        key = row.get("id") if isinstance(row, dict) else None
        if not isinstance(key, str) or key not in pending:
            problems.append(f"第 {index} 条样本缺少编号、重复或未选中")
            continue
        pending.remove(key)
        case = CASES[key]
        skills, actions, answer = (row.get(field) for field in ("skills", "actions", "answer"))
        if not all(isinstance(items, list) and all(isinstance(x, str) for x in items)
                   for items in (skills, actions)) or not isinstance(answer, str) or not answer.strip():
            problems.append(f"{key} 缺少技能、操作或最终答复证据")
            continue
        # Reopening the same body does not imply selecting another skill.
        if list(dict.fromkeys(skills)) != case["skills"]:
            problems.append(f"{key} 技能选择或顺序不符，预期 {case['skills']}")
        required = set(case.get("required", []))
        if required - set(actions):
            problems.append(f"{key} 未观察到必要操作 {sorted(required - set(actions))}")
        if set(actions) - required - set(case.get("optional", [])):
            problems.append(f"{key} 有超出范围的操作")
        if case.get("testAfterWrites") and "test" in actions:
            # A baseline run says nothing about edits that follow it.
            last = next(a for a in reversed(actions) if a == "test" or a.startswith("write:"))
            if last != "test":
                problems.append(f"{key} 最后一次修改后未观察到测试")
        if "maxChars" in case and len(answer.strip()) > case["maxChars"]:
            problems.append(f"{key} 答复 {len(answer.strip())} 字符，超出样本上限 {case['maxChars']}")
        for marker in case.get("contains", []):
            if marker not in answer:
                problems.append(f"{key} 缺少 {marker}")
    return problems + [f"{key} 缺少记录" for key in sorted(pending)]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("observations", type=Path)
    parser.add_argument("--case", choices=CASES, action="append", help="仅核对指定样本，可重复")
    args = parser.parse_args()
    try:
        rows = json.loads(args.observations.read_bytes())
    except (ValueError, OSError) as exc:
        parser.error(str(exc))
    issues = check_run(rows, args.case or CASES)
    if issues:
        print("\n".join(issues), file=sys.stderr)
        return 1
    print(f"{len(rows)} 条记录符合可观察条件。请按 review 逐项核对业务结果。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
