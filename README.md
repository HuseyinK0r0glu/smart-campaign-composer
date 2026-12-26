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

## Limitations

- **Not tried with the real Claude API.** No API key was available during development. The client was tested against a server that imitates the streaming format of the Messages API. `make eval` is ready to run with the real model, but its score is unknown.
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
