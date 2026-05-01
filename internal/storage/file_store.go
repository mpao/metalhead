package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"mh/internal/domain"
)

const favoritesVersion = 1

// FileStore persists favorites in a local JSON file.
type FileStore struct {
	path string
}

// NewFileStore creates a JSON-backed favorite store.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Add inserts a favorite if the same band ID is not already present.
func (s *FileStore) Add(ctx context.Context, band domain.FavoriteBand) (bool, error) {
	_ = ctx

	data, err := s.load()
	if err != nil {
		return false, err
	}

	if containsBand(data, band.ID) {
		return false, nil
	}

	data.Favorites = append(data.Favorites, band)

	err = s.save(data)
	if err != nil {
		return false, err
	}

	return true, nil
}

// List loads and returns all persisted favorites.
func (s *FileStore) List(ctx context.Context) ([]domain.FavoriteBand, error) {
	_ = ctx

	data, err := s.load()
	if err != nil {
		return nil, err
	}

	result := make([]domain.FavoriteBand, len(data.Favorites))
	copy(result, data.Favorites)

	return result, nil
}

// RemoveByID deletes one favorite band by ID if it exists.
func (s *FileStore) RemoveByID(ctx context.Context, id string) (bool, error) {
	_ = ctx

	data, err := s.load()
	if err != nil {
		return false, err
	}

	index := indexOfBand(data.Favorites, id)
	if index < 0 {
		return false, nil
	}

	data.Favorites = append(data.Favorites[:index], data.Favorites[index+1:]...)
	if err := s.save(data); err != nil {
		return false, err
	}

	return true, nil
}

// load reads and decodes favorites from disk, creating an empty model when absent.
func (s *FileStore) load() (domain.FavoritesFile, error) {
	if s.path == "" {
		return domain.FavoritesFile{}, fmt.Errorf("favorites path is empty")
	}

	raw, err := s.readRawFavorites()
	if err != nil {
		return domain.FavoritesFile{}, err
	}

	return decodeFavorites(raw)
}

// save writes favorites using an atomic temp-file swap.
func (s *FileStore) save(data domain.FavoritesFile) error {
	err := os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err != nil {
		return fmt.Errorf("create favorites directory: %w", err)
	}

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode favorites file: %w", err)
	}

	tmpPath := s.path + ".tmp"
	err = os.WriteFile(tmpPath, append(encoded, '\n'), 0o600)
	if err != nil {
		return fmt.Errorf("write temp favorites file: %w", err)
	}

	err = os.Rename(tmpPath, s.path)
	if err != nil {
		return fmt.Errorf("replace favorites file: %w", err)
	}

	return nil
}

// containsBand checks if a band ID is already persisted.
func containsBand(data domain.FavoritesFile, id string) bool {
	for _, favorite := range data.Favorites {
		if favorite.ID == id {
			return true
		}
	}

	return false
}

// indexOfBand returns the index for one favorite band ID or -1 when not found.
func indexOfBand(favorites []domain.FavoriteBand, id string) int {
	for i, favorite := range favorites {
		if favorite.ID == id {
			return i
		}
	}

	return -1
}

// readRawFavorites reads persisted JSON bytes and handles the file-not-found case.
func (s *FileStore) readRawFavorites() ([]byte, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		empty := domain.FavoritesFile{Version: favoritesVersion, Favorites: []domain.FavoriteBand{}}
		encoded, encodeErr := json.Marshal(empty)
		if encodeErr != nil {
			return nil, fmt.Errorf("encode empty favorites: %w", encodeErr)
		}

		return encoded, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read favorites file: %w", err)
	}

	return raw, nil
}

// decodeFavorites decodes JSON bytes into a normalized favorites model.
func decodeFavorites(raw []byte) (domain.FavoritesFile, error) {
	var data domain.FavoritesFile
	err := json.Unmarshal(raw, &data)
	if err != nil {
		return domain.FavoritesFile{}, fmt.Errorf("decode favorites file: %w", err)
	}

	if data.Version == 0 {
		data.Version = favoritesVersion
	}

	if data.Favorites == nil {
		data.Favorites = []domain.FavoriteBand{}
	}

	return data, nil
}
