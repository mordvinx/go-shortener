package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStorageSurvivesRestart(t *testing.T) {
	binaryPath := filepath.Join(t.TempDir(), "shortener")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binaryPath, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	for _, mode := range []string{"flag", "environment", "environment overrides flag", "empty environment preserves flag"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "shortener.json")
			var args, env []string
			switch mode {
			case "empty environment preserves flag":
				path = filepath.Join(dir, "flag.json")
				args = []string{"-f", path}
				env = []string{"FILE_STORAGE_PATH="}
			case "flag":
				path = filepath.Join(dir, "flag.json")
				args = []string{"-f", path}
			case "environment":
				path = filepath.Join(dir, "env.json")
				env = []string{"FILE_STORAGE_PATH=" + path}
			case "environment overrides flag":
				path = filepath.Join(dir, "env.json")
				args = []string{"-f", filepath.Join(dir, "unused.json")}
				env = []string{"FILE_STORAGE_PATH=" + path}
			}
			address, stop := startStorageServer(t, binaryPath, dir, args, env)
			first := createStoredLink(t, address, "https://example.com/first", false)
			firstCounter := linkCounter(t, first)
			batch := createStoredBatch(t, address)
			stop()
			// Explicitly reopen the expected file, proving which path was selected.
			address, stop = startStorageServer(t, binaryPath, dir, []string{"-f", path}, nil)
			assertStoredLink(t, address, first, "https://example.com/first")
			for i, link := range batch {
				assertStoredLink(t, address, link, batchOriginals[i])
			}
			second := createStoredLink(t, address, "https://example.com/second", true)
			if got := linkCounter(t, second); got <= firstCounter {
				t.Fatalf("counter did not advance: %d <= %d", got, firstCounter)
			}
			stop()
			address, stop = startStorageServer(t, binaryPath, dir, []string{"-f", path}, nil)
			defer stop()
			assertStoredLink(t, address, first, "https://example.com/first")
			assertStoredLink(t, address, second, "https://example.com/second")
		})
	}
	t.Run("file preserves link ownership", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "owned.jsonl")
		checkStoredOwnership(t, binaryPath, dir, []string{"-f", path})
	})
	t.Run("memory without configured storage", func(t *testing.T) {
		dir := t.TempDir()
		address, stop := startStorageServer(t, binaryPath, dir, nil, nil)
		const original = "https://example.com/in-memory"
		link := createStoredLink(t, address, original, false)
		assertStoredLink(t, address, link, original)
		batch := createStoredBatch(t, address)
		for i, short := range batch {
			assertStoredLink(t, address, short, batchOriginals[i])
		}
		stop()

		address, stop = startStorageServer(t, binaryPath, dir, nil, nil)
		defer stop()
		assertMissingLink(t, address, link)
		if _, err := os.Stat(filepath.Join(dir, "shortener.json")); !os.IsNotExist(err) {
			t.Fatalf("unexpected default storage file: %v", err)
		}
	})
	t.Run("postgres takes precedence and persists", func(t *testing.T) {
		dsn := os.Getenv("SHORTENER_TEST_DATABASE_DSN")
		if dsn == "" {
			t.Skip("set SHORTENER_TEST_DATABASE_DSN to an empty test database")
		}
		dir := t.TempDir()
		// A directory is an invalid file path. Startup succeeds only if PostgreSQL takes precedence.
		args := []string{"-d", dsn, "-f", dir}
		address, stop := startStorageServer(t, binaryPath, dir, args, nil)
		const original = "https://example.com/in-postgres"
		link := createStoredLink(t, address, original, false)
		batch := createStoredBatch(t, address)
		stop()

		address, stop = startStorageServer(t, binaryPath, dir, args, nil)
		defer stop()
		assertStoredLink(t, address, link, original)
		assertDuplicateLink(t, address, original, "http://"+address+link[strings.LastIndex(link, "/"):])
		for i, short := range batch {
			assertStoredLink(t, address, short, batchOriginals[i])
		}
		for i, short := range createStoredBatch(t, address) {
			want := "http://" + address + batch[i][strings.LastIndex(batch[i], "/"):]
			if short != want {
				t.Fatalf("repeated batch URL=%q, want %q", short, want)
			}
		}
		second := createStoredLink(t, address, "https://example.com/another-postgres-link", true)
		if linkCounter(t, second) <= linkCounter(t, batch[len(batch)-1]) {
			t.Fatal("counter did not advance after restart")
		}
		assertMissingLink(t, address, "unknown-id")
		stop()
		checkStoredOwnership(t, binaryPath, dir, args)
	})
}

func checkStoredOwnership(t *testing.T, binaryPath, dir string, args []string) {
	t.Helper()
	env := []string{"AUTH_SECRET=integration-test-only-key"}
	address, stop := startStorageServer(t, binaryPath, dir, args, env)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: time.Second}
	const original = "https://example.com/owned-url"
	created, err := client.Post("http://"+address+"/", "text/plain", strings.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	short, readErr := io.ReadAll(created.Body)
	created.Body.Close()
	if created.StatusCode != http.StatusCreated || readErr != nil {
		t.Fatalf("create owned URL: status=%d, error=%v", created.StatusCode, readErr)
	}
	stop()

	address, stop = startStorageServer(t, binaryPath, dir, args, env)
	res, err := client.Get("http://" + address + "/api/user/urls")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list after restart: status=%d", res.StatusCode)
	}
	var links []struct {
		Short    string `json:"short_url"`
		Original string `json:"original_url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&links); err != nil {
		t.Fatal(err)
	}
	createdURL, err := url.Parse(string(short))
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Original != original || links[0].Short != "http://"+address+createdURL.Path {
		t.Fatalf("unexpected owned URLs after restart: %+v", links)
	}

	const otherOriginal = "https://example.com/other-owner"
	otherURL := createStoredLink(t, address, otherOriginal, false)
	otherID := otherURL[strings.LastIndex(otherURL, "/")+1:]
	ownerID := strings.TrimPrefix(createdURL.Path, "/")

	second, err := client.Post("http://"+address+"/", "text/plain", strings.NewReader("https://example.com/second-owned-url"))
	if err != nil {
		t.Fatal(err)
	}
	secondShort, readErr := io.ReadAll(second.Body)
	second.Body.Close()
	if second.StatusCode != http.StatusCreated || readErr != nil {
		t.Fatalf("create second owned URL: status=%d, error=%v", second.StatusCode, readErr)
	}
	secondURL, err := url.Parse(string(secondShort))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal([]string{ownerID, strings.TrimPrefix(secondURL.Path, "/"), otherID, "unknown-id"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		payload string
		status  int
	}{
		{payload: `["`, status: http.StatusBadRequest},
		{payload: string(payload), status: http.StatusAccepted},
	} {
		req, err := http.NewRequest(http.MethodDelete, "http://"+address+"/api/user/urls", strings.NewReader(tc.payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		deletion, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		deletion.Body.Close()
		if deletion.StatusCode != tc.status {
			t.Fatalf("delete: status=%d, want %d", deletion.StatusCode, tc.status)
		}
	}

	assertDeletedLink(t, address, createdURL.Path)
	assertDeletedLink(t, address, secondURL.Path)
	assertStoredLink(t, address, otherURL, otherOriginal)
	list, err := client.Get("http://" + address + "/api/user/urls")
	if err != nil {
		t.Fatal(err)
	}
	list.Body.Close()
	if list.StatusCode != http.StatusNoContent {
		t.Fatalf("list after deletion: status=%d, want 204", list.StatusCode)
	}

	stop()
	address, stop = startStorageServer(t, binaryPath, dir, args, env)
	defer stop()
	assertDeletedLink(t, address, createdURL.Path)
	assertDeletedLink(t, address, secondURL.Path)
	assertStoredLink(t, address, otherURL, otherOriginal)
}

func assertDeletedLink(t *testing.T, address, path string) {
	t.Helper()
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	deadline := time.Now().Add(3 * time.Second)
	for {
		res, err := client.Get("http://" + address + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode == http.StatusGone {
			return
		}
		if res.StatusCode != http.StatusTemporaryRedirect || time.Now().After(deadline) {
			t.Fatalf("resolve deleted URL: status=%d, want 410", res.StatusCode)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assertDuplicateLink(t *testing.T, address, original, want string) {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	for _, endpoint := range []string{"/", "/api/shorten"} {
		body, contentType := original, "text/plain"
		if endpoint != "/" {
			raw, err := json.Marshal(map[string]string{"url": original})
			if err != nil {
				t.Fatal(err)
			}
			body, contentType = string(raw), "application/json"
		}
		resp, err := client.Post("http://"+address+endpoint, contentType, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict || resp.Header.Get("Content-Type") != contentType {
			t.Fatalf("duplicate %s: status=%d, Content-Type=%q", endpoint, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if endpoint == "/" {
			got, err := io.ReadAll(resp.Body)
			if err != nil || string(got) != want {
				t.Fatalf("duplicate plain result=%q, err=%v, want %q", got, err, want)
			}
		} else {
			var got struct {
				Result string `json:"result"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || got.Result != want {
				t.Fatalf("duplicate JSON result=%q, err=%v, want %q", got.Result, err, want)
			}
		}
	}
}

var batchOriginals = [2]string{"https://example.com/batch-a", "https://example.com/batch-b"}

func createStoredBatch(t *testing.T, address string) []string {
	t.Helper()
	payload := []map[string]string{
		{"correlation_id": "a", "original_url": batchOriginals[0]},
		{"correlation_id": "b", "original_url": batchOriginals[1]},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: time.Second}
	response, err := client.Post("http://"+address+"/api/shorten/batch", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated || response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("batch: status=%d, Content-Type=%q", response.StatusCode, response.Header.Get("Content-Type"))
	}
	var items []struct {
		CorrelationID string `json:"correlation_id"`
		ShortURL      string `json:"short_url"`
	}
	if err := json.NewDecoder(response.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) != len(payload) {
		t.Fatalf("batch returned %d results, want %d", len(items), len(payload))
	}
	links := make([]string, len(items))
	for i, item := range items {
		if item.CorrelationID != payload[i]["correlation_id"] || !strings.HasPrefix(item.ShortURL, "http://"+address+"/") {
			t.Fatalf("unexpected batch item: %+v", item)
		}
		links[i] = item.ShortURL
	}
	return links
}

func assertMissingLink(t *testing.T, address, link string) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	response, err := client.Get("http://" + address + "/" + strings.TrimPrefix(u.Path, "/"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing link status=%d, want 404", response.StatusCode)
	}
}

func startStorageServer(t *testing.T, binaryPath, dir string, args, env []string) (string, func()) {
	t.Helper()
	address := freeAddress(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	cmd := exec.CommandContext(ctx, binaryPath, append([]string{"-a", address, "-b", "http://" + address}, args...)...)
	cmd.Dir = dir
	for _, item := range os.Environ() {
		if !strings.HasPrefix(item, "SERVER_ADDRESS=") && !strings.HasPrefix(item, "BASE_URL=") && !strings.HasPrefix(item, "FILE_STORAGE_PATH=") && !strings.HasPrefix(item, "DATABASE_DSN=") && !strings.HasPrefix(item, "AUTH_SECRET=") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	logFile, err := os.CreateTemp(dir, "server-*.log")
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		cancel()
		logFile.Close()
		t.Fatal(err)
	}
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	var once sync.Once
	stop := func() { once.Do(func() { cancel(); <-done; logFile.Close() }) }
	t.Cleanup(stop)
	client := &http.Client{Timeout: time.Second}
	for {
		select {
		case <-done:
			logs, _ := os.ReadFile(logFile.Name())
			t.Fatalf("server exited: %v\n%s", waitErr, logs)
		default:
		}
		response, err := client.Get("http://" + address + "/")
		if err == nil {
			response.Body.Close()
			return address, stop
		}
		select {
		case <-ctx.Done():
			t.Fatalf("server not ready: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func createStoredLink(t *testing.T, address, original string, asJSON bool) string {
	t.Helper()
	endpoint, contentType, body := "/", "text/plain", original
	if asJSON {
		endpoint = "/api/shorten"
		contentType = "application/json"
		data, _ := json.Marshal(map[string]string{"url": original})
		body = string(data)
	}
	client := &http.Client{Timeout: time.Second}
	response, err := client.Post("http://"+address+endpoint, contentType, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d body=%q", response.StatusCode, data)
	}
	if asJSON {
		var result struct {
			Result string `json:"result"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result.Result
	}
	return string(data)
}

func assertStoredLink(t *testing.T, address, short, original string) {
	t.Helper()
	parsed, err := url.Parse(short)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("http://" + address + parsed.Path)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusTemporaryRedirect || response.Header.Get("Location") != original {
		t.Fatalf("resolve status=%d location=%q", response.StatusCode, response.Header.Get("Location"))
	}
}

func linkCounter(t *testing.T, short string) uint64 {
	t.Helper()
	parsed, err := url.Parse(short)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(parsed.Path, "/")
	if len(id) < 6 {
		t.Fatalf("invalid ID %q", id)
	}
	data, err := base64.RawURLEncoding.DecodeString(id[4:])
	if err != nil || len(data) > 8 {
		t.Fatalf("invalid counter %q", id)
	}
	var padded [8]byte
	copy(padded[8-len(data):], data)
	return binary.BigEndian.Uint64(padded[:])
}
