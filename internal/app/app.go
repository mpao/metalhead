package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"mh/internal/archive"
	"mh/internal/storage"
	"mh/internal/ui"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// BinaryName is the CLI binary name and can be overridden at build time via ldflags.
var BinaryName = "mh"

// Version is the CLI version and can be overridden at build time via ldflags.
var Version = "dev"

// App composes CLI commands and their dependencies.
type App struct {
	root     *cobra.Command
	searcher archive.BandService
	store    storage.FavoriteStore
	selector *ui.Selector
	out      io.Writer
}

// Dependencies defines explicit collaborators used by the CLI application.
type Dependencies struct {
	Searcher archive.BandService
	Store    storage.FavoriteStore
	Selector *ui.Selector
	Out      io.Writer
}

// NewDefaultApp builds an App using defaults loaded from Viper configuration.
func NewDefaultApp() (*App, error) {
	v, err := loadConfig()
	if err != nil {
		return nil, err
	}

	searcher, err := archive.NewClient(archive.ClientConfig{
		BaseURL:        v.GetString("archive.base_url"),
		UserAgent:      v.GetString("archive.user_agent"),
		TimeoutSeconds: v.GetInt("archive.timeout_seconds"),
	})
	if err != nil {
		return nil, fmt.Errorf("initialize archive client: %w", err)
	}

	deps := Dependencies{
		Searcher: searcher,
		Store:    storage.NewFileStore(v.GetString("storage.path")),
		Selector: ui.NewSelector(os.Stdin, os.Stdout),
		Out:      os.Stdout,
	}

	return NewApp(deps)
}

// NewApp builds an App from explicit dependencies.
func NewApp(deps Dependencies) (*App, error) {
	if deps.Searcher == nil {
		return nil, fmt.Errorf("searcher dependency is required")
	}

	if deps.Store == nil {
		return nil, fmt.Errorf("store dependency is required")
	}

	if deps.Selector == nil {
		return nil, fmt.Errorf("selector dependency is required")
	}

	if deps.Out == nil {
		return nil, fmt.Errorf("output writer dependency is required")
	}

	application := &App{
		searcher: deps.Searcher,
		store:    deps.Store,
		selector: deps.Selector,
		out:      deps.Out,
	}

	application.root = application.newRootCommand()
	return application, nil
}

// Execute runs the root command.
func (a *App) Execute() error {
	return a.root.Execute()
}

// newRootCommand assembles root and subcommands.
func (a *App) newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     BinaryName,
		Short:   "Track your favorite metal bands",
		Version: Version,
	}

	cmd.AddCommand(a.newAddCommand())
	cmd.AddCommand(a.newListCommand())
	cmd.AddCommand(a.newRemoveCommand())
	cmd.AddCommand(a.newInfoCommand())
	cmd.AddCommand(a.newCheckCommand())
	cmd.AddCommand(a.newVersionCommand())
	cmd.SetHelpCommand(a.newHelpCommand(cmd))

	return cmd
}

// loadConfig reads default and optional file-based configuration through Viper.
func loadConfig() (*viper.Viper, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user home: %w", err)
	}

	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(filepath.Join(home, ".config", "metalhead"))
	v.SetEnvPrefix("MH")
	v.AutomaticEnv()

	v.SetDefault("archive.base_url", "https://www.metal-archives.com")
	v.SetDefault("archive.timeout_seconds", 10)
	v.SetDefault("archive.user_agent", "metalhead-cli/0.1")
	v.SetDefault("storage.path", filepath.Join(home, ".config", "metalhead", "preferences.json"))

	err = v.ReadInConfig()
	if err != nil && !isConfigNotFound(err) {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	return v, nil
}

// isConfigNotFound reports whether Viper read failure is a missing config file.
func isConfigNotFound(err error) bool {
	_, ok := err.(viper.ConfigFileNotFoundError)
	return ok
}
