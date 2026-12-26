package esitest

import (
	"fmt"
	"maps"
	nhttp "net/http"
)

// Scripted answers the requests a test describes and leaves the rest to Inner.
// It stands in for what cannot be recorded: an answer ESI gives only to a signed-in character.
type Scripted struct {
	Inner nhttp.RoundTripper
	// Answer returns the JSON body ESI would send, and false for a request it does not play.
	Answer func(req *nhttp.Request) (any, bool)
	// Headers are sent with every scripted answer, on top of the usual ones.
	Headers map[string]string
}

func (s *Scripted) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	body, played := s.Answer(req)
	if !played {
		resp, err := s.Inner.RoundTrip(req)
		if err != nil {
			return nil, fmt.Errorf("esitest: scripted: %w", err)
		}

		return resp, nil
	}
	fixture := generic(req)
	fixture.Body = mustJSON(body)
	maps.Copy(fixture.Headers, s.Headers)

	return fixture.Response(), nil
}
