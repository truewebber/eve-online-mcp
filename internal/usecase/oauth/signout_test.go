package oauth

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
)

const (
	// A bigint advisory key shows in pg_locks as its two halves, with objsubid 1.
	waitingForCharacterSQL = `
		SELECT EXISTS (
			SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND objsubid = 1
				AND (classid::bigint << 32) | objid::bigint = $1
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
		)`
	characterDeletedSQL = `SELECT deleted_at IS NOT NULL FROM characters WHERE character_id = $1`
	lockWait            = 10 * time.Second
	lockPoll            = 5 * time.Millisecond
)

type codesWithPutHeld struct {
	repo    *mocks.MockAuthcodeRepository
	reached chan struct{}
	release func()
}

func holdPutOfCodes(t *testing.T, db *postgres.DB) codesWithPutHeld {
	t.Helper()
	stored := codes(t, db)
	released := make(chan struct{})
	held := codesWithPutHeld{
		repo:    mocks.NewMockAuthcodeRepository(gomock.NewController(t)),
		reached: make(chan struct{}),
		release: sync.OnceFunc(func() { close(released) }),
	}
	// A test that fails while Put is held must still let the callback's transaction end, or the
	// store cannot close.
	t.Cleanup(held.release)
	held.repo.EXPECT().Put(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, c authcode.Code) error {
		close(held.reached)
		<-released

		return stored.Put(ctx, c)
	})
	held.repo.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(stored.Get).AnyTimes()
	held.repo.EXPECT().Take(gomock.Any(), gomock.Any()).DoAndReturn(stored.Take).AnyTimes()
	held.repo.EXPECT().HasUnexpired(gomock.Any(), gomock.Any()).DoAndReturn(stored.HasUnexpired).AnyTimes()

	return held
}

func waitUntilSignOutWaitsForCharacterLock(t *testing.T, db *postgres.DB, characterID int64, signedOut <-chan error) {
	t.Helper()
	deadline := time.After(lockWait)
	for {
		var waiting bool
		if err := db.Pool().QueryRow(t.Context(), waitingForCharacterSQL, characterID).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		select {
		case err := <-signedOut:
			t.Fatalf("the sign-out did not wait for the sign-in in progress: %v", err)
		case <-deadline:
			t.Fatal("no sign-out and nothing waiting for the character lock")
		case <-time.After(lockPoll):
		}
	}
}

type callbackHeld struct {
	server *Server
	codes  codesWithPutHeld
	old    *dbsession.Session
}

// holdCallback is a server whose callback for the character stops right before it stores its code.
// The character already has a session, and a login waits for the callback "eve-code", "eve-state".
func holdCallback(t *testing.T, db *postgres.DB, characterID int64) callbackHeld {
	t.Helper()
	ctx := t.Context()
	seedJaneDoe(t, db, characterID)
	old, err := sessions(t, db).Create(ctx, dbsession.Session{
		CharacterID: characterID, RefreshToken: "rt-old", Scopes: write.RequestedScopes(), MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := logins(t, db).Put(ctx, loginstate.Login{
		State: "eve-state", PKCEVerifier: "v", MCPClientID: "c", RedirectURI: redirect, CodeChallenge: pkceChallenge,
	}); err != nil {
		t.Fatal(err)
	}
	ccp := ssoNotExpectingRevoke(t)
	ccp.EXPECT().ExchangeCode(gomock.Any(), "eve-code", "v").Return(grantedToken(int(characterID), janeDoe, newRT, "h"), nil)
	held := holdPutOfCodes(t, db)

	return callbackHeld{server: testServerOver(t, db, ccp, held.repo), codes: held, old: old}
}

type callbackResult struct {
	authorized Authorization
	err        error
}

func TestASignOutInTheMiddleOfACallbackWaitsAndThenSeesItsCode(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := t.Context()
	const characterID int64 = 2112000733
	held := holdCallback(t, db, characterID)
	s := held.server
	calledBack := make(chan callbackResult, 1)
	go func() {
		authorized, err := s.CompleteCallback(ctx, "eve-code", "eve-state")
		calledBack <- callbackResult{authorized: authorized, err: err}
	}()
	<-held.codes.reached
	signedOut := make(chan error, 1)
	go func() {
		_, err := s.sessionFor(int(characterID), held.old.ID).Logout(ctx)
		signedOut <- err
	}()
	waitUntilSignOutWaitsForCharacterLock(t, db, characterID, signedOut)
	held.codes.release()
	parked := <-calledBack
	if parked.err != nil {
		t.Fatal(parked.err)
	}
	if err := <-signedOut; err != nil {
		t.Fatal(err)
	}
	checkTheNewSignInStands(t, db, s, characterID, parked.authorized)
}

// checkTheNewSignInStands: the character is not deleted, the callback's code exchanges, and the session it gives answers.
func checkTheNewSignInStands(t *testing.T, db *postgres.DB, s *Server, characterID int64, authorized Authorization) {
	t.Helper()
	ctx := t.Context()
	var deleted bool
	if err := db.Pool().QueryRow(ctx, characterDeletedSQL, characterID).Scan(&deleted); err != nil || deleted {
		t.Fatalf("character soft-deleted %v err %v", deleted, err)
	}
	if authorized.RedirectURI != redirect || authorized.Code == "" {
		t.Fatalf("authorized %+v", authorized)
	}
	if _, err := s.Exchange(ctx, CodeExchange{
		Code: authorized.Code, Verifier: pkceVerifier, RedirectURI: redirect,
	}); err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if _, err := s.sessionFor(int(characterID), liveSID(t, db, characterID)).Character(ctx); err != nil {
		t.Fatalf("the new session does not answer: %v", err)
	}
	var live string
	if err := db.Pool().QueryRow(ctx, liveRefreshTokenSQL, characterID).Scan(&live); err != nil || live != newRT {
		t.Fatalf("the new session holds %q err %v", live, err)
	}
}
