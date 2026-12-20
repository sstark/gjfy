package httpio

import (
	"bytes"
	"net/http"

	"github.com/sstark/gjfy/fileio"
	"github.com/sstark/gjfy/misc"
)

func HandleStaticFav() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.WriteHeader(http.StatusOK)
		w.Write(fileio.Favicon)
	})
}

func HandleStaticLogoSmall() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		w.Write(fileio.GjfyLogoSmall)
	})
}

func HandleStaticCss(assets *AssetStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := assets.Load()
		http.ServeContent(w, r, fileio.CssFileName, a.Updated, bytes.NewReader(a.Css))
	})
}

func HandleStaticLogo(assets *AssetStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := assets.Load()
		http.ServeContent(w, r, fileio.LogoFileName, a.Updated, bytes.NewReader(a.Logo))
	})
}

func HandleStaticClientShellScript(urlbase string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-sh")
		w.WriteHeader(http.StatusOK)
		misc.ClientShellScript(w, urlbase+ApiNew)
	})
}
