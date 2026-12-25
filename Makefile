COMPOSE_TEST = docker compose -f compose.test.yaml

.PHONY: up down reset logs test test-backend test-web eval e2e

up: ## Uygulamayı başlat: http://localhost:8088
	docker compose up --build

down:
	docker compose down

reset: ## Veritabanını da sil; sonraki açılışta yeniden seed edilir
	docker compose down -v

logs:
	docker compose logs -f api worker

test: ## Tüm testler; yalnızca Docker gerekir. Backend ve web paralel çalışır.
	@$(MAKE) --no-print-directory -j2 --output-sync=target test-backend test-web

test-backend:
	@$(COMPOSE_TEST) build -q backend
	@$(COMPOSE_TEST) run --rm backend; code=$$?; $(COMPOSE_TEST) rm -sf db >/dev/null 2>&1; exit $$code

test-web:
	@$(COMPOSE_TEST) build -q web
	@$(COMPOSE_TEST) run --rm --no-deps web

eval: ## AI doğruluk ölçümü; ANTHROPIC_API_KEY varsa gerçek Claude ile
	docker compose run --build --rm api eval
