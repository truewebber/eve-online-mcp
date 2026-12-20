// Package docs carries the documents the public listener serves verbatim,
// so /llms-full.txt is always the catalog this binary was built with.
package docs

//go:generate go run ../internal/gen/embedconst -pkg docs -out docs.gen.go Tools=TOOLS.md Auth=AUTH.md
