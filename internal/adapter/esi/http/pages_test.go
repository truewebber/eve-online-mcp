package http

import (
	nhttp "net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	sinceFirstPage = 10 * time.Minute
	assetsOnPages  = 6
	assetPages     = 2
	pagesAllowed   = 10
)

func TestAPagedReadIsAsOldAsItsOldestPageAndCachedOnlyWhenEveryPageIs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		recorded, err := esitest.Load()
		if err != nil {
			t.Fatal(err)
		}
		c := mustClient(t, testOptions(esi.DefaultBaseURL), &nhttp.Client{Transport: &esitest.Game{Inner: recorded}})
		assets := esi.Path("characters", esi.ID(esitest.FixtureCharacterID), "assets")
		if _, err := c.Get(t.Context(), assets, nil, map[string]any{"page": 1}, nil); err != nil {
			t.Fatal(err)
		}
		time.Sleep(sinceFirstPage)
		for _, read := range []struct {
			name   string
			cached bool
		}{{"the second page comes from ESI", false}, {"both pages are in the cache", true}} {
			got, err := c.GetAllPages(t.Context(), assets, nil, nil, pagesAllowed)
			if err != nil {
				t.Fatal(err)
			}
			if got.FromCache != read.cached || got.AgeSeconds != sinceFirstPage.Seconds() {
				t.Fatalf("%s: from cache %v, %v seconds old", read.name, got.FromCache, got.AgeSeconds)
			}
			if len(j.Slice(got.Data)) != assetsOnPages || got.PageCount() != assetPages || got.Truncated {
				t.Fatalf("%s: %d rows of %d pages, truncated %v", read.name, len(j.Slice(got.Data)), got.PageCount(), got.Truncated)
			}
		}
	})
}
