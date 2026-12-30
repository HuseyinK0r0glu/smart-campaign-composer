#!/usr/bin/env python3
"""Copy this project's raw Claude Code sessions to ai-sessions/, masking secrets.

Only matched text is replaced; no record is dropped, shortened or rewritten.
Extra words to mask (one regex per line) go in .mask-patterns, which is not
committed because the list itself would reveal them.

Usage: python3 scripts/export_sessions.py
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = Path.home() / ".claude/projects" / re.sub(r"[^A-Za-z0-9]", "-", str(ROOT))
TARGET = ROOT / "ai-sessions"

RULES = [
    (r"sk-ant-(?!secret)[A-Za-z0-9_-]{8,}", "[API_KEY]"),
    (r"gh[opsu]_[A-Za-z0-9]{20,}", "[GITHUB_TOKEN]"),
    # example.com addresses are seed data; noreply is the commit trailer
    (r"[A-Za-z0-9._%+-]+@(?!example\.com|anthropic\.com)[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.(?:com|net|org|tr|io|ai|dev)\b", "[EMAIL]"),
    # tracking links in emails: the token and the id of the email, also URL-encoded
    (r"(?i)((?:[?&]|%3F|%26|\\u0026)(?:token|eid)(?:=|%3D|\\u003d))(?!\[)[^\s\"'\\&<>)\]%]+", r"\1[TRACKING]"),
    # the Claude account id, also inside quoted JSON
    (r'(?i)(accountUuid\\*"\s*:\s*\\*")[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}', r"\1[MASKED]"),
    (r"Desktop[-/](?!INSIDER.ONE.CASE)[A-Za-z0-9][A-Za-z0-9_-]*", "Desktop/[OTHER_PROJECT]"),
]


def main() -> None:
    extra = ROOT / ".mask-patterns"
    if extra.exists():
        RULES.extend((p, "[MASKED]") for p in extra.read_text().splitlines() if p.strip())
    rules = [(re.compile(p), r) for p, r in RULES]
    # remote-control/ holds a second copy of the same session, same record ids
    files = sorted(f for f in SOURCE.rglob("*.jsonl") if "remote-control" not in f.parts)
    if not files:
        sys.exit(f"No sessions found in {SOURCE}")
    for f in files:
        text, total = f.read_text(), 0
        for pattern, repl in rules:
            text, n = pattern.subn(repl, text)
            total += n
        for i, line in enumerate(text.splitlines(), 1):
            try:
                json.loads(line)
            except ValueError:
                # the session is live, so its last line may be half written
                if i != text.count("\n") + 1:
                    sys.exit(f"{f.name}:{i} is no longer valid JSON; not exporting")
        out = TARGET / f.relative_to(SOURCE)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(text)
        print(f"{out.relative_to(ROOT)}: {total} masked")


if __name__ == "__main__":
    main()
