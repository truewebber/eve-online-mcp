package eve

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	nhttp "net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	idsPath     = "/universe/ids"
	amarrSystem = "Amarr"
)

// pilotESI is ESI as the fixture pilot meets it. The public world is the recordings.
// What ESI tells only him, the people of his story and what ESI answers to his writes
// are stated by the test. A request that none of them holds fails the call.
//
// A story is the JSON ESI would answer with, so it carries EVE's own ids.
// Items: 34 Tritanium, 35 Pyerite, 587 Rifter, 24698 Drake, 486 200mm AutoCannon I, 439 1MN Afterburner I,
// 2046 Damage Control I, 691 Rifter Blueprint, 11562 Shield Boost Amplifier I Blueprint, 27 the office a corporation rents.
// Skills: 3327 Spaceship Command, 3329 Minmatar Frigate, 3300 Gunnery, 3380 Industry.
// Places: station 60003760 Jita 4-4, station 60008494 the Amarr hub, structure 1030000000001 the fixture citadel,
// systems 30000142 Jita and 30000144 Perimeter.
// Corporations: 1000125 CONCORD, 1000035 Caldari Navy, 98000001 Fixture Industries, the pilot's own.
// Characters: 2112000001 the pilot, 2112000002 Old Rival, 2112000003 Shop Foreman.
type pilotESI struct {
	// told is keyed by method and path, "GET /characters/2112000001/orders", and by the query as well
	// where ESI answers by it: "GET /characters/2112000001/industry/jobs?include_completed=true".
	told map[string]any
	// people are the characters and corporations of the story. They do not exist, so no recording names them.
	people []person
	// unknown are ids /universe/names does not know, a mailing list for one. ESI answers 404 to a whole
	// request that holds one of them, and names nothing of that request.
	unknown []int

	mu         sync.Mutex
	wrote      []esiWrite
	namesAsked int
	namesFound int
}

type person struct {
	id   int
	name string
	// category is the list /universe/ids puts them in: characters, corporations or alliances.
	category string
}

type esiWrite struct {
	call  string
	query string
	body  any
}

func pilotGets(parts ...any) string {
	return nhttp.MethodGet + " " + pilotPath(parts...).String()
}

func (p *pilotESI) answer(recorded *esitest.Transport) func(*nhttp.Request) (any, bool) {
	return func(req *nhttp.Request) (any, bool) {
		if req.Method == nhttp.MethodPost && req.URL.Path == namesPath {
			return p.named(req, recorded)
		}
		if req.Method == nhttp.MethodPost && req.URL.Path == idsPath {
			return p.identified(req, recorded)
		}
		call := req.Method + " " + req.URL.Path
		body, stated := p.told[call+"?"+req.URL.RawQuery]
		if !stated {
			body, stated = p.told[call]
		}
		if stated && req.Method != nhttp.MethodGet {
			p.keep(call, req)
		}

		return body, stated
	}
}

func (p *pilotESI) keep(call string, req *nhttp.Request) {
	var sent any
	if req.Body != nil {
		if err := json.NewDecoder(req.Body).Decode(&sent); err != nil && err != io.EOF {
			sent = err.Error()
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wrote = append(p.wrote, esiWrite{call: call, query: req.URL.RawQuery, body: sent})
}

func (p *pilotESI) written() []esiWrite {
	p.mu.Lock()
	defer p.mu.Unlock()

	return slices.Clone(p.wrote)
}

// asked reads what a request asks for and leaves the request as it was.
func asked[T any](req *nhttp.Request) []T {
	raw, err := io.ReadAll(req.Body)
	req.Body = io.NopCloser(bytes.NewReader(raw))
	var list []T
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return nil
	}

	return list
}

// named answers a names request that asks for people of the story: their names, and the recorded
// names of the rest. A request without them, or with an id nothing names, is left to the recordings.
func (p *pilotESI) named(req *nhttp.Request, recorded *esitest.Transport) (any, bool) {
	names, _ := recorded.Fixture(nhttp.MethodPost + " " + namesPath)
	var world []map[string]any
	if json.Unmarshal(names.Body, &world) != nil {
		return nil, false
	}
	ids := asked[int](req)
	if p.countNames(ids) {
		return esitest.Refusal{Status: nhttp.StatusNotFound, Text: "Not found"}, true
	}
	rows := make([]map[string]any, 0, len(ids))
	storied := false
	for _, askedID := range ids {
		if who := slices.IndexFunc(p.people, func(one person) bool { return one.id == askedID }); who >= 0 {
			storied = true
			rows = append(rows, map[string]any{
				"id": askedID, fName: p.people[who].name, "category": esi.CategoryKind(p.people[who].category),
			})

			continue
		}
		at := slices.IndexFunc(world, func(row map[string]any) bool { return j.Int(row["id"]) == askedID })
		if at < 0 {
			return nil, false
		}
		rows = append(rows, world[at])
	}

	return rows, storied
}

// countNames counts a names request and says whether ESI refuses it for an id it does not know.
func (p *pilotESI) countNames(ids []int) bool {
	refused := slices.ContainsFunc(ids, func(id int) bool { return slices.Contains(p.unknown, id) })
	p.mu.Lock()
	defer p.mu.Unlock()
	p.namesAsked++
	if !refused {
		p.namesFound++
	}

	return refused
}

// names is how many names requests reached ESI, and how many of them it answered.
func (p *pilotESI) names() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.namesAsked, p.namesFound
}

// identified answers a lookup by name that asks for people of the story: the recorded answer with them added.
func (p *pilotESI) identified(req *nhttp.Request, recorded *esitest.Transport) (any, bool) {
	ids, _ := recorded.Fixture(nhttp.MethodPost + " " + idsPath)
	world := map[string][]map[string]any{}
	if json.Unmarshal(ids.Body, &world) != nil {
		return nil, false
	}
	storied := false
	for _, name := range asked[string](req) {
		for _, one := range p.people {
			if strings.EqualFold(strings.TrimSpace(name), one.name) {
				storied = true
				world[one.category] = append(world[one.category], map[string]any{"id": one.id, fName: one.name})
			}
		}
	}

	return world, storied
}

// signIn gives the tools of the signed-in fixture pilot over this ESI. Writes are previewed and confirmed
// against a confirm box that the caller reads the audit rows from.
func (p *pilotESI) signIn(t *testing.T) (pilotTools, context.Context) {
	t.Helper()
	recorded := esitest.Recorded(t)
	writing := writingSession(t, clientOver(t, &esitest.Scripted{Inner: recorded, Answer: p.answer(recorded)}), true)
	box := &confirmBox{tokens: map[string]confirm.Confirm{}}
	writing.confirms.EXPECT().Put(gomock.Any(), gomock.Any()).DoAndReturn(box.put).AnyTimes()
	writing.confirms.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(box.get).AnyTimes()
	writing.confirms.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(box.drop).AnyTimes()
	writing.confirms.EXPECT().Count(gomock.Any(), gomock.Any()).DoAndReturn(box.countConfirm).AnyTimes()
	writing.mutations.EXPECT().Append(gomock.Any(), gomock.Any()).DoAndReturn(box.append).AnyTimes()

	return pilotTools{Tools: writing.tools, box: box}, writing.signedIn(t)
}

type pilotTools struct {
	*Tools

	box *confirmBox
}

// answered is a tool's answer as the JSON a client gets.
func answered(t *testing.T, got any, err error) map[string]any {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}

	return asMap(t, got)
}

// column reads one field of every row of an answer's list, in order.
func column(answer map[string]any, list, field string) []any {
	rows := j.Maps(answer[list])
	out := make([]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, row[field])
	}

	return out
}
