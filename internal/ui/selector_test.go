package ui

import (
	"strings"
	"testing"

	"mh/internal/domain"
)

// TestSelectFavoriteForRemovalSelect verifies successful favorite selection.
func TestSelectFavoriteForRemovalSelect(t *testing.T) {
	t.Parallel()

	favorites := []domain.FavoriteBand{
		{ID: "39", Name: "Nightwish"},
		{ID: "165", Name: "Opeth"},
	}

	selector := NewSelector(strings.NewReader("2\n"), &strings.Builder{})
	got, canceled, err := selector.SelectFavoriteForRemoval(favorites)
	if err != nil {
		t.Fatalf("unexpected select error: %v", err)
	}
	if canceled {
		t.Fatalf("expected canceled=false")
	}
	if got.ID != "165" {
		t.Fatalf("unexpected selected ID: %q", got.ID)
	}
}

// TestSelectFavoriteForRemovalCancel verifies cancel option handling.
func TestSelectFavoriteForRemovalCancel(t *testing.T) {
	t.Parallel()

	favorites := []domain.FavoriteBand{{ID: "39", Name: "Nightwish"}}

	selector := NewSelector(strings.NewReader("0\n"), &strings.Builder{})
	_, canceled, err := selector.SelectFavoriteForRemoval(favorites)
	if err != nil {
		t.Fatalf("unexpected cancel error: %v", err)
	}
	if !canceled {
		t.Fatalf("expected canceled=true")
	}
}

// TestSelectFavoriteForRemovalRetriesInvalid verifies invalid input retries.
func TestSelectFavoriteForRemovalRetriesInvalid(t *testing.T) {
	t.Parallel()

	favorites := []domain.FavoriteBand{{ID: "39", Name: "Nightwish"}}

	selector := NewSelector(strings.NewReader("x\n1\n"), &strings.Builder{})
	got, canceled, err := selector.SelectFavoriteForRemoval(favorites)
	if err != nil {
		t.Fatalf("unexpected retry error: %v", err)
	}
	if canceled {
		t.Fatalf("expected canceled=false after retry")
	}
	if got.ID != "39" {
		t.Fatalf("unexpected selected ID after retry: %q", got.ID)
	}
}

// TestSelectFavoriteForInfoSelect verifies successful favorite selection for info.
func TestSelectFavoriteForInfoSelect(t *testing.T) {
	t.Parallel()

	favorites := []domain.FavoriteBand{
		{ID: "39", Name: "Nightwish"},
		{ID: "165", Name: "Opeth"},
	}

	selector := NewSelector(strings.NewReader("1\n"), &strings.Builder{})
	got, canceled, err := selector.SelectFavoriteForInfo(favorites)
	if err != nil {
		t.Fatalf("unexpected select error: %v", err)
	}
	if canceled {
		t.Fatalf("expected canceled=false")
	}
	if got.ID != "39" {
		t.Fatalf("unexpected selected ID: %q", got.ID)
	}
}

// TestSelectFavoriteForInfoCancel verifies cancel option handling for info.
func TestSelectFavoriteForInfoCancel(t *testing.T) {
	t.Parallel()

	favorites := []domain.FavoriteBand{{ID: "39", Name: "Nightwish"}}

	selector := NewSelector(strings.NewReader("0\n"), &strings.Builder{})
	_, canceled, err := selector.SelectFavoriteForInfo(favorites)
	if err != nil {
		t.Fatalf("unexpected cancel error: %v", err)
	}
	if !canceled {
		t.Fatalf("expected canceled=true")
	}
}
