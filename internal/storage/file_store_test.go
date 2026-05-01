package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"mh/internal/domain"
)

// TestFileStoreAdd verifies initial insert and duplicate handling.
func TestFileStoreAdd(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewFileStore(filepath.Join(dir, "preferences.json"))

	band := domain.FavoriteBand{
		ID:      "125",
		Name:    "Metallica",
		URL:     "https://www.metal-archives.com/bands/Metallica/125",
		AddedAt: time.Now().UTC(),
	}

	added, err := store.Add(context.Background(), band)
	if err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}

	if !added {
		t.Fatalf("expected first insertion to be added")
	}

	added, err = store.Add(context.Background(), band)
	if err != nil {
		t.Fatalf("unexpected duplicate add error: %v", err)
	}

	if added {
		t.Fatalf("expected duplicate insertion to return added=false")
	}
}

// TestFileStoreList verifies that stored favorites are returned by List.
//
//nolint:gocyclo // Test assertions are intentionally explicit for failure diagnostics.
func TestFileStoreList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewFileStore(filepath.Join(dir, "preferences.json"))

	band := domain.FavoriteBand{
		ID:      "39",
		Name:    "Nightwish",
		URL:     "https://www.metal-archives.com/bands/Nightwish/39",
		AddedAt: time.Now().UTC(),
	}

	_, err := store.Add(context.Background(), band)
	if err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}

	got, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("unexpected list error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected one band in list, got %d", len(got))
	}

	if got[0].ID != band.ID || got[0].Name != band.Name {
		t.Fatalf("unexpected listed band: %#v", got[0])
	}
}

// TestFileStoreRemoveByID verifies that one favorite can be removed by ID.
//
//nolint:gocyclo // Test assertions are intentionally explicit for failure diagnostics.
func TestFileStoreRemoveByID(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewFileStore(filepath.Join(dir, "preferences.json"))

	first := domain.FavoriteBand{
		ID:      "39",
		Name:    "Nightwish",
		URL:     "https://www.metal-archives.com/bands/Nightwish/39",
		AddedAt: time.Now().UTC(),
	}
	second := domain.FavoriteBand{
		ID:      "165",
		Name:    "Opeth",
		URL:     "https://www.metal-archives.com/bands/Opeth/165",
		AddedAt: time.Now().UTC(),
	}

	if _, err := store.Add(context.Background(), first); err != nil {
		t.Fatalf("unexpected add first error: %v", err)
	}
	if _, err := store.Add(context.Background(), second); err != nil {
		t.Fatalf("unexpected add second error: %v", err)
	}

	removed, err := store.RemoveByID(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("unexpected remove error: %v", err)
	}
	if !removed {
		t.Fatalf("expected removal to return removed=true")
	}

	got, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("unexpected list error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected one remaining favorite, got %d", len(got))
	}
	if got[0].ID != second.ID {
		t.Fatalf("unexpected remaining favorite ID: %q", got[0].ID)
	}
}

// TestFileStoreRemoveByIDMissing verifies missing IDs are handled without errors.
func TestFileStoreRemoveByIDMissing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewFileStore(filepath.Join(dir, "preferences.json"))

	removed, err := store.RemoveByID(context.Background(), "does-not-exist")
	if err != nil {
		t.Fatalf("unexpected remove missing error: %v", err)
	}
	if removed {
		t.Fatalf("expected removed=false for missing ID")
	}
}
