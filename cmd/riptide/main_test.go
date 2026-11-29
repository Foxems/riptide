package main

import (
	"runtime/debug"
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
