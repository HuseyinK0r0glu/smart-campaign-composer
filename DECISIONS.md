# Decisions

Each section gives the decision, the reason and the alternative that was rejected. Who raised the changes made after a review, me or Claude Code, is in [the last section](#changes-after-review).

## Architecture

**React.** The case document says Vue.js; the email that came with it says the frontend is my choice. I followed the email.

**One database: the queue and the rate limit also live in Postgres.** Approval freezes the recipient list and queues the messages in the same transaction. With Redis or RabbitMQ I would also have needed an outbox for the case "campaign approved but not queued". 100 messages/s per channel is a small load for Postgres. The cost: this design is not enough for thousands of messages per second; at that point the queue has to be split out.

**Not Kafka.** I raised this in review and compared the two for this job:

| Need | Postgres queue (now) | Kafka |
|---|---|---|
| Approve and queue together | One transaction | Two systems: needs an outbox table and a relay |
| Consent withdrawn after approval | Update the queued row | A record in the log cannot be taken back; the check has to be made against the database anyway |
| Retry one message in 3 seconds | `due_at` on the row | No delay per message; needs retry topics or a scheduler |
| 100 messages/s shared by all workers | One row per channel | Not provided; still needs a shared store |
| "Did this person get it?" | SQL query | A separate table fed by a consumer |
| Throughput | Enough for hundreds, up to a few thousand, per second | Hundreds of thousands and more per second |
| Several systems reading the same events, replay | Weak | Its main strength |
| Running it | Already there | Another cluster to run and monitor |

The provider limit caps this system at 200 messages/s, far below what Postgres handles, so Kafka would add parts without making anything faster. I would add it when other systems (analytics, billing, customer profile) need the delivery events, or when many customers' campaigns need thousands of messages per second. Even then the database would stay the source of truth for consent and status, and `messages` would feed Kafka through an outbox.

**API and worker are separate processes from one codebase.** The number of workers scales independently of the API. Compose starts two workers so that the concurrency claims are exercised in the default setup.

**One contract for both sides.** The API used to be described twice, as Go structs and as TypeScript types, and nothing noticed when they differed. Now `contracts/openapi.yaml` is the source and both are generated, including the Go routes, so a route without a handler does not compile. The generated files are committed, so building needs no generator; `make test` fails if they are out of date. The domain keeps its own types and `httpapi/contract.go` maps them, so a column or an internal field does not become public by accident. Rejected: generating the contract from Go code, because then the backend decides and the contract only follows. Limit: maps keyed by status or channel are plain string keys in the contract, so a misspelt key there is not caught.

**The list is filtered and sorted by the database.** Doing it in the browser would only cover the page that was loaded. Sort names are looked up in a fixed list; a parameter never becomes SQL.

**An abandoned campaign is marked failed when it is read.** If the API stops while preparing one, it would stay "preparing" for ever. After 5 minutes, opening it or loading the list marks it failed, before the list is counted and filtered. Rejected: a periodic cleanup, one more background loop for a state that only matters when someone looks. The cost: the database says "composing" until then, and reading can write.

## AI

**The model produces a closed rule language, not SQL.** JSON in `any_of / all_of` form with 7 condition types. Unknown fields, types, cities and out-of-range numbers are rejected. Only the backend builds SQL, and values are bind parameters. Rejected: running generated SQL under a read-only role. That would limit injection but make the rule harder to validate and to explain to the user.

**AND/OR with a fixed depth.** An OR of AND groups instead of a recursive tree. It covers the same expressions and keeps the schema and the on-screen explanation simple.

**An empty rule does not mean "everyone".** To target everyone, the model has to write `everyone` explicitly. Missing output cannot turn into a mass send by accident.

**Everything is validated again despite structured output.** The schema fixes the shape but does not express rules such as city names or number ranges. When validation fails, the error goes back to the model once. If the second attempt also fails, the audience step stops; for copy, the draft is shown to the marketer together with its problems. The same happens when the second call gets no answer: a readable first draft is worth more than an error, and its blocking problems still stop approval. Storing the outcome has its own time limit, so it also works when the AI has used up its three minutes.

**Two separate calls.** Audience first, then copy. The copy can be checked against the longest name in the audience, and the user sees the audience without waiting for the text.

**Prompt injection: limit its effect instead of trusting the model.**
1. The brief is escaped as JSON and placed inside a tag it cannot close. Invisible and text-direction characters are removed first, so the model does not read anything the marketer cannot see.
2. The model has no tools and its output is a closed rule language. Even if it is fooled, the worst it can do is propose the wrong audience or copy.
3. The consent filter, the limits and approval are outside the model.
4. A link that is not in the brief blocks approval, in the backend too. Links are compared whole: the scheme (`http` or `https`), `www.`, the case of the host, a closing slash and punctuation after the link are ignored; the host, path, query and fragment have to be the same. A link a person types while editing is allowed. Limit: a bare domain is only recognised with a common ending, so `example.xyz` without `http://` or `www.` is not seen as a link. A number that is not in the brief shows as a warning, and so does a percentage that the brief does not have as a percentage: the 30 of "the last 30 days" does not allow "30% off". It is a warning and not a block, because a marketer may change a discount on purpose while editing. Other units are not compared, so "30 TL" still passes when the brief has "30 days".
5. A person makes the final decision, and the rule is shown in plain language.

**Accuracy is measured by the people a rule selects, not by its text.** The eval runs the expected and the produced rule on the same database and computes precision and recall. Two rules that spell the same audience differently score the same. The cases, in English and Turkish, include vague and deceptive briefs and ones with injection.

**The mock LLM produces raw JSON behind the same interface.** Parsing, validation and streaming code are the same in both modes. When Claude fails there is no fallback to the mock, because the user would not notice that the text did not come from the real model.

**The default model is `claude-opus-5-6` at low effort.** The task is short and structured. `ANTHROPIC_MODEL` changes it. The API's server-side `fallbacks` feature is on: if a safety classifier declines the request, another model answers.

## Content

**The 160-character limit applies after personalization.** `{{first_name}}` is 14 characters, "Abdurrahman" is 11. The check uses the longest value in the audience and is repeated with the real recipients at approval. People without a name get "valued customer" ("değerli müşterimiz" in Turkish copy), which is counted too.

**A warning about SMS parts.** Letters such as ş, ğ and ı, which Turkish names contain, switch an SMS to UCS-2 and cut a part to 70 characters. The case sets the limit at 160 characters, so this is not blocked; the number of parts is shown.

## Approval

**Approval applies to the version that was seen.** The request carries a version number; if the content changed in between, the answer is 409. A row lock serializes concurrent approvals, and a second approval of the same version succeeds without adding anything. `UNIQUE (campaign_id, user_id, channel)` is the last safeguard.

**The audience is computed and frozen when sending starts, and an approval has to match what was seen.** Without a schedule, sending starts at approval. The number on screen and the number sent can differ by a few people if a new purchase comes in between, and I preferred the up-to-date one. A few means up to 5 recipients per channel, or 1% if that is more. Beyond that, up or down, nothing is queued or scheduled: the screen shows the new numbers and asks again. The approval carries the numbers the screen showed. A scheduled start is not compared with them (see below). Limits: it compares counts and not people, and in a very small audience 5 is a large share. Rejected: asking again on any change, which a busy shop would trigger all the time.

## Scheduling

**A scheduled audience is computed at the sending time, not at approval.** The marketer approves a rule and the texts; the number is an estimate, and the screen says so.

| | At the sending time (chosen) | Frozen at approval |
|---|---|---|
| "Added to cart in the last 30 days, did not buy", sent 5 days later | The 30 days before sending. Someone who bought meanwhile gets no reminder | The 30 days before approval. Buyers are still reminded |
| What was approved | The rule; people and number can change | Exactly these people |
| A new, longer name breaks the limit | Possible, so everything is checked again at the start | Not possible |
| Implementation | A worker starts it | Messages wait in the queue with a later `due_at` |

A reminder that is wrong for the person who gets it is worse than a number that moved. If the campaign cannot be sent as approved, nobody gets anything: it goes back to draft with the reason, instead of being sent to a part of the audience.

**One row decides who wins.** A scheduled campaign has no messages, only its row. Starting and cancelling both lock that row and then read its status, so one of them wins and the other is told. Starting queues the messages and changes the status in one transaction, so a worker that dies leaves nothing behind and another one starts it. Every worker looks once a second, with `SKIP LOCKED`. Rejected: a scheduler process or a cron extension, which would be one more thing to run and would still need the same lock.

**Cancelling returns to a draft with a new version.** The marketer usually wants to change something and send it later, so there is no "cancelled" status. The new version makes a late repeat of the old approval fail instead of scheduling it again.

**Times are UTC, compared on the database clock.** The browser sends the instant and shows its time zone next to it; the database decides whether it is in the past. Consent is checked at the start and before every request, as for any campaign.

## A/B test

**The variant is a hash of campaign and person, computed in SQL.** The review counts and the approval use the same expression, so the numbers on screen are the ones that are sent. A person always gets the same variant in a campaign, on both channels, however often approval or a scheduled start is repeated; another campaign divides people differently. Rejected: sorting the audience and cutting it in the middle. That gives exact halves, but a person's variant would change whenever somebody joins or leaves the audience, which happens between approval and a scheduled start.

**The variant is stored on the message but is not part of its unique key.** With `(campaign, user, channel, variant)` a mistake in the split could send both variants to one person. The key stays `(campaign, user, channel)`, and the database refuses the second.

**Both variants come from one request,** like the two languages, because B has to differ from A in an idea and the two have to make the same offer. Two equal variants are repaired once and are then a warning, not a block: the marketer may have a reason, and no rule for the recipient is broken.

**No winner.** The mock provider reports only whether a message was accepted. Delivery rates differ by chance, not because of the text, so the page says what is missing instead of comparing them.

## Delivery

**The guarantee: requested at least once, delivered at most once.** Sending exactly once over a network is impossible. The message id is the idempotency key and is the same on every attempt. If the connection drops after the provider accepted but before it answered, the message is marked ambiguous and asked again with the same key. When attempts run out, the provider is queried for the status. If that also gets no answer, the result is "Unknown", not "Failed", because a wrong "failed" leads to a second, manual send. The query and the write of the result have separate time limits, so a provider that does not answer cannot keep the result from being stored. This guarantee depends on the provider supporting idempotency keys.

**Timed ownership (lease).** A worker takes a message for 30 seconds with `SKIP LOCKED`. If it dies, another worker takes over. An old worker that wakes up late has lost ownership and can neither send nor change the status; it logs the loss and does not count the message. A worker that waits through a pause renews its lease before it waits again, so a live worker does not lose its message.

**A message that keeps stopping workers is given up.** `attempts` is stored only after an answer, so a message that crashes its worker would be tried forever. Every request is written to `send_attempts` before it leaves; one that never got an outcome means that the worker stopped in between. After 5 of those the provider is asked for the status, and the message ends as sent, failed or unknown. This budget is separate from the 5 attempts: a killed worker costs a healthy message one of its five, a normal restart and a 429 cost nothing. Rejected: a counter of takeovers. It would also count messages that the stopped worker was only holding. Limit: a crash before the request is not counted.

**90 slots per second, not 100.** Slots are handed out on the database clock and can be used at most 100 ms late. In any 1-second window at most 1.1 × 90 + 1 = 100 requests can leave. With 100 slots, a single delay would exceed the limit. The cost is about 10% of capacity.

**A 429 pauses the whole channel.** The next message would get the same answer, so the wait is written to the shared table. `Retry-After` can be seconds or an HTTP date; the date is compared with the response's `Date` to cope with clock differences. The header is followed exactly up to one hour. A longer value is cut to one hour and logged, because one wrong header would otherwise stop the channel for as long as it says, and nobody could end that from the app. The limit is per second, so an honest wait is seconds or minutes. If a longer value is real, the header is not fully obeyed: after an hour a few requests go out, get a 429, and the channel pauses again, about once an hour until the provider is ready. Nothing is lost or sent twice. Rejected: obeying any value and adding a command to end the pause, because the channel would stand still until someone notices. A 429 does not use up the message's attempts. Other errors get exponential backoff with jitter and at most 5 attempts; a 4xx other than 429 is not retried.

**Consent is enforced in three places.** When recipients are selected at approval, when consent is withdrawn (queued messages are dropped in the same transaction), and right before every request. What remains are the milliseconds between the last check and the request leaving. A dropped message does not come back if consent is given again.

**Go's hidden retry is turned off.** `net/http` resends a request that carries an `Idempotency-Key` by itself when the connection breaks. That bypassed both the rate limit and the attempt log. Its test: `TestBrokenConnectionIsOneRequest`.

**Logs tell the story of a campaign, metrics count.** At 90 messages a second a line for each would hide everything else, so `info` has lifecycle events and a summary per worker every 5 seconds, and `debug` has each step. A 429 is one line and not one for each request in flight. Lines carry ids and never recipients or texts, because logs are copied to more places than the database is.

**Healthchecks show a sick container; they do not heal it.** The worker and the mock provider have one in `compose.yaml`, so `docker compose ps` shows "unhealthy" and `up --wait`, which CI uses, fails on it. Docker Compose does not restart a container for being unhealthy; `restart: unless-stopped` only acts when the process exits. The worker's check only reaches the database: a send loop that hangs still looks healthy. Rejected: a container that restarts unhealthy ones, because it needs the Docker socket.

## UI

**SSE for streaming.** Data flows one way, so WebSocket was unnecessary. Generation finishes on the server even if the browser is closed, and a reload finds the result.

**Live status is read from the database.** A full snapshot is sent every half second. It is correct whichever worker did the sending, and a reconnecting client needs no history. The cost: every open tab is one query loop.

**Approval is two steps in the same bar instead of a modal.** The second step states the number of messages and that it cannot be undone.

## Languages

**Both languages, in the UI and the backend.** The first version was only in Turkish and the second only in English. After reviewing it I asked for both, with a switch.

**The interface language and the language of the copy are separate.** A marketer can read the app in English and send a campaign in Turkish. The switch decides labels, errors, the audience description and the AI's questions. The copy follows the brief, unless the brief asks for another language. The name fallback ("valued customer" / "değerli müşterimiz") and city spelling follow the copy, because recipients see them.

**Each recipient's language is a mode of the campaign, chosen with the brief.** The default stays one language for everyone. In the other mode the users' `preferred_language` decides, and the AI writes both versions in one request, so that they make the same offer. Rejected: one request per language. It would be a little faster and repair only the broken version, but the two could promise different things. The cost of one request is that a repair writes both again. With one language, the model gets exactly the instructions it had before.

**Only a version somebody gets can block approval.** Every version goes through the same checks, each with the longest name of its own recipients. A version with no recipients on a channel is not checked for it, because it is never sent. Approval counts the recipients again, so a version that was not needed on screen but is now is still checked.

**Existing databases get the same languages as new ones.** Turkish is the default, since the users are in Türkiye, and every fifth fake user gets English, in the migration and in the seed. Only the invented `@example.com` users are touched: guessing the language of real people would be wrong.

**English text is the key, Turkish is a catalogue.** Two languages do not justify a translation library. A test parses the source and fails if a backend text has no Turkish or takes different arguments; in the web, the type checker compares the two dictionaries.

**The language travels in `Accept-Language`.** The backend keeps no interface language per user. Delivery errors are stored as codes and worded on display. The exception is text written by the AI, and the reason a campaign could not be prepared: those are stored in the language of that moment and do not change with the switch.

**One prompt in English for both languages.** Two translated prompts would drift apart. Expressions that differ are spelled out: "over 30" starts at 31, the Turkish "30 yaş üstü" at 30.

## CI

**Two jobs side by side.** One runs `make test`, the other starts the app as a reviewer would, without `.env` or a key. If the tests fail, the second job still tells whether the app starts. Rejected: one job doing both in order. It would share the build cache, but take the sum of both times and skip the second check when the first fails.

**Little to trust.** The token can only read the code, there are no secrets, and the one action used is pinned to a commit, because a tag can be moved. The cost: no build cache between runs, so every run compiles the dependencies again. A new push to a pull request cancels its outdated run; runs on `main` are never cancelled.

## Changes after review

Who raised each point and who chose the solution. The proofs, my reasons and the sessions are in [ai-sessions/README.md](ai-sessions/README.md).

| Change | Raised by | Solution |
|---|---|---|
| Two languages, logs, list filters, Kafka comparison, API contract, `make seed`, campaign pages (2026-12-26 and 27) | Me | Built by Claude Code at my request |
| Separate time limits for the status lookup and the write ([#2](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/2)) | Me | Proposed by Claude Code, accepted by me |
| Lease renewed during a pause ([#4](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/4)) | Me | Same |
| A message that keeps stopping workers is given up ([#6](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/6)) | Me | Same |
| A lost lease is noticed when a result is stored ([#7](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/7)) | Me | Same |
| The first draft survives a failed repair ([#8](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/8)) | Me | Same |
| Nothing may follow the JSON value ([#9](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/9)) | Me | Same |
| Tabs and invisible characters in a brief ([#10](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/10)) | Me | Same |
| `Retry-After` limited to one hour ([#12](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/12)) | Me; Claude Code corrected a detail: there was a limit, of 24 hours | Same |
| A percentage must match a percentage ([#14](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/14)) | Claude Code | Chosen by me from its options |
| Links compared whole ([#15](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/15)) | Claude Code | Chosen by Claude Code at my request, approved by me |
| Approval asks again when the audience moved ([#16](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/16)) | Claude Code | Same |
| Abandoned campaigns fail in the list too ([#17](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/17)) | Claude Code | Same |
| Healthchecks for the worker and the mock provider ([#18](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/18)) | Claude Code | Same |
| Limiter test independent of machine speed ([#19](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/19)) | Claude Code | Same |
| CI, each recipient's language, scheduling, A/B test ([#1](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/1), [#3](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/3), [#5](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/5), [#11](https://github.com/HuseyinK0r0glu/smart-campaign-composer/pull/11)) | The case's bonus list; I asked for all four | Designed and chosen by Claude Code; I asked it not to stop for my approval |
