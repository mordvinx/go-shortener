package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShortenBatchErrors(t *testing.T) {
	tests := []struct {
		name, body string
		want       int
		wantCall   bool
	}{
		{"invalid JSON", `[`, http.StatusBadRequest, false},
		{"empty batch", `[]`, http.StatusBadRequest, false},
		{"invalid URL rejects entire batch", `[{"correlation_id":"a","original_url":"https://example.com/"},{"correlation_id":"b","original_url":"relative"}]`, http.StatusBadRequest, false},
		{"storage failure", `[{"correlation_id":"a","original_url":"https://example.com/"}]`, http.StatusInternalServerError, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortener := &recordingShortener{err: errors.New("storage unavailable")}
			h := Handler{Base: "http://localhost:8080/", Shortener: shortener}
			w := httptest.NewRecorder()
			h.Router().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(tt.body)))
			if w.Code != tt.want || shortener.called != tt.wantCall {
				t.Fatalf("got status=%d, service called=%t; want %d, %t", w.Code, shortener.called, tt.want, tt.wantCall)
			}
		})
	}
}
