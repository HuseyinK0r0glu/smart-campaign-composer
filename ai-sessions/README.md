# AI session records

- Tool: Claude Code. The code, tests and documents were produced in these sessions.
- Each `.jsonl` file is the raw record of one session, copied with `python3 scripts/export_sessions.py`. Conversations are not shortened, rewritten or translated, so parts of them are in Turkish.
- Masked: API keys, tokens, the ids in email tracking links, email addresses, names of third parties and names of unrelated projects. They appear as labels such as `[EMAIL]`, `[OTHER_PROJECT]` and `[MASKED]`.
- A session commits its own record, so the file ends just before that commit.
- Claude Code keeps a second copy of the same session for remote access (same record ids). It is a duplicate and is not included.
- The four bonus items (CI, each recipient's language, scheduling, A/B test) were done in session `cb4ac7e5-….jsonl`. Its opening prompt was written by Claude Code, in session `3df8e416-3b22-5eb4-acc4-a45adc4f67a3`; so was a list of review suggestions for the rest of the code. Both were made at my request, and that session is included.
- In the bonus session I chose to have all four items finished without stopping for my review of each design and diff. Claude Code merged those pull requests itself, after the tests and CI passed.
- `9b6caa33-….jsonl` and `d2f9c040-….jsonl` are the sessions that worked on review findings at the same time, in their own branches and pull requests.
- `d5f8cd4a-….jsonl` is the eval run of 2026-12-27. I had no Claude Pro account available at the time, so a friend ran the eval on their own computer and account and sent me the result. The prompts in that session are theirs. The session also fixed the eval's timing column and edited the README; those changes were checked and brought in during the main session. My friend agreed to the record being published.
- My friend's prompts in that session, as typed, were:
  1. `sonuçları çıkar istediği şekilde ver bana` (get the results and give them to me the way they want). Asked which results, they picked the option "Claude ile eval" (eval with Claude).
  2. `hepsi` (all of them: run all 36 cases, after the first 6 had passed)
  3. `commit yapma, oturumları export et, bu tabloları da README.md ye yaz 36casei` (do not commit, export the sessions, and write these tables for the 36 cases into README.md)

  They also ran the login command of the eval account. The app was not tested with a real Claude API key, because the API is billed separately from a subscription.
- In that record, the search results from my friend's mailbox (Claude looked there for the case email), a listing of personal files, private Claude instructions, name, user name, account ids and sign-in link are masked as `[MASKED: private data]`, `[NAME]`, `[USER]` and similar. The conversation and the eval output are kept.

## Where I directed the work

These are my requests in the main session (`fbefbc44-….jsonl`):

- React for the frontend, with Insider One's own fonts and colours.
- Turkish and English together, with a switch, in both the UI and the backend. The first versions had one language only.
- Testing with a Claude subscription instead of paid API credit. This led to `make eval-subscription`.
- Checking what data reaches Claude (no phone numbers or email addresses) and whether sending uses a real third-party provider (it does not; the case asks for a mock).

## My reviews and what changed

After using the app and reading the code I asked for these on 2026-12-27. My original words are in the main session.

| What I found or questioned | What changed |
|---|---|
| The layout of the campaigns page looked off and unlike Insider One; the statuses were plain | Table with aligned columns under a dark band as on the site; statuses are pills with icons |
| No logger: I could not see what the workers do | Structured logs in the API, the workers and the mock provider. This also exposed two database errors in the worker that were ignored without a trace; they are now logged |
| Should the worker use Kafka instead of the current design? | Compared in `DECISIONS.md`; the Postgres queue stays, with the conditions under which Kafka would be right |
| No way to filter or order the campaigns | Filters by status, date and text, and sorting by every column, done by the database |
| The page of a single campaign should also look like Insider One | Same band, panels and icons |
| No contract between frontend and backend; types were written twice | `contracts/openapi.yaml` generates the types of both sides, and `make test` checks them |
| Reviewers need a script for the test data | `make seed`, and the data is described in `README.md` |

## My code review of 2026-12-29

The eight findings came from my review of the code. The prompt that handed them over was written by Claude Code in session `3df8e416-3b22-5eb4-acc4-a45adc4f67a3`. Claude Code first proved each finding with a failing test and proposed a fix and an alternative; then it stopped for my decision. All eight were real, and I accepted all eight proposed fixes.

| Finding | Result | PR |
|---|---|---|
| A slow status lookup leaves no time to store the result, so the message is sent again and again | Separate time limits; the message ends as "unknown" | [#2](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/2) |
| The lease is not renewed while a message waits through pauses | Renewed, only if still owned | [#4](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/4) |
| A message that crashes its worker is retried forever | Given up after 5 interrupted requests, after asking the provider | [#6](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/6) |
| A lost lease goes unnoticed when a result is stored | Logged by id; the message is not counted | [#7](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/7) |
| A failed repair call throws away the first draft | The draft is kept with its issues; the error is logged | [#8](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/8) |
| The JSON check accepts `{"a":1}}` | Everything after the first value is rejected | [#9](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/9) |
| Cleaning a brief joins words at tabs and keeps invisible characters | Tabs become spaces; invisible and direction characters are removed, emoji and Turkish text are kept | [#10](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/10) |
| One wrong `Retry-After` can stop a channel for a day | Limit of one hour, logged when it cuts. A longer real value is therefore not fully obeyed; `DECISIONS.md` explains it | [#12](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/12) |

Two related bugs came up while the findings were checked, and I accepted their fixes too: when the AI's time limit ran out, the failure itself could not be stored (in #8), and a `Retry-After` number too large to parse was ignored (in #12).

Afterwards, on a fresh clone of `main`, `make test` passed. One campaign went to all users while one of the two workers was killed: 7,459 of 7,459 messages accepted, 0 duplicates, a peak of 94 requests/s per channel, 0 `Retry-After` violations.

## Five review points of 2026-12-29

The five points and the prompt that handed them over were written by Claude Code in session `3df8e416-3b22-5eb4-acc4-a45adc4f67a3`. The work was done in session `d2f9c040-….jsonl`; the copy of that record here was taken before the work was finished.

For point 1, Claude Code proved the problem, proposed options and stopped, and I chose option A. I then told it not to ask for the other points: for points 2–5 it recommended and implemented a solution, which I reviewed and approved afterwards. All five problems were reproduced, and none was rejected.

| Point | Result | My reason | PR |
|---|---|---|---|
| 1. "%30" passed when the brief had 30 only as a number of days | A percentage has to match a percentage; a warning, not a block | An automatic check can be wrong, and the marketer reads the text before approving it, so they should make the final call | [#14](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/14) |
| 2. `shop.com` passed when the brief had `myshop.com` | Links are compared whole. Also fixed: a period added after an invented link unblocked approval | I agree with comparing whole links; the `example.xyz` limit is fine because it is documented | [#15](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/15) |
| 3. An old draft could reach far more people than the screen showed | Approval asks again when a channel moved by more than 5 people or 1%. A scheduled start is not compared | Small changes are normal and should not force another review, a bigger one should be looked at again; the audience of a scheduled campaign is meant to be calculated on the day | [#16](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/16) |
| 4. The list showed an abandoned campaign as preparing | Marked failed when the list is read | I agree with marking it then | [#17](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/17) |
| 5. Docker could not show an unhealthy worker or mock provider | Healthchecks, also checked in CI. Nothing is restarted because of them | I agree, as long as the documents say it does not restart anything | [#18](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/18) |

Afterwards I asked for one more fix: the limiter test failed on a loaded machine. Its check of at most 100 requests a second is unchanged; callers now take a new slot when one expires, and the rate of 90 slots a second is read from the database clock ([#19](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/19)).
