package repository

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileRestoreAndDuplicate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.json")
	store, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "first", URL: "https://example.com/first"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "second", URL: "https://example.com/second"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "first", URL: "https://wrong.example"}); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("duplicate error=%v", err)
	}
	restored, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		if got, err := restored.Get(t.Context(), id); err != nil || got != "https://example.com/"+id {
			t.Errorf("Get(%q)=(%q,%v)", id, got, err)
		}
	}
	if restored.NextCounter() != 2 {
		t.Errorf("next counter=%d", restored.NextCounter())
	}
	if _, err := restored.Get(t.Context(), "unknown"); err == nil {
		t.Error("missing ID should return error")
	}
}

func TestFileRestoreMaximumSequence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.json")
	data := `{"uuid":"12","short_url":"a","original_url":"https://example.com/a"}
{"uuid":"3","short_url":"b","original_url":"https://example.com/b"}
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if store.NextCounter() != 12 {
		t.Fatalf("counter=%d, want 12", store.NextCounter())
	}
	if err := store.Save(t.Context(), Link{ID: "c", URL: "https://example.com/c"}); err != nil {
		t.Fatal(err)
	}
	restored, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if restored.NextCounter() != 13 {
		t.Errorf("counter=%d, want 13", restored.NextCounter())
	}
}

func TestFileRejectsInvalidData(t *testing.T) {
	for _, data := range []string{`{`, `{}`, `{"uuid":"bad","short_url":"a","original_url":"x"}`} {
		path := filepath.Join(t.TempDir(), "links.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewFile(path); err == nil {
			t.Errorf("accepted invalid file %s", data)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != data {
			t.Errorf("load changed invalid file: %q, %v", got, err)
		}
	}
}

func TestFileRestoreDuplicateReportsLoadError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.jsonl")
	data := `{"uuid":"1","short_url":"a","original_url":"https://example.com/a"}
{"uuid":"2","short_url":"a","original_url":"https://example.com/b"}
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := NewFile(path)
	if !errors.Is(err, ErrAlreadyExists) || !strings.Contains(err.Error(), "restore link from storage") {
		t.Fatalf("restore error = %v, want duplicate error with restore context", err)
	}
}

func TestFileWriteError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.json")
	store, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A directory prevents appending a record.
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "new", URL: "https://example.com/new"}); err == nil {
		t.Fatal("expected write error")
	}
	if _, err := store.Get(t.Context(), "new"); err == nil {
		t.Error("failed save became visible")
	}
	if store.NextCounter() != 0 {
		t.Error("failed save advanced counter")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "new", URL: "https://example.com/new"}); err != nil {
		t.Fatalf("retry save: %v", err)
	}
	restored, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := restored.Get(t.Context(), "new"); err != nil || got != "https://example.com/new" {
		t.Fatalf("restored link = %q, %v", got, err)
	}
	if restored.NextCounter() != 1 {
		t.Fatalf("restored counter = %d, want 1", restored.NextCounter())
	}
}

func TestFileReadError(t *testing.T) {
	if _, err := NewFile(t.TempDir()); err == nil {
		t.Error("expected error when reading a directory as a file")
	}
}

func TestFileAppendsJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.jsonl")
	// Preserve formatting of existing records: saving must append, not rewrite.
	original := "{\"uuid\": \"1\", \"short_url\": \"first\", \"original_url\": \"https://example.com/first\"}\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), Link{ID: "second", URL: "https://example.com/second"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), original) {
		t.Fatal("existing records were rewritten")
	}
	appended := strings.TrimPrefix(string(data), original)
	var record fileRecord
	if err := json.Unmarshal([]byte(appended), &record); err != nil {
		t.Fatal(err)
	}
	if record.ShortURL != "second" || record.UUID != "2" || !strings.HasSuffix(appended, "\n") {
		t.Fatalf("invalid appended record: %q", appended)
	}
}
