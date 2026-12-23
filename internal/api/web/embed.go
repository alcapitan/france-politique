package web

import (
	"embed"
	"net/http"
)

//go:embed index.html styles.css app.js
var assets embed.FS

// IndexHandler serves the embedded single-page interface at "/".
func IndexHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := assets.ReadFile("index.html")
		if err != nil {
			http.Error(w, "interface unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	}
}

// AssetsHandler serves static files under "/assets/*".
func AssetsHandler() http.Handler {
	return http.StripPrefix("/assets/", http.FileServer(http.FS(assets)))
}
