package esitest

import (
	"errors"
	nhttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	testContact = "recorder@example.test"
	statusPath  = "/status"
)

// liveESI is a server that answers every request with status and body, and keeps what it was asked.
type liveESI struct {
	url   string
	mu    sync.Mutex
	asked []*nhttp.Request
}

func openLiveESI(t *testing.T, status int, body string) *liveESI {
	t.Helper()
	live := &liveESI{}
	server := httptest.NewServer(nhttp.HandlerFunc(func(w nhttp.ResponseWriter, req *nhttp.Request) {
		live.mu.Lock()
		live.asked = append(live.asked, req)
		live.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	live.url = server.URL

	return live
}

func (l *liveESI) requests() []*nhttp.Request {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]*nhttp.Request(nil), l.asked...)
}

func recorderAt(t *testing.T, live *liveESI) (*Recorder, string) {
	t.Helper()
	dir := t.TempDir()
	recorder, err := NewRecorder(live.url, testContact, dir)
	if err != nil {
		t.Fatal(err)
	}

	return recorder, dir
}

func written(t *testing.T, dir string) map[string]Fixture {
	t.Helper()
	fixtures, err := ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	return fixtures
}

func TestARecordingIsWhatESIAnsweredAndTheRequestNamesTheContact(t *testing.T) {
	t.Parallel()
	live := openLiveESI(t, nhttp.StatusOK, `{"players": 23456}`)
	recorder, dir := recorderAt(t, live)
	spec := Spec{Method: nhttp.MethodGet, Path: statusPath}
	if err := recorder.Update(t.Context(), []Spec{spec}); err != nil {
		t.Fatal(err)
	}
	got, ok := written(t, dir)[fixtureKey(spec)]
	if !ok || got.Source != SourceRecorded || got.Status != nhttp.StatusOK || string(compactJSON(got.Body)) != `{"players":23456}` {
		t.Fatalf("fixture %+v found %v", got, ok)
	}
	asked := live.requests()
	if len(asked) != 1 || asked[0].URL.Path != statusPath {
		t.Fatalf("ESI was asked %d times: %+v", len(asked), asked)
	}
	if agent := asked[0].Header.Get("User-Agent"); !strings.HasSuffix(agent, " "+testContact) {
		t.Fatalf("User-Agent %q does not end with the contact", agent)
	}
	if date := asked[0].Header.Get("X-Compatibility-Date"); date != CompatDate {
		t.Fatalf("X-Compatibility-Date %q", date)
	}
}

func TestAnAnswerWithAnotherStatusIsNotWritten(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answered int
		spec     Spec
	}{
		"ESI is down":                {nhttp.StatusServiceUnavailable, Spec{Method: nhttp.MethodGet, Path: statusPath}},
		"a route that should not be": {nhttp.StatusOK, Spec{Method: nhttp.MethodPost, Path: "/route/1/2", Status: nhttp.StatusNotFound}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder, dir := recorderAt(t, openLiveESI(t, tc.answered, `{"error":"x"}`))
			err := recorder.Update(t.Context(), []Spec{tc.spec})
			if !errors.Is(err, errUnexpectedStatus) {
				t.Fatalf("err %v", err)
			}
			if files := written(t, dir); len(files) != 0 {
				t.Fatalf("written anyway: %+v", files)
			}
		})
	}
}

func TestAnExpectedErrorStatusIsRecorded(t *testing.T) {
	t.Parallel()
	live := openLiveESI(t, nhttp.StatusNotFound, `{"error":"No route found"}`)
	recorder, dir := recorderAt(t, live)
	spec := Spec{Method: nhttp.MethodPost, Path: "/route/1/2", Status: nhttp.StatusNotFound}
	if err := recorder.Update(t.Context(), []Spec{spec}); err != nil {
		t.Fatal(err)
	}
	if got := written(t, dir)[fixtureKey(spec)]; got.Status != nhttp.StatusNotFound || got.Source != SourceRecorded {
		t.Fatalf("fixture %+v", got)
	}
}

func TestAWrittenFixtureNeverAsksESI(t *testing.T) {
	t.Parallel()
	live := openLiveESI(t, nhttp.StatusForbidden, `{"error":"Forbidden"}`)
	recorder, dir := recorderAt(t, live)
	wallet := Spec{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID), "wallet"), Written: true}
	if err := recorder.Update(t.Context(), []Spec{wallet}); err != nil {
		t.Fatal(err)
	}
	got := written(t, dir)[fixtureKey(wallet)]
	if got.Source != SourceWritten || got.Status != nhttp.StatusOK || string(got.Body) != "1000000" {
		t.Fatalf("fixture %+v", got)
	}
	if asked := live.requests(); len(asked) != 0 {
		t.Fatalf("ESI was asked for a written fixture: %d requests", len(asked))
	}
}

func TestASnapshotAlreadyThereIsKept(t *testing.T) {
	t.Parallel()
	live := openLiveESI(t, nhttp.StatusOK, `[{"price": 2}]`)
	recorder, dir := recorderAt(t, live)
	book := orderBook(ForgeRegion, TritaniumType)
	kept := Fixture{
		Method: book.Method, Path: book.Path, Query: book.Query,
		Source: SourceRecorded, CompatDate: CompatDate, Status: nhttp.StatusOK, Body: []byte(`[{"price":1}]`),
	}
	if err := Write(dir, kept); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Update(t.Context(), []Spec{book}); err != nil {
		t.Fatal(err)
	}
	if got := written(t, dir)[fixtureKey(book)]; string(compactJSON(got.Body)) != `[{"price":1}]` {
		t.Fatalf("the snapshot was recorded again: %s", got.Body)
	}
	if asked := live.requests(); len(asked) != 0 {
		t.Fatalf("ESI was asked for a snapshot that is there: %d requests", len(asked))
	}
}

func TestARecorderIsNotBuiltWithoutItsParts(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(os.TempDir(), "unused")
	for _, tc := range []struct {
		baseURL, contact, dir string
		want                  error
	}{
		{"", testContact, dir, errBaseURLRequired},
		{"https://esi.example.test", "", dir, errContactRequired},
		{"https://esi.example.test", testContact, "", errDirRequired},
	} {
		if recorder, err := NewRecorder(tc.baseURL, tc.contact, tc.dir); !errors.Is(err, tc.want) || recorder != nil {
			t.Fatalf("want %v: recorder %v err %v", tc.want, recorder, err)
		}
	}
}

func TestTheLiveRecorderNeedsAContact(t *testing.T) {
	t.Setenv("CONTACT", "")
	if recorder, err := LiveRecorder(); !errors.Is(err, errContactRequired) || recorder != nil {
		t.Fatalf("recorder %v err %v", recorder, err)
	}
}

// A file the catalog does not name is an answer nobody stated: it is not recorded again and nothing writes it.
func TestTheCatalogAndTestdataAgreeOnWhereAFixtureCameFrom(t *testing.T) {
	t.Parallel()
	onDisk := written(t, Testdata())
	for _, spec := range Catalog() {
		got, ok := onDisk[fixtureKey(spec)]
		if !ok {
			t.Fatalf("%s %s: no fixture", spec.Method, spec.Path)
		}
		delete(onDisk, fixtureKey(spec))
		if !spec.Written {
			if got.Source != SourceRecorded || got.Status != expectedStatus(spec) {
				t.Fatalf("%s %s: on disk source %q status %d, the catalog records status %d", spec.Method, spec.Path, got.Source, got.Status, expectedStatus(spec))
			}

			continue
		}
		want, err := WrittenFixture(spec)
		if err != nil {
			t.Fatal(err)
		}
		if got.Source != SourceWritten || got.Status != want.Status || string(compactJSON(got.Body)) != string(want.Body) {
			t.Fatalf("%s %s: on disk %+v, the catalog writes status %d body %s", spec.Method, spec.Path, got, want.Status, want.Body)
		}
	}
	for _, unnamed := range onDisk {
		t.Errorf("%s: no catalog entry names this fixture", unnamed.Filename())
	}
}
