package theme

import (
	"testing"

	"github.com/lucasb-eyer/go-colorful"
)

func TestAllThemesValid(t *testing.T) {
	if len(All) != 20 {
		t.Fatalf("expected 20 themes, got %d", len(All))
	}
	seen := map[string]bool{}
	for _, th := range All {
		if th.Name == "" || th.Display == "" || th.Tagline == "" {
			t.Errorf("incomplete metadata for theme %+v", th)
		}
		if seen[th.Name] {
			t.Errorf("duplicate theme name %q", th.Name)
		}
		seen[th.Name] = true

		for label, hex := range map[string]string{
			"AppBg":           string(th.AppBg),
			"GraphDownBottom": string(th.GraphDownBottom),
			"GraphDownTop":    string(th.GraphDownTop),
			"GraphUpBottom":   string(th.GraphUpBottom),
			"GraphUpTop":      string(th.GraphUpTop),
			"AccentDL":        string(th.AccentDL),
			"AccentUL":        string(th.AccentUL),
			"AccentLat":       string(th.AccentLat),
			"AccentHL":        string(th.AccentHL),
			"Danger":          string(th.DangerColor()),
			"HexFG":           th.HexFG(),
		} {
			if _, err := colorful.Hex(hex); err != nil {
				t.Errorf("theme %q invalid hex for %s (%q): %v", th.Name, label, hex, err)
			}
		}
	}
}

func TestGetFallbackAndCase(t *testing.T) {
	if got := Get("OCEAN"); got.Name != "ocean" {
		t.Fatalf("Get(OCEAN) = %q, want ocean", got.Name)
	}
	if got := Get("nonexistent"); got.Name != DefaultTheme.Name {
		t.Fatalf("Get(nonexistent) = %q, want %q", got.Name, DefaultTheme.Name)
	}
}
