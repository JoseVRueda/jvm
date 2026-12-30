package winenv_test

import (
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/JoseVRueda/jvm/internal/winenv"
	"github.com/JoseVRueda/jvm/internal/winenv/winenvtest"
)

func TestGetAndSetKeepTheType(t *testing.T) {
	key := winenvtest.Key(t)
	if v, err := key.Get("Path"); err != nil || v.Exists {
		t.Fatalf("missing value = %+v, %v", v, err)
	}
	// Longer than the 1024 characters at which setx cuts.
	long := `%USERPROFILE%\bin;`
	for len(long) < 3000 {
		long += `C:\some\folder;`
	}
	for _, want := range []winenv.Value{
		{Data: long, Type: registry.EXPAND_SZ, Exists: true},
		{Data: `C:\jdk`, Type: registry.SZ, Exists: true},
	} {
		if err := key.Set("Path", want); err != nil {
			t.Fatal(err)
		}
		if got, err := key.Get("Path"); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
	}
}

func TestGetFromAMissingKey(t *testing.T) {
	key := winenv.Key{Root: registry.CURRENT_USER, Path: `Software\jvm-test-missing`}
	if v, err := key.Get("Path"); err != nil || v.Exists {
		t.Errorf("got %+v, %v", v, err)
	}
}

func TestPrepend(t *testing.T) {
	t.Setenv("JVM_TEST_HOME", `C:\jvm`)
	const entry = `C:\jvm\default\bin`
	for _, tt := range []struct{ path, want string }{
		{"", entry},
		{`C:\a;%USERPROFILE%\b;`, entry + `;C:\a;%USERPROFILE%\b;`},
		{entry + `;C:\a`, entry + `;C:\a`},
		{`C:\a;c:\JVM\default\bin\;C:\b`, entry + `;C:\a;C:\b`},
		{`C:\a;"C:\jvm\default\bin";%JVM_TEST_HOME%\default\bin`, entry + `;C:\a`},
	} {
		if got := winenv.Prepend(tt.path, entry); got != tt.want {
			t.Errorf("Prepend(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestScriptsPolicy(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(p winenv.PolicyKeys)
		want string
	}{
		{"nothing set", func(winenv.PolicyKeys) {}, "Restricted"},
		{"machine", func(p winenv.PolicyKeys) { setPolicy(t, p.LocalMachine, "RemoteSigned") }, "RemoteSigned"},
		{"user over machine", func(p winenv.PolicyKeys) {
			setPolicy(t, p.LocalMachine, "RemoteSigned")
			setPolicy(t, p.CurrentUser, "AllSigned")
		}, "AllSigned"},
		{"undefined is skipped", func(p winenv.PolicyKeys) {
			setPolicy(t, p.CurrentUser, "Undefined")
			setPolicy(t, p.LocalMachine, "Bypass")
		}, "Bypass"},
		{"group policy wins", func(p winenv.PolicyKeys) {
			setPolicy(t, p.CurrentUser, "Bypass")
			setPolicy(t, p.UserPolicy, "AllSigned")
		}, "AllSigned"},
		{"group policy turns scripts off", func(p winenv.PolicyKeys) {
			setPolicy(t, p.CurrentUser, "Bypass")
			k, err := registry.OpenKey(p.MachinePolicy.Root, p.MachinePolicy.Path, registry.SET_VALUE)
			if err != nil {
				t.Fatal(err)
			}
			defer k.Close()
			if err := k.SetDWordValue("EnableScripts", 0); err != nil {
				t.Fatal(err)
			}
		}, "Restricted"},
	} {
		keys := winenv.PolicyKeys{
			MachinePolicy: winenvtest.Key(t), UserPolicy: winenvtest.Key(t),
			CurrentUser: winenvtest.Key(t), LocalMachine: winenvtest.Key(t),
		}
		tt.set(keys)
		if got := keys.Effective(); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func setPolicy(t *testing.T, key winenv.Key, policy string) {
	t.Helper()
	if err := key.Set("ExecutionPolicy", winenv.Value{Data: policy, Type: registry.SZ, Exists: true}); err != nil {
		t.Fatal(err)
	}
}
