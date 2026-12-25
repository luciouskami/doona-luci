package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"
)

const (
	entryPath  = "/cgi-bin/luci/doona"
	cookieName = "doona_luci"
	port       = ":9527"
)

type grant struct {
	sid     string
	expires time.Time
}

type gateway struct {
	address  string
	login    string
	check    func(context.Context, string) bool
	upstream http.Handler
	mu       sync.Mutex
	grants   map[string]grant
}

func newGateway(host string, check func(context.Context, string) bool, upstream http.Handler) http.Handler {
	return &gateway{
		address: host + port,
		login:   "http://" + host + "/cgi-bin/luci/admin/services/doona",
		check:   check, upstream: upstream, grants: make(map[string]grant),
	}
}

// LuCI scopes its HTTP cookie to /cgi-bin/luci. The dashboard receives
// an opaque reference, never a copy of the LuCI session ID.
func (g *gateway) enter(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie("sysauth_http")
	if err != nil || !g.check(r.Context(), c.Value) {
		http.Redirect(w, r, g.login, http.StatusSeeOther)
		return
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		http.Error(w, "Session unavailable", http.StatusServiceUnavailable)
		return
	}
	id := base64.RawURLEncoding.EncodeToString(key[:])
	now := time.Now()
	g.mu.Lock()
	for k, ticket := range g.grants {
		if ticket.sid == c.Value || !now.Before(ticket.expires) {
			delete(g.grants, k)
		}
	}
	g.grants[id] = grant{c.Value, now.Add(12 * time.Hour)}
	g.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/ui/", http.StatusSeeOther)
}

func (g *gateway) authorized(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	g.mu.Lock()
	ticket, ok := g.grants[c.Value]
	g.mu.Unlock()
	return ok && time.Now().Before(ticket.expires) && g.check(r.Context(), ticket.sid)
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Host != g.address {
		http.Error(w, "Invalid host", http.StatusForbidden)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("Origin") != "http://"+g.address {
		http.Error(w, "Invalid origin", http.StatusForbidden)
		return
	}
	if r.Method == "GET" && r.URL.Path == entryPath {
		g.enter(w, r)
		return
	}
	if !g.authorized(r) {
		if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/ui/" || r.URL.Path == "/ui" || r.Header.Get("Sec-Fetch-Dest") == "document") {
			http.Redirect(w, r, entryPath, http.StatusSeeOther)
			return
		}
		http.Error(w, "LuCI login required", http.StatusUnauthorized)
		return
	}
	// Event streams can outlive the login. Do not wait for another page load.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	timer := time.AfterFunc(4*time.Second, func() {
		for ctx.Err() == nil {
			if !g.authorized(r) {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(4 * time.Second):
			}
		}
	})
	defer timer.Stop()
	g.upstream.ServeHTTP(w, r)
}

func newProxy(target *url.URL, secret string) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.Host = target.Host
			p.Out.Header.Del("Cookie")
			p.Out.Header.Del("Origin")
			p.Out.Header.Del("Referer")
			p.Out.Header.Set("Authorization", "Bearer "+secret)
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			r.Header.Del("Access-Control-Allow-Origin")
			r.Header.Set("Cache-Control", "no-store")
			return nil
		},
	}
}
