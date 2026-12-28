package esitest

import (
	"encoding/json"
	"errors"
	"fmt"
	nhttp "net/http"
)

const namesPath = "/universe/names"

var ErrNoFixture = errors.New("esitest: no fixture")

type Transport struct {
	fixtures map[string]Fixture
}

func Load() (*Transport, error) {
	return LoadDir(Testdata())
}

func LoadDir(dir string) (*Transport, error) {
	fixtures, err := ReadDir(dir)
	if err != nil {
		return nil, err
	}

	return &Transport{fixtures: fixtures}, nil
}

func (t *Transport) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	key := Key(req.Method, req.URL.Path, req.URL.Query())
	f, ok := t.fixtures[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoFixture, key)
	}
	if req.Method == nhttp.MethodPost && req.URL.Path == namesPath {
		return namesAsked(req, f)
	}

	return f.Response(), nil
}

// namesAsked answers as ESI does: the rows of the ids asked for,
// and 404 for the whole request when the recording does not name one of them.
func namesAsked(req *nhttp.Request, recorded Fixture) (*nhttp.Response, error) {
	var asked []int
	if err := json.NewDecoder(req.Body).Decode(&asked); err != nil {
		return nil, fmt.Errorf("esitest: names asked: %w", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(recorded.Body, &rows); err != nil {
		return nil, fmt.Errorf("esitest: names recorded: %w", err)
	}
	byID := map[int]map[string]any{}
	for _, row := range rows {
		if rowID, ok := row["id"].(float64); ok {
			byID[int(rowID)] = row
		}
	}
	named := make([]map[string]any, 0, len(asked))
	for _, askedID := range asked {
		row, ok := byID[askedID]
		if !ok {
			return gameError(nhttp.StatusNotFound, "Ensure all IDs are valid before resolving."), nil
		}
		named = append(named, row)
	}
	recorded.Body = mustJSON(named)

	return recorded.Response(), nil
}

func (t *Transport) Fixture(key string) (Fixture, bool) {
	f, ok := t.fixtures[key]

	return f, ok
}
