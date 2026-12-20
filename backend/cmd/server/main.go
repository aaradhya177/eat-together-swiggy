package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"eat-together/backend/internal/api"
	"eat-together/backend/internal/provider"
	"eat-together/backend/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dataDir := os.Getenv("EAT_DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatal(err)
	}
	db, err := store.Open("file:" + filepath.ToSlash(filepath.Join(dataDir, "demo.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	food, err := provider.NewMCP(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer food.Close()
	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(db, food))
	frontend := filepath.Join("..", "frontend", "dist")
	if _, err := os.Stat(filepath.Join(frontend, "index.html")); err == nil {
		mux.Handle("/", http.FileServer(http.Dir(frontend)))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "Frontend not built. Run npm run dev or npm run build in frontend.", 503)
		})
	}
	addr := os.Getenv("EAT_ADDR")
	if addr == "" && os.Getenv("PORT") != "" {
		addr = ":" + os.Getenv("PORT")
	} else if addr == "" {
		addr = "127.0.0.1:8080"
	}
	var handler http.Handler = mux
	password := os.Getenv("EAT_DEMO_PASSWORD")
	if os.Getenv("PORT") != "" && password == "" {
		log.Fatal("Hosted demo requires EAT_DEMO_PASSWORD for private access")
	}
	if password != "" {
		handler = privateDemo(mux, password)
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("Eat Together Go backend at http://%s (MCP local fixtures; no real orders)", addr)
	if err = srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

const reviewCookie = "eat_together_review"

// reviewCredential derives separate credentials for links and browser sessions.
func reviewCredential(secret, purpose string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(purpose))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// privateDemo grants access through a shareable review link without a sign-in prompt.
func privateDemo(next http.Handler, password string) http.Handler {
	invite := reviewCredential(password, "eat-together-review-link")
	session := reviewCredential(password, "eat-together-review-cookie")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if token, found := strings.CutPrefix(r.URL.Path, "/review/"); found {
			if r.Method != http.MethodGet || !hmac.Equal([]byte(token), []byte(invite)) {
				http.Error(w, "Review link is invalid.", http.StatusNotFound)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: reviewCookie, Value: session, Path: "/", HttpOnly: true,
				Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
				SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 60 * 60,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		cookie, err := r.Cookie(reviewCookie)
		if err != nil || !hmac.Equal([]byte(cookie.Value), []byte(session)) {
			http.Error(w, "Private Eat Together demo. Open the review link provided with the submission.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
