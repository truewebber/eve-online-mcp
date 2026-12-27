package oauth

import (
	"context"

	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
)

type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// Register keeps the redirect URIs that are on the allow-list and refuses a client that has none.
func (s *Server) Register(ctx context.Context, name string, redirectURIs []string) (Client, error) {
	var allowed []string
	for _, uri := range redirectURIs {
		if s.redirectAllowed(uri) {
			allowed = append(allowed, uri)
		}
	}
	if len(allowed) == 0 {
		return Client{}, ErrRedirectNotAllowed
	}
	client := Client{ID: randomID(clientIDBytes), Name: name, RedirectURIs: allowed}
	err := s.clients.Upsert(ctx, oauthclient.Client{ID: client.ID, Name: client.Name, RedirectURIs: client.RedirectURIs})
	if err != nil {
		return Client{}, wrap("Register", err)
	}

	return client, nil
}
