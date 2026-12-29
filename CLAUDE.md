# Campaign Composer

Turns a brief into an audience rule and SMS/email copy, and sends it after approval. Go backend, Postgres, React UI.

## Commands

Only Docker is needed.

- `make up`: the app, http://localhost:8088
- `make test`: all tests (`make test-backend`, `make test-web` and `make test-contracts` also run separately)
- `make eval`: AI accuracy measurement; with `ANTHROPIC_API_KEY` set it calls the real Claude and costs money
- `make eval-subscription`: the same on the developer's own Claude subscription, through Claude Code; never used by the app
- `make contracts`: regenerates the API types of both sides from `contracts/openapi.yaml`
- `make seed`: adds sample campaigns and prints what is in the database
- `make logs`: follows the backend; start with `LOG_LEVEL=debug make up` to see every message
- `make reset`: deletes the database; it is seeded again on the next start

Fast loop with local tools: `cd backend && go test ./...` (database tests are skipped without `TEST_DATABASE_URL`), `cd web && npm run check`, `cd web && npm run dev` (uses the API of a running `make up`).

CI (`.github/workflows/ci.yml`) runs `make test`, and in a second job `docker compose up` without `.env` followed by `scripts/check-health.sh` and `scripts/check-app.sh`. It needs no secrets; keep it that way.

## Layout

- `contracts/openapi.yaml`: every request, response and route; the only place their shape is written
- `backend/cmd/`: `api`, `worker`, `mockprovider`, `eval`, `seed`
- `backend/internal/contract`: generated Go types and routes; never edited
- `backend/internal/logging`: log setup, levels, attributes carried in the context
- `backend/internal/i18n`: the two languages; Turkish catalogue, name fallback, city names
- `backend/internal/segment`: the rule language; validation, SQL, description in English and Turkish
- `backend/internal/content`: personalization, channel limits, faithfulness to the brief
- `backend/internal/llm`: the `Client` interface; `Claude` and `Mock`
- `backend/internal/composer`: prompts, parsing of model output, repair
- `backend/internal/campaign`: campaign storage, audience query, approval, scheduling, consent
- `backend/internal/delivery`: start of scheduled campaigns, queue, rate limit, retry, worker
- `backend/internal/httpapi`: HTTP, SSE, metrics; `contract.go` maps domain types to contract types
- `backend/internal/eval`: cases (`cases.json`) and scoring
- `web/src`: UI; API calls in `api.ts`, generated types in `contract.gen.ts`, texts in both languages in `i18n.ts`, visual rules in `DESIGN.md`

## Rules that must not break

- Model output is untrusted. Only `segment.Rule.Compile` produces SQL, and every value is a bind parameter.
- The consent filter is never left to the model: `Approve` applies it when selecting recipients, `Queue.Begin` right before every request.
- Every request to the provider goes through `Limiter.Reserve`, `Queue.Begin` and `Slot.Expired`, in that order.
- `messages.id` is the idempotency key sent to the provider; it does not change on retry.
- Do not remove `req.GetBody = nil` in `Provider.Send`. Without it Go resends a broken request by itself, bypassing the rate limit.
- The worker's message updates carry the `lease` condition. An update that matches no row is `errLeaseLost`: log it, count nothing.
- Starting and cancelling a scheduled campaign lock its row first and then check its status (`campaign/schedule.go`). Its audience is computed at the start, through the same `prepare` and `queue` as an approval.
- Logs never contain names, addresses, phone numbers or message texts; log ids. `delivery/TestLogShowsDeliveryWithoutPersonalData` checks the worker.
- If Claude fails, do not fall back to the mock; show the error.

## When changing things

- An API change starts in `contracts/openapi.yaml`, then `make contracts`, then fix what the Go and TypeScript compilers report. Commit the generated files.
- A new condition type changes `segment/conditions.go`, `Condition.UnmarshalJSON`, `segment/schema.go`, `composer/prompts.go` and `eval/cases.json` together.
- The text rules in `content/content.go` and `web/src/text.ts` must match; the backend's are authoritative.
- A schema change is a new `db/migrations/NNN_*.sql` file; applied files are never edited.
- Every user-facing text exists in English and Turkish. Backend: write English in `i18n.New(...)` and add the Turkish to `i18n/turkish.go`. Web: add it to both dictionaries in `i18n.ts`. Tests and the type checker catch a missing one.
- The interface language (`Accept-Language`) and the copy's are independent. The copy is in `analysis.language` for everyone, or in each user's `preferred_language` (`campaigns.language_mode`). Name fallback and city spelling use the language of the text a person gets.
- A campaign holds a list of texts, told apart by `content.Key`. `Plan.Keys` says which ones there are and `Plan.keySQL` who gets which language and A/B variant; audience and approval both use them.
- Store codes, not sentences (`messages.last_error`), so that text can be shown in either language.
- The mock has one parser per language: `llm/mock_en.go` and `llm/mock_tr.go`.
- Code, comments and documents are in English. The database stores Istanbul and Izmir in their English form.
