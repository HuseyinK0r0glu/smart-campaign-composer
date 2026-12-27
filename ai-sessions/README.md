# AI session records

- Tool: Claude Code. The code, tests and documents were produced in these sessions.
- Each `.jsonl` file is the raw record of one session, copied with `python3 scripts/export_sessions.py`. Conversations are not shortened, rewritten or translated, so parts of them are in Turkish.
- Masked: API keys, tokens, email addresses, names of third parties and names of unrelated projects. They appear as labels such as `[EMAIL]`, `[OTHER_PROJECT]` and `[MASKED]`.
- A session commits its own record, so the file ends just before that commit.
- Claude Code keeps a second copy of the same session for remote access (same record ids). It is a duplicate and is not included.
- `d5f8cd4a-….jsonl` is the eval run of 2026-12-27. It ran on another computer with another person's Claude account, one folder above the repository. Claude searched that person's mailbox for the case email. The search results, a listing of their personal files, their private Claude instructions, name, user name, account ids and sign-in link are masked as `[MASKED: private data]`, `[NAME]`, `[USER]` and similar. The conversation and the eval output are kept.
