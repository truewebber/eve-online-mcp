package eve

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	pilotCorpName = "Fixture Industries"
	oldRivalID    = 2_112_000_002
	oldRival      = "Old Rival"
	rifterLossID  = 501
	drakeKillID   = 502
)

// pilotPeople are the people of the pilot's story: himself, his corporation and a rival.
func pilotPeople() []person {
	return []person{
		{id: esitest.FixtureCharacterID, name: fixturePilotName, category: fCharacters},
		{id: corpOfPlayers, name: pilotCorpName, category: fCorporations},
		{id: oldRivalID, name: oldRival, category: fCharacters},
	}
}

// CONCORD paid a bounty, which the pilot has read. His corporation accepted his application
// and the Caldari Navy changed his standing; he has opened neither. ESI leaves is_read out of an unread one.
func pilotNotifications() json.RawMessage {
	return fmt.Appendf(nil, `[
		{"notification_id": 1, "is_read": true, "sender_id": 1000125, "sender_type": "corporation", "text": "amount: 1250000.0\ncharID: 2112000001\n", "timestamp": "2026-08-17T10:00:00Z", "type": "BountyClaimMsg"},
		{"notification_id": 3, "sender_id": 98000001, "sender_type": "corporation", "text": "applicationText: ''\n", "timestamp": "2026-08-18T09:30:00Z", "type": "CharAppAcceptMsg"},
		{"notification_id": 2, "sender_id": 1000035, "sender_type": "corporation", "text": %q, "timestamp": "2026-08-16T07:00:00Z", "type": "NPCStandingsGained"}
	]`, strings.Repeat("standing ", 40))
}

func TestNotificationsComeNewestFirstWithTheirSendersNamedAndTheUnreadCounted(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{
		told: map[string]any{pilotGets("notifications"): pilotNotifications()}, people: pilotPeople(),
	}).signIn(t)
	got, err := tools.SocialNotifications(ctx, SocialNotificationsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "unread": 2,
		"notifications": [
			{"type": "CharAppAcceptMsg", "from": "Fixture Industries", "timestamp": "2026-08-18T09:30:00Z", "read": false},
			{"type": "BountyClaimMsg", "from": "CONCORD", "timestamp": "2026-08-17T10:00:00Z", "read": true},
			{"type": "NPCStandingsGained", "from": "Caldari Navy", "timestamp": "2026-08-16T07:00:00Z", "read": false}
		],
		"returned": 3, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestANotificationInDetailCarriesItsTextOnOneLineCutAt300Characters(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{
		told: map[string]any{pilotGets("notifications"): pilotNotifications()}, people: pilotPeople(),
	}).signIn(t)
	got, err := tools.SocialNotifications(ctx, SocialNotificationsIn{ResponseFormat: formatDetailed})
	answer := answered(t, got, err)
	want := []any{"applicationText: '' ", "amount: 1250000.0 charID: 2112000001 ", strings.Repeat("standing ", 40)[:300]}
	if shown := column(answer, "notifications", "detail"); !sameList(shown, want) {
		t.Fatalf("detail %q, want %q", shown, want)
	}
	got, err = tools.SocialNotifications(ctx, SocialNotificationsIn{Limit: 1})
	answer = answered(t, got, err)
	if answer[fUnread] != 2.0 || answer["total_available"] != 3.0 || len(column(answer, "notifications", fType)) != 1 {
		t.Fatalf("the unread count is of every notification, not of the rows shown: %+v", answer)
	}
}

func sameList(got, want []any) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}

// A brawling Rifter with two guns, an afterburner, a damage control and ammunition money in the hold,
// and a Drake hull saved with one module.
func pilotFittings() json.RawMessage {
	return json.RawMessage(`[
		{"fitting_id": 7, "name": "Solo Rifter", "description": "Brawl under the guns.", "items": [{"type_id": 486, "flag": "HiSlot0", "quantity": 1}, {"type_id": 486, "flag": "HiSlot1", "quantity": 1}, {"type_id": 439, "flag": "MedSlot0", "quantity": 1}, {"type_id": 2046, "flag": "LoSlot0", "quantity": 1}, {"type_id": 34, "flag": "Cargo", "quantity": 500}], "ship_type_id": 587},
		{"fitting_id": 8, "name": "Bare Drake", "description": "", "items": [{"type_id": 2046, "flag": "LoSlot0", "quantity": 1}], "ship_type_id": 24698}
	]`)
}

func TestSavedFittingsNameTheShipAndCountTheModules(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets(fFittings): pilotFittings()}}).signIn(t)
	got, err := tools.FittingList(ctx, FittingListIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot",
		"fittings": [
			{"fitting_id": 7, "name": "Solo Rifter", "ship": "Rifter", "module_count": 5},
			{"fitting_id": 8, "name": "Bare Drake", "ship": "Drake", "module_count": 1}
		],
		"returned": 2, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestAFittingInDetailListsEachModuleWithItsSlot(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets(fFittings): pilotFittings()}}).signIn(t)
	got, err := tools.FittingList(ctx, FittingListIn{ResponseFormat: formatDetailed})
	answer := answered(t, got, err)
	wantJSON(t, map[string]any{fFittings: answer[fFittings]}, `{"fittings": [
		{"fitting_id": 7, "name": "Solo Rifter", "ship": "Rifter", "module_count": 5, "description": "Brawl under the guns.",
			"modules": ["200mm AutoCannon I x1 [HiSlot0]", "200mm AutoCannon I x1 [HiSlot1]", "1MN Afterburner I x1 [MedSlot0]",
				"Damage Control I x1 [LoSlot0]", "Tritanium x500 [Cargo]"]},
		{"fitting_id": 8, "name": "Bare Drake", "ship": "Drake", "module_count": 1, "modules": ["Damage Control I x1 [LoSlot0]"]}
	]}`)
}

// The pilot lost a Rifter in Perimeter to two attackers, and the next morning killed the rival's Drake in Jita.
// Hulls are priced at the recorded averages: Rifter 313,559.15, Drake 51,066,629.14.
func pilotKills() map[string]any {
	return map[string]any{
		pilotGets("killmails", "recent"): json.RawMessage(`[
			{"killmail_id": 501, "killmail_hash": "aa11"},
			{"killmail_id": 502, "killmail_hash": "bb22"}
		]`),
		"GET /killmails/501/aa11": json.RawMessage(`{
			"killmail_id": 501,
			"attackers": [
				{"character_id": 2112000002, "final_blow": true},
				{"corporation_id": 1000035}
			],
			"killmail_time": "2026-08-17T20:00:00Z",
			"solar_system_id": 30000144,
			"victim": {"character_id": 2112000001, "corporation_id": 98000001, "ship_type_id": 587}
		}`),
		"GET /killmails/502/bb22": json.RawMessage(`{
			"killmail_id": 502,
			"attackers": [
				{"character_id": 2112000001, "final_blow": true}
			],
			"killmail_time": "2026-08-18T08:00:00Z",
			"solar_system_id": 30000142,
			"victim": {"character_id": 2112000002, "corporation_id": 1000035, "ship_type_id": 24698}
		}`),
	}
}

func TestKillmailsTellKillsFromLossesNewestFirst(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: pilotKills(), people: pilotPeople()}).signIn(t)
	got, err := tools.SocialKillmails(ctx, SocialKillmailsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "kills": 1, "losses": 1,
		"hull_value_caveat": "Hull only — fitted modules and cargo are not included.",
		"killmails": [
			{"role": "kill", "time": "2026-08-18T08:00:00Z", "system": "Jita", "victim": "Old Rival", "ship_lost": "Drake"},
			{"role": "loss", "time": "2026-08-17T20:00:00Z", "system": "Perimeter", "victim": "Fixture Pilot", "ship_lost": "Rifter"}
		],
		"page": 1, "total_pages": 1, "returned": 2, "truncated": false
	}`)
}

func TestAKillmailInDetailPricesTheHullCountsTheAttackersAndLinksZkillboard(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: pilotKills(), people: pilotPeople()}).signIn(t)
	got, err := tools.SocialKillmails(ctx, SocialKillmailsIn{ResponseFormat: formatDetailed})
	answer := answered(t, got, err)
	wantJSON(t, map[string]any{fKillmails: answer[fKillmails]}, `{"killmails": [
		{"role": "kill", "time": "2026-08-18T08:00:00Z", "system": "Jita", "victim": "Old Rival", "ship_lost": "Drake",
			"hull_value": "51.07m", "attackers": 1, "zkill": "https://zkillboard.com/kill/502"},
		{"role": "loss", "time": "2026-08-17T20:00:00Z", "system": "Perimeter", "victim": "Fixture Pilot", "ship_lost": "Rifter",
			"hull_value": "313.56k", "attackers": 2, "zkill": "https://zkillboard.com/kill/501"}
	]}`)
}

// The rival wrote to the pilot, to his corporation and to a mailing list. /universe/names does not know a
// mailing list, and answers 404 to a whole request that holds one.
func fleetMail() *pilotESI {
	return &pilotESI{
		people: pilotPeople(), unknown: []int{145000042},
		told: map[string]any{pilotGets("mail", 7001): json.RawMessage(`{
			"from": 2112000002, "subject": "Fleet on Saturday", "timestamp": "1999-12-31T18:00:00Z",
			"body": "Form up at <b>19:00</b>.", "read": true, "labels": [1],
			"recipients": [
				{"recipient_id": 2112000001, "recipient_type": "character"},
				{"recipient_id": 98000001, "recipient_type": "corporation"},
				{"recipient_id": 145000042, "recipient_type": "mailing_list"}
			]
		}`)},
	}
}

func TestAMailToAMailingListStillNamesItsSenderAndTheOthers(t *testing.T) {
	t.Parallel()
	world := fleetMail()
	tools, ctx := world.signIn(t)
	for range 2 {
		got, err := tools.MailRead(ctx, MailReadIn{MailID: 7001})
		wantJSON(t, answered(t, got, err), `{
			"mail_id": 7001, "from": "Old Rival", "to": ["Fixture Pilot", "Fixture Industries", "Unknown #145000042"],
			"subject": "Fleet on Saturday", "timestamp": "1999-12-31T18:00:00Z", "body": "Form up at 19:00.",
			"data_age": "0s old"
		}`)
	}
	if asked, found := world.names(); asked-found > 3 || found > 2 {
		t.Fatalf("four ids, one of them unknown, are told apart in three refusals and two answers, and not asked "+
			"again: %d requests, %d answered", asked, found)
	}
}

// Every 404 is an error against the character's budget at ESI. A mail to twelve ids ESI does not know is
// still read, and telling them apart stops at ten refusals: the names it did not get to stay unknown.
func TestTellingUnknownIDsApartStopsBeforeTheErrorBudgetIsSpent(t *testing.T) {
	t.Parallel()
	world := &pilotESI{people: pilotPeople(), told: map[string]any{}}
	recipients := make([]map[string]any, 0, 12)
	for id := 145000001; id <= 145000012; id++ {
		world.unknown = append(world.unknown, id)
		recipients = append(recipients, map[string]any{"recipient_id": id, "recipient_type": "mailing_list"})
	}
	world.told[pilotGets("mail", 7002)] = map[string]any{
		fFrom: oldRivalID, fSubject: "To every list", fTimestamp: "1999-12-31T18:00:00Z", fBody: "Hello.", fRecipients: recipients,
	}
	tools, ctx := world.signIn(t)
	got, err := tools.MailRead(ctx, MailReadIn{MailID: 7002})
	if to := j.Slice(answered(t, got, err)["to"]); len(to) != 12 || to[0] != "Unknown #145000001" {
		t.Fatalf("the mail is read, its recipients unnamed: %v", to)
	}
	if asked, found := world.names(); asked-found != 10 {
		t.Fatalf("%d names requests were refused, want the ten a lookup may spend", asked-found)
	}
}
