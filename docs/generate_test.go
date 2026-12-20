package docs

import (
	"os"
	"testing"
)

func TestGeneratedDocsMatchTheFiles(t *testing.T) {
	t.Parallel()
	for path, embedded := range map[string]string{"TOOLS.md": Tools, "AUTH.md": Auth} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(raw) != embedded {
			t.Fatalf("%s changed since docs.gen.go was generated: run make generate", path)
		}
	}
}
