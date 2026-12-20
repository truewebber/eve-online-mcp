package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	serverJSONPath       = "../../server.json"
	registryDescMaxRunes = 100
)

type registryEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	WebsiteURL  string `json:"websiteUrl"`
	Icons       []struct {
		Src string `json:"src"`
	} `json:"icons"`
	Remotes []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"remotes"`
}

func readServerJSON(t *testing.T) registryEntry {
	t.Helper()
	raw, err := os.ReadFile(serverJSONPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var entry registryEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatalf("parse: %v", err)
	}

	return entry
}

func TestServerJSONVersionIsTheBinaryVersion(t *testing.T) {
	t.Parallel()
	if got := readServerJSON(t).Version; got != version {
		t.Fatalf("server.json version %q, binary %q: bump both in one commit", got, version)
	}
}

// The registry grants an HTTP-verified domain exactly its reverse-DNS
// namespace, so the name has to match the host every URL points at.
func TestServerJSONNameMatchesItsHost(t *testing.T) {
	t.Parallel()
	entry := readServerJSON(t)
	if !regexp.MustCompile(`^[a-zA-Z0-9.-]+/[a-zA-Z0-9._-]+$`).MatchString(entry.Name) {
		t.Fatalf("name %q", entry.Name)
	}
	if n := len([]rune(entry.Description)); n == 0 || n > registryDescMaxRunes {
		t.Fatalf("description is %d runes, registry allows 1..%d", n, registryDescMaxRunes)
	}
	host := strings.TrimPrefix(entry.WebsiteURL, "https://")
	labels := strings.Split(host, ".")
	for i, j := 0, len(labels)-1; i < j; i, j = i+1, j-1 {
		labels[i], labels[j] = labels[j], labels[i]
	}
	if ns := strings.Join(labels, ".") + "/"; !strings.HasPrefix(entry.Name, ns) {
		t.Fatalf("name %q is not in namespace %q of %s", entry.Name, ns, host)
	}
	if len(entry.Remotes) != 1 || entry.Remotes[0].Type != "streamable-http" ||
		entry.Remotes[0].URL != entry.WebsiteURL+"/mcp" {
		t.Fatalf("remotes %+v", entry.Remotes)
	}
	for _, icon := range entry.Icons {
		if !strings.HasPrefix(icon.Src, entry.WebsiteURL+"/") {
			t.Fatalf("icon %q is not served by %s", icon.Src, entry.WebsiteURL)
		}
	}
}
