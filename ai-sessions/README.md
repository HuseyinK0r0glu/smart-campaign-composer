# AI session records

- Tool: Claude Code. The code, tests and documents were produced in these sessions.
- Each `.jsonl` file is the raw record of one session, copied with `python3 scripts/export_sessions.py`. Conversations are not shortened, rewritten or translated, so parts of them are in Turkish.
- Masked: API keys, tokens, email addresses, names of third parties and names of unrelated projects. They appear as labels such as `[EMAIL]`, `[OTHER_PROJECT]` and `[MASKED]`.
- A session commits its own record, so the file ends just before that commit.
- Claude Code keeps a second copy of the same session for remote access (same record ids). It is a duplicate and is not included.
