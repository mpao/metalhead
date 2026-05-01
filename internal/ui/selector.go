package ui

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"mh/internal/domain"
)

// Selector provides interactive band selection for ambiguous search results.
type Selector struct {
	in  io.Reader
	out io.Writer
}

type favoritePromptConfig struct {
	Header           string
	Prompt           string
	PromptErrContext string
}

// NewSelector builds a selector using the provided input and output streams.
func NewSelector(in io.Reader, out io.Writer) *Selector {
	return &Selector{in: in, out: out}
}

// Select asks the user to choose one band candidate from a numbered list.
func (s *Selector) Select(candidates []domain.BandCandidate) (domain.BandCandidate, error) {
	if len(candidates) == 0 {
		return domain.BandCandidate{}, fmt.Errorf("no candidates to select")
	}

	if err := s.printCandidates(candidates); err != nil {
		return domain.BandCandidate{}, err
	}

	reader := bufio.NewReader(s.in)
	return s.selectFromReader(reader, candidates)
}

// SelectFavoriteForRemoval asks the user to choose one saved favorite to remove.
func (s *Selector) SelectFavoriteForRemoval(
	favorites []domain.FavoriteBand,
) (domain.FavoriteBand, bool, error) {
	return s.selectFavoriteWithPrompt(
		favorites,
		favoritePromptConfig{
			Header:           "Select one band to remove:\n",
			Prompt:           "Select a band to remove (0 to cancel): ",
			PromptErrContext: "write removal prompt",
		},
	)
}

// SelectFavoriteForInfo asks the user to choose one saved favorite to inspect.
func (s *Selector) SelectFavoriteForInfo(
	favorites []domain.FavoriteBand,
) (domain.FavoriteBand, bool, error) {
	return s.selectFavoriteWithPrompt(
		favorites,
		favoritePromptConfig{
			Header:           "Select one favorite band:\n",
			Prompt:           "Select a band to inspect (0 to cancel): ",
			PromptErrContext: "write info prompt",
		},
	)
}

// selectFavoriteWithPrompt asks the user to choose one favorite with custom prompt labels.
//
//nolint:gocyclo // Interactive prompt loop requires explicit validation branches for UX clarity.
func (s *Selector) selectFavoriteWithPrompt(
	favorites []domain.FavoriteBand,
	config favoritePromptConfig,
) (domain.FavoriteBand, bool, error) {
	if len(favorites) == 0 {
		return domain.FavoriteBand{}, false, fmt.Errorf("no favorites to select")
	}

	if err := s.printFavoriteCandidatesWithHeader(favorites, config.Header); err != nil {
		return domain.FavoriteBand{}, false, err
	}

	reader := bufio.NewReader(s.in)
	for {
		if _, err := io.WriteString(s.out, config.Prompt); err != nil {
			return domain.FavoriteBand{}, false, fmt.Errorf("%s: %w", config.PromptErrContext, err)
		}

		line, err := readSelectionLine(reader)
		if err != nil {
			return domain.FavoriteBand{}, false, err
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "0" {
			return domain.FavoriteBand{}, true, nil
		}

		choice, err := parseIndex(trimmed, len(favorites))
		if err != nil {
			_, _ = io.WriteString(s.out, err.Error()+"\n")
			continue
		}

		return favorites[choice], false, nil
	}
}

// selectFromReader keeps prompting until the user provides a valid selection.
func (s *Selector) selectFromReader(
	reader *bufio.Reader,
	candidates []domain.BandCandidate,
) (domain.BandCandidate, error) {
	for {
		_, err := io.WriteString(s.out, "Select a band by number: ")
		if err != nil {
			return domain.BandCandidate{}, fmt.Errorf("write prompt: %w", err)
		}

		line, err := readSelectionLine(reader)
		if err != nil {
			return domain.BandCandidate{}, err
		}

		choice, err := parseIndex(line, len(candidates))
		if err != nil {
			_, _ = io.WriteString(s.out, err.Error()+"\n")
			continue
		}

		return candidates[choice], nil
	}
}

// readSelectionLine reads one selection line and allows EOF with buffered content.
func readSelectionLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", fmt.Errorf("read selection: %w", err)
	}

	return line, nil
}

// printCandidates displays all candidate bands with deterministic numbering.
func (s *Selector) printCandidates(candidates []domain.BandCandidate) error {
	_, err := io.WriteString(s.out, "Multiple bands found:\n")
	if err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	for i, candidate := range candidates {
		line := fmt.Sprintf(
			"%d) %s [%s] | %s | %s\n",
			i+1,
			candidate.Name,
			candidate.ID,
			nonEmpty(candidate.Genre),
			nonEmpty(candidate.Country),
		)
		_, writeErr := io.WriteString(s.out, line)
		if writeErr != nil {
			return fmt.Errorf("write candidate line: %w", writeErr)
		}
	}

	return nil
}

// printFavoriteCandidatesWithHeader displays saved favorites with a custom section header.
func (s *Selector) printFavoriteCandidatesWithHeader(
	favorites []domain.FavoriteBand,
	header string,
) error {
	if _, err := io.WriteString(s.out, header); err != nil {
		return fmt.Errorf("write favorites header: %w", err)
	}

	for i, favorite := range favorites {
		line := fmt.Sprintf("%d) %s [%s]\n", i+1, favorite.Name, favorite.ID)
		if _, err := io.WriteString(s.out, line); err != nil {
			return fmt.Errorf("write favorites candidate line: %w", err)
		}
	}

	if _, err := io.WriteString(s.out, "0) Cancel\n"); err != nil {
		return fmt.Errorf("write favorites cancel option: %w", err)
	}

	return nil
}

// nonEmpty normalizes empty metadata values for user-facing output.
func nonEmpty(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "n/a"
	}

	return trimmed
}

// parseIndex validates and converts a 1-based selection into a zero-based index.
func parseIndex(raw string, size int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, fmt.Errorf("please provide a number between 1 and %d", size)
	}

	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("please provide a valid number between 1 and %d", size)
	}

	if value < 1 || value > size {
		return 0, fmt.Errorf("please provide a number between 1 and %d", size)
	}

	return value - 1, nil
}
