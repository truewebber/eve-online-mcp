# ============================================================================
# Go: build, lint, generate, test
# ============================================================================

.PHONY: build run lint lint-fix gen generate assets test test-store ci

build: ## Build ./eve-mcp
	$(GO) build -o $(BINARY) $(CMD_PATH)

run: postgres migrate build ## Local Postgres, schema, then the binary
	./$(BINARY)

lint: ## golangci-lint
	$(GOLANGCI_LINT) run ./...

lint-fix: ## golangci-lint --fix
	$(GOLANGCI_LINT) run --fix ./...

gen: ## oapi-codegen from api/http.yaml
	$(OAPI_CODEGEN) -config api/http.cfg.yaml -o internal/service/http/api.gen.go api/http.yaml

ASSETS_SRC := docs/assets
ASSETS_OUT := .build/assets

assets: ## Render docs/assets/*.svg into internal/service/http/assets.gen.go (rsvg-convert, magick)
	mkdir -p $(ASSETS_OUT)
	rsvg-convert -w 512 -h 512 $(ASSETS_SRC)/icon.svg -o $(ASSETS_OUT)/icon.png
	rsvg-convert -w 180 -h 180 -b '#07090e' $(ASSETS_SRC)/icon.svg -o $(ASSETS_OUT)/apple-touch-icon.png
	rsvg-convert -w 1200 -h 630 $(ASSETS_SRC)/og.svg -o $(ASSETS_OUT)/og.png
	@# ImageMagick's own SVG renderer gets gradients wrong: rsvg draws each size, magick only packs the .ico.
	magick png:<(rsvg-convert -w 16 -h 16 $(ASSETS_SRC)/favicon.svg) \
		png:<(rsvg-convert -w 32 -h 32 $(ASSETS_SRC)/favicon.svg) \
		png:<(rsvg-convert -w 48 -h 48 $(ASSETS_SRC)/favicon.svg) $(ASSETS_OUT)/favicon.ico
	$(GO) run ./internal/gen/embedconst -pkg httpsvc -out internal/service/http/assets.gen.go \
		faviconICO=$(ASSETS_OUT)/favicon.ico faviconSVG=$(ASSETS_SRC)/favicon.svg \
		iconSVG=$(ASSETS_SRC)/icon.svg iconPNG=$(ASSETS_OUT)/icon.png \
		appleTouchIconPNG=$(ASSETS_OUT)/apple-touch-icon.png openGraphPNG=$(ASSETS_OUT)/og.png

generate: ## go generate ./...
	$(GO) generate ./...

test: ## Offline tests; store tests skip without DATABASE_URL
	@echo "offline: recorded ESI fixtures; store and migration tests skip without DATABASE_URL — use make test-store"
	$(GO) test ./...

test-store: postgres migrate ## Tests that need DATABASE_URL
	DATABASE_URL=$(DATABASE_URL) $(GO) test ./internal/postgres ./internal/postgres/pgtest ./internal/adapter/sso ./internal/adapter/sso/http ./internal/adapter/esi ./internal/adapter/esi/http ./internal/usecase/oauth ./internal/usecase/session ./internal/usecase/sweep ./internal/usecase/eve ./internal/domain/write ./internal/domain/sweeplock/pgx ./internal/domain/character/pgx ./internal/domain/oauthclient/pgx ./internal/domain/loginstate/pgx ./internal/domain/authcode/pgx ./internal/domain/confirm/pgx ./internal/domain/mutation/pgx ./internal/domain/session/pgx -count=1

ci: lint ## Lint, offline tests, store tests, tests/
	DATABASE_URL= $(GO) test ./...
	$(MAKE) test-store
	DATABASE_URL=$(DATABASE_URL) $(GO) test ./tests/... -count=1
