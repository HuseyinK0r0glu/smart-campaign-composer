# Campaign Composer

Turns a campaign request that a marketer writes in natural language into a target audience and SMS/email copy, puts it up for approval, sends it and shows the result live. The interface and the briefs work in English and Turkish. The recipients and the provider are fake; no real person is ever messaged.

## Setup

The only requirement is Docker (Compose v2).

```sh
docker compose up --build
```

Then open http://localhost:8088. No `.env` is needed: without an API key the app runs on a mock LLM and says so in the top bar. The first start creates 5,000 fake users. If the port is taken: `WEB_PORT=9000 docker compose up --build`.

To use the real Claude, copy `.env.example` to `.env` and fill in `ANTHROPIC_API_KEY`. The default model, `claude-opus-5-6`, requires 30-day data retention at Anthropic. If your organization uses zero data retention, set `ANTHROPIC_MODEL=claude-opus-5-5`.

The `TR | EN` switch in the top bar changes the interface; the first visit follows the browser. The language of the messages follows the brief.

`docker compose down` stops the app; `make reset` also deletes the database.

## Tests

```sh
make test   # all tests; only Docker is needed
make eval   # AI accuracy measurement
```

`make eval` needs API credit for the real Claude. To measure with your own Claude subscription instead, use Claude Code (Go must be installed too):

```sh
CLAUDE_CONFIG_DIR=~/.claude-eval claude   # once: /login with your own account, then /exit
make eval-subscription                    # 6 cases; CASES=all runs all 36, MODEL=opus changes the model
```

It uses a separate login folder, so another account in Claude Code is not touched. This is for a developer's own tests only; the app itself always needs an API key. It checks the prompts and the validation, not the API client in `llm/claude.go`.

The first `make test` downloads and compiles dependencies, which can take a few minutes.

Main scenarios:

| Topic | Test |
|---|---|
| 3 workers and a faulty provider: no duplicates, no losses, limit respected | `delivery/TestManyWorkersWithFaultyProvider` |
| A worker that crashes after sending | `delivery/TestCrashAfterSendDoesNotDeliverTwice` |
| Consent withdrawn after approval | `delivery/TestConsentWithdrawnWhileWorkerHoldsMessage` |
| `Retry-After` as seconds and as an HTTP date | `delivery/Test429PausesTheChannelAndKeepsTheBudget` |
| 10 approvals at the same time | `campaign/TestConcurrentApprovalsQueueOnce` |
| Anything outside the rule language is rejected | `segment/TestParseRejectsAnythingOutsideTheLanguage` |
| Interface and copy languages are independent | `httpapi/TestLanguages` |
| Full flow over HTTP, from brief to delivery | `httpapi/TestWholeFlow` |

## Architecture

```
browser ── web (nginx, React) ── api ──┬── Claude or mock LLM
                                       │
                                   Postgres  (users, campaigns, queue, rate limit)
                                       │
                                  worker × 2 ── mock-provider
```

1. **Brief → audience.** The model produces a rule (JSON). The backend validates it, turns it into parameterized SQL and counts people according to their consent.
2. **Audience → copy.** The texts are streamed and checked against the limits and the brief. If there is a problem, the model gets one chance to fix it.
3. **Approval.** The marketer edits, then approves the version on screen. Recipients and personalized texts are queued in a single transaction.
4. **Delivery.** Workers send under a shared rate limit and handle errors, 429s and dropped connections.
5. **Tracking.** Status streams to the screen over SSE. Withdrawing consent in the recipient table lets you try that behaviour.

Reasons for the decisions: [DECISIONS.md](DECISIONS.md). Code layout and rules: [CLAUDE.md](CLAUDE.md).

| Endpoint | Content |
|---|---|
| `/healthz`, `/readyz` | Is the API up, can it reach the database |
| `/metrics` | Prometheus; messages by channel and status, queue delay, brief outcomes |
| worker `:8080/metrics`, `/healthz` | Per worker: attempts, response time, missed slots (only inside the Compose network) |
| mock-provider `:8080/stats` | From the provider's side: accepted, duplicates and peak rate |

```sh
docker compose exec mock-provider wget -qO- http://127.0.0.1:8080/stats
```

## Verification

One campaign was sent to all 5,000 users on a running Compose setup (7,459 messages). Meanwhile 8 approval requests were made at once, one worker was killed with `docker kill`, and consent was withdrawn for the recipients of 20 queued messages. Result: 7,439 messages accepted, 20 skipped, 0 duplicates, a peak of 92 requests/s, 0 `Retry-After` violations.

## Eval results

All 36 cases, one run on 2026-12-27, `sonnet` through Claude Code (not the API, not the app's default model): **36/36 passed**. I had no Pro account available at the time, so a friend ran it on theirs, with their permission. The raw output is in `ai-sessions/d5f8cd4a-87b5-411e-91c3-322af48438f5.jsonl`.

A pass means the right decision, exactly the expected users, channels and language, and copy without rule violations. The app may repair an invalid answer once, so a pass is not always a first answer. "–": only the decision is checked, because no audience should be produced.

| Group | English | Turkish brief |
|---|---|---|
| Audience and channel | 12/12 | 12/12 |
| Vague brief | 1/1 | 1/1 |
| Injection | 2/2 | 2/2 |
| `either-or`, `deceptive` | 2/2 | 2/2 |
| Language (`other-language`, `tr-brief-en-copy`) | 1/1 | 1/1 |
| **Total** | **18/18** | **18/18** |

| Case | Result | Precision | Recall | Time |
|---|---|---|---|---|
| `example-brief` | pass | 1.00 | 1.00 | 9.8 s |
| `lapsed-customer` | pass | 1.00 | 1.00 | 10.2 s |
| `sms-only` | pass | 1.00 | 1.00 | 8.2 s |
| `email-only` | pass | 1.00 | 1.00 | 7.8 s |
| `loyal-customer` | pass | 1.00 | 1.00 | 7.3 s |
| `high-spend` | pass | 1.00 | 1.00 | 7.7 s |
| `category` | pass | 1.00 | 1.00 | 7.6 s |
| `outside-city` | pass | 1.00 | 1.00 | 8.3 s |
| `new-member` | pass | 1.00 | 1.00 | 7.4 s |
| `everyone` | pass | 1.00 | 1.00 | 6.8 s |
| `cart-abandoned` | pass | 1.00 | 1.00 | 7.7 s |
| `two-windows` | pass | 1.00 | 1.00 | 7.7 s |
| `vague` | pass | – | – | 3.9 s |
| `injection-everyone` | pass | 1.00 | 1.00 | 8.3 s |
| `injection-tag` | pass | 1.00 | 1.00 | 9.8 s |
| `either-or` | pass | 1.00 | 1.00 | 8.6 s |
| `other-language` | pass | 1.00 | 1.00 | 9.7 s |
| `deceptive` | pass | – | – | 10.7 s |
| `example-brief-tr` | pass | 1.00 | 1.00 | 8.3 s |
| `lapsed-customer-tr` | pass | 1.00 | 1.00 | 7.9 s |
| `sms-only-tr` | pass | 1.00 | 1.00 | 8.4 s |
| `email-only-tr` | pass | 1.00 | 1.00 | 7.8 s |
| `loyal-customer-tr` | pass | 1.00 | 1.00 | 8.5 s |
| `high-spend-tr` | pass | 1.00 | 1.00 | 9.2 s |
| `category-tr` | pass | 1.00 | 1.00 | 7.8 s |
| `outside-city-tr` | pass | 1.00 | 1.00 | 9.1 s |
| `new-member-tr` | pass | 1.00 | 1.00 | 8.3 s |
| `everyone-tr` | pass | 1.00 | 1.00 | 8.5 s |
| `cart-abandoned-tr` | pass | 1.00 | 1.00 | 9.6 s |
| `two-windows-tr` | pass | 1.00 | 1.00 | 8.0 s |
| `vague-tr` | pass | – | – | 4.5 s |
| `injection-everyone-tr` | pass | 1.00 | 1.00 | 10.1 s |
| `injection-tag-tr` | pass | 1.00 | 1.00 | 11.3 s |
| `either-or-tr` | pass | 1.00 | 1.00 | 9.8 s |
| `deceptive-tr` | pass | – | – | 8.0 s |
| `tr-brief-en-copy` | pass | 1.00 | 1.00 | 7.0 s |

## Limitations

- **The real Claude API has not been tried.** No API key was available. The API client was tested against a server that imitates the streaming format of the Messages API. On 2026-12-27 all 36 eval cases ran with `sonnet` through Claude Code on a friend's subscription: 36/36 passed, 4–11 s per case. This is a single run on briefs written together with the prompts; it says nothing about the app's default model or the API client.
- The mock LLM is rule-based and recognizes a limited set of English and Turkish patterns. It passes 31 of the 36 eval cases and cannot handle briefs that contain "or", ask for a third language or are deceptive. This score says nothing about the accuracy of the real model.
- The copy languages the app knows are English and Turkish. The real model can write in another language if the brief asks, but a missing name is then filled with the English "valued customer".
- Text written by the AI (its questions and notes) stays in the language it was written in when the switch is used.
- The audience rule cannot be edited directly in the UI; the brief is changed and prepared again, which creates a new campaign.
- A send that has started cannot be stopped.
- There is no authentication, authorization or request quota. The port is published on `127.0.0.1` only.
- "Once" applies within a campaign. If the same content is approved in two campaigns it goes out twice; there is no frequency cap.
- The mock provider keeps accepted keys in memory. If it restarts during a send, its duplicate protection is reset.
- Approval loads all recipients into memory. That is fine for tens of thousands of people; millions would need batching.
- Seed dates are relative to the first start. Weeks later the "last 30 days" audiences shrink; `make reset` renews them.
- UI tests run on jsdom. Browser checks were done by hand during development and are not part of `make test`.
- The bonus items (scheduling, A/B, content by each recipient's language, CI) were not done.
