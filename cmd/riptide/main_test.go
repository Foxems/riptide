package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	noInfo := func() (*debug.BuildInfo, bool) { return nil, false }

	if got := resolveVersionFromInfo("v2.0.0", noInfo); got != "v2.0.0" {
		t.Fatalf("ldflags version = %q, want v2.0.0", got)
	}

	modInfo := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v1.4.0"}}, true
	}
	if got := resolveVersionFromInfo("dev", modInfo); got != "v1.4.0" {
		t.Fatalf("module version = %q, want v1.4.0", got)
	}

	vcsInfo := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{
			Main: debug.Module{Version: "(devel)"},
			Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "abcdef1234567890"},
				{Key: "vcs.modified", Value: "true"},
			},
		}, true
	}
	if got := resolveVersionFromInfo("dev", vcsInfo); got != "dev-abcdef1-dirty" {
		t.Fatalf("vcs version = %q, want dev-abcdef1-dirty", got)
	}

	if got := resolveVersionFromInfo("dev", noInfo); got != "dev" {
		t.Fatalf("fallback version = %q, want dev", got)
	}
}

func TestNonInteractiveCLI(t *testing.T) {
	if mode := os.Getenv("RIPTIDE_CLI_TEST_CHILD"); mode != "" {
		flag.CommandLine = flag.NewFlagSet("riptide", flag.ExitOnError)
		os.Args = []string{"riptide"}
		if mode == "version" {
			os.Args = append(os.Args, "--version")
		}
		os.Exit(run())
	}
	for _, mode := range []string{"version", "tui"} {
		root := filepath.Join(t.TempDir(), "never-created")
		cmd := exec.Command(os.Args[0], "-test.run=^TestNonInteractiveCLI$")
		cmd.Env = append(os.Environ(), "RIPTIDE_CLI_TEST_CHILD="+mode, "APPDATA="+root, "HOME="+root, "XDG_CONFIG_HOME="+root)
		out, err := cmd.CombinedOutput()
		if mode == "version" && (err != nil || !strings.Contains(string(out), "riptide ")) {
			t.Fatalf("version: %q %v", out, err)
		}
		if mode == "tui" && (err == nil || !strings.Contains(string(out), "terminal")) {
			t.Fatalf("redirected TUI: %q %v", out, err)
		}
		if _, err = os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("unexpected config access: %v", err)
		}
	}
}
