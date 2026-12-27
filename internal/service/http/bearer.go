package httpsvc

import (
	"context"
	"net/http"
	"strconv"

	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
)

const claimSID = "sid"

func (h *API) verifyAccess(ctx context.Context, token string, _ *http.Request) (*mcpauth.TokenInfo, error) {
	access, err := h.oauth.VerifyAccess(ctx, token)
	if err != nil {
		return nil, mcpauth.ErrInvalidToken
	}

	return &mcpauth.TokenInfo{
		Scopes:     []string{oauth.ScopeEVE},
		Expiration: access.ExpiresAt,
		UserID:     strconv.Itoa(access.CharacterID),
		Extra:      map[string]any{claimSID: access.SessionID},
	}, nil
}

func accessOf(info *mcpauth.TokenInfo) (oauth.Access, bool) {
	characterID, err := strconv.Atoi(info.UserID)
	if err != nil || characterID == 0 {
		return oauth.Access{}, false
	}
	sessionID, ok := info.Extra[claimSID].(int64)
	if !ok || sessionID == 0 {
		return oauth.Access{}, false
	}

	return oauth.Access{CharacterID: characterID, SessionID: sessionID, ExpiresAt: info.Expiration}, true
}

func (h *API) protectMCP(next http.Handler) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := mcpauth.TokenInfoFromContext(r.Context())
		if info == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}
		access, ok := accessOf(info)
		if !ok {
			http.Error(w, "unknown character", http.StatusUnauthorized)

			return
		}
		ctx, err := h.oauth.Attach(r.Context(), access)
		if err != nil {
			http.Error(w, "unknown character", http.StatusUnauthorized)

			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})

	return mcpauth.RequireBearerToken(h.verifyAccess, &mcpauth.RequireBearerTokenOptions{
		ResourceMetadataURL: h.oauth.MetadataURL(),
		Scopes:              []string{oauth.ScopeEVE},
		ClockSkew:           oauth.JWTLeeway,
	})(inner)
}
