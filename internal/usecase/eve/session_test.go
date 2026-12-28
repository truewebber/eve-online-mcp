package eve

import (
	"context"
	"errors"
	nhttp "net/http"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	esihttp "github.com/truewebber/eve-online-mcp/internal/adapter/esi/http"
	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/observe"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	fixturePilotName = "Fixture Pilot"
	fixtureSessionID = int64(1)
)

func fixtureSession(t *testing.T) *actor {
	t.Helper()

	return sessionOver(t, fixtureTransport(t))
}

func fixtureTransport(t *testing.T) nhttp.RoundTripper {
	t.Helper()
	tr, err := esitest.Load()
	if err != nil {
		t.Fatal(err)
	}

	return &esitest.Fallback{Inner: tr}
}

func sessionOver(t *testing.T, transport nhttp.RoundTripper) *actor {
	t.Helper()

	return toolSession(t, clientOver(t, transport), true)
}

func clientOver(t *testing.T, transport nhttp.RoundTripper) esi.Client {
	t.Helper()
	client, err := esihttp.New(esi.Options{
		BaseURL:    esi.DefaultBaseURL,
		CompatDate: esitest.CompatDate,
		UserAgent:  "eve-mcp-test",
		Observe:    observe.New(),
	}, &nhttp.Client{Transport: transport}, mocks.QuietLogger(gomock.NewController(t)))
	if err != nil {
		t.Fatal(err)
	}

	return client
}

var errInner = errors.New("dial tcp 10.0.0.1:5432: pgx-detail")

func toolSession(t *testing.T, esiClient esi.Client, refresh bool) *actor {
	t.Helper()

	return writingSession(t, esiClient, refresh).actor
}

type writingActor struct {
	actor     *actor
	tools     *Tools
	session   *session.Session
	confirms  *mocks.MockConfirmRepository
	mutations *mocks.MockMutationRepository
}

func (w writingActor) signedIn(t *testing.T) context.Context {
	t.Helper()

	return session.With(t.Context(), w.session)
}

// fixtureRuntime is the session runtime over a store that holds the fixture pilot's one sign-in.
// With refresh, CCP gives an access token for its refresh token.
func fixtureRuntime(t *testing.T, ctrl *gomock.Controller, refresh bool) *session.Session {
	t.Helper()
	chars := mocks.NewMockCharacterRepository(ctrl)
	sess := mocks.NewMockSessionRepository(ctrl)
	ssoC := mocks.NewMockSSOClient(ctrl)
	id := esitest.FixtureCharacterID
	sid := fixtureSessionID
	scopes := write.RequestedScopes()
	sess.EXPECT().LiveByID(gomock.Any(), sid).Return(&dbsession.Session{
		ID: sid, CharacterID: int64(id), Scopes: scopes, RefreshToken: "refresh",
	}, nil).AnyTimes()
	chars.EXPECT().Get(gomock.Any(), int64(id)).Return(&character.Character{
		ID: int64(id), Name: fixturePilotName,
	}, nil).AnyTimes()
	if refresh {
		sess.EXPECT().LockForRefresh(gomock.Any(), sid, gomock.Any()).DoAndReturn(
			func(_ context.Context, _ int64, fn func(string) (string, error)) error {
				_, err := fn("refresh")

				return err
			},
		).AnyTimes()
		ssoC.EXPECT().AccessToken(gomock.Any(), "refresh").Return(&sso.CharacterToken{
			AccessToken: "at", RefreshToken: "refresh",
			AccessExpiresAt: time.Now().Add(time.Hour),
			CharacterID:     id, CharacterName: fixturePilotName, Scopes: scopes,
		}, nil).AnyTimes()
	}
	runtime, err := session.Open(session.Options{
		SSO: ssoC, Characters: chars, Sessions: sess, Logger: mocks.QuietLogger(ctrl),
		Codes:    mocks.NewMockAuthcodeRepository(ctrl),
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	})
	if err != nil {
		t.Fatal(err)
	}

	return runtime
}

func writingSession(t *testing.T, esiClient esi.Client, refresh bool) writingActor {
	t.Helper()
	ctrl := gomock.NewController(t)
	logger := mocks.QuietLogger(ctrl)
	muts := mocks.NewMockMutationRepository(ctrl)
	confs := mocks.NewMockConfirmRepository(ctrl)
	muts.EXPECT().CountMailCap(gomock.Any(), gomock.Any()).Return(0, nil).AnyTimes()
	if mock, ok := esiClient.(*mocks.MockESIClient); ok {
		mock.EXPECT().ForUser(gomock.Any()).Return(mock).AnyTimes()
	}
	resolver, err := esihttp.NewResolver(esiClient, logger)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := New(Options{ESI: esiClient, Resolver: resolver, Confirms: confs, Mutations: muts, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	signedIn := fixtureRuntime(t, ctrl, refresh).ForCharacter(esitest.FixtureCharacterID, fixtureSessionID)

	return writingActor{
		actor: tools.actorOf(signedIn), tools: tools, session: signedIn, confirms: confs, mutations: muts,
	}
}
