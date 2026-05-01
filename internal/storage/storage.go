package storage

import (
	"context"

	"mh/internal/domain"
)

// FavoriteStore persists and queries favorite bands.
type FavoriteStore interface {
	// Add inserts a favorite record when it does not already exist.
	Add(ctx context.Context, band domain.FavoriteBand) (bool, error)
	// List returns all persisted favorite bands.
	List(ctx context.Context) ([]domain.FavoriteBand, error)
	// RemoveByID deletes one favorite by band ID.
	RemoveByID(ctx context.Context, id string) (bool, error)
}
