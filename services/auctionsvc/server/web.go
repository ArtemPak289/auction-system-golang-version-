package server

import (
	"auction-system/shared"
	"embed"
	"github.com/go-chi/chi/v5"
	"io/fs"
	"net/http"
)

//go:embed web/*
var pages embed.FS

func (s *Server) web(r chi.Router) {
	root, _ := fs.Sub(pages, "web")
	static := http.FileServer(http.FS(root))
	r.Get("/", static.ServeHTTP)
	r.Get("/app.js", static.ServeHTTP)
	r.Get("/style.css", static.ServeHTTP)

	// Expose only the signed-in user's own wallet. Never proxy arbitrary URLs.
	r.Post("/account", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Username string `json:"username"`
		}
		if err := decode(r, &body); err != nil {
			shared.WriteError(w, 400, "Enter your name")
			return
		}
		var result struct {
			Key string `json:"apiKey"`
		}
		err := shared.NewHTTPClient(s.cfg.UsersvcURL, "").DoJSON("POST", "/users", body, nil, &result)
		if err != nil {
			shared.WriteError(w, 400, "Could not create account")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		shared.WriteJSON(w, 201, result)
	})
	r.With(s.authOptional).Get("/account", s.wallet)
	r.With(s.authOptional).Post("/account/deposit", s.wallet)
}

func (s *Server) wallet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(r)
	if !ok {
		shared.WriteError(w, 401, "Check your API key")
		return
	}
	var body any
	path := "/users/" + user.ID
	if r.Method == "POST" {
		var deposit struct {
			Amount int64 `json:"amount"`
		}
		if err := decode(r, &deposit); err != nil || deposit.Amount <= 0 {
			shared.WriteError(w, 400, "Enter a positive amount")
			return
		}
		body = deposit
		path += "/deposit"
	} else {
		path += "/portfolio"
	}
	var result map[string]any
	err := shared.NewHTTPClient(s.cfg.UsersvcURL, "").DoJSON(r.Method, path, body, map[string]string{"Authorization": r.Header.Get("Authorization")}, &result)
	if err != nil {
		shared.WriteError(w, 502, "Wallet unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, 200, result)
}
