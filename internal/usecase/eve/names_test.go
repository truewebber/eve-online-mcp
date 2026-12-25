package eve

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

// The fixture character has one sell order: Tritanium, standing in a player structure.
// The item is named through /universe/names, the structure through /universe/structures.
// A rename cannot be recorded from ESI, so esitest.Game plays it.
const (
	citadelName    = esitest.FixtureStructureName
	citadelRenamed = "Jita - Under New Management"
	itemRenamed    = "Tritanium Ingot"
	withinADay     = 23 * time.Hour
	afterADay      = 24*time.Hour + time.Minute
	structurePath  = "/universe/structures/1030000000001"
	namesPath      = "/universe/names"
)

type shownOrder struct {
	item, location string
}

type orderDesk struct {
	game    *esitest.Game
	session *session.Session
}

func openOrderDesk(t *testing.T) orderDesk {
	t.Helper()
	game := &esitest.Game{Inner: fixtureTransport(t)}

	return orderDesk{game: game, session: sessionOver(t, game)}
}

func (d orderDesk) show(t *testing.T) shownOrder {
	t.Helper()
	got, err := eveMarketOrders(t.Context(), d.session, marketOrdersIn{})
	if err != nil {
		t.Fatal(err)
	}
	orders := j.Maps(asMap(t, got)[fOrders])
	if len(orders) != 1 {
		t.Fatalf("orders %+v", got)
	}

	return shownOrder{item: j.Str(orders[0][fItem]), location: j.Str(orders[0][fLocation])}
}

func TestRenamedStructureAndItemShowWithinADay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		desk := openOrderDesk(t)
		if got := desk.show(t); got != (shownOrder{item: itemTritanium, location: citadelName}) {
			t.Fatalf("before the rename: %+v", got)
		}
		desk.game.Rename(esitest.FixtureStructureID, citadelRenamed)
		desk.game.Rename(esitest.TritaniumType, itemRenamed)
		time.Sleep(afterADay)
		if got := desk.show(t); got != (shownOrder{item: itemRenamed, location: citadelRenamed}) {
			t.Fatalf("a day after the rename: %+v", got)
		}
	})
}

func TestNamesAreNotAskedAgainWithinADay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		desk := openOrderDesk(t)
		desk.show(t)
		desk.game.Rename(esitest.FixtureStructureID, citadelRenamed)
		time.Sleep(withinADay)
		if got := desk.show(t); got != (shownOrder{item: itemTritanium, location: citadelName}) {
			t.Fatalf("23 hours on: %+v", got)
		}
		if desk.game.Asked(structurePath) != 1 || desk.game.Asked(namesPath) != 1 {
			t.Fatalf("ESI asked for names again: structure %d, names %d", desk.game.Asked(structurePath), desk.game.Asked(namesPath))
		}
	})
}

func TestESIDownShowsTheLastKnownNamesAndTriesAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		desk := openOrderDesk(t)
		desk.show(t)
		desk.game.Rename(esitest.FixtureStructureID, citadelRenamed)
		desk.game.Rename(esitest.TritaniumType, itemRenamed)
		time.Sleep(afterADay)
		desk.game.SetDown(true)
		if got := desk.show(t); got != (shownOrder{item: itemTritanium, location: citadelName}) {
			t.Fatalf("ESI down: %+v", got)
		}
		asked := desk.game.Asked(structurePath)
		desk.show(t)
		if desk.game.Asked(structurePath) == asked {
			t.Fatal("the second call did not try the structure again")
		}
		desk.game.SetDown(false)
		if got := desk.show(t); got != (shownOrder{item: itemRenamed, location: citadelRenamed}) {
			t.Fatalf("ESI back: %+v", got)
		}
	})
}

func TestStructureThatShutTheCharacterOutKeepsItsName(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		desk := openOrderDesk(t)
		desk.show(t)
		time.Sleep(afterADay)
		desk.game.ShutOut(esitest.FixtureStructureID)
		if got := desk.show(t); got.location != citadelName {
			t.Fatalf("shut out: %+v", got)
		}
		asked := desk.game.Asked(structurePath)
		desk.show(t)
		if desk.game.Asked(structurePath) == asked {
			t.Fatal("the second call did not try the structure again")
		}
	})
}

func TestStructureNeverSeenIsUnknown(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		desk := openOrderDesk(t)
		desk.game.ShutOut(esitest.FixtureStructureID)
		if got := desk.show(t); !strings.HasPrefix(got.location, "Unknown #") {
			t.Fatalf("%+v", got)
		}
	})
}
