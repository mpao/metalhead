package main

import (
	"os"

	"mh/internal/app"
)

// main builds the CLI application and executes the root command.
func main() {
	cli, err := app.NewDefaultApp()
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}

	err = cli.Execute()
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}
