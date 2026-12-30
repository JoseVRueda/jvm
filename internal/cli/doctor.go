package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/store"
	"github.com/JoseVRueda/jvm/internal/winenv"
)

// report prints the findings of doctor and counts the problems.
type report struct {
	out      io.Writer
	problems int
}

func (r *report) ok(message string) { fmt.Fprintf(r.out, "ok       %s\n", message) }

func (r *report) problem(message, fix string) {
	r.problems++
	fmt.Fprintf(r.out, "problem  %s\n         fix: %s\n", message, fix)
}

// note is something to know that does not need fixing.
func (r *report) note(message, fix string) {
	fmt.Fprintf(r.out, "note     %s\n         %s\n", message, fix)
}

func doctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Find what keeps the right Java from being used",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := store.Root()
			if err != nil {
				return err
			}
			v, err := readVariables()
			if err != nil {
				return err
			}
			r := &report{out: cmd.OutOrStdout()}
			if err := r.checkDefault(root); err != nil {
				return err
			}
			r.checkVariables(root, v)
			r.checkTerminal(root)
			switch r.problems {
			case 0:
				return nil
			case 1:
				return errors.New("1 problem found")
			}
			return fmt.Errorf("%d problems found", r.problems)
		},
	}
}

func (r *report) checkDefault(root string) error {
	installed, err := store.List(root)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(installed, func(jdk store.Installed) bool { return store.IsDefault(root, jdk) })
	if i < 0 {
		r.problem("there is no default version", "jvm default <version> (see jvm ls)")
		return nil
	}
	r.ok("the default version is " + name(installed[i]))
	return nil
}

func (r *report) checkVariables(root string, v variables) {
	link := store.DefaultLink(root)
	bin := filepath.Join(link, "bin")

	switch {
	case winenv.SameDir(v.userHome.Data, link):
		r.ok("JAVA_HOME follows the default version")
	case v.userHome.Exists:
		r.problem("the JAVA_HOME of your user is "+v.userHome.Data+", not the default version", "jvm setup")
	default:
		r.problem("your user has no JAVA_HOME", "jvm setup")
	}

	inPath := slices.ContainsFunc(winenv.Split(v.userPath.Data), func(entry string) bool {
		return winenv.SameDir(v.expand(entry), bin)
	})
	switch {
	case !inPath:
		r.problem("the PATH of your user does not have "+bin, "jvm setup")
	case len(v.otherJava(v.userPath, bin)) > 0:
		for _, dir := range v.otherJava(v.userPath, bin) {
			r.problem("the PATH of your user finds the Java in "+dir+" first", "jvm setup")
		}
	default:
		r.ok("the PATH of your user has the default version")
	}

	for _, dir := range v.otherJava(v.machinePath, bin) {
		r.problem("the system PATH has a Java that CMD and IDEs find first: "+dir,
			"as administrator, open \"Edit the system environment variables\" and remove it from the system Path")
	}
}

func (r *report) checkTerminal(root string) {
	if !store.IsSession(root, os.Getenv("JVM_SESSION")) {
		r.note("this terminal is not set up, so jvm use does not work in it",
			"add to your PowerShell 7 profile ($PROFILE): jvm env --use-on-cd | Out-String | Invoke-Expression")
	}
	if policy := windows.policies.Effective(); policy == "Restricted" || policy == "AllSigned" {
		r.note("Windows PowerShell 5.1 has the execution policy "+policy+", so its profile cannot run jvm env",
			"use PowerShell 7, or run in 5.1: Set-ExecutionPolicy -Scope CurrentUser RemoteSigned")
	}
}
