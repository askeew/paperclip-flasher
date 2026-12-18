package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoginFailureDoesNotExposePassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	backend := server.URL
	server.Close()
	c := Controller{backend: backend, client: server.Client()}
	password := "private&password=with spaces"
	_, err := c.login(password)
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), password) || strings.Contains(err.Error(), url.QueryEscape(password)) {
		t.Fatal("login error exposed the password")
	}
	var requestErr *url.Error
	if !errors.As(err, &requestErr) || requestErr.URL != backend+"/user/login" {
		t.Fatalf("expected a query-free request error, got %T", err)
	}
	dir := t.TempDir()
	reason := "sensor error=" + err.Error()
	path := filepath.Join(dir, "halted.json")
	if _, err := saveStop(path, reason, nil); err != nil {
		t.Fatal(err)
	}
	stop, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(stop), url.QueryEscape(password)) {
		t.Fatal("stop record exposed the password", err)
	}
	c.dir, c.message, c.halted = dir, reason, true
	c.sessions = map[string]Session{}
	w := httptest.NewRecorder()
	c.handler(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), url.QueryEscape(password)) {
		t.Fatal("public status exposed the password")
	}
}

func TestLoginTimeoutDoesNotExposePassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 20 * time.Millisecond
	c := Controller{backend: server.URL, client: client}
	password := "private?key=with spaces"
	_, err := c.login(password)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a timeout, got %T", err)
	}
	if strings.Contains(err.Error(), password) || strings.Contains(err.Error(), url.QueryEscape(password)) {
		t.Fatal("login timeout exposed the password")
	}
}

func TestLoginInvalidBackendDoesNotExposePassword(t *testing.T) {
	c := Controller{backend: "http://[", client: &http.Client{}}
	password := "private&password=with spaces"
	_, err := c.login(password)
	if err == nil {
		t.Fatal("expected an invalid URL error")
	}
	if strings.Contains(err.Error(), password) || strings.Contains(err.Error(), url.QueryEscape(password)) {
		t.Fatal("invalid backend error exposed the password")
	}
}

func TestLoginStillSendsPasswordToStockBackend(t *testing.T) {
	password := "private&password=with spaces"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/login" || r.URL.Query().Get("password") != password {
			t.Error("stock login request changed")
		}
		_, _ = w.Write([]byte(`{"JWT Token":"fresh"}`))
	}))
	defer server.Close()
	c := Controller{backend: server.URL, client: server.Client()}
	if token, err := c.login(password); err != nil || token != "fresh" {
		t.Fatal("stock login failed", err)
	}
}

func TestReadRetryIsBoundedAndDoesNotReplayWritesOrLogin(t *testing.T) {
	for _, test := range []struct {
		method, path string
		status, want int
	}{
		{"GET", "/mcb/status", 503, 2},
		{"GET", "/dbg/icinfo", 401, 1},
		{"PUT", "/mcb/setting", 503, 1},
		{"GET", "/user/login?username=admin", 503, 1},
	} {
		calls := 0
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(test.status) }))
		c := Controller{backend: s.URL, client: s.Client()}
		_, err := c.native(test.method, test.path, nil, false)
		s.Close()
		if err == nil || calls != test.want {
			t.Fatalf("%s %s: calls=%d err=%v", test.method, test.path, calls, err)
		}
	}
}

func TestReadRecoversAfterTransientFailure(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`{"ready":true}`))
	}))
	defer s.Close()
	c := Controller{backend: s.URL, client: s.Client()}
	b, err := c.native("GET", "/mcb/status", nil, false)
	if err != nil || string(b) != `{"ready":true}` || calls != 2 {
		t.Fatal(string(b), err, calls)
	}
}
