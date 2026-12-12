package scienceprefs

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestScienceRepositories(t *testing.T) {
	for _, tc := range []struct {
		name  string
		prefs Preferences
		want  []string
	}{
		{"follow session", Preferences{}, nil},
		{"ignore blank lines", Preferences{CRANMirror: " ", RRepositories: " \r\n\n "}, nil},
		{"custom CRAN", Preferences{CRANMirror: " HTTPS://Mirror.example.org:8443/CRAN/// "}, []string{"https://mirror.example.org:8443/CRAN"}},
		{"extra repositories", Preferences{RRepositories: " https://example.org/私有/ \r\n\nhttps://[::1]:443/cran%20mirror/"}, []string{DefaultCRAN, "https://example.org/私有", "https://[::1]:443/cran%20mirror"}},
		{"stable order and deduplication", Preferences{CRANMirror: "https://r.example", RRepositories: "https://a.example/REPO\nhttps://R.EXAMPLE/\nhttps://b.example\nhttps://A.example/REPO/\nhttps://a.example/repo"}, []string{"https://r.example", "https://a.example/REPO", "https://b.example", "https://a.example/repo"}},
		{"literals and escaped data", Preferences{CRANMirror: "https://127.0.0.1:9090/", RRepositories: "https://[2001:db8::1]/%2F/%25\nhttps://local./data"}, []string{"https://127.0.0.1:9090", "https://[2001:db8::1]/%2F/%25", "https://local./data"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.prefs)
			if err != nil {
				t.Fatal(err)
			}
			var decoded Preferences
			if err := json.Unmarshal(raw, &decoded); err != nil || decoded != tc.prefs {
				t.Fatal("preferences did not round trip")
			}
			got, err := decoded.Repositories()
			if err != nil || !slices.Equal(got, tc.want) || (got == nil) != (tc.want == nil) {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestScienceRepositoriesRejectInvalidURL(t *testing.T) {
	bad := []string{
		"https://mirror.example/%FF",
		"https://mirror.example/a/../b", "https://mirror.example/a%2f./b", "https://mirror.example/a/%2e./b", "https://mirror.example/a%23b", "https://mirror.example/%3F",
		"not a URL", "http://mirror.example", "file:///tmp", "//mirror.example", "https:mirror.example", "https://", "https:///nohost",
		"https://user@mirror.example", "https://user:secret@mirror.example", "https://@mirror.example", "https://mirror.example?", "https://mirror.example#", "https://mirror.example/#section",
		"https://mirror.example/?a=1", "https://mirror.example:", "https://mirror.example:0", "https://mirror.example:99999", "https://mirror.example:abcd",
		"https://[host]", "https://[fe80::1%25eth0]", "https://[:::", "https://001.0.0.1", "https://127.0.0.1.", "https://256.0.0.1",
		"https://.example", "https://m..example", "https://bad-.example", "https://-bad.example", "https://" + strings.Repeat("a", 64) + ".example",
		"https://mirror.example/x y", "https://mirror.example/\x00", "https://mirror.example/%7f", "https://mirror.example/%Q0", "https://mirror.example/%0A",
		"https://mirror.example/a\\b", "https://mirror.example/%5c", "https://mirror.example/\t", "https://mirror.example/<bad>", "https://mirror.example/\x80",
		"https://mirror.example/" + strings.Repeat("a", 2048),
	}
	for i, raw := range bad {
		for _, prefs := range []Preferences{{CRANMirror: raw}, {RRepositories: "https://accepted.example\n" + raw}} {
			got, err := prefs.Repositories()
			if err != ErrRepositoryURL || got != nil {
				t.Fatalf("entry %d should reject the entire list with a redacted error", i)
			}
		}
	}
}

func TestScienceRepositoriesBounds(t *testing.T) {
	url := "https://mirror.example/"
	p := Preferences{CRANMirror: url + strings.Repeat("a", 2048-len(url))}
	for i := range 11 {
		p.RRepositories += url + strconv.Itoa(i) + "\n"
	}
	if repos, err := p.Repositories(); err != nil || len(repos) != 12 {
		t.Fatalf("upper bound rejected: %v", err)
	}
	p.RRepositories += url + "12"
	if repos, err := p.Repositories(); err != ErrRepositoryLimit || repos != nil {
		t.Fatal("accepted too many repositories")
	}
}
