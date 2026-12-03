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
)

func TestRequestBodyLimit(t *testing.T) {
	for _, path := range []string{"/", "/api/shorten"} {
		for _, compressed := range []bool{false, true} {
			for _, extra := range []int{0, 1} {
				t.Run(fmt.Sprintf("%s/gzip=%t/extra=%d", path, compressed, extra), func(t *testing.T) {
					prefix, suffix := "https://example.com/", ""
					if path == "/api/shorten" {
						prefix, suffix = `{"url":"`+prefix, `"}`
					}
					body := []byte(prefix + strings.Repeat("a", int(middleware.MaxBodyBytes)+extra-len(prefix)-len(suffix)) + suffix)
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
					}
					if response.Code != want {
						t.Fatalf("status=%d, want %d", response.Code, want)
					}
					if shortener.called != (extra == 0) {
						t.Fatalf("Shorten called=%t", shortener.called)
					}
				})
			}
		}
	}
}
