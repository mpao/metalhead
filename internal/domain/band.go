package domain

import "time"

// BandCandidate represents a band candidate resolved from Metal Archives search.
type BandCandidate struct {
	Country string `json:"country"`
	Genre   string `json:"genre"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
}

// FavoriteBand represents a persisted favorite band record.
type FavoriteBand struct {
	AddedAt time.Time `json:"added_at"`
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	URL     string    `json:"url"`
}

// LatestRelease contains the most recent release data for a band.
type LatestRelease struct {
	AlbumName string
	Type      string
	Year      string
}

// LineupMember represents one current lineup member and their roles.
type LineupMember struct {
	Name  string
	Roles string
}

// BandInfo contains detailed information shown by the info command.
//
// Metadata fields and collections stay visually separated for readability.
//
//nolint:govet // Field order is intentionally grouped by semantic sections.
type BandInfo struct {
	Country     string
	Discography []LatestRelease
	Lineup      []LineupMember
	Status      string
}

// FavoritesFile defines the on-disk JSON format for favorites persistence.
type FavoritesFile struct {
	Favorites []FavoriteBand `json:"favorites"`
	Version   int            `json:"version"`
}
