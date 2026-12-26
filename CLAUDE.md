# Campaign Composer

Turns a brief into an audience rule and SMS/email copy, and sends it after approval. Go backend, Postgres, React UI.

## Commands

Only Docker is needed.

- `make up`: the app, http://localhost:8088
- `make test`: all tests (`make test-backend` and `make test-web` also run separately)
- `make eval`: AI accuracy measurement; with `ANTHROPIC_API_KEY` set it calls the real Claude and costs money
- `make eval-subscription`: the same on the developer's own Claude subscription, through Claude Code; never used by the app
- `make reset`: deletes the database; it is seeded again on the next start

Fast loop with local tools: `cd backend && go test ./...` (database tests are skipped without `TEST_DATABASE_URL`), `cd web && npm run check`, `cd web && npm run dev` (uses the API of a running `make up`).

## Layout

- `backend/cmd/`: `api`, `worker`, `mockprovider`, `eval`
- `backend/internal/i18n`: the two languages; Turkish catalogue, name fallback, city names
- `backend/internal/segment`: the rule language; validation, SQL, description in English and Turkish
- `backend/internal/content`: personalization, channel limits, faithfulness to the brief
- `backend/internal/llm`: the `Client` interface; `Claude` and `Mock`
- `backend/internal/composer`: prompts, parsing of model output, repair
- `backend/internal/campaign`: campaign storage, audience query, approval, consent
- `backend/internal/delivery`: queue, rate limit, retry, worker
- `backend/internal/httpapi`: HTTP, SSE, metrics
- `backend/internal/eval`: cases (`cases.json`) and scoring
- `web/src`: UI; API types in `api.ts`, texts in both languages in `i18n.ts`, visual rules in `DESIGN.md`

## Rules that must not break

- Model output is untrusted. Only `segment.Rule.Compile` produces SQL, and every value is a bind parameter.
- The consent filter is never left to the model: `Approve` applies it when selecting recipients, `Queue.Begin` right before every request.
- Every request to the provider goes through `Limiter.Reserve`, `Queue.Begin` and `Slot.Expired`, in that order.
- `messages.id` is the idempotency key sent to the provider; it does not change on retry.
- Do not remove `req.GetBody = nil` in `Provider.Send`. Without it Go resends a broken request by itself, bypassing the rate limit.
- The worker's message updates carry the `lease` condition.
- If Claude fails, do not fall back to the mock; show the error.

## When changing things

- A new condition type changes `segment/conditions.go`, `Condition.UnmarshalJSON`, `segment/schema.go`, `composer/prompts.go` and `eval/cases.json` together.
- The text rules in `content/content.go` and `web/src/text.ts` must match; the backend's are authoritative.
- A schema change is a new `db/migrations/NNN_*.sql` file; applied files are never edited.
- Every user-facing text exists in English and Turkish. Backend: write English in `i18n.New(...)` and add the Turkish to `i18n/turkish.go`. Web: add it to both dictionaries in `i18n.ts`. Tests and the type checker catch a missing one.
- There are two independent languages: the interface (`Accept-Language`) and the copy (`analysis.language`, follows the brief). Name fallback and city spelling use the copy's.
- Store codes, not sentences (`messages.last_error`), so that text can be shown in either language.
- The mock has one parser per language: `llm/mock_en.go` and `llm/mock_tr.go`.
- Code, comments and documents are in English. The database stores Istanbul and Izmir in their English form.
