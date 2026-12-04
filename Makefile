# Everything needs only Go and Docker. Foundry runs from its official image.

# Docker on Windows needs a Windows path for the mount; elsewhere pwd is fine.
ROOT := $(shell pwd -W 2>/dev/null || pwd)
export MSYS_NO_PATHCONV := 1
FORGE := docker run --rm --user 0 -e HOME=/root -v "$(ROOT):/work" -w /work \
	-v fwg-svm:/root/.svm --entrypoint forge ghcr.io/foundry-rs/foundry:stable

.PHONY: build test contracts up down wipe-besu wipe-all logs

build:
	go build -o bin/fair-word-game .

test:
	go vet ./...
	go test ./...
	$(FORGE) test

contracts:
	$(FORGE) build

up:
	docker compose up -d --build --wait

down:
	docker compose down

wipe-besu:
	docker compose down
	docker volume rm --force fair-word-game_besu-data

wipe-all:
	docker compose down -v

logs:
	docker compose logs -f api
