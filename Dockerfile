# Build stage: compile a static Go binary.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY main.go ./
COPY internal ./internal
# The caches survive between builds, so only changed packages are recompiled.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build     CGO_ENABLED=0 go build -trimpath -o /fair-word-game .

# Run stage: just the binary, no shell, running as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /fair-word-game /fair-word-game
EXPOSE 8080
ENTRYPOINT ["/fair-word-game"]
