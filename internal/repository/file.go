package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
)

type fileRecord struct {
	UUID        string `json:"uuid"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

type File struct {
	mu     sync.Mutex
	path   string
	memory *Memory
	next   uint64
}

func NewFile(path string) (*File, error) {
	f := &File{path: path, memory: NewMemory()}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open storage: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	for {
		var record fileRecord
		if err := decoder.Decode(&record); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode storage: %w", err)
		}
		number, err := strconv.ParseUint(record.UUID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse storage sequence: %w", err)
		}
		if err := f.memory.Save(record.ShortURL, record.OriginalURL); err != nil {
			return nil, fmt.Errorf("restore link from storage: %w", err)
		}
		if number > f.next {
			f.next = number
		}
	}
	return f, nil
}

// NextCounter is passed to the service at startup, before serving requests.
// UUIDs start at 1, while generator counters start at 0.
func (f *File) NextCounter() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.next
}

func (f *File) Save(id, url string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.memory.Save(id, url); err != nil {
		return fmt.Errorf("save link to file storage: %w", err)
	}
	record := fileRecord{UUID: strconv.FormatUint(f.next+1, 10), ShortURL: id, OriginalURL: url}
	if err := f.appendRecord(record); err != nil {
		f.memory.remove(id)
		return err
	}
	f.next++
	return nil
}

func (f *File) appendRecord(record fileRecord) error {
	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open storage for append: %w", err)
	}
	encodeErr := json.NewEncoder(file).Encode(record)
	closeErr := file.Close()
	if encodeErr != nil {
		return fmt.Errorf("append storage: %w", encodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close storage: %w", closeErr)
	}
	return nil
}

func (f *File) Get(id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.memory.Get(id)
}
