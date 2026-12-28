package eve

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	nobody     = "Nobody Home"
	rifter     = "Rifter"
	twoCarryIt = "Jita Trader"
)

// namedTools are the tools of a signed-in character over a resolver that knows the given names.
// The confirm and mutation repositories expect no call: a name that is not found writes nothing.
func namedTools(t *testing.T, known map[string]esi.NameResolution) (*Tools, context.Context) {
	t.Helper()
	ctrl := gomock.NewController(t)
	esiClient := mocks.NewMockESIClient(ctrl)
	writing := writingSession(t, esiClient, false)
	resolver := mocks.NewMockESIResolver(ctrl)
	resolver.EXPECT().ForUser(gomock.Any()).Return(resolver)
	resolver.EXPECT().ResolveNames(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(known, nil).AnyTimes()
	tools, err := New(Options{
		ESI: esiClient, Resolver: resolver, Logger: mocks.QuietLogger(ctrl),
		Confirms: mocks.NewMockConfirmRepository(ctrl), Mutations: mocks.NewMockMutationRepository(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}

	return tools, writing.signedIn(t)
}

func TestAWriteGivenANameNobodyCarriesNamesItAndWritesNothing(t *testing.T) {
	t.Parallel()
	shipOnly := map[string]esi.NameResolution{"rifter": {Query: rifter, Chosen: &esi.NameMatch{ID: 587, Name: rifter}}}
	for name, tc := range map[string]struct {
		known map[string]esi.NameResolution
		call  func(*Tools, context.Context) (any, error)
		names []string
	}{
		"contacts set": {call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.ContactsSet(ctx, ContactsSetIn{Names: []string{nobody}, Standing: 5})
		}, names: []string{nobody}},
		"contacts delete": {call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.ContactsDelete(ctx, ContactsDeleteIn{Names: []string{nobody}})
		}, names: []string{nobody}},
		"mail send": {call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.MailSend(ctx, MailSendIn{To: []string{nobody}, Subject: "hi", Body: "hi"})
		}, names: []string{nobody}},
		"mail compose": {call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.MailCompose(ctx, MailComposeIn{To: []string{nobody}, Subject: "hi", Body: "hi"})
		}, names: []string{nobody}},
		"fitting with an unknown ship": {call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.FittingSave(ctx, FittingSaveIn{Name: "fit", Ship: nobody})
		}, names: []string{nobody}},
		"fitting with an unknown module": {known: shipOnly, call: func(tools *Tools, ctx context.Context) (any, error) {
			return tools.FittingSave(ctx, FittingSaveIn{Name: "fit", Ship: rifter, Modules: []fittingModule{{Name: nobody}}})
		}, names: []string{nobody}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tools, ctx := namedTools(t, tc.known)
			out, err := tc.call(tools, ctx)
			failure, classified := errors.AsType[ToolError](err)
			unresolved, named := errors.AsType[UnresolvedError](err)
			if out != nil || !classified || failure.Kind != KindError || failure.Reason != ReasonUnresolved {
				t.Fatalf("out %v failure %+v err %v", out, failure, err)
			}
			if !named || !slices.Equal(unresolved.Names, tc.names) {
				t.Fatalf("names %v, want %v", unresolved.Names, tc.names)
			}
		})
	}
}

func TestAWriteGivenANameTwoCarrySaysWhoAndWritesNothing(t *testing.T) {
	t.Parallel()
	known := map[string]esi.NameResolution{"jita trader": {
		Query:        twoCarryIt,
		Chosen:       &esi.NameMatch{ID: 11, Name: twoCarryIt, Category: fCharacters, Kind: "character"},
		Alternatives: []esi.NameMatch{{ID: 22, Name: twoCarryIt, Category: fCorporations, Kind: "corporation"}},
	}}
	const described = `"Jita Trader" is a character (#11) and also a corporation (#22)`
	for name, call := range map[string]func(*Tools, context.Context) (any, error){
		"contacts set": func(tools *Tools, ctx context.Context) (any, error) {
			return tools.ContactsSet(ctx, ContactsSetIn{Names: []string{twoCarryIt}, Standing: 5})
		},
		"mail send": func(tools *Tools, ctx context.Context) (any, error) {
			return tools.MailSend(ctx, MailSendIn{To: []string{twoCarryIt}, Subject: "hi", Body: "hi"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tools, ctx := namedTools(t, known)
			out, err := call(tools, ctx)
			failure, classified := errors.AsType[ToolError](err)
			ambiguous, named := errors.AsType[AmbiguousError](err)
			if out != nil || !classified || failure.Kind != KindError || failure.Reason != ReasonAmbiguous {
				t.Fatalf("out %v failure %+v err %v", out, failure, err)
			}
			if !named || !slices.Equal(ambiguous.Matches, []string{described}) {
				t.Fatalf("matches %v, want %q", ambiguous.Matches, described)
			}
		})
	}
}
