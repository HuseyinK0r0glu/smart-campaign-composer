COMPOSE_TEST = docker compose -f compose.test.yaml

.PHONY: up down reset seed logs test test-backend test-web eval eval-subscription contracts test-contracts

up: ## Start the app: http://localhost:8088
	docker compose up --build

down:
	docker compose down

reset: ## Also delete the database; it is seeded again on the next start
	docker compose down -v

seed: ## Add sample campaigns to the fake users, and show what is in the database
	docker compose run --build --rm api seed

logs: ## Follow what the backend does; start with LOG_LEVEL=debug to see every message
	docker compose logs -f --tail 200 api worker mock-provider

test: ## All tests; only Docker is needed. The three parts run in parallel.
	@$(MAKE) --no-print-directory -j3 --output-sync=target test-backend test-web test-contracts

test-backend:
	@$(COMPOSE_TEST) build -q backend
	@$(COMPOSE_TEST) run --rm backend; code=$$?; $(COMPOSE_TEST) rm -sf db >/dev/null 2>&1; exit $$code

test-web:
	@$(COMPOSE_TEST) build -q web
	@$(COMPOSE_TEST) run --rm --no-deps web

test-contracts: ## Does the generated code match contracts/openapi.yaml?
	@docker build -q -f contracts/Dockerfile --target check . >/dev/null && echo "contracts: up to date"

contracts: ## Regenerate the API types of both sides after changing contracts/openapi.yaml
	docker build -f contracts/Dockerfile --target out --output type=local,dest=. .

eval: ## Measure AI accuracy; uses the real Claude if ANTHROPIC_API_KEY is set
	docker compose run --build --rm api eval

eval-subscription: ## Measure with your own Claude subscription (needs Go and Claude Code); CASES=all, MODEL=opus
	@./scripts/eval-subscription.sh
