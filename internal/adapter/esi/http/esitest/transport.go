package esitest

import (
	"encoding/json"
	"errors"
	"fmt"
	nhttp "net/http"

	"go.uber.org/mock/gomock"
)

const namesPath = "/universe/names"

var ErrNoFixture = errors.New("esitest: no fixture")

type Transport struct {
	fixtures map[string]Fixture
	test     gomock.TestHelper
}

// Recorded is ESI as it was recorded. A request that nothing recorded fails the test.
func Recorded(t gomock.TestHelper) *Transport {
	t.Helper()
	fixtures, err := ReadDir(Testdata())
	if err != nil {
		t.Fatalf("%v", err)
	}

	return &Transport{fixtures: fixtures, test: t}
}

func (t *Transport) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	key := Key(req.Method, req.URL.Path, req.URL.Query())
	f, ok := t.fixtures[key]
	if !ok {
		t.test.Errorf("ESI was asked %s: nothing recorded answers it and the test states no answer", key)

		return nil, fmt.Errorf("%w: %s", ErrNoFixture, key)
	}
	if req.Method == nhttp.MethodPost && req.URL.Path == namesPath {
		return t.namesAsked(req, f)
	}

	return f.Response(), nil
}

func (t *Transport) Fixture(key string) (Fixture, bool) {
	f, ok := t.fixtures[key]

	return f, ok
}

// namesAsked answers with the recorded rows of the ids asked for. An id the recording does not hold fails the test.
func (t *Transport) namesAsked(req *nhttp.Request, recorded Fixture) (*nhttp.Response, error) {
	var asked []int
	err := json.NewDecoder(req.Body).Decode(&asked)
	if err != nil {
		return nil, fmt.Errorf("esitest: names asked: %w", err)
	}
	var rows []map[string]any
	if err = json.Unmarshal(recorded.Body, &rows); err != nil {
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
			t.test.Errorf("ESI was asked to name %d: the recording of %s does not hold it", askedID, namesPath)

			return nil, fmt.Errorf("%w: name of %d", ErrNoFixture, askedID)
		}
		named = append(named, row)
	}
	recorded.Body, err = marshalBody(named)
	if err != nil {
		return nil, err
	}

	return recorded.Response(), nil
}
