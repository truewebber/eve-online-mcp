package esitest

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	nhttp "net/http"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	esihttp "github.com/truewebber/eve-online-mcp/internal/adapter/esi/http"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/observe"
)

var update = flag.Bool("update", false, "record fixtures from live ESI") //nolint:gochecknoglobals // golden-file -update flag

func TestFixtures(t *testing.T) { //nolint:paralleltest // -update writes testdata and must not race
	if *update {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		recorder, err := LiveRecorder()
		if err != nil {
			t.Fatal(err)
		}
		if err := recorder.Update(ctx, Catalog()); err != nil {
			t.Fatal(err)
		}
	}
	assertCatalog(t)
	assertStatusRoundTrip(t)
}

func assertCatalog(t *testing.T) {
	t.Helper()
	tr := Recorded(t)
	for _, spec := range Catalog() {
		f, ok := tr.Fixture(fixtureKey(spec))
		if !ok {
			t.Fatalf("missing fixture %s %s", spec.Method, spec.Path)
		}
		if f.Status == 0 {
			t.Fatalf("%s: empty status", f.Key())
		}
		if f.CompatDate != CompatDate {
			t.Fatalf("%s: compat %q", f.Key(), f.CompatDate)
		}
		if len(f.Headers) == 0 {
			t.Fatalf("%s: no headers", f.Key())
		}
		if !json.Valid(f.Body) && len(f.Body) > 0 {
			t.Fatalf("%s: body is not JSON", f.Key())
		}
		if spec.Status == statusErrorLimited {
			if f.Headers["X-Esi-Error-Limit-Remain"] == "" || f.Headers["X-Esi-Error-Limit-Reset"] == "" {
				t.Fatalf("%s: 420 missing error-limit headers", f.Key())
			}
		}
		if spec.Query["page"] != "" && f.Headers["X-Pages"] == "" {
			t.Fatalf("%s: paged fixture missing X-Pages", f.Key())
		}
	}
}

func assertStatusRoundTrip(t *testing.T) {
	t.Helper()
	tr := Recorded(t)
	c, err := esihttp.New(esi.Options{
		BaseURL:    esi.DefaultBaseURL,
		CompatDate: CompatDate,
		UserAgent:  userAgent,
		Observe:    observe.New(),
	}, &nhttp.Client{Transport: tr}, mocks.QuietLogger(gomock.NewController(t)))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Get(t.Context(), esi.Path("/status"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("status body %s: %v", raw, err)
	}
	if _, ok := body["players"]; !ok {
		t.Fatalf("status missing players: %s", raw)
	}
}

// Jita I. No recording names a planet.
const jitaFirstPlanet = 40009077

func TestARequestNothingRecordedAnswersFailsTheTest(t *testing.T) {
	t.Parallel()
	medalsPath := Path("characters", id(FixtureCharacterID), "medals")
	failed := mocks.NewMockTestHelper(gomock.NewController(t))
	failed.EXPECT().Helper().AnyTimes()
	failed.EXPECT().Errorf(gomock.Any(), "GET "+medalsPath)
	failed.EXPECT().Errorf(gomock.Any(), jitaFirstPlanet, namesPath)
	recorded := Recorded(failed)
	for _, asked := range []struct{ method, path, body string }{
		{method: nhttp.MethodGet, path: medalsPath},
		{method: nhttp.MethodPost, path: namesPath, body: fmt.Sprintf("[%d, %d]", TritaniumType, jitaFirstPlanet)},
	} {
		req, err := nhttp.NewRequestWithContext(t.Context(), asked.method, esi.DefaultBaseURL+asked.path, strings.NewReader(asked.body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := recorded.RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, ErrNoFixture) || resp != nil {
			t.Fatalf("%s %s was answered: %v", asked.method, asked.path, err)
		}
	}
}

func TestNamesAreAnsweredForTheIDsAskedAndNoOthers(t *testing.T) {
	t.Parallel()
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodPost, esi.DefaultBaseURL+namesPath,
		strings.NewReader(fmt.Sprintf("[%d, %d]", JitaSystem, TritaniumType)))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Recorded(t).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var named []struct {
		Name string `json:"name"`
		ID   int    `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&named); err != nil {
		t.Fatal(err)
	}
	if len(named) != 2 || named[0].ID != JitaSystem || named[0].Name != "Jita" || named[1].ID != TritaniumType || named[1].Name != "Tritanium" {
		t.Fatalf("%+v", named)
	}
}
