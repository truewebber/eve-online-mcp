FROM golang:1.27.5 AS build

WORKDIR /src

COPY . .

# No `go mod download`: it also fetches the linter and the other tools of
# go.mod, seven times what the binary needs.
RUN CGO_ENABLED=0 go build -o /eve-mcp ./cmd/eve-mcp

FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /eve-mcp /eve-mcp

USER nonroot:nonroot

ENTRYPOINT ["/eve-mcp"]
