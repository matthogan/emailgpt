package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/app"
)

type rootOptions struct {
	configPath string
	version    string
	commit     string
	date       string
}

func Execute(version, commit, date string) error {
	opts := &rootOptions{version: version, commit: commit, date: date}
	root := &cobra.Command{
		Use:           "emailgpt",
		Short:         "Local Gmail-to-LLM email assistant",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&opts.configPath, "config", "", "config file path")
	root.AddCommand(runCommand(opts), scanCommand(opts), authCommand(opts), configCommand(opts), dbCommand(opts), gmailCommand(opts), senderCommand(opts), rateCommand(opts), queueCommand(opts), requestCommand(opts), doctorCommand(opts), versionCommand(opts))
	if err := root.ExecuteContext(context.Background()); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}

func loadConfig(opts *rootOptions) (app.Config, error) {
	path := opts.configPath
	if path == "" {
		path = app.DefaultConfigPath()
	}
	return app.LoadConfig(path)
}

func configPath(opts *rootOptions) string {
	if opts.configPath != "" {
		return app.ExpandPath(opts.configPath)
	}
	return app.ExpandPath(app.DefaultConfigPath())
}
