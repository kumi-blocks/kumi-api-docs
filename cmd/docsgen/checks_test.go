package main

import (
	"regexp"
	"strings"
	"testing"
)

func testConfig() siteConfig {
	return siteConfig{
		APIs:           []apiConfig{{EdgePrefix: "/ledger"}, {EdgePrefix: "/events"}},
		AllowedHosts:   []string{"api.kumi.dev", "kumi.dev", "*.rfc-editor.org"},
		ForbiddenTerms: []string{"query-api", "x-kumi-tenant-id"},
	}
}

func TestFindLeaksAcceptsThePublicSite(t *testing.T) {
	content := `<p>Chame <code>https://api.kumi.dev/ledger/v1/ledgers</code>; veja https://www.rfc-editor.org/rfc/rfc9457 e kumi.dev.</p>
<p>2026-12-14T12:00:01Z, versão 1.2.3, kura.v1.yaml</p>`
	if leaks := findLeaks(content, testConfig(), nil); len(leaks) > 0 {
		t.Fatalf("unexpected leaks: %v", leaks)
	}
}

func TestFindLeaksRejectsWhatIsNotPublic(t *testing.T) {
	cases := map[string]string{
		"url host":        "https://builder.internal.example.net/x",
		"bare host":       "rode em builder.lan agora",
		"mdns host":       "rode em box.local agora",
		"ipv4":            "em 192.168.1.20",
		"ipv6":            "em [fd00::1:2]",
		"term":            "o QUERY-API responde",
		"header":          "manda X-Kumi-Tenant-Id",
		"pattern":         "o tópico kura.hold.v1",
		"unprefixed path": "<code>/v1/ledgers</code>",
	}
	cfg := testConfig()
	patterns := []*regexp.Regexp{regexp.MustCompile(`kura\.[a-z_]+\.v1`)}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if leaks := findLeaks(content, cfg, patterns); len(leaks) == 0 {
				t.Fatalf("%q was accepted", content)
			}
		})
	}
}

func TestHostAllowedMatchesExactOrWildcard(t *testing.T) {
	allowed := []string{"api.kumi.dev", "*.rfc-editor.org"}
	for host, want := range map[string]bool{
		"api.kumi.dev":       true,
		"API.kumi.dev.":      true,
		"evil.api.kumi.dev":  false,
		"www.rfc-editor.org": true,
		"rfc-editor.org":     false,
		"kumi.dev":           false,
	} {
		if got := hostAllowed(host, allowed); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestUnprefixedPathsReportsEveryOccurrence(t *testing.T) {
	content := "/ledger/v1/a /v1/b x/v1/c /events/v1/d"
	leaks := unprefixedPaths(content, []string{"/ledger", "/events"})
	if len(leaks) != 2 || !strings.Contains(leaks[0], "/v1/b") || !strings.Contains(leaks[1], "/v1/c") {
		t.Fatalf("got %v", leaks)
	}
}
