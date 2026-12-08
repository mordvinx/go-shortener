package middleware

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

// MaxBodyBytes limits both compressed and decompressed request bodies.
const MaxBodyBytes int64 = 1 << 20 // 1 MiB, both compressed and decompressed.

// Gzip decodes gzip requests and compresses JSON and HTML responses when accepted.
func Gzip(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
				r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
				reader, err := gzip.NewReader(r.Body)
				if err != nil {
					gzipBodyError(w, err)
					return
				}
				body, err := io.ReadAll(http.MaxBytesReader(w, io.NopCloser(reader), MaxBodyBytes))
				reader.Close()
				if err != nil {
					gzipBodyError(w, err)
					return
				}
				r.Body.Close()
				r.Body = io.NopCloser(bytes.NewReader(body))
				r.ContentLength = int64(len(body))
				r.Header.Del("Content-Encoding")
				r.Header.Del("Content-Length")
			}

			// Responses can differ by Accept-Encoding, including the uncompressed variant.
			w.Header().Add("Vary", "Accept-Encoding")
			if !acceptsGzip(r.Header.Values("Accept-Encoding")) || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			wrapped := &gzipResponseWriter{ResponseWriter: w}
			defer func() {
				if wrapped.writer != nil {
					if err := wrapped.writer.Close(); err != nil {
						logger.Info("failed to close gzip response", zap.Error(err))
					}
				}
			}()
			next.ServeHTTP(wrapped, r)
		})
	}
}

func gzipBodyError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, "Invalid gzip body", http.StatusBadRequest)
}

func acceptsGzip(values []string) bool {
	wildcard := false
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			parts := strings.Split(item, ";")
			name := strings.ToLower(strings.TrimSpace(parts[0]))
			if name != "gzip" && name != "*" {
				continue
			}
			quality := 1.0
			for _, parameter := range parts[1:] {
				key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
				if ok && strings.EqualFold(key, "q") {
					parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
					if err != nil || !(parsed >= 0 && parsed <= 1) {
						quality = 0
					} else {
						quality = parsed
					}
				}
			}
			if name == "gzip" {
				return quality > 0
			}
			wildcard = quality > 0
		}
	}
	return wildcard
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if w.wroteHeader || (status >= 100 && status < 200 && status != http.StatusSwitchingProtocols) {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.wroteHeader = true
	contentType, _, _ := mime.ParseMediaType(w.Header().Get("Content-Type"))
	if (contentType == "application/json" || contentType == "text/html") &&
		w.Header().Get("Content-Encoding") == "" && status >= 200 &&
		status != http.StatusNoContent && status != http.StatusNotModified {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
		w.writer = gzip.NewWriter(w.ResponseWriter)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *gzipResponseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", http.DetectContentType(body))
		}
		w.WriteHeader(http.StatusOK)
	}
	if w.writer != nil {
		return w.writer.Write(body)
	}
	return w.ResponseWriter.Write(body)
}
