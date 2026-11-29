package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	RepoURL     = "https://github.com/Foxems/riptide"
	ReleasesURL = RepoURL + "/releases"
	apiLatest   = "https://api.github.com/repos/Foxems/riptide/releases/latest"
)

var validTag = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,127}$`)

// IsProjectURL permits only links that Riptide itself can construct.
func IsProjectURL(s string) bool {
	tag, ok := strings.CutPrefix(s, ReleasesURL+"/tag/")
	return s == RepoURL || s == ReleasesURL || (ok && validTag.MatchString(tag))
}

type Result struct {
	Current         string
	Latest          string
	UpdateAvailable bool
	OpenURL         string
	Err             error
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

// Check queries GitHub Releases and reports whether a newer version exists.
func Check(ctx context.Context, current string) Result {
	return checkEndpoint(ctx, apiLatest, current)
}

func checkEndpoint(ctx context.Context, endpoint, current string) Result {
	r := Result{
		Current: current,
		OpenURL: RepoURL,
	}
	if strings.TrimSpace(r.Current) == "" {
		r.Current = "dev"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		r.Err = err
		return r
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "riptide/"+r.Current)

	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		r.Err = err
		return r
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		r.Err = fmt.Errorf("github api status %d", resp.StatusCode)
		return r
	}

	var rel ghRelease
	const limit = 512 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		r.Err = fmt.Errorf("invalid release response")
		return r
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		r.Err = err
		return r
	}
	if !validTag.MatchString(rel.TagName) {
		r.Err = fmt.Errorf("invalid release tag")
		return r
	}

	r.Latest = rel.TagName
	if canCompare(r.Current) && isNewer(r.Latest, r.Current) {
		r.UpdateAvailable = true
		r.OpenURL = ReleasesURL + "/tag/" + r.Latest
	}
	return r
}

func canCompare(v string) bool {
	n := normalize(v)
	return n != "" && n != "dev"
}

func normalize(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	return v
}

func isNewer(latest, current string) bool {
	a := parseSemver(normalize(latest))
	b := parseSemver(normalize(current))
	if a == nil || b == nil {
		return false
	}
	for i := range 3 {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseSemver(v string) []int {
	if v == "" || v == "dev" {
		return nil
	}
	parts := strings.Split(v, ".")
	out := []int{0, 0, 0}
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			digits := leadingDigits(parts[i])
			if digits == "" {
				return nil
			}
			n, _ = strconv.Atoi(digits)
		}
		out[i] = n
	}
	return out
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
