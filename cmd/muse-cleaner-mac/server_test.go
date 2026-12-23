//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerRejectsForeignRequests(t *testing.T) {
	s := newServer("127.0.0.1:4321")
	h := s.handler()
	for _, c := range []struct {
		name, method, path, host, token string
		want                            int
	}{
		{"page", "GET", "/", s.inst.Addr, "", 200},
		{"rebinding", "GET", "/", "evil.example", "", 403},
		{"no token", "POST", "/api/run", s.inst.Addr, "", 403},
		{"bad token", "POST", "/api/run", s.inst.Addr, "x", 403},
		{"state", "POST", "/api/state", s.inst.Addr, s.inst.Token, 200},
		{"get api", "GET", "/api/state", s.inst.Addr, s.inst.Token, 405},
		{"unknown op", "POST", "/api/run", s.inst.Addr, s.inst.Token, 400},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"op":"nope"}`))
		r.Host = c.host
		r.Header.Set("X-Token", c.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, w.Code, c.want)
		}
	}
	s.busy = "doctor"
	r := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(`{"op":"doctor"}`))
	r.Host = s.inst.Addr
	r.Header.Set("X-Token", s.inst.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusConflict {
		t.Errorf("second operation: %d, want 409", w.Code)
	}
}
