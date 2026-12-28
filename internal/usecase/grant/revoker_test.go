package grant

import (
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	pilot   = int64(90000001)
	refresh = "eve-refresh-of-the-pilot"
)

var (
	errCCPRefused = errors.New("CCP refused: status 400")
	errStoreDown  = errors.New("store is down")
)

type parts struct {
	sso      *mocks.MockSSOClient
	sessions *mocks.MockSessionRepository
	codes    *mocks.MockAuthcodeRepository
	logged   *mocks.RecordedLogger
	revoker  *Revoker
}

func open(t *testing.T) parts {
	t.Helper()
	ctrl := gomock.NewController(t)
	logged := mocks.RecordingLogger(ctrl)
	p := parts{
		sso:      mocks.NewMockSSOClient(ctrl),
		sessions: mocks.NewMockSessionRepository(ctrl),
		codes:    mocks.NewMockAuthcodeRepository(ctrl),
		logged:   logged,
	}
	revoker, err := NewRevoker(Options{SSO: p.sso, Sessions: p.sessions, Codes: p.codes, Logger: logged.Logger})
	if err != nil {
		t.Fatal(err)
	}
	p.revoker = revoker

	return p
}

func TestARevokeIsSentOnlyForACharacterNeitherSignedInNorSigningIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		signedIn  bool
		signingIn bool
		sent      int
	}{
		{name: "no session and no parked sign-in", signedIn: false, signingIn: false, sent: 1},
		{name: "a live session", signedIn: true, signingIn: false, sent: 0},
		{name: "a parked sign-in", signedIn: false, signingIn: true, sent: 0},
		{name: "both", signedIn: true, signingIn: true, sent: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := open(t)
			p.sessions.EXPECT().HasLive(gomock.Any(), pilot).Return(tc.signedIn, nil).AnyTimes()
			p.codes.EXPECT().HasUnexpired(gomock.Any(), pilot).Return(tc.signingIn, nil).AnyTimes()
			p.sso.EXPECT().ForgetAccess(refresh)
			p.sso.EXPECT().Revoke(gomock.Any(), refresh).Return(nil).Times(tc.sent)
			p.revoker.Revoke(t.Context(), []Cleared{{CharacterID: pilot, RefreshToken: refresh}})
			if lines := p.logged.Errors(); len(lines) != 0 {
				t.Fatalf("logged %q", lines)
			}
		})
	}
}

func TestEveryClearedTokenOfAFreeCharacterGetsItsOwnRequest(t *testing.T) {
	t.Parallel()
	p := open(t)
	p.sessions.EXPECT().HasLive(gomock.Any(), pilot).Return(false, nil).Times(2)
	p.codes.EXPECT().HasUnexpired(gomock.Any(), pilot).Return(false, nil).Times(2)
	for _, tok := range []string{"first", "second"} {
		p.sso.EXPECT().ForgetAccess(tok)
		p.sso.EXPECT().Revoke(gomock.Any(), tok).Return(nil)
	}
	p.revoker.Revoke(t.Context(), []Cleared{
		{CharacterID: pilot, RefreshToken: "first"},
		{CharacterID: pilot, RefreshToken: "second"},
	})
}

func TestARevokeCCPRefusesIsLoggedOnceWithoutTheToken(t *testing.T) {
	t.Parallel()
	p := open(t)
	p.sessions.EXPECT().HasLive(gomock.Any(), pilot).Return(false, nil)
	p.codes.EXPECT().HasUnexpired(gomock.Any(), pilot).Return(false, nil)
	p.sso.EXPECT().ForgetAccess(refresh)
	p.sso.EXPECT().Revoke(gomock.Any(), refresh).Return(errCCPRefused)
	p.revoker.Revoke(t.Context(), []Cleared{{CharacterID: pilot, RefreshToken: refresh}})
	lines := p.logged.Errors()
	if len(lines) != 1 {
		t.Fatalf("logged %q", lines)
	}
	if !strings.Contains(lines[0], errCCPRefused.Error()) || strings.Contains(lines[0], refresh) {
		t.Fatalf("logged %q", lines[0])
	}
}

func TestNothingIsSentWhenTheStoreCannotSayWhoIsSignedIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		liveErr    error
		parkedErr  error
		askedCodes int
	}{
		{name: "sessions", liveErr: errStoreDown, parkedErr: nil, askedCodes: 0},
		{name: "auth codes", liveErr: nil, parkedErr: errStoreDown, askedCodes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := open(t)
			p.sessions.EXPECT().HasLive(gomock.Any(), pilot).Return(false, tc.liveErr)
			p.codes.EXPECT().HasUnexpired(gomock.Any(), pilot).Return(false, tc.parkedErr).Times(tc.askedCodes)
			p.sso.EXPECT().ForgetAccess(refresh)
			p.revoker.Revoke(t.Context(), []Cleared{{CharacterID: pilot, RefreshToken: refresh}})
			lines := p.logged.Errors()
			if len(lines) != 1 || strings.Contains(lines[0], refresh) {
				t.Fatalf("logged %q", lines)
			}
		})
	}
}

func TestForgetSendsNothingToCCP(t *testing.T) {
	t.Parallel()
	p := open(t)
	p.sso.EXPECT().ForgetAccess(refresh)
	p.revoker.Forget([]Cleared{{CharacterID: pilot, RefreshToken: refresh}})
}

func TestARevokerNeedsEveryDependency(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	whole := Options{
		SSO:      mocks.NewMockSSOClient(ctrl),
		Sessions: mocks.NewMockSessionRepository(ctrl),
		Codes:    mocks.NewMockAuthcodeRepository(ctrl),
		Logger:   mocks.QuietLogger(ctrl),
	}
	for _, tc := range []struct {
		name string
		drop func(*Options)
		want error
	}{
		{name: "sso", drop: func(o *Options) { o.SSO = nil }, want: errSSORequired},
		{name: "sessions", drop: func(o *Options) { o.Sessions = nil }, want: errSessionsRequired},
		{name: "codes", drop: func(o *Options) { o.Codes = nil }, want: errCodesRequired},
		{name: "logger", drop: func(o *Options) { o.Logger = nil }, want: errLoggerRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := whole
			tc.drop(&opts)
			if _, err := NewRevoker(opts); !errors.Is(err, tc.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
