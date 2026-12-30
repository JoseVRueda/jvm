// Package cli implements the jvm commands.
package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/foojay"
	"github.com/JoseVRueda/jvm/internal/store"
)

// Version is set when a release is built.
var Version string

// buildVersion is Version, or what Go recorded in the executable, which is how
// go install tells which release it built.
func buildVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// Run executes a command line and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	root := &cobra.Command{
		Use:               "jvm",
		Short:             "Java version manager for Windows",
		Version:           buildVersion(),
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(distrosCommand(), lsRemoteCommand(), ltsCommand(),
		installCommand(), lsCommand(), uninstallCommand(),
		envCommand(), useCommand(), currentCommand(),
		defaultCommand(), setupCommand(), doctorCommand())
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	// Ctrl+C or closing the window cancels the context, so an install can clean
	// up after itself.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(stderr, "jvm: %v\n", err)
		return 1
	}
	return 0
}

// newClient builds the catalog client. JVM_API_URL replaces the endpoint.
func newClient(cmd *cobra.Command) (*foojay.Client, error) {
	root, err := store.Root()
	if err != nil {
		return nil, err
	}
	return &foojay.Client{
		BaseURL:  cmp.Or(os.Getenv("JVM_API_URL"), foojay.DefaultBaseURL),
		CacheDir: filepath.Join(root, "cache", "catalog"),
		Warn:     func(message string) { warn(cmd, message) },
	}, nil
}

func warn(cmd *cobra.Command, message string) {
	fmt.Fprintf(cmd.ErrOrStderr(), "jvm: warning: %s\n", message)
}
