GNO_REF := $(shell sed -n 's/^  GNO_REF: //p' .github/workflows/ci.yml)
export GNO_REF

COMPOSE := docker compose -f dev/compose.yaml

.PHONY: up down logs

up:
	$(COMPOSE) up -d --wait --build

down:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

.PHONY: scenarios scenario
scenarios:
	python3 dev/scenarios.py

scenario:
	python3 dev/scenarios.py $(NAME)

.PHONY: gas
gas:
	python3 dev/gas.py
