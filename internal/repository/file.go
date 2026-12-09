package repository

import (
	"bytes"
	"context"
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
		if err := f.memory.Save(context.Background(), record.ShortURL, record.OriginalURL); err != nil {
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

func (f *File) Save(ctx context.Context, id, url string) error {
	_, err := f.SaveBatch(ctx, []Link{{ID: id, URL: url}})
	return err
}

func (f *File) SaveBatch(ctx context.Context, links []Link) ([]string, error) {
	if len(links) == 0 {
		return nil, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ids, err := f.memory.SaveBatch(ctx, links)
	if err != nil {
		return nil, fmt.Errorf("save links to file storage: %w", err)
	}

	if err := f.appendRecords(links); err != nil {
		f.memory.removeBatch(links)
		return nil, err
	}
	f.next += uint64(len(links))
	return ids, nil
}

func (f *File) appendRecords(links []Link) error {
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	for i, link := range links {
		record := fileRecord{UUID: strconv.FormatUint(f.next+uint64(i)+1, 10), ShortURL: link.ID, OriginalURL: link.URL}
		if err := encoder.Encode(record); err != nil {
			return fmt.Errorf("encode storage record: %w", err)
		}
	}

	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open storage for append: %w", err)
	}
	_, writeErr := file.Write(data.Bytes())
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("append storage: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close storage: %w", closeErr)
	}
	return nil
}

func (f *File) Get(ctx context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.memory.Get(ctx, id)
}
