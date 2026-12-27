package session

import (
	"context"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	authcodepgx "github.com/truewebber/eve-online-mcp/internal/domain/authcode/pgx"
	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	"github.com/truewebber/eve-online-mcp/internal/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
)

func pgxOptions(t *testing.T, pool *pgxpool.Pool, ssoC sso.Client, logger log.Logger) Options {
	t.Helper()

	return Options{
		Characters: pgtest.Repo(t, characterpgx.New, pool),
		Sessions:   pgtest.Repo(t, sessionpgx.New, pool),
		Codes:      pgtest.Repo(t, authcodepgx.New, pool),
		SSO:        ssoC,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error {
			return postgres.WithinTx(ctx, pool, fn)
		},
		Logger: logger,
	}
}
