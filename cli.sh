#!/usr/bin/env bash
# Calls the API from the command line, for trying the service by hand.
#
#   ./cli.sh health            # is the service up, which contract is deployed
#   ./cli.sh add-user alice    # register a player; prints its API key (shown only once)
#   ./cli.sh dump-game         # what the chain holds for the deployed game, as JSON
#
# dump-game reads the chain directly, not through the API, with Foundry's cast
# from its Docker image. The contract address comes from /health.
# API_URL overrides the address, default http://localhost:8080.
set -euo pipefail

API_URL=${API_URL:-http://localhost:8080}

usage() {
	sed -n '4,6s/^#   //p' "$0"
	exit 1
}

# call METHOD PATH [BODY]: prints the response body, then the HTTP status on
# stderr, so the body alone can be piped (./cli.sh health | jq .).
call() {
	curl -sS -X "$1" "$API_URL$2" ${3:+-H 'Content-Type: application/json' -d "$3"} -w '%{stderr}HTTP %{http_code}\n'
}

# dump_game WORDGAME_ADDRESS: one Foundry container, in the stack's Docker network
# (Besu is http://besu:8545 there), runs the script below and prints its JSON.
dump_game() {
	MSYS_NO_PATHCONV=1 docker run --rm -i --network fair-word-game_default -e WORDGAME="$1" \
		--entrypoint sh ghcr.io/foundry-rs/foundry:stable -s <<'SCRIPT'
set -e
rpc="--rpc-url http://besu:8545"
read_contract() { cast call "$@" $rpc; }

medals=$(read_contract "$WORDGAME" 'medals()(address)')
cat <<JSON
{
  "chainId": $(cast chain-id $rpc),
  "block": $(cast block-number $rpc),
  "wordGame": {
    "address": "$WORDGAME",
    "medals": "$medals",
    "revealWindow": $(read_contract "$WORDGAME" 'revealWindow()(uint64)'),
    "commitCount": $(read_contract "$WORDGAME" 'commitCount()(uint64)')
  },
  "medals": {
    "address": "$medals",
    "name": $(read_contract "$medals" 'name()(string)'),
    "symbol": $(read_contract "$medals" 'symbol()(string)'),
    "game": "$(read_contract "$medals" 'game()(address)')"
  }
}
JSON
SCRIPT
}

case "${1:-}" in
health)
	call GET /health
	;;
add-user)
	[ $# -eq 2 ] || usage
	call POST /users "{\"username\":\"$2\"}"
	;;
dump-game)
	address=$(curl -s "$API_URL/health" | sed -n 's/.*"wordGame":"\([^"]*\)".*/\1/p') || true
	[ -n "$address" ] || { echo "no deployed contract: is the service up? (make up)" >&2; exit 1; }
	dump_game "$address"
	;;
*)
	usage
	;;
esac
