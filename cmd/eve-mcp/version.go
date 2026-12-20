package main

import "runtime/debug"

const develVersion = "devel"

// The release version is the git tag the binary was built from. Go stamps
// it at build time (v0.4.0, a pseudo-version between tags, +dirty for an
// unclean tree); the source carries no number of its own.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return develVersion
	}

	return info.Main.Version
}
