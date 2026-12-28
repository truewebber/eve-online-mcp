package esitest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	nhttp "net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
)

const (
	recordTimeout = 30 * time.Second
	maxBody       = 16 << 20
	userAgent     = "eve-mcp-test"
)

var (
	errBaseURLRequired  = errors.New("esitest: recorder needs the ESI base URL")
	errContactRequired  = errors.New("esitest: recorder needs CONTACT, which goes into the User-Agent")
	errDirRequired      = errors.New("esitest: recorder needs the fixture directory")
	errUnexpectedStatus = errors.New("esitest: ESI answered with a status the catalog does not expect")
)

type Recorder struct {
	baseURL string
	contact string
	dir     string
}

func NewRecorder(baseURL, contact, dir string) (*Recorder, error) {
	switch {
	case baseURL == "":
		return nil, errBaseURLRequired
	case contact == "":
		return nil, errContactRequired
	case dir == "":
		return nil, errDirRequired
	}

	return &Recorder{baseURL: baseURL, contact: contact, dir: dir}, nil
}

// LiveRecorder records from ESI into testdata. CCP asks every client for a contact in its User-Agent.
func LiveRecorder() (*Recorder, error) {
	return NewRecorder(esi.DefaultBaseURL, os.Getenv("CONTACT"), Testdata())
}

func (r *Recorder) request(ctx context.Context, spec Spec) (*nhttp.Request, error) {
	u, err := r.esiURL(spec.Path, spec.Query)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if spec.Body != nil {
		raw, err := json.Marshal(spec.Body)
		if err != nil {
			return nil, fmt.Errorf("esitest: encode body: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := nhttp.NewRequestWithContext(ctx, spec.Method, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("esitest: request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent+" "+r.contact)
	req.Header.Set("X-Compatibility-Date", CompatDate)
	if spec.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func (r *Recorder) record(ctx context.Context, spec Spec) (Fixture, error) {
	req, err := r.request(ctx, spec)
	if err != nil {
		return Fixture{}, err
	}
	client := &nhttp.Client{Timeout: recordTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return Fixture{}, fmt.Errorf("esitest: %s %s: %w", spec.Method, spec.Path, err)
	}
	defer resp.Body.Close()
	if want := expectedStatus(spec); resp.StatusCode != want {
		return Fixture{}, fmt.Errorf("%w: %d, want %d", errUnexpectedStatus, resp.StatusCode, want)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return Fixture{}, fmt.Errorf("esitest: read %s %s: %w", spec.Method, spec.Path, err)
	}

	return Fixture{
		Method:     spec.Method,
		Path:       spec.Path,
		Query:      spec.Query,
		Source:     SourceRecorded,
		CompatDate: CompatDate,
		Status:     resp.StatusCode,
		Headers:    keepHeaders(resp.Header),
		Body:       compactJSON(raw),
	}, nil
}

func expectedStatus(spec Spec) int {
	if spec.Status == 0 {
		return nhttp.StatusOK
	}

	return spec.Status
}

func (r *Recorder) esiURL(esiPath string, query map[string]string) (*url.URL, error) {
	u, err := url.Parse(r.baseURL)
	if err != nil {
		return nil, fmt.Errorf("esitest: base url: %w", err)
	}
	//nolint:gosec // G125: fixture paths are esi.Path output. PathEscape of the joined path would encode the slashes.
	u = u.JoinPath(strings.TrimPrefix(esiPath, "/"))
	if len(query) == 0 {
		return u, nil
	}
	q := url.Values{}
	for k, v := range query {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	return u, nil
}

func keepHeaders(h nhttp.Header) map[string]string {
	drop := map[string]struct{}{
		"Connection":        {},
		"Keep-Alive":        {},
		"Transfer-Encoding": {},
		"Te":                {},
		"Trailer":           {},
		"Upgrade":           {},
		"Content-Encoding":  {},
		"Content-Length":    {},
	}
	out := map[string]string{}
	for k, vs := range h {
		if _, skip := drop[nhttp.CanonicalHeaderKey(k)]; skip {
			continue
		}
		if len(vs) == 0 || vs[0] == "" {
			continue
		}
		out[k] = vs[0]
	}

	return out
}

func compactJSON(raw []byte) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	if json.Valid(raw) {
		var buf bytes.Buffer
		if err := json.Compact(&buf, raw); err == nil {
			return buf.Bytes()
		}

		return raw
	}

	enc, err := json.Marshal(string(raw))
	if err != nil {
		return json.RawMessage("null")
	}

	return enc
}
