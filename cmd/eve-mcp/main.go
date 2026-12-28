package main

import (
	"context"
	"errors"
	"fmt"
	nhttp "net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	esihttp "github.com/truewebber/eve-online-mcp/internal/adapter/esi/http"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	ssohttp "github.com/truewebber/eve-online-mcp/internal/adapter/sso/http"
	authcodepgx "github.com/truewebber/eve-online-mcp/internal/domain/authcode/pgx"
	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	confirmpgx "github.com/truewebber/eve-online-mcp/internal/domain/confirm/pgx"
	loginstatepgx "github.com/truewebber/eve-online-mcp/internal/domain/loginstate/pgx"
	mutationpgx "github.com/truewebber/eve-online-mcp/internal/domain/mutation/pgx"
	oauthclientpgx "github.com/truewebber/eve-online-mcp/internal/domain/oauthclient/pgx"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	sweeplockpgx "github.com/truewebber/eve-online-mcp/internal/domain/sweeplock/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/observe"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
	httpsvc "github.com/truewebber/eve-online-mcp/internal/service/http"
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
	"github.com/truewebber/eve-online-mcp/internal/usecase/sweep"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := log.NewLogger()
	defer func() { _ = logger.Close() }()

	if err := start(logger); err != nil {
		logger.Error("fatal", "err", err)

		return 1
	}

	return 0
}

func start(logger log.Logger) error {
	if helpRequested() {
		logger.Info(usage)

		return nil
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	db, err := postgres.Open(context.Background(), cfg.DatabaseURL, logger)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer db.Close()
	app, err := openApplication(cfg, db, logger)
	if err != nil {
		return err
	}
	go app.sweep.Start(context.Background())

	return listen(cfg, db, app, logger)
}

func helpRequested() bool {
	if len(os.Args) < minCLIArgs {
		return false
	}
	switch os.Args[1] {
	case "help", "-h", "--help":
		return true
	default:
		return false
	}
}

type repositories struct {
	characters *characterpgx.Repo
	sessions   *sessionpgx.Repo
	clients    *oauthclientpgx.Repo
	logins     *loginstatepgx.Repo
	codes      *authcodepgx.Repo
	confirms   *confirmpgx.Repo
	mutations  *mutationpgx.Repo
	sweepLock  *sweeplockpgx.Lock
}

func openRepositories(pool *pgxpool.Pool) (repositories, error) {
	var (
		repos repositories
		errs  [8]error
	)
	repos.characters, errs[0] = characterpgx.New(pool)
	repos.sessions, errs[1] = sessionpgx.New(pool)
	repos.clients, errs[2] = oauthclientpgx.New(pool)
	repos.logins, errs[3] = loginstatepgx.New(pool)
	repos.codes, errs[4] = authcodepgx.New(pool)
	repos.confirms, errs[5] = confirmpgx.New(pool)
	repos.mutations, errs[6] = mutationpgx.New(pool)
	repos.sweepLock, errs[7] = sweeplockpgx.New(pool)
	if err := errors.Join(errs[:]...); err != nil {
		return repositories{}, fmt.Errorf("open repositories: %w", err)
	}

	return repos, nil
}

const (
	httpTimeout         = 30 * time.Second
	idleConnsPerRequest = 2
)

func newHTTPClient() *nhttp.Client {
	idle := esihttp.MaxConcurrency * idleConnsPerRequest

	return &nhttp.Client{
		Timeout:   httpTimeout,
		Transport: &nhttp.Transport{MaxIdleConns: idle, MaxIdleConnsPerHost: idle},
	}
}

type adapters struct {
	esi      esi.Client
	resolver esi.Resolver
	sso      sso.Client
}

func openAdapters(cfg config, logger log.Logger, obs *observe.Registry) (adapters, error) {
	httpClient := newHTTPClient()
	esiClient, err := esihttp.New(esi.Options{
		BaseURL:    esi.DefaultBaseURL,
		UserAgent:  cfg.UserAgent,
		CompatDate: defaultCompatDate,
		Observe:    obs,
	}, httpClient, logger)
	if err != nil {
		return adapters{}, fmt.Errorf("open esi: %w", err)
	}
	resolver, err := esihttp.NewResolver(esiClient, logger)
	if err != nil {
		return adapters{}, fmt.Errorf("open esi resolver: %w", err)
	}
	ssoClient, err := ssohttp.New(sso.Options{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		CallbackURL:  cfg.CallbackURL,
		UserAgent:    cfg.UserAgent,
		Scopes:       write.RequestedScopes(),
	}, httpClient, logger)
	if err != nil {
		return adapters{}, fmt.Errorf("open sso: %w", err)
	}

	return adapters{esi: esiClient, resolver: resolver, sso: ssoClient}, nil
}

type application struct {
	host    *oauth.Host
	oauth   *oauth.Server
	tools   *eve.Tools
	sweep   *sweep.Runner
	observe *observe.Registry
}

func openApplication(cfg config, db *postgres.DB, logger log.Logger) (application, error) {
	obs := observe.New()
	repos, err := openRepositories(db.Pool())
	if err != nil {
		return application{}, err
	}
	clients, err := openAdapters(cfg, logger, obs)
	if err != nil {
		return application{}, err
	}
	host, err := oauth.NewHost(cfg.PublicURL, mcpPath, cfg.CallbackURL)
	if err != nil {
		return application{}, fmt.Errorf("open host: %w", err)
	}
	oauthServer, err := openOAuth(cfg, db, host, repos, clients, logger)
	if err != nil {
		return application{}, err
	}
	tools, err := eve.New(eve.Options{
		ESI: clients.esi, Resolver: clients.resolver,
		Confirms: repos.confirms, Mutations: repos.mutations, Logger: logger,
	})
	if err != nil {
		return application{}, fmt.Errorf("open tools: %w", err)
	}
	runner, err := sweep.New(sweep.Options{
		Lock:      repos.sweepLock,
		Logins:    repos.logins,
		Codes:     repos.codes,
		Confirms:  repos.confirms,
		Sessions:  repos.sessions,
		Mutations: repos.mutations,
		Clients:   repos.clients,
		SSO:       clients.sso,
		Logger:    logger,
	})
	if err != nil {
		return application{}, fmt.Errorf("open sweep: %w", err)
	}

	return application{host: host, oauth: oauthServer, tools: tools, sweep: runner, observe: obs}, nil
}

func openOAuth(
	cfg config, db *postgres.DB, host *oauth.Host, repos repositories, clients adapters, logger log.Logger,
) (*oauth.Server, error) {
	pool := db.Pool()
	runtime, err := session.Open(session.Options{
		SSO:        clients.sso,
		Characters: repos.characters,
		Sessions:   repos.sessions,
		Codes:      repos.codes,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error {
			return postgres.WithinTx(ctx, pool, fn)
		},
		Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}
	opts := oauthOptions(cfg)
	opts.Host, opts.Runtime, opts.SSO, opts.Logger = host, runtime, clients.sso, logger
	opts.Clients, opts.Logins, opts.Codes, opts.Sessions = repos.clients, repos.logins, repos.codes, repos.sessions
	server, err := oauth.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open oauth: %w", err)
	}

	return server, nil
}

func oauthOptions(cfg config) oauth.Options {
	return oauth.Options{
		HMACKey:           cfg.hmacKey,
		ExtraRedirects:    cfg.ExtraRedirects,
		LoopbackRedirects: cfg.LoopbackRedirects,
	}
}

func httpOptions(cfg config, app application, logger log.Logger) httpsvc.Options {
	return httpsvc.Options{
		OAuth:             app.oauth,
		Host:              app.host,
		Tools:             app.tools,
		RegistryAuth:      cfg.RegistryAuth,
		MCPTryVerify:      cfg.MCPTryVerify,
		TrustConnectingIP: cfg.TrustConnectingIP,
		Logger:            logger,
	}
}

func listen(cfg config, db *postgres.DB, app application, logger log.Logger) error {
	h, err := httpsvc.New(httpOptions(cfg, app, logger))
	if err != nil {
		return fmt.Errorf("open http: %w", err)
	}
	if err := httpsvc.ListenAndServe(h, httpsvc.ListenOptions{
		Listen:         cfg.Listen,
		InternalListen: cfg.InternalListen,
		Version:        buildVersion(),
		Ready:          db.Ping,
		Logger:         logger,
		Metrics:        app.observe.Handler(),
		Observe:        app.observe,
	}); err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	return nil
}

const (
	mcpPath    = "/mcp"
	minCLIArgs = 2
	usage      = `eve-mcp — MCP server that exposes EVE Online accounts to LLM clients

Usage:
  eve-mcp                  run the server (config from env / ./.env)

Required env: CLIENT_ID, DATABASE_URL, HMAC_KEY, LISTEN_HOST_PORT,
INTERNAL_LISTEN_HOST_PORT, PUBLIC_URL. See .env.example.
Clients connect to {PUBLIC_URL}/mcp and sign in with their EVE account.
`
)
