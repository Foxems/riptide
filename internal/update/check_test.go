package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v1.4.0", "v1.3.1", true},
		{"v1.3.1", "v1.3.1", false},
		{"v1.3.0", "v1.3.1", false},
		{"1.10.0", "1.9.9", true},
		{"v2.0.0", "v1.9.9", true},
		{"v1.3.2", "v1.3.1-3-gabc-dirty", true},
		{"v1.3.1", "dev", false},
		{"", "v1.0.0", false},
	}
	for _, c := range cases {
		if got := isNewer(c.latest, c.current); got != c.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestReleaseMetadataLimits(t *testing.T) {
	for _, body := range []string{
		`{"tag_name":"not a tag"}`,
		`{"tag_name":"v2.0.0"}` + strings.Repeat(" ", 512<<10),
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		result := checkEndpoint(context.Background(), srv.URL, "v1.0")
		srv.Close()
		if result.Err == nil || result.UpdateAvailable {
			t.Fatal("accepted invalid release metadata")
		}
	}
}

func TestNormalize(t *testing.T) {
	if got := normalize("v1.3.1-3-gabcdef-dirty"); got != "1.3.1" {
		t.Fatalf("normalize = %q", got)
	}
}

func TestCheckEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghRelease{
			TagName: "v2.0.0",
			HTMLURL: "https://example.org/ignored",
		})
	}))
	defer srv.Close()

	res := checkEndpoint(context.Background(), srv.URL, "v1.4.0")
	if res.Err != nil {
		t.Fatalf("unexpected err: %v", res.Err)
	}
	if !res.UpdateAvailable || res.Latest != "v2.0.0" {
		t.Fatalf("expected update available, got %+v", res)
	}
	if res.OpenURL != ReleasesURL+"/tag/v2.0.0" {
		t.Fatalf("unexpected OpenURL: %q", res.OpenURL)
	}

	upToDate := checkEndpoint(context.Background(), srv.URL, "v2.0.0")
	if upToDate.UpdateAvailable || upToDate.OpenURL != RepoURL {
		t.Fatalf("expected up-to-date repo link, got %+v", upToDate)
	}
}
