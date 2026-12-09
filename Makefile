# Local reproduction of the lab. `make help` lists the targets.
SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

CLI := node tools/shard/cli.mjs
NX := npx nx
export TIMING_API_URL ?= http://localhost:8080
export NX_DAEMON ?= false
export NX_TUI ?= false
RUN_KEY ?= local-$(shell date +%s)
# Optional setup override for plan and simulate: inline JSON or a JSON file,
# e.g. make plan SETUP=docs/evidence/hosted-setup.json
SETUP ?=
SETUP_FLAG := $(if $(SETUP),--setup '$(SETUP)')

.PHONY: help install up down reset test seed plan compare simulate setup-what-if history-demo evidence lint check

help: ## List the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

install: ## Install Node, Ruby and Go dependencies
	npm ci
	cd apps/rails && bundle config set --local path vendor/bundle && bundle install
	cd apps/timing-api && go mod download

up: ## Start Postgres and the timing API (docker compose)
	docker compose up -d --build --wait
	$(CLI) wait

down: ## Stop the stack and keep the history
	docker compose down

reset: ## Stop the stack and delete the history
	docker compose down -v

test: ## Run every project's test:unit target, unsharded, writing JUnit to dist/junit
	$(NX) run-many -t test:unit --output-style=static

seed: test ## Run the unsharded tests and record them as history
	for f in dist/junit/*.xml; do p=$$(basename "$$f" .xml); $(CLI) ingest --project "$$p" --file "$$f" --run-key $(RUN_KEY); done

plan: ## Plan shards with all three strategies and print the estimates
	$(CLI) plan $(SETUP_FLAG)

compare: ## Plan, run every shard of every strategy, record and report
	$(CLI) compare --run-key $(RUN_KEY)

simulate: ## Estimate the longest shard for 2 to 6 shards from history
	$(CLI) simulate $(SETUP_FLAG)

setup-what-if: ## Plan with hosted-runner setup and with near-zero setup
	bash tools/evidence/setup-what-if.sh

history-demo: ## Show that plans go cold when history is lost, and recover on import
	bash tools/evidence/history-demo.sh

evidence: ## Reset, run the whole lab, and regenerate docs/evidence and docs/images
	bash tools/evidence/run.sh

lint: ## Lint the workflow, Go code and shell scripts
	actionlint
	$(NX) run timing-api:lint --output-style=static
	shellcheck apps/*/scripts/*.sh tools/evidence/*.sh

check: lint ## Lint, then run the Go store tests against the compose Postgres
	$(NX) run timing-api:integration-test --output-style=static
