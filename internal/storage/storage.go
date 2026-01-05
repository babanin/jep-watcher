package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type JEPEntry struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Type      string    `json:"type"`
	Component string    `json:"component"`
	URL       string    `json:"url"`
	LastCheck time.Time `json:"last_check"`
}

type JEPContent struct {
	Number      int               `json:"number"`
	Title       string            `json:"title"`
	Metadata    map[string]string `json:"metadata"`
	Content     string            `json:"content"`
	ContentHash string            `json:"content_hash"`
	Created     time.Time         `json:"created"`
	Updated     time.Time         `json:"updated"`
	FetchedAt   time.Time         `json:"fetched_at"`
}

type JEPIndex struct {
	JEPs      map[int]*JEPEntry `json:"jeps"`
	UpdatedAt time.Time         `json:"updated_at"`
}

type Storage struct {
	dataDir string
}

func New(dataDir string) (*Storage, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	jepsDir := filepath.Join(dataDir, "jeps")
	if err := os.MkdirAll(jepsDir, 0755); err != nil {
		return nil, fmt.Errorf("create jeps dir: %w", err)
	}
	return &Storage{dataDir: dataDir}, nil
}

func (s *Storage) indexPath() string {
	return filepath.Join(s.dataDir, "jeps.json")
}

func (s *Storage) jepPath(number int) string {
	return filepath.Join(s.dataDir, "jeps", fmt.Sprintf("%d.json", number))
}

func (s *Storage) LoadIndex() (*JEPIndex, error) {
	path := s.indexPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &JEPIndex{JEPs: make(map[int]*JEPEntry)}, nil
		}
		return nil, fmt.Errorf("read index: %w", err)
	}

	var index JEPIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("unmarshal index: %w", err)
	}

	if index.JEPs == nil {
		index.JEPs = make(map[int]*JEPEntry)
	}

	return &index, nil
}

func (s *Storage) SaveIndex(index *JEPIndex) error {
	index.UpdatedAt = time.Now()

	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal index: %w", err)
	}

	return s.atomicWrite(s.indexPath(), data)
}

func (s *Storage) LoadJEP(number int) (*JEPContent, error) {
	path := s.jepPath(number)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read jep %d: %w", number, err)
	}

	var jep JEPContent
	if err := json.Unmarshal(data, &jep); err != nil {
		return nil, fmt.Errorf("unmarshal jep %d: %w", number, err)
	}

	return &jep, nil
}

func (s *Storage) SaveJEP(jep *JEPContent) error {
	data, err := json.MarshalIndent(jep, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal jep %d: %w", jep.Number, err)
	}

	return s.atomicWrite(s.jepPath(jep.Number), data)
}

func (s *Storage) DeleteJEP(number int) error {
	path := s.jepPath(number)
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete jep %d: %w", number, err)
	}
	return nil
}

func (s *Storage) atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	defer func() {
		if tmpPath != "" {
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}

	tmpPath = ""
	return nil
}

func (s *Storage) HasIndex() bool {
	_, err := os.Stat(s.indexPath())
	return err == nil
}
