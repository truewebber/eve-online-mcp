package esitest

import (
	"context"
	"fmt"
)

// Update brings the fixtures of specs up to date. A snapshot that is already there is kept.
func (r *Recorder) Update(ctx context.Context, specs []Spec) error {
	have, err := ReadDir(r.dir)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		if _, recorded := have[fixtureKey(spec)]; recorded && spec.Snapshot {
			continue
		}
		f, err := r.fixture(ctx, spec)
		if err != nil {
			return fmt.Errorf("%s %s: %w", spec.Method, spec.Path, err)
		}
		if err := Write(r.dir, f); err != nil {
			return err
		}
	}

	return nil
}

func (r *Recorder) fixture(ctx context.Context, spec Spec) (Fixture, error) {
	if spec.Written {
		return WrittenFixture(spec)
	}

	return r.record(ctx, spec)
}

func fixtureKey(spec Spec) string {
	f := Fixture{Method: spec.Method, Path: spec.Path, Query: spec.Query}

	return f.Key()
}
