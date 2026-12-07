# Fair Word Game

A word-guessing game that (almost) nobody can rig.

## The game

1. A gamemaster starts a round with a secret five-letter word and a deadline.
2. Players each commit one guess before the deadline.
3. After the deadline, during a short reveal window, the solution is revealed, then
   the correct guesses.
4. When the reveal window ends, the round is finalized: the first three players who
   guessed correctly win gold, silver and bronze medal NFTs.
   If the gamemaster never revealed the solution, the round is voided.

## Why a blockchain

The gamemaster is the party players would otherwise have to trust. On a shared chain the contract
guarantees that:

- **nobody can copy a guess.** Players commit a salted hash of their guess, bound
  to the round and to their own address, and reveal the word only later.
- **the gamemaster can't change the solution.** It is committed as a hash when the
  round starts, and the reveal must match it.
- **nobody can guess late, and the gamemaster can't veto.** The deadline and the
  reveal window are checked on chain, the window's length is the same for every
  round, and the gamemaster must reveal before the players do.
- **"first" is decided by the chain,** not by an operator's clock: each commit gets
  a sequence number in chain order.
- **the scoring can be replayed by anyone,** and medals are publicly verifiable.

## Not 100% fair

- **The gamemaster can tell a friend the solution in advance,** and there is no way
  to detect it.
- **The gamemaster can pick a word that doesn't exist.** This can only be detected
  after the reveal.
- **Guesses in the same block are ranked in the order the validator chose.** On this
  chain the operator runs the validators, so they could reorder them.
- **The gamemaster can leave players almost no time to reveal.** Players can
  reveal only after the solution and before the same reveal deadline, so a
  gamemaster who reveals in the window's last seconds makes them miss it. This
  service reveals right after the deadline, but the contract doesn't require it.

## The smart contracts

**[`contracts/WordGame.sol`](contracts/WordGame.sol)**: the game rules. One instance;
rounds are entries in a mapping. It has no owner or admin. 

| Function | Called by | What it does                                                                                                                                        |
|---|---|-----------------------------------------------------------------------------------------------------------------------------------------------------|
| `startRound(roundId, solutionCommit, deadline)` | any account, which becomes the round's gamemaster | Starts a round; only `keccak256(word, salt, roundId)` goes on chain. The reveal window ends at `deadline + revealWindow`. The length of the reveal window (in seconds) is fixed when the contract is deployed.                          |
| `commitGuess(roundId, guessCommit)` | player | Records `keccak256(word, salt, roundId, player)` and a sequence number; one per player, before the deadline                                         |
| `revealSolution(roundId, word, salt)` | the round's gamemaster | In the reveal window: publishes the solution, checked against its commitment                                                                        |
| `revealGuess(roundId, word, salt)` | player | In the reveal window, after the solution: publishes a guess, checked against its commitment; correct ones enter a 3-slot podium ordered by sequence |
| `finalize(roundId)` | anyone | After the reveal window: records `winners` and mints medals, or voids the round                                                                     |

**[`contracts/Medals.sol`](contracts/Medals.sol)**: the medal NFTs minted by WordGame.

- Token id = `roundId * 10 + rank` (1 gold, 2 silver, 3 bronze), so a round can't
  have two golds.
- Holders can transfer and burn medals. Who *won* stays recorded in WordGame's
  `winners`, separately from who *holds* the medal now.
- `tokenURI` = a base URL fixed at deployment + token id.

## The API

[`api/openapi.yaml`](api/openapi.yaml): the minimum for a complete round.
The API hides the blockchain: users never handle keys or transactions.

| Endpoint | API key | What it does |
|---|---|---|
| `POST /users` | — | Register as a player: get an Ethereum account and an API key |
| `GET /rounds` | — | List the rounds open for guesses |
| `GET /rounds/{id}` | — | A round's id and deadline |
| `POST /rounds` | gamemaster's | Start a round: word + seconds until the deadline |
| `POST /rounds/{id}/guesses` | player's | Commit a guess |
| `GET /medals` | player's | The medals the caller holds |
| `POST /medals/{tokenId}/transfer` | holder's | Give a medal you hold to another player |
| `POST /medals/{tokenId}/burn` | holder's | Burn a medal you hold |

- **Users identify themselves with an API key** (`X-Api-Key` header); the service
  stores only its hash. Players get theirs once, at registration. There is a single
  gamemaster, created when the service starts; its key comes from the operator's
  `GAMEMASTER_API_KEY` setting.
  OAuth 2.0 / OpenID Connect can replace API keys later.
- **Writes are synchronous:** a request that changes the chain is answered once its
  transaction is mined, with the real outcome: success, or the contract's reason for
  rejecting it (e.g. the round's deadline has passed).
- **The service runs the rest of the round by itself:** it reveals the solution and
  every guess in the reveal window, and finalizes when the window ends.
- **Deployment is automatic,** including redeploying if the chain is wiped.
- **Later extensions:** round results, a scoreboard, medal metadata.

### Trade-off: synchronous writes

A transaction isn't done when it is sent, only when it is mined into a block. This
API waits for that, which keeps clients simple: one request, one definite answer.
On this chain a block comes every 2 seconds, so a write takes a few seconds.

The alternative is asynchronous writes: answer `202 Accepted` at once, keep
following the transaction in the background, and let clients ask for its status.
That needs a status endpoint and more client logic. It can be added later without changing the contracts.

## Accounts and keys

Every action on the chain is a transaction signed with an account's private key.
The service holds the keys on behalf of its users (custodial) and signs every
transaction itself, sending it with `eth_sendRawTransaction`.

| Account            | Signs |
|--------------------|---|
| Service            | Deploying the contracts (once per deployment), then `finalize` at the end of each round; no special rights (anyone may call `finalize`) |
| Gamemaster         | Starting rounds and revealing their solutions |
| One per player     | Committing and revealing guesses; transferring and burning their medals |

A user's API key and their Ethereum private key are different things: the API key
only tells the service who is calling; the private key never leaves the service.

The service generates every key itself (a random key per account; the
prefunded development accounts aren't used) and stores it in Postgres, encrypted
with AES-256-GCM under `MASTER_KEY`. A key is decrypted in memory only to sign.
The trade-offs: it is simple and keeps instances stateless, but whoever has both
the database and `MASTER_KEY` can sign for every user, the master key sits in an
environment variable, and keys can't be rotated. In production the keys would
live in a key management service or a signing service.

## Several instances

The service keeps nothing on local disk: users, keys, rounds, guesses and medals
are in Postgres, so several instances can run behind a load balancer, sharing the
database and the Besu node.

- **Deploying:** a Postgres advisory lock lets one instance deploy the contracts;
  the others then use its deployment.
- **Sending:** each account's transactions are sent one at a time, under a Postgres
  advisory lock, with the nonce from the node's count of the account's
  transactions.
- **Background work** (revealing, finalizing, settling the leftovers of requests
  that timed out) runs on every instance without a lock: the contract rejects a
  step done twice, which counts as done, and two instances settling the same row
  write the same result.

What this costs (duplicate transactions, a single Besu node) is under Known
limitations.


## Running it

You need Go and Docker. The service needs Postgres and a Besu node;
`docker-compose.yml` runs both, next to the service. Foundry runs from its Docker
image, so it doesn't need installing. Clone with `git clone --recurse-submodules` (OpenZeppelin and forge-std
are submodules). The service embeds the compiled contracts, so use `make` rather
than a plain `go build`: it compiles the contracts first (`make contracts`).

```
make test   # Go tests and the contract tests (forge test)
make up     # Besu, Postgres and the service; API on http://localhost:8080
make down        # stop; the chain and the database are kept
make wipe-besu   # stop and delete the chain only, as if the chain was reset
make wipe-all    # stop and delete the chain and the database
```

`cli.sh` calls the API from the command line:

```
./cli.sh health                  # can the service reach Postgres and the chain; the deployed contract
./cli.sh add-user alice          # register a player; the API key is shown once, and saved in .keys/alice
./cli.sh start-round CRANE 300   # as the gamemaster: the solution, and seconds until the deadline
./cli.sh rounds                  # the rounds open for guesses
./cli.sh round 1                 # one round
./cli.sh guess alice 1 SLATE     # as player alice: guess in round 1; only its hash goes on chain
./cli.sh medals alice            # as player alice: the medals alice holds
./cli.sh transfer alice 11 bob   # as player alice: give medal 11 to bob
./cli.sh burn alice 11           # as player alice: burn medal 11
./cli.sh dump-game               # what the chain holds for the deployed game, read with Foundry's cast
./cli.sh clocks                  # Besu's clock and this machine's; they should match to the second
```

The service deploys the contracts on first start, and again after the chain is
wiped: try `make wipe-besu`, then `make up`, and `./cli.sh health` shows a new
deployment.

A write answers once its transaction is mined, or 504 after `TX_TIMEOUT`. After
a 504 the transaction may still be mined: every instance checks such leftovers
every 10 seconds, so the round or guess counts once it is mined (or is dropped if it
never will be).

After a round's deadline the service reveals its solution, then every guess in
it, during the reveal window: every instance checks for due reveals every 2
seconds. `./cli.sh dump-game` shows them (`solutionRevealed`, and each guess's
`revealed`). Wrong guesses are revealed too: the contract, not the service, judges
each guess, so anyone can check the scoring on chain.

When the reveal window ends (`REVEAL_WINDOW` after the deadline), the service
finalizes the round: the first three correct guesses get their medals, and
`./cli.sh medals alice` lists alice's. `dump-game` shows each round's medals and
who holds them on chain.

A round whose solution was not revealed in the window is voided, without medals.
The service reveals it a few seconds after the deadline, so this happens only if
no instance could send it during the whole window: none was running, Besu or
Postgres was down, or the solution could not be decrypted (`MASTER_KEY`
changed). After the window the contract refuses reveals, so the round can only
be voided: a gamemaster can't reveal late, at a moment that suits them.

A player can give a medal they hold to another player (`./cli.sh transfer alice
11 bob`) or burn it (`./cli.sh burn alice 11`). Who won it stays recorded on
chain either way.

Settings (environment variables; `docker-compose.yml` has development values):

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | Postgres connection string |
| `BESU_ENDPOINT` | Besu JSON-RPC endpoint |
| `MASTER_KEY` | 32 bytes as hex; encrypts every private key in the database |
| `GAMEMASTER_API_KEY` | the gamemaster's API key, at least 32 characters |
| `HTTP_ADDR` | where the API listens, default `:8080` |
| `PUBLIC_URL` | where clients reach the API, default `http://localhost:8080`; medal metadata URLs start with it |
| `REVEAL_WINDOW` | length of each round's reveal window, default `2m`; fixed at deployment |
| `TX_TIMEOUT` | how long a write may wait for the chain, mining included, default `30s` |

# Known limitations

Found in testing and left as they are, to keep the project small.

- **One Besu node.** Nonces come from the node's count of each account's
  transactions. Behind a load balancer, a node may not yet know a transaction sent
  through another, so a write can be refused. *Fix:* keep nonces in Postgres and
  rewind them when a transaction is lost, or send each account's transactions
  through one node.
- **Many parallel writes by one account hang.** Requests for the same account wait
  for each other while each holds a database connection, and the one in front
  needs one more. With more of them than the pool has connections (one per CPU,
  at least 4), all wait until their clients give up. Mostly the gamemaster
  starting many rounds at once. *Fix:* let fewer requests wait than the pool has
  connections, or wait for the lock without holding a connection.
- **Lenient requests:** no body size limit, unknown JSON fields and trailing data
  are accepted, and 404/405 for unknown paths and methods are plain text, not
  `{"error": ...}`. *Fix:* `http.MaxBytesReader`, `DisallowUnknownFields`, and a
  fallback handler.
- **`REVEAL_WINDOW` must not change without a chain wipe.** The contract keeps the
  window it was deployed with, but the service times reveals with the setting.
  *Fix:* read `revealWindow()` from the contract at startup.
- **The service shows only its own players.** The game is the contract, open to
  anyone who can reach Besu; the service makes it easier to take part. An
  unregistered player who talks to the chain directly can take a podium place
  and get its medal, but neither is visible through the service. A medal moved
  outside the API (it takes the player's key, which only the service holds)
  keeps its old holder in `GET /medals`. *Fix:* store medals by address, or let
  only registered players guess (a contract change); follow the Medals
  contract's `Transfer` events.
- **Medals of a round finalized long before are missed.** The service looks for
  a round's medals only in the last 5000 blocks (about 2.8 hours), the most Besu
  searches at once. If the round was finalized outside the service, or by an
  instance that crashed before storing them, and no instance runs for that long,
  the round is stored as finalized without medals. *Fix:* read the contract's
  `winners` mapping instead of its events.

## Status

Work in progress: the local stack, the contract tests, player registration,
contract deployment, starting rounds, guessing, revealing, finalizing, and
listing, transferring and burning medals work.
