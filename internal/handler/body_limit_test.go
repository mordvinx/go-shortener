package handler

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mordvinx/go-shortener/internal/middleware"
	"github.com/mordvinx/go-shortener/internal/repository"
	"github.com/mordvinx/go-shortener/internal/service"
)

func TestRequestBodyLimit(t *testing.T) {
	for _, path := range []string{"/", "/api/shorten"} {
		for _, compressed := range []bool{false, true} {
			for _, extra := range []int{0, 1} {
				t.Run(fmt.Sprintf("%s/gzip=%t/extra=%d", path, compressed, extra), func(t *testing.T) {
					prefix := "https://example.com/"
					padding := "a"
					if path == "/api/shorten" {
						prefix = `{"url":"` + prefix + `"}`
						padding = " "
					}
					body := []byte(prefix + strings.Repeat(padding, int(middleware.MaxBodyBytes)+extra-len(prefix)))
					if compressed {
						var encoded bytes.Buffer
						writer := gzip.NewWriter(&encoded)
						if _, err := writer.Write(body); err != nil {
							t.Fatal(err)
						}
						if err := writer.Close(); err != nil {
							t.Fatal(err)
						}
						body = encoded.Bytes()
					}
					shortener := &recordingShortener{}
					h := &Handler{Base: "http://localhost:8080", Shortener: shortener}
					req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
					if compressed {
						req.Header.Set("Content-Encoding", "gzip")
					}
					response := httptest.NewRecorder()
					h.Router().ServeHTTP(response, req)
					want := http.StatusCreated
					if extra > 0 {
						want = http.StatusRequestEntityTooLarge
					} else if path == "/" {
						want = http.StatusBadRequest
					}
					if response.Code != want {
						t.Fatalf("status=%d, want %d", response.Code, want)
					}
					if shortener.called != (want == http.StatusCreated) {
						t.Fatalf("Shorten called=%t", shortener.called)
					}
				})
			}
		}
	}
}

func TestOriginalURLLengthLimit(t *testing.T) {
	const prefix = "https://example.com/"
	atLimit := prefix + strings.Repeat("é", (2048-len(prefix))/2)
	atLimit += strings.Repeat("a", 2048-len(atLimit))
	for _, endpoint := range []struct {
		path   string
		format string
	}{
		{"/", "%s"},
		{"/api/shorten", `{"url":"%s"}`},
		{"/api/shorten/batch", `[{"correlation_id":"1","original_url":"%s"}]`},
	} {
		t.Run(endpoint.path, func(t *testing.T) {
			h := &Handler{Base: "http://localhost:8080", Shortener: service.NewShortener(repository.NewMemory(), 0)}
			router := h.Router()
			for _, tc := range []struct {
				url    string
				status int
			}{
				{atLimit, http.StatusCreated},
				{atLimit + "a", http.StatusBadRequest},
			} {
				req := httptest.NewRequest(http.MethodPost, endpoint.path, strings.NewReader(fmt.Sprintf(endpoint.format, tc.url)))
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				if response.Code != tc.status {
					t.Errorf("URL of %d bytes: status=%d, want %d", len(tc.url), response.Code, tc.status)
				}
			}
		})
	}
}
