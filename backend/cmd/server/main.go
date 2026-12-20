package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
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
	dbPath := filepath.Join(dataDir, "demo.db")
	db, err := store.Open("file:" + filepath.ToSlash(dbPath) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		log.Fatal(err)
	}
	_ = os.Chmod(dbPath, 0600)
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
		mux.Handle("/", staticHandler(frontend))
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
	trustProxy := os.Getenv("EAT_TRUST_PROXY") == "1" || strings.EqualFold(os.Getenv("EAT_TRUST_PROXY"), "true") || os.Getenv("PORT") != ""
	var handler http.Handler = mux
	password := os.Getenv("EAT_DEMO_PASSWORD")
	hosted := os.Getenv("PORT") != "" || !isLoopbackAddr(addr)
	if hosted && password == "" {
		log.Fatal("Hosted demo requires EAT_DEMO_PASSWORD for private access")
	}
	if hosted && len(password) < 16 {
		log.Fatal("Hosted demo requires EAT_DEMO_PASSWORD of at least 16 characters")
	}
	if password != "" {
		handler = privateDemo(mux, password)
	}
	handler = securityHeaders(handler, trustProxy, password != "")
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

const defaultReviewCookie = "eat_together_review"
const defaultReviewMaxAge = 7 * 24 * 60 * 60 // 7 days (reduced from 30 days)
const reviewCookie = defaultReviewCookie

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isHTTPS(r *http.Request, trustProxy bool) bool {
	if r.TLS != nil {
		return true
	}
	return trustProxy && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func securityHeaders(next http.Handler, trustProxy, isPrivate bool) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", csp)
		if isHTTPS(r, trustProxy) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if isPrivate {
			h.Set("X-Robots-Tag", "noindex, nofollow")
		}
		next.ServeHTTP(w, r)
	})
}

// staticHandler prevents directory listings and sets private immutable caching on hashed assets.
func staticHandler(root string) http.Handler {
	fs := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		if clean != "/" && strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
		if info, err := os.Stat(full); err == nil && info.IsDir() && clean != "/" {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(clean, "/assets/") {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		fs.ServeHTTP(w, r)
	})
}

// reviewCredential derives separate credentials for links and browser sessions.
func reviewCredential(secret, purpose string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(purpose))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func reviewCookieConfig() (string, int) {
	name := os.Getenv("EAT_REVIEW_COOKIE_NAME")
	if name == "" {
		name = defaultReviewCookie
	}
	maxAge := defaultReviewMaxAge
	if raw := os.Getenv("EAT_REVIEW_COOKIE_MAX_AGE_SECONDS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 30*24*60*60 {
			maxAge = n
		}
	}
	return name, maxAge
}

// privateDemo grants access through a shareable review link without a sign-in prompt.
func privateDemo(next http.Handler, password string) http.Handler {
	invite := reviewCredential(password, "eat-together-review-link")
	session := reviewCredential(password, "eat-together-review-cookie")
	cookieName, maxAge := reviewCookieConfig()
	trustProxy := os.Getenv("EAT_TRUST_PROXY") == "1" || strings.EqualFold(os.Getenv("EAT_TRUST_PROXY"), "true") || os.Getenv("PORT") != ""
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/review/logout" && r.Method == http.MethodPost {
			if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
				http.Error(w, "Cross-origin logout denied.", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				expectedScheme := "http"
				if isHTTPS(r, trustProxy) {
					expectedScheme = "https"
				}
				if err != nil || !strings.EqualFold(u.Scheme, expectedScheme) || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "Cross-origin logout denied.", http.StatusForbidden)
					return
				}
			}
			http.SetCookie(w, &http.Cookie{
				Name: cookieName, Value: "", Path: "/", HttpOnly: true,
				Secure: isHTTPS(r, trustProxy), SameSite: http.SameSiteLaxMode, MaxAge: -1,
			})
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path != "/review/logout" {
			if token, found := strings.CutPrefix(r.URL.Path, "/review/"); found {
				if r.Method != http.MethodGet || !hmac.Equal([]byte(token), []byte(invite)) {
					http.Error(w, "Review link is invalid.", http.StatusNotFound)
					return
				}
				http.SetCookie(w, &http.Cookie{
					Name: cookieName, Value: session, Path: "/", HttpOnly: true,
					Secure:   isHTTPS(r, trustProxy),
					SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
				})
				// Serve the checkout at the original review URL so copying the address
				// from a browser always preserves access for the next reviewer.
				checkout := r.Clone(r.Context())
				checkout.URL.Path = "/"
				checkout.URL.RawPath = ""
				next.ServeHTTP(w, checkout)
				return
			}
		}
		cookie, err := r.Cookie(cookieName)
		if err != nil || !hmac.Equal([]byte(cookie.Value), []byte(session)) {
			w.Header().Set("Cache-Control", "private, no-store")
			if r.Method == http.MethodGet && r.URL.Path == "/" {
				showReviewAccessPage(w)
				return
			}
			http.Error(w, "Private Eat Together demo. Open the review link provided with the submission.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func showReviewAccessPage(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Eat Together — Private demo</title>
<style>
body{margin:0;background:#fff8f3;color:#222;font:16px system-ui,sans-serif;min-height:100dvh;display:grid;place-items:center;box-sizing:border-box;padding:24px}
main{max-width:420px;background:white;border-radius:22px;padding:32px;box-shadow:0 8px 32px #55341c14}
.brand{font-weight:800;color:#d64e0a;font-size:22px;margin:0 0 28px}
h1{font-size:25px;line-height:1.2;margin:0 0 14px}p{line-height:1.55;color:#57534e;margin:0 0 12px}p:last-child{margin-bottom:0}
</style></head><body><main><div class="brand">Eat Together</div><h1>Open your demo link</h1>
<p>This prototype is available by invitation. Ask the person who shared it for the complete review link.</p>
<p>Once you open that link, you can explore and try the app without signing in.</p></main></body></html>`))
}
