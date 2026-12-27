package eve

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

func TestAFailingESIReadIsAClassifiedFailureAndLeavesTheSessionLive(t *testing.T) {
	t.Parallel()
	client := mocks.NewMockESIClient(gomock.NewController(t))
	client.EXPECT().Get(gomock.Any(), esi.Path("/status"), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(esi.Result{}, esi.Error{Msg: "esi unavailable", Status: 500})
	writing := writingSession(t, client, false)
	_, err := writing.tools.ServerStatus(writing.signedIn(t), NoArgs{})
	failure, ok := errors.AsType[ToolError](err)
	if !ok || failure.Kind != KindESI || failure.Reason != ReasonESI {
		t.Fatalf("failure %+v from %v", failure, err)
	}
	refused, ok := errors.AsType[ESIRefusedError](err)
	if !ok || refused.Status != 500 {
		t.Fatalf("status %+v", refused)
	}
}

func serverUp() esi.Result {
	return esi.Result{Data: map[string]any{"players": 1}}
}

func TestACharacterKeepsItsESIClientBetweenCalls(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	root, own := mocks.NewMockESIClient(ctrl), mocks.NewMockESIClient(ctrl)
	root.EXPECT().ForUser(gomock.Any()).Return(own)
	own.EXPECT().Get(gomock.Any(), esi.Path("/status"), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(serverUp(), nil).Times(2)
	writing := writingSession(t, root, false)
	for range 2 {
		if _, err := writing.tools.ServerStatus(writing.signedIn(t), NoArgs{}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAToolCalledWithoutASessionIsAnAuthFailure(t *testing.T) {
	t.Parallel()
	writing := writingSession(t, mocks.NewMockESIClient(gomock.NewController(t)), false)
	_, err := writing.tools.ServerStatus(t.Context(), NoArgs{})
	failure, ok := errors.AsType[ToolError](err)
	if !ok || failure.Kind != KindAuth || failure.Reason != ReasonAuth {
		t.Fatalf("failure %+v from %v", failure, err)
	}
}

func TestCorporationRefusalsAreClassified(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err    error
		reason Reason
	}{
		{errNPCCorp, ReasonNPCCorp},
		{errMissingCorpRole, ReasonCorpRole},
		{errNoCorporation, ReasonNoCorporation},
	} {
		failure, ok := errors.AsType[ToolError](failed(wrap("tool", tc.err)))
		if !ok || failure.Kind != KindError || failure.Reason != tc.reason {
			t.Fatalf("%v classified %+v", tc.err, failure)
		}
	}
}

func TestACharacterThatSignsInAgainKeepsItsESIClient(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	root, own := mocks.NewMockESIClient(ctrl), mocks.NewMockESIClient(ctrl)
	root.EXPECT().ForUser(gomock.Any()).Return(own)
	own.EXPECT().Get(gomock.Any(), esi.Path("/status"), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(serverUp(), nil).Times(2)
	writing := writingSession(t, root, false)
	if _, err := writing.tools.ServerStatus(writing.signedIn(t), NoArgs{}); err != nil {
		t.Fatal(err)
	}
	const nextSessionID = 2
	writing.session.RebuildGrant(nextSessionID)
	if _, err := writing.tools.ServerStatus(writing.signedIn(t), NoArgs{}); err != nil {
		t.Fatal(err)
	}
	again, err := writing.tools.actorOf(writing.session)
	if err != nil || again.guarded != nextSessionID {
		t.Fatalf("the write guard stayed with the old session: %+v err %v", again, err)
	}
}

func TestReferencePriceIsTheAverageThenTheAdjustedThenNothing(t *testing.T) {
	t.Parallel()
	const both, adjustedOnly, unlisted = 34, 35, 36
	resolver := mocks.NewMockESIResolver(gomock.NewController(t))
	listed := resolver.EXPECT().ReferencePrices(gomock.Any()).Return(map[int]map[string]float64{
		both:         {"average": 10.5, "adjusted": 7},
		adjustedOnly: {"adjusted": 7},
	}, nil).Times(3)
	resolver.EXPECT().ReferencePrices(gomock.Any()).Return(nil, errInner).After(listed)
	a := &actor{Resolver: resolver}
	for _, tc := range []struct {
		typeID int
		want   float64
	}{{both, 10.5}, {adjustedOnly, 7}, {unlisted, 0}, {both, 0}} {
		if got := a.referencePrice(t.Context(), tc.typeID); got != tc.want {
			t.Fatalf("type %d: %v, want %v", tc.typeID, got, tc.want)
		}
	}
}

func TestNewRefusesAMissingDependency(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	full := Options{
		ESI: mocks.NewMockESIClient(ctrl), Resolver: mocks.NewMockESIResolver(ctrl),
		Confirms: mocks.NewMockConfirmRepository(ctrl), Mutations: mocks.NewMockMutationRepository(ctrl),
		Logger: mocks.QuietLogger(ctrl),
	}
	if _, err := New(full); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		strip func(*Options)
		want  error
	}{
		{func(o *Options) { o.ESI = nil }, errESIRequired},
		{func(o *Options) { o.Resolver = nil }, errResolverRequired},
		{func(o *Options) { o.Confirms = nil }, errConfirmsRequired},
		{func(o *Options) { o.Mutations = nil }, errMutationsRequired},
		{func(o *Options) { o.Logger = nil }, errLoggerRequired},
	} {
		opts := full
		tc.strip(&opts)
		if tools, err := New(opts); !errors.Is(err, tc.want) || tools != nil {
			t.Fatalf("want %v: tools %v err %v", tc.want, tools, err)
		}
	}
}
