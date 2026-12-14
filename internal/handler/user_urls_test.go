package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/mordvinx/go-shortener/internal/repository"
	"github.com/mordvinx/go-shortener/internal/service"
)

func TestDeleteUserURLsQueueFull(t *testing.T) {
	queue := make(chan Deletion, 1)
	h := &Handler{Deletions: queue}
	router := h.Router()

	for _, status := range []int{http.StatusAccepted, http.StatusServiceUnavailable} {
		r := httptest.NewRequest(http.MethodDelete, "/api/user/urls", strings.NewReader(`["abc"]`))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("delete: got status %d, want %d", w.Code, status)
		}
	}
}

func TestUserURLs(t *testing.T) {
	h := &Handler{
		Base: "http://localhost:8080/", Shortener: service.NewShortener(repository.NewMemory(), 0),
		AuthKey: []byte("test-secret"),
	}
	router := h.Router()
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	created := request(http.MethodPost, "/", "https://example.com/one", nil)
	cookies := created.Result().Cookies()
	if created.Code != http.StatusCreated || len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatalf("first request: status=%d, cookies=%v", created.Code, cookies)
	}
	owner := cookies[0]
	batch := request(http.MethodPost, "/api/shorten/batch", `[{"correlation_id":"1","original_url":"https://example.com/two"}]`, owner)
	if batch.Code != http.StatusCreated {
		t.Fatalf("batch: status=%d", batch.Code)
	}
	other := request(http.MethodGet, "/api/user/urls", "", nil)
	if other.Code != http.StatusNoContent || len(other.Result().Cookies()) != 1 || other.Result().Cookies()[0].Value == owner.Value {
		t.Fatalf("new user: status=%d, cookies=%v", other.Code, other.Result().Cookies())
	}

	list := request(http.MethodGet, "/api/user/urls", "", owner)
	var links []userURL
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &links) != nil || len(links) != 2 {
		t.Fatalf("owner list: status=%d, body=%s", list.Code, list.Body)
	}
	got := make(map[string]string)
	for _, link := range links {
		got[link.OriginalURL] = link.ShortURL
	}
	if got["https://example.com/one"] != created.Body.String() || !strings.HasPrefix(got["https://example.com/two"], h.Base) {
		t.Fatalf("incorrect owned links: %v", got)
	}

	tampered := *owner
	tampered.Value = "invalid-" + owner.Value
	rejected := request(http.MethodGet, "/api/user/urls", "", &tampered)
	if rejected.Code != http.StatusUnauthorized || len(rejected.Result().Cookies()) != 1 {
		t.Fatalf("tampered cookie: status=%d, cookies=%v", rejected.Code, rejected.Result().Cookies())
	}

	now := time.Now()
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   (userTokens{key: h.AuthKey}).verify(owner.Value),
		IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
		ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)),
	}).SignedString(h.AuthKey)
	if err != nil {
		t.Fatal(err)
	}
	rejected = request(http.MethodGet, "/api/user/urls", "", &http.Cookie{Name: userCookie, Value: expired})
	if rejected.Code != http.StatusUnauthorized {
		t.Fatalf("expired cookie: got status %d, want %d", rejected.Code, http.StatusUnauthorized)
	}
}
