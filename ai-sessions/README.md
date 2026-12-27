# AI session records

- Tool: Claude Code. The code, tests and documents were produced in these sessions.
- Each `.jsonl` file is the raw record of one session, copied with `python3 scripts/export_sessions.py`. Conversations are not shortened, rewritten or translated, so parts of them are in Turkish.
- Masked: API keys, tokens, email addresses, names of third parties and names of unrelated projects. They appear as labels such as `[EMAIL]`, `[OTHER_PROJECT]` and `[MASKED]`.
- A session commits its own record, so the file ends just before that commit.
- Claude Code keeps a second copy of the same session for remote access (same record ids). It is a duplicate and is not included.
- `d5f8cd4a-….jsonl` is the eval run of 2026-12-27. I had no Claude Pro account available at the time, so a friend ran the eval on their own computer and account and sent me the result. The prompts in that session are theirs. The session also fixed the eval's timing column and edited the README; those changes were checked and brought in during the main session. My friend agreed to the record being published.
- In that record, the search results from my friend's mailbox (Claude looked there for the case email), a listing of personal files, private Claude instructions, name, user name, account ids and sign-in link are masked as `[MASKED: private data]`, `[NAME]`, `[USER]` and similar. The conversation and the eval output are kept.

## Where I directed the work

These are my requests in the main session (`fbefbc44-….jsonl`):

- React for the frontend, with Insider One's own fonts and colours.
- Turkish and English together, with a switch, in both the UI and the backend. The first versions had one language only.
- Testing with a Claude subscription instead of paid API credit. This led to `make eval-subscription`.
- Checking what data reaches Claude (no phone numbers or email addresses) and whether sending uses a real third-party provider (it does not; the case asks for a mock).
