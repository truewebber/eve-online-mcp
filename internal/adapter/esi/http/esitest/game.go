package esitest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	nhttp "net/http"
	"strconv"
	"sync"
	"time"
)

const gameCacheTime = time.Hour

// Game is ESI over a game that goes on after the fixtures were written.
// Every answer is dated now, expires an hour later, and is a 304 when unchanged.
type Game struct {
	Inner nhttp.RoundTripper

	mu      sync.Mutex
	renamed map[int]string
	shut    map[int]bool
	down    bool
	asked   map[string]int
}

// Rename gives a structure, or anything /universe/names resolves, a new name.
func (g *Game) Rename(id int, name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.renamed == nil {
		g.renamed = map[int]string{}
	}
	g.renamed[id] = name
}

// ShutOut makes ESI answer 403 for a structure, as when its owner removes the character's access.
func (g *Game) ShutOut(structureID int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.shut == nil {
		g.shut = map[int]bool{}
	}
	g.shut[structureID] = true
}

// SetDown makes ESI answer 503 to everything, as around the daily downtime.
func (g *Game) SetDown(down bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.down = down
}

// Asked is how many requests reached ESI for a path.
func (g *Game) Asked(path string) int {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.asked[path]
}

func (g *Game) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	path := req.URL.Path
	g.mu.Lock()
	if g.asked == nil {
		g.asked = map[string]int{}
	}
	g.asked[path]++
	down, shut := g.down, g.shut[structureAt(path)]
	g.mu.Unlock()
	if down {
		return gameError(nhttp.StatusServiceUnavailable, "The datasource tranquility is temporarily unavailable"), nil
	}
	if shut {
		return gameError(nhttp.StatusForbidden, "Forbidden"), nil
	}
	resp, err := g.Inner.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("esitest: game: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("esitest: game: %w", err)
	}
	body = g.withRenames(path, body)
	sum := sha256.Sum256(body)
	etag := strconv.Quote(hex.EncodeToString(sum[:]))
	stampNow(resp.Header, etag)
	if req.Header.Get("If-None-Match") == etag {
		resp.StatusCode, resp.Status, body = nhttp.StatusNotModified, "304 Not Modified", nil
	}
	resp.Body, resp.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))

	return resp, nil
}

func (g *Game) withRenames(path string, body []byte) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.renamed) == 0 {
		return body
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return body
	}
	switch v := decoded.(type) {
	case map[string]any:
		if name, ok := g.renamed[structureAt(path)]; ok {
			v[fieldName] = name
		}
	case []any:
		for _, row := range v {
			entry, ok := row.(map[string]any)
			if !ok {
				continue
			}
			rowID, ok := entry["id"].(float64)
			if !ok {
				continue
			}
			if name, ok := g.renamed[int(rowID)]; ok {
				entry[fieldName] = name
			}
		}
	}

	renamed, err := json.Marshal(decoded)
	if err != nil {
		return body
	}

	return renamed
}

func structureAt(path string) int {
	var structureID int
	if _, err := fmt.Sscanf(path, "/universe/structures/%d", &structureID); err != nil {
		return 0
	}

	return structureID
}

func stampNow(h nhttp.Header, etag string) {
	now := time.Now().UTC()
	h.Set("Date", now.Format(nhttp.TimeFormat))
	h.Set("Expires", now.Add(gameCacheTime).Format(nhttp.TimeFormat))
	h.Set("ETag", etag)
}

func gameError(status int, message string) *nhttp.Response {
	body := fmt.Appendf(nil, `{"error":%q}`, message)
	header := nhttp.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("X-Esi-Error-Limit-Remain", "100")
	header.Set("X-Esi-Error-Limit-Reset", "60")

	return &nhttp.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, nhttp.StatusText(status)),
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}
