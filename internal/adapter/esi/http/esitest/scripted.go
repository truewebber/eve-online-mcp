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

// Refusal is an error a test states in place of an answer: the status ESI gives and the text of its "error" field.
type Refusal struct {
	Status int
	Text   string
}

// Told answers the requests a test lists by method and path, "GET /characters/2112000001/skills".
func Told(answers map[string]any) func(*nhttp.Request) (any, bool) {
	return func(req *nhttp.Request) (any, bool) {
		body, told := answers[req.Method+" "+req.URL.Path]

		return body, told
	}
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
	if refusal, refused := body.(Refusal); refused {
		return gameError(refusal.Status, refusal.Text), nil
	}
	raw, err := marshalBody(body)
	if err != nil {
		return nil, err
	}
	fixture := Fixture{
		Method: req.Method, Path: req.URL.Path, Source: SourceWritten, CompatDate: CompatDate, Status: nhttp.StatusOK,
		Headers: map[string]string{
			"Content-Type":             "application/json",
			"X-Compatibility-Date":     CompatDate,
			"X-Esi-Error-Limit-Remain": "100",
			"X-Esi-Error-Limit-Reset":  "60",
			"ETag":                     `"scripted"`,
			"Expires":                  "Wed, 19 Aug 2026 00:00:00 GMT",
		},
		Body: raw,
	}
	maps.Copy(fixture.Headers, s.Headers)

	return fixture.Response(), nil
}
