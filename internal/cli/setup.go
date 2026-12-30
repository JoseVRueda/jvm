package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/windows/registry"

	"github.com/JoseVRueda/jvm/internal/store"
	"github.com/JoseVRueda/jvm/internal/winenv"
)

func setupCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Point your JAVA_HOME and PATH to the default version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := store.Root()
			if err != nil {
				return err
			}
			link := store.DefaultLink(root)
			if _, err := os.Stat(filepath.Join(link, "bin", "java.exe")); err != nil {
				return errors.New("there is no default version; run: jvm default <version>")
			}
			v, err := readVariables()
			if err != nil {
				return err
			}
			if err := setUpUser(cmd, root, v); err != nil {
				return err
			}
			// What is in the system PATH goes first, and only an administrator
			// can change it.
			if other := v.otherJava(v.machinePath, filepath.Join(link, "bin")); len(other) > 0 {
				warn(cmd, "the system PATH has another Java, which wins over this one: "+
					strings.Join(other, ", ")+"; to fix it, run: jvm doctor")
			}
			return nil
		},
	}
}

// setUpUser changes the variables of the user, after saving them and asking.
func setUpUser(cmd *cobra.Command, root string, v variables) error {
	out := cmd.OutOrStdout()
	link := store.DefaultLink(root)
	bin := filepath.Join(link, "bin")

	entries := winenv.Split(v.userPath.Data)
	if winenv.SameDir(v.userHome.Data, link) && len(entries) > 0 && winenv.SameDir(entries[0], bin) {
		fmt.Fprintln(out, "Already set up")
		return nil
	}

	old := v.userHome.Data
	if !v.userHome.Exists {
		old = "(not set)"
	}
	fmt.Fprintf(out, "This changes the environment variables of your user:\n"+
		"  JAVA_HOME  %s\n          -> %s\n"+
		"  Path       adds %s at the start\n"+
		"The current values are saved in %s. The system PATH is not touched.\n"+
		"Continue? [y/N] ", old, link, bin, filepath.Join(root, "backups"))
	reply, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if reply = strings.ToLower(strings.TrimSpace(reply)); reply != "y" && reply != "yes" {
		fmt.Fprintln(out)
		return errors.New("cancelled; nothing was changed")
	}

	backup, err := saveVariables(root, v)
	if err != nil {
		return fmt.Errorf("cannot save the current values, so nothing was changed: %w", err)
	}
	path := winenv.Value{Data: winenv.Prepend(v.userPath.Data, bin), Type: v.userPath.Type, Exists: true}
	home := winenv.Value{Data: link, Type: v.userHome.Type, Exists: true}
	if !v.userPath.Exists {
		path.Type = registry.EXPAND_SZ
	}
	if !v.userHome.Exists {
		home.Type = registry.SZ
	}
	// Running programs are told even if only one of the two could be written.
	defer windows.notify()
	if err := windows.user.Set("Path", path); err != nil {
		return fmt.Errorf("cannot write Path: %w", err)
	}
	if err := windows.user.Set("JAVA_HOME", home); err != nil {
		return fmt.Errorf("cannot write JAVA_HOME (the previous values are in %s): %w", backup, err)
	}
	fmt.Fprintln(out, "Done. Open a new terminal, and restart your IDE, to use it.")
	return nil
}

// saveVariables writes the values that setup replaces to a new file.
func saveVariables(root string, v variables) (string, error) {
	data, err := json.MarshalIndent(map[string]winenv.Value{"JAVA_HOME": v.userHome, "Path": v.userPath}, "", "  ")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "env-"+time.Now().Format("20060102-150405")+"-*.json")
	if err != nil {
		return "", err
	}
	_, err = file.Write(data)
	return file.Name(), errors.Join(err, file.Close())
}
