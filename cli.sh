#!/usr/bin/env bash
# Calls the API from the command line, for trying the service by hand.
#
#   ./cli.sh health                  # is the service up, which contract is deployed
#   ./cli.sh add-user alice          # register a player; prints its API key (shown only once)
#   ./cli.sh start-round CRANE 300   # as the gamemaster: solution, seconds until the deadline
#   ./cli.sh rounds                  # the rounds open for guesses
#   ./cli.sh round 1                 # one round
#   ./cli.sh dump-game               # what the chain holds for the deployed game, as JSON
#
# dump-game reads the chain directly, not through the API, with Foundry's cast
# from its Docker image. The contract address comes from /health.
# API_URL overrides the address, default http://localhost:8080. GAMEMASTER_API_KEY
# overrides the gamemaster's key, default the development one in docker-compose.yml.
set -euo pipefail

API_URL=${API_URL:-http://localhost:8080}
GAMEMASTER_API_KEY=${GAMEMASTER_API_KEY:-dev-gamemaster-key-0123456789abcdef}

usage() {
	sed -n '4,9s/^#   //p' "$0"
	exit 1
}

# call METHOD PATH [BODY [API_KEY]]: prints the response body, then the HTTP
# status on stderr, so the body alone can be piped (./cli.sh health | jq .).
call() {
	curl -sS -X "$1" "$API_URL$2" ${3:+-H 'Content-Type: application/json' -d "$3"} \
		${4:+-H "X-Api-Key: $4"} -w '%{stderr}HTTP %{http_code}\n'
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

# A contract can't list what it stores, so the rounds are found through their
# RoundStarted events: the round id is the event's second topic.
rounds=""
for topic in $(cast logs --address "$WORDGAME" --from-block 0 \
		'RoundStarted(uint64 indexed,address indexed,uint64,uint64)' $rpc --json |
		grep -o '"topics":\["0x[0-9a-f]*","0x[0-9a-f]*"' | sed 's/.*","//; s/"$//'); do
	id=$(cast to-dec "$topic")
	fields=$(read_contract "$WORDGAME" 'rounds(uint64)(address,bytes32,bytes32,uint64,uint64,bool,bool)' \
		"$id" --json | tr -d ' \n[]')
	IFS=, read -r gamemaster commit solution deadline reveal revealed finalized <<FIELDS
$fields
FIELDS
	rounds="$rounds${rounds:+,}
    {\"id\": $id, \"gamemaster\": $gamemaster, \"solutionCommit\": $commit, \"solutionHash\": $solution,
     \"deadline\": $deadline, \"revealDeadline\": $reveal, \"solutionRevealed\": $revealed, \"finalized\": $finalized}"
done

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
  "rounds": [$rounds
  ],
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
start-round)
	[ $# -eq 3 ] || usage
	call POST /rounds "{\"solution\":\"$2\",\"seconds\":$3}" "$GAMEMASTER_API_KEY"
	;;
rounds)
	call GET /rounds
	;;
round)
	[ $# -eq 2 ] || usage
	call GET "/rounds/$2"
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
