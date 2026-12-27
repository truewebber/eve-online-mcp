package eve

import (
	"errors"
)

const (
	sentenceUnresolved = "That name could not be resolved. Names must be exact — call eve_universe_search."
	noteSectionFailed  = "This section could not be loaded. The rest of the result is still valid."
	kindError          = "Error"
	invariantRequired  = "is required"
)

var ErrCSPAUnpriced = errors.New("eve: cspa unpriced")

type UnresolvedError struct {
	Names []string
}

func (e UnresolvedError) Error() string { return "eve: name unresolved" }

type ValidationError struct {
	Field     string
	Invariant string
}

func (e ValidationError) Error() string { return e.Field + " " + e.Invariant }

type CSPAExceedsError struct {
	Cost     float64
	Approved int
}

func (e CSPAExceedsError) Error() string { return "eve: cspa exceeds approved_cost" }

type PreviewReadError struct {
	Read string
	err  error
}

func (e PreviewReadError) Error() string { return "eve: preview read failed" }

func (e PreviewReadError) Unwrap() error { return e.err }

func unresolvedResult(names ...string) map[string]any {
	return map[string]any{
		fError:  sentenceUnresolved,
		fKind:   kindError,
		"names": names,
	}
}

func sectionNote(a *actor, section string, err error) string {
	a.Logger.Error("eve: "+section, "err", err, "character", a.CharacterID)

	return noteSectionFailed
}

func ambiguousResult(matches []string) map[string]any {
	return map[string]any{
		fError:    "More than one match; confirm which one is meant with eve_universe_search.",
		fKind:     kindError,
		"matches": matches,
	}
}
