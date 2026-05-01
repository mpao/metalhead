package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"mh/internal/archive"
	"mh/internal/domain"

	"github.com/spf13/cobra"
)

const checkWorkers = 6

type checkRow struct {
	Band    domain.FavoriteBand
	Release domain.LatestRelease
}

type bandInfoView struct {
	Band domain.FavoriteBand
	Info domain.BandInfo
}

// newAddCommand creates the add subcommand.
func (a *App) newAddCommand() *cobra.Command {
	var nameFlag string

	cmd := &cobra.Command{
		Use:   "add [band-name...]",
		Short: "Add a band to favorites",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := resolveBandName(nameFlag, args)
			if name == "" {
				return fmt.Errorf("band name is required")
			}

			return a.runAdd(cmd.Context(), name)
		},
	}

	cmd.Flags().StringVar(&nameFlag, "name", "", "Band name to search")
	return cmd
}

// newCheckCommand creates the check subcommand placeholder.
func (a *App) newCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Check latest release for each saved band",
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runCheck(cmd.Context())
		},
	}
}

// newListCommand creates the list subcommand.
func (a *App) newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List saved favorite bands",
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runList(cmd.Context())
		},
	}
}

// newRemoveCommand creates the interactive remove subcommand.
func (a *App) newRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Remove one band from favorites",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runRemove(cmd.Context())
		},
	}
}

// newInfoCommand creates the interactive info subcommand.
func (a *App) newInfoCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Show detailed info for one saved band",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runInfo(cmd.Context())
		},
	}
}

// newVersionCommand prints build metadata exposed by ldflags.
func (a *App) newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print CLI version information",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := io.WriteString(
				a.out,
				fmt.Sprintf("%s %s\n", BinaryName, Version),
			)
			return err
		},
	}
}

// newHelpCommand creates an explicit help command for root and subcommands.
func (a *App) newHelpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Show help for a command",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return root.Help()
			}

			target, _, err := root.Find(args)
			if err != nil {
				return err
			}

			if target == nil {
				return fmt.Errorf("unknown command %q", strings.Join(args, " "))
			}

			return target.Help()
		},
	}
}

// resolveBandName merges flag and positional input into a single band name value.
func resolveBandName(nameFlag string, args []string) string {
	if strings.TrimSpace(nameFlag) != "" {
		return strings.TrimSpace(nameFlag)
	}

	if len(args) == 0 {
		return ""
	}

	return strings.TrimSpace(strings.Join(args, " "))
}

// runAdd executes the add flow: search, disambiguation, and persistence.
func (a *App) runAdd(ctx context.Context, name string) error {
	result, err := a.searcher.SearchBand(ctx, name)
	if err != nil {
		return mapSearchError(err, name)
	}

	candidate, err := a.pickCandidate(result)
	if err != nil {
		return err
	}

	band := domain.FavoriteBand{
		ID:      candidate.ID,
		Name:    candidate.Name,
		URL:     candidate.URL,
		AddedAt: time.Now().UTC(),
	}

	added, err := a.store.Add(ctx, band)
	if err != nil {
		return fmt.Errorf("save favorite band: %w", err)
	}

	return a.printAddResult(added, band)
}

// runList prints all saved favorite bands.
func (a *App) runList(ctx context.Context) error {
	bands, err := a.store.List(ctx)
	if err != nil {
		return fmt.Errorf("load favorite bands: %w", err)
	}

	if len(bands) == 0 {
		_, writeErr := io.WriteString(a.out, "No favorite bands saved yet\n")
		return writeErr
	}

	return writeListTable(a.out, bands)
}

// runRemove removes one favorite band chosen interactively by the user.
//
//nolint:gocyclo // Command flow is intentionally explicit for user-facing UX branches.
func (a *App) runRemove(ctx context.Context) error {
	bands, err := a.store.List(ctx)
	if err != nil {
		return fmt.Errorf("load favorite bands: %w", err)
	}

	if len(bands) == 0 {
		_, writeErr := io.WriteString(a.out, "No favorite bands saved yet\n")
		return writeErr
	}

	selected, canceled, err := a.selector.SelectFavoriteForRemoval(bands)
	if err != nil {
		return fmt.Errorf("select band to remove: %w", err)
	}

	if canceled {
		_, writeErr := io.WriteString(a.out, "Removal canceled\n")
		return writeErr
	}

	removed, err := a.store.RemoveByID(ctx, selected.ID)
	if err != nil {
		return fmt.Errorf("remove favorite band: %w", err)
	}

	if !removed {
		_, writeErr := io.WriteString(a.out, "Band not found in favorites\n")
		return writeErr
	}

	return writeRemovalSuccess(a.out, selected)
}

// runInfo fetches and prints detailed data for one interactively selected favorite band.
//
//nolint:gocyclo // Command flow is intentionally explicit for user-facing UX branches.
func (a *App) runInfo(ctx context.Context) error {
	bands, err := a.store.List(ctx)
	if err != nil {
		return fmt.Errorf("load favorite bands: %w", err)
	}

	if len(bands) == 0 {
		_, writeErr := io.WriteString(a.out, "No favorite bands saved yet\n")
		return writeErr
	}

	selected, canceled, err := a.selector.SelectFavoriteForInfo(bands)
	if err != nil {
		return fmt.Errorf("select band for info: %w", err)
	}

	if canceled {
		_, writeErr := io.WriteString(a.out, "Info canceled\n")
		return writeErr
	}

	info, err := a.searcher.BandInfo(ctx, selected)
	if err != nil {
		return fmt.Errorf("load band info: %w", err)
	}

	return writeBandInfo(a.out, bandInfoView{Band: selected, Info: info})
}

// runCheck fetches and prints the latest release for each saved favorite band.
func (a *App) runCheck(ctx context.Context) error {
	bands, err := a.store.List(ctx)
	if err != nil {
		return fmt.Errorf("load favorite bands: %w", err)
	}

	if len(bands) == 0 {
		_, writeErr := io.WriteString(a.out, "No favorite bands saved yet\n")
		return writeErr
	}

	rows := a.fetchCheckRows(ctx, bands)
	return writeCheckTable(a.out, rows)
}

// fetchCheckRows retrieves latest releases concurrently while preserving input order.
//
//nolint:funlen // Concurrency wiring and ordered collection are intentionally co-located.
func (a *App) fetchCheckRows(ctx context.Context, bands []domain.FavoriteBand) []checkRow {
	rows := make([]checkRow, len(bands))
	results := make(chan indexedCheckRow, len(bands))
	semaphore := make(chan struct{}, checkWorkers)

	var wg sync.WaitGroup
	for i, band := range bands {
		index := i
		currentBand := band
		wg.Add(1)

		go func() {
			defer wg.Done()

			semaphore <- struct{}{}
			release, err := a.searcher.LatestRelease(ctx, currentBand)
			<-semaphore

			if err != nil {
				release = domain.LatestRelease{AlbumName: "n/a", Year: "n/a", Type: "n/a"}
			}

			results <- indexedCheckRow{Row: checkRow{Band: currentBand, Release: release}, Index: index}
		}()
	}

	wg.Wait()
	close(results)

	for result := range results {
		rows[result.Index] = result.Row
	}

	return rows
}

type indexedCheckRow struct {
	Row   checkRow
	Index int
}

// writeListTable renders favorite bands in an aligned two-column table.
func writeListTable(out io.Writer, bands []domain.FavoriteBand) error {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "band\tid"); err != nil {
		return fmt.Errorf("write list header: %w", err)
	}

	for _, band := range bands {
		if _, err := fmt.Fprintf(tw, "%s\t%s\n", band.Name, band.ID); err != nil {
			return fmt.Errorf("write list row: %w", err)
		}
	}

	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush list table: %w", err)
	}

	return nil
}

// writeCheckTable renders check rows in an aligned four-column table.
func writeCheckTable(out io.Writer, rows []checkRow) error {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "band\tnome album\tanno\ttipologia"); err != nil {
		return fmt.Errorf("write check header: %w", err)
	}

	for _, row := range rows {
		if _, err := fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\n",
			row.Band.Name,
			normalizeReleaseField(row.Release.AlbumName),
			normalizeReleaseField(row.Release.Year),
			normalizeReleaseField(row.Release.Type),
		); err != nil {
			return fmt.Errorf("write check row: %w", err)
		}
	}

	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush check table: %w", err)
	}

	return nil
}

// normalizeReleaseField maps blank release values to n/a.
func normalizeReleaseField(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "n/a"
	}

	return trimmed
}

// writeBandInfo renders one band info report with metadata, lineup, and discography.
func writeBandInfo(out io.Writer, view bandInfoView) error {
	if err := writeBandInfoHeader(out, view); err != nil {
		return err
	}

	if err := writeBandInfoLineup(out, view.Info.Lineup); err != nil {
		return err
	}

	return writeBandInfoDiscography(out, view.Info.Discography)
}

// writeBandInfoHeader writes band metadata fields for the info command output.
func writeBandInfoHeader(out io.Writer, view bandInfoView) error {
	if _, err := fmt.Fprintf(out, "Band: %s [%s]\n", view.Band.Name, view.Band.ID); err != nil {
		return fmt.Errorf("write band header: %w", err)
	}

	country := normalizeReleaseField(view.Info.Country)
	if _, err := fmt.Fprintf(out, "Country: %s\n", country); err != nil {
		return fmt.Errorf("write country: %w", err)
	}

	status := normalizeReleaseField(view.Info.Status)
	if _, err := fmt.Fprintf(out, "Status: %s\n", status); err != nil {
		return fmt.Errorf("write status: %w", err)
	}

	return nil
}

// writeBandInfoLineup writes the lineup section in table form.
//
//nolint:gocyclo // Table rendering has straightforward branch-heavy IO error handling.
func writeBandInfoLineup(out io.Writer, lineup []domain.LineupMember) error {
	if _, err := io.WriteString(out, "\nLineup:\n"); err != nil {
		return fmt.Errorf("write lineup heading: %w", err)
	}

	if len(lineup) == 0 {
		if _, err := io.WriteString(out, "- n/a\n"); err != nil {
			return fmt.Errorf("write empty lineup: %w", err)
		}
		return nil
	}

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "member\troles"); err != nil {
		return fmt.Errorf("write lineup table header: %w", err)
	}

	for _, member := range lineup {
		if _, err := fmt.Fprintf(
			tw,
			"%s\t%s\n",
			normalizeReleaseField(member.Name),
			normalizeReleaseField(member.Roles),
		); err != nil {
			return fmt.Errorf("write lineup row: %w", err)
		}
	}

	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush lineup table: %w", err)
	}

	return nil
}

// writeBandInfoDiscography writes the full discography section in table form.
//
//nolint:gocyclo // Table rendering has straightforward branch-heavy IO error handling.
func writeBandInfoDiscography(out io.Writer, discography []domain.LatestRelease) error {
	if _, err := io.WriteString(out, "\nDiscography:\n"); err != nil {
		return fmt.Errorf("write discography heading: %w", err)
	}

	if len(discography) == 0 {
		if _, err := io.WriteString(out, "- n/a\n"); err != nil {
			return fmt.Errorf("write empty discography: %w", err)
		}
		return nil
	}

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "album\tyear\ttype"); err != nil {
		return fmt.Errorf("write discography table header: %w", err)
	}

	for _, release := range discography {
		if _, err := fmt.Fprintf(
			tw,
			"%s\t%s\t%s\n",
			normalizeReleaseField(release.AlbumName),
			normalizeReleaseField(release.Year),
			normalizeReleaseField(release.Type),
		); err != nil {
			return fmt.Errorf("write discography row: %w", err)
		}
	}

	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush discography table: %w", err)
	}

	return nil
}

// pickCandidate returns a unique candidate or asks the user to choose one.
func (a *App) pickCandidate(result archive.SearchResult) (domain.BandCandidate, error) {
	if result.Unique != nil {
		return *result.Unique, nil
	}

	if len(result.Candidates) == 0 {
		return domain.BandCandidate{}, fmt.Errorf("no band candidates available")
	}

	return a.selector.Select(result.Candidates)
}

// mapSearchError maps search-specific failures to user-facing errors.
func mapSearchError(err error, name string) error {
	if err == archive.ErrBandNotFound {
		return fmt.Errorf("no band found for %q", name)
	}

	return fmt.Errorf("search band: %w", err)
}

// printAddResult prints success or duplicate messages for add command output.
func (a *App) printAddResult(added bool, band domain.FavoriteBand) error {
	if !added {
		msg := fmt.Sprintf("Band already in favorites: %s [%s]\n", band.Name, band.ID)
		_, err := io.WriteString(a.out, msg)
		return err
	}

	msg := fmt.Sprintf("Added band: %s [%s]\n", band.Name, band.ID)
	_, err := io.WriteString(a.out, msg)
	return err
}

// writeRemovalSuccess prints a successful removal message.
func writeRemovalSuccess(out io.Writer, band domain.FavoriteBand) error {
	msg := fmt.Sprintf("Removed band: %s [%s]\n", band.Name, band.ID)
	_, err := io.WriteString(out, msg)
	return err
}
