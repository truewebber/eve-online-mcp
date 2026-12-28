package eve

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/j"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	oldFriendID  = 11
	newFriendID  = 22
	oldFriend    = "Old Friend"
	newFriend    = "New Friend"
	bountyPrizes = "bounty_prizes"
	thera        = "Thera"
	jita         = "Jita"
	ccpDetail    = "ccp-detail"
)

// script is the tools of a signed-in character with every dependency a mock the test scripts.
type script struct {
	tools     *Tools
	esi       *mocks.MockESIClient
	resolver  *mocks.MockESIResolver
	confirms  *mocks.MockConfirmRepository
	mutations *mocks.MockMutationRepository
}

func scriptedTools(t *testing.T) (script, context.Context) {
	t.Helper()
	ctrl := gomock.NewController(t)
	scripted := script{
		esi: mocks.NewMockESIClient(ctrl), resolver: mocks.NewMockESIResolver(ctrl),
		confirms: mocks.NewMockConfirmRepository(ctrl), mutations: mocks.NewMockMutationRepository(ctrl),
	}
	writing := writingSession(t, scripted.esi, false)
	scripted.resolver.EXPECT().ForUser(gomock.Any()).Return(scripted.resolver).AnyTimes()
	tools, err := New(Options{
		ESI: scripted.esi, Resolver: scripted.resolver, Logger: mocks.QuietLogger(ctrl),
		Confirms: scripted.confirms, Mutations: scripted.mutations,
	})
	if err != nil {
		t.Fatal(err)
	}
	scripted.tools = tools

	return scripted, writing.signedIn(t)
}

func checkRefused(t *testing.T, err error, kind Kind, reason Reason) {
	t.Helper()
	failure, ok := errors.AsType[ToolError](err)
	if !ok || failure.Kind != kind || failure.Reason != reason {
		t.Fatalf("want kind %d reason %d, got %+v (%v)", kind, reason, failure, err)
	}
}

func pilotPath(parts ...any) esi.Route {
	return esiPath(append([]any{"characters", esiID(esitest.FixtureCharacterID)}, parts...)...)
}

func TestAMailToMoreNamesThanTheCapIsRefusedBeforeAnyNameIsLookedUp(t *testing.T) {
	t.Parallel()
	names := make([]string, 0, 21)
	for i := range 21 {
		names = append(names, fmt.Sprintf("Pilot %d", i))
	}
	t.Run("twenty-one names", func(t *testing.T) {
		t.Parallel()
		scripted, ctx := scriptedTools(t)
		_, err := scripted.tools.MailSend(ctx, MailSendIn{To: names, Subject: "hi", Body: "hi"})
		checkRefused(t, err, KindError, ReasonValidation)
		invalid, _ := errors.AsType[ValidationError](err)
		if invalid.Field != "to" || invalid.Invariant != "must have at most 20 names" {
			t.Fatalf("%+v", invalid)
		}
	})
	t.Run("twenty names pass the cap and are looked up", func(t *testing.T) {
		t.Parallel()
		scripted, ctx := scriptedTools(t)
		scripted.resolver.EXPECT().ResolveNames(gomock.Any(), names[:20], gomock.Any(), gomock.Any()).Return(nil, nil)
		_, err := scripted.tools.MailSend(ctx, MailSendIn{To: names[:20], Subject: "hi", Body: "hi"})
		checkRefused(t, err, KindError, ReasonUnresolved)
	})
}

func TestDeletingAFittingTheCharacterDoesNotHaveNamesTheIDAndAsksNoConfirmation(t *testing.T) {
	t.Parallel()
	scripted, ctx := scriptedTools(t)
	scripted.esi.EXPECT().Get(gomock.Any(), pilotPath(fFittings), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(esi.Result{Data: []any{map[string]any{fFittingID: 7, fName: "Solo Rifter"}}}, nil)
	_, err := scripted.tools.FittingDelete(ctx, FittingDeleteIn{FittingID: 9})
	checkRefused(t, err, KindError, ReasonNoFitting)
	if missing, _ := errors.AsType[FittingNotFoundError](err); missing.FittingID != 9 {
		t.Fatalf("%+v", missing)
	}
}

// One name is a contact already and one is new: ESI is asked to update the first, then to add the second.
func TestAContactWriteThatStopsHalfwaySaysWhatWasDone(t *testing.T) {
	t.Parallel()
	badGateway := esi.Error{Msg: ccpDetail, Status: 502}
	for name, tc := range map[string]struct {
		updateErr, addErr error
		writes            int
		reason            Reason
		partial           *PartialWriteError
	}{
		"the update is done and the add fails": {
			addErr: badGateway, writes: 2, reason: ReasonPartialWrite,
			partial: &PartialWriteError{Status: 502, Standing: 5, Updated: 1, Added: 0},
		},
		"the update fails and nothing was done": {updateErr: badGateway, writes: 1, reason: ReasonESI},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			scripted, ctx := scriptedTools(t)
			in := confirmedContactsSet(ctx, t, scripted)
			scripted.esi.EXPECT().Put(gomock.Any(), pilotPath(fContacts), gomock.Any(), gomock.Any(), []int{oldFriendID}).Return(nil, tc.updateErr)
			if tc.updateErr == nil {
				scripted.esi.EXPECT().Post(gomock.Any(), pilotPath(fContacts), gomock.Any(), gomock.Any(), []int{newFriendID}).Return(nil, tc.addErr)
			}
			expectContactAuditRows(t, scripted, tc.writes)
			_, err := scripted.tools.ContactsSet(ctx, in)
			checkRefused(t, err, KindESI, tc.reason)
			partial, isPartial := errors.AsType[PartialWriteError](err)
			if isPartial != (tc.partial != nil) {
				t.Fatalf("partial %v: %v", isPartial, err)
			}
			if tc.partial != nil && (partial.Status != tc.partial.Status || partial.Standing != tc.partial.Standing ||
				partial.Updated != tc.partial.Updated || partial.Added != tc.partial.Added) {
				t.Fatalf("%+v", partial)
			}
		})
	}
}

func expectContactAuditRows(t *testing.T, scripted script, rows int) {
	t.Helper()
	scripted.mutations.EXPECT().Append(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, row mutation.Mutation) error {
		if row.CharacterID != esitest.FixtureCharacterID || row.SessionID != fixtureSessionID || row.Tool != write.ToolContactsSet {
			t.Errorf("the audit row is not this session's: %+v", row)
		}

		return nil
	}).Times(rows)
}

// confirmedContactsSet previews a standing of 5 for an old and a new contact and returns the call that confirms it.
func confirmedContactsSet(ctx context.Context, t *testing.T, scripted script) ContactsSetIn {
	t.Helper()
	scripted.resolver.EXPECT().ResolveNames(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(map[string]esi.NameResolution{
		"old friend": {Query: oldFriend, Chosen: &esi.NameMatch{ID: oldFriendID, Name: oldFriend, Category: fCharacters}},
		"new friend": {Query: newFriend, Chosen: &esi.NameMatch{ID: newFriendID, Name: newFriend, Category: fCharacters}},
	}, nil).Times(2)
	scripted.esi.EXPECT().GetAllPages(gomock.Any(), pilotPath(fContacts), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(esi.Result{Data: []any{map[string]any{"contact_id": oldFriendID}}}, nil).Times(2)
	var stored confirm.Confirm
	scripted.confirms.EXPECT().Put(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, c confirm.Confirm) error {
		stored = c

		return nil
	})
	in := ContactsSetIn{Names: []string{oldFriend, newFriend}, Standing: 5}
	preview, err := scripted.tools.ContactsSet(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	in.ConfirmToken = j.Str(asMap(t, preview)["confirm_token"])
	if in.ConfirmToken == "" || stored.Value != in.ConfirmToken || stored.SessionID != fixtureSessionID {
		t.Fatalf("the token %q is not stored for this session: %+v", in.ConfirmToken, stored)
	}
	scripted.confirms.EXPECT().Get(gomock.Any(), in.ConfirmToken).DoAndReturn(func(context.Context, string) (*confirm.Confirm, error) {
		return &stored, nil
	})
	scripted.confirms.EXPECT().Delete(gomock.Any(), in.ConfirmToken).Return(nil)

	return in
}

func TestAJournalWithNoEntryOfTheAskedCodeIsEmptyAndListsTheCodesThereAre(t *testing.T) {
	t.Parallel()
	entries := []any{
		map[string]any{fRefType: "market_escrow", "amount": -50.0, fDate: "2026-12-02T10:00:00Z"},
		map[string]any{fRefType: bountyPrizes, "amount": 1000.0, fDate: "2026-12-01T10:00:00Z"},
	}
	for asked, want := range map[string]struct {
		rows    int
		present []string
	}{
		"player_donation": {rows: 0, present: []string{bountyPrizes, "market_escrow"}},
		bountyPrizes:      {rows: 1},
	} {
		t.Run(asked, func(t *testing.T) {
			t.Parallel()
			scripted, ctx := scriptedTools(t)
			scripted.esi.EXPECT().GetAllPages(gomock.Any(), pilotPath("wallet", "journal"), gomock.Any(), gomock.Any(), gomock.Any()).
				Return(esi.Result{Data: entries}, nil)
			got, err := scripted.tools.WalletHistory(ctx, WalletHistoryIn{RefType: asked})
			if err != nil {
				t.Fatal(err)
			}
			out := asMap(t, got)
			journal, isList := out[fJournal].([]any)
			if !isList || len(journal) != want.rows {
				t.Fatalf("journal %+v", out[fJournal])
			}
			if _, said := out["error"]; said {
				t.Fatalf("an empty journal is not an error: %+v", out)
			}
			var present []string
			for _, code := range j.Slice(out["ref_types_present"]) {
				present = append(present, j.Str(code))
			}
			if !slices.Equal(present, want.present) {
				t.Fatalf("codes present %v want %v", present, want.present)
			}
		})
	}
}

func routeSystems(scripted *mocks.MockESIResolver) {
	scripted.EXPECT().IDsFromNames(gomock.Any(), []string{thera, jita}).Return(map[string]any{
		fSystems: []any{
			map[string]any{"id": esitest.TheraSystem, fName: thera},
			map[string]any{"id": esitest.JitaSystem, fName: jita},
		},
	}, nil)
}

func TestARouteOutOfWormholeSpaceIsNoRouteOnWhatESIRecordedlyAnswers(t *testing.T) {
	t.Parallel()
	recorded, err := esitest.Load()
	if err != nil {
		t.Fatal(err)
	}
	client := clientOver(t, recorded)
	ctrl := gomock.NewController(t)
	resolver := mocks.NewMockESIResolver(ctrl)
	resolver.EXPECT().ForUser(gomock.Any()).Return(resolver)
	routeSystems(resolver)
	tools, err := New(Options{
		ESI: client, Resolver: resolver, Logger: mocks.QuietLogger(ctrl),
		Confirms: mocks.NewMockConfirmRepository(ctrl), Mutations: mocks.NewMockMutationRepository(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = tools.UniverseRoute(writingSession(t, client, true).signedIn(t), UniverseRouteIn{Origin: thera, Destination: jita})
	checkRefused(t, err, KindError, ReasonNoRoute)
	if !errors.Is(err, ErrNoRoute) {
		t.Fatalf("%v", err)
	}
}

func TestOnlyAMissingRouteIsNoRoute(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer any
		err    error
		kind   Kind
		reason Reason
	}{
		"ESI answers 404":            {err: esi.Error{Msg: ccpDetail, Status: 404}, kind: KindError, reason: ReasonNoRoute},
		"ESI answers an empty route": {answer: map[string]any{"route": []any{}}, kind: KindError, reason: ReasonNoRoute},
		"ESI is down":                {err: esi.Error{Msg: ccpDetail, Status: 502}, kind: KindESI, reason: ReasonESI},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			scripted, ctx := scriptedTools(t)
			routeSystems(scripted.resolver)
			scripted.esi.EXPECT().Post(gomock.Any(), esiPath("route", esiID(esitest.TheraSystem), esiID(esitest.JitaSystem)), gomock.Any(), gomock.Any(), gomock.Any()).
				Return(tc.answer, tc.err)
			_, err := scripted.tools.UniverseRoute(ctx, UniverseRouteIn{Origin: thera, Destination: jita})
			checkRefused(t, err, tc.kind, tc.reason)
		})
	}
}
