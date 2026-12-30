package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/shell"
	"github.com/JoseVRueda/jvm/internal/store"
)

func envCommand() *cobra.Command {
	var shellName string
	var useOnCd bool
	command := &cobra.Command{
		Use:   "env",
		Short: "Print the script that sets up a terminal, for your profile",
		Long: "Print the script that sets up a terminal. Add this to your PowerShell profile ($PROFILE):\n\n" +
			"  jvm env --shell powershell --use-on-cd | Out-String | Invoke-Expression",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if shellName != "powershell" {
				return errors.New("only powershell is supported")
			}
			root, err := store.Root()
			if err != nil {
				return err
			}
			executable, err := os.Executable()
			if err != nil {
				return err
			}
			store.CleanSessions(root)
			// The parent process is the shell that runs this command.
			session, err := store.NewSession(root, os.Getppid(), startingJDK(root))
			if err != nil {
				return err
			}
			_, err = io.WriteString(cmd.OutOrStdout(), shell.PowerShell(shell.Options{
				SessionsDir: filepath.Dir(session),
				Session:     session,
				Executable:  executable,
				UseOnCd:     useOnCd,
			}))
			return err
		},
	}
	command.Flags().StringVar(&shellName, "shell", "powershell", "shell to write the script for")
	command.Flags().BoolVar(&useOnCd, "use-on-cd", false, "switch versions when entering a folder with a version file")
	return command
}

// startingJDK is what a new terminal starts on: the default version, else the
// Java it already had. It is empty when there is neither.
func startingJDK(root string) string {
	for _, dir := range []string{filepath.Join(root, "default"), os.Getenv("JAVA_HOME")} {
		if dir == "" {
			continue
		}
		// Following a junction of jvm now means that changing it later does
		// not change this terminal.
		if target, err := os.Readlink(dir); err == nil &&
			(store.IsSession(root, dir) || dir == filepath.Join(root, "default")) {
			dir = target
		}
		if _, err := os.Stat(filepath.Join(dir, "bin", "java.exe")); err == nil && filepath.IsAbs(dir) {
			return dir
		}
	}
	return ""
}

// sessionPath is the junction of this terminal, or an error that says how to
// set one up.
func sessionPath(root string) (string, error) {
	session := os.Getenv("JVM_SESSION")
	if !store.IsSession(root, session) {
		return "", fmt.Errorf("this terminal is not set up; run: jvm env | Out-String | Invoke-Expression (see jvm env --help)")
	}
	return session, nil
}
