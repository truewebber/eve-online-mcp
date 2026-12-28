package eve

import (
	"errors"
)

const (
	noteSectionFailed = "This section could not be loaded. The rest of the result is still valid."
	invariantRequired = "is required"
)

var (
	ErrCSPAUnpriced = errors.New("eve: cspa unpriced")
	ErrNoRoute      = errors.New("eve: no gate route")
)

type UnresolvedError struct {
	Names []string
}

func (e UnresolvedError) Error() string { return "eve: name unresolved" }

type AmbiguousError struct {
	Matches []string
}

func (e AmbiguousError) Error() string { return "eve: name ambiguous" }

type FittingNotFoundError struct {
	FittingID int
}

func (e FittingNotFoundError) Error() string { return "eve: no fitting with that id" }

// PartialWriteError is a write of several ESI calls that stopped after some of them were done.
type PartialWriteError struct {
	Status   int
	Standing float64
	Updated  int
	Added    int
	err      error
}

func (e PartialWriteError) Error() string { return "eve: write partially applied: " + e.err.Error() }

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

func sectionNote(a *actor, section string, err error) string {
	a.Logger.Error("eve: "+section, "err", err, "character", a.CharacterID)

	return noteSectionFailed
}
