package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGateway(t *testing.T) {
	const (
		host      = "192.0.2.1"
		addr      = host + ":9527"
		entryPath = "/cgi-bin/luci/doona"
		api       = "/api/status"
	)
	sid := strings.Repeat("ab", 16)
	loggedIn := true
	gateway := newGateway(host, func(_ context.Context, id string) bool {
		return loggedIn && id == sid
	}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	request := func(method, authority, path, origin string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Host = authority
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s%s (Origin %q): got %d, want %d", method, authority, path, origin, w.Code, want)
		}
		return w
	}

	root := request("GET", addr, "/", "", nil, http.StatusSeeOther)
	if got := root.Header().Get("Location"); got != entryPath {
		t.Fatalf("root redirected to %q, want %q", got, entryPath)
	}
	request("GET", addr, api, "", nil, http.StatusUnauthorized)
	luci := &http.Cookie{Name: "sysauth_http", Value: sid}
	login := request("GET", addr, entryPath, "", luci, http.StatusSeeOther)
	if got := login.Header().Get("Location"); got != "/ui/" {
		t.Fatalf("entry redirected to %q, want /ui/", got)
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want one gateway session", len(cookies))
	}
	grant := cookies[0]
	if grant.Value == "" || strings.Contains(grant.Value, sid) || grant.Name == luci.Name {
		t.Fatal("expected an opaque gateway cookie distinct from the LuCI session")
	}
	if grant.Path != "/" || !grant.HttpOnly || grant.SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected HttpOnly SameSite=Strict cookie for /, got %s", grant)
	}
	if grant.MaxAge != 0 || !grant.Expires.IsZero() {
		t.Fatalf("expected a session cookie, got %s", grant)
	}

	request("GET", addr, api, "", grant, http.StatusNoContent)
	request("GET", "other.invalid:9527", api, "", grant, http.StatusForbidden)
	request("POST", addr, api, "", grant, http.StatusForbidden)
	request("POST", addr, api, "http://"+host, grant, http.StatusForbidden)
	request("POST", addr, api, "http://"+addr, grant, http.StatusNoContent)
	loggedIn = false
	request("GET", addr, api, "", grant, http.StatusUnauthorized)
}

func TestProxyCredentialIsolation(t *testing.T) {
	secret := strings.Repeat("cd", 32)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Cookie")) != 0 {
			t.Error("browser cookies reached upstream")
		}
		if got := r.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer "+secret {
			t.Error("expected only the gateway's bearer token upstream")
		}
		w.Header().Add("Set-Cookie", "session=upstream")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/status", nil)
	r.Header.Set("Cookie", "session=browser; other=value")
	r.Header.Set("Authorization", "Bearer browser")
	w := httptest.NewRecorder()
	newProxy(target, secret).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("proxy returned %d, want 204", w.Code)
	}
	if len(w.Header().Values("Set-Cookie")) != 0 {
		t.Error("upstream cookies reached the browser")
	}
}
