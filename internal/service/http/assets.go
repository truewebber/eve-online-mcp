package httpsvc

import (
	"net/http"
)

const assetCacheControl = "public, max-age=86400"

func (h *API) GetFavicon(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, faviconICO, "image/x-icon")
}

func (h *API) GetFaviconSVG(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, faviconSVG, "image/svg+xml")
}

func (h *API) GetIconSVG(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, iconSVG, "image/svg+xml")
}

func (h *API) GetIconPNG(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, iconPNG, "image/png")
}

func (h *API) GetAppleTouchIcon(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, appleTouchIconPNG, "image/png")
}

func (h *API) GetOpenGraphImage(w http.ResponseWriter, _ *http.Request) {
	serveAsset(w, openGraphPNG, "image/png")
}

func serveAsset(w http.ResponseWriter, body, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", assetCacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := w.Write([]byte(body)); err != nil {
		return
	}
}
