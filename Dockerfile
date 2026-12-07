# Contracts stage: compile the Solidity contracts, keep the ABI and bytecode the
# service embeds. Same files as a local build, so the bytecode is the same too.
FROM ghcr.io/foundry-rs/foundry:stable AS contracts
USER root
WORKDIR /src
COPY foundry.toml ./
COPY contracts ./contracts
COPY lib ./lib
# The cache keeps the downloaded Solidity compiler between builds.
RUN --mount=type=cache,target=/root/.svm \
    forge build && \
    forge inspect WordGame abi --json > /WordGame.abi.json && \
    forge inspect WordGame bytecode > /WordGame.bin &&     forge inspect Medals abi --json > /Medals.abi.json

# Build stage: compile a static Go binary, with the contract embedded.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY *.go ./
COPY internal ./internal
COPY --from=contracts /WordGame.abi.json /WordGame.bin /Medals.abi.json ./internal/blockchain/
# The caches survive between builds, so only changed packages are recompiled.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /fair-word-game .

# Run stage: Alpine, a small Linux with a package manager, for curl (the health
# check). The service runs as a non-root user.
FROM alpine:3.25
RUN apk add --no-cache curl && adduser -D -H fwg
COPY --from=build /fair-word-game /fair-word-game
USER fwg
EXPOSE 8080
ENTRYPOINT ["/fair-word-game"]
