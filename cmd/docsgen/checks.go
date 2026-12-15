package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	urlHost    = regexp.MustCompile(`(?i)\b(?:https?|wss?|ftp)://([^/\s"'<>:)\]` + "`" + `]+)`)
	domainName = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|net|org|io|dev|app|cloud|br|ai|local|lan|internal|home\.arpa|localhost|ts\.net|corp)\b`)
	ipv4       = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6       = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){3,7}[0-9a-f]{1,4}\b|\[[0-9a-f]*:[0-9a-f]*:[0-9a-f:]*\]`)
)

type edgeRoutes struct {
	Modules []struct {
		Name   string `yaml:"name"`
		Prefix string `yaml:"prefix"`
		Routes []struct {
			Method string `yaml:"method"`
			Path   string `yaml:"path"`
			Scope  string `yaml:"scope"`
		} `yaml:"routes"`
	} `yaml:"modules"`
}

func checkEdgeRoutes(set *apiSet, path string, report *problems) {
	data, err := os.ReadFile(path)
	if err != nil {
		report.add("edge routes: %v", err)
		return
	}
	var table edgeRoutes
	if err := yaml.Unmarshal(data, &table); err != nil {
		report.add("edge routes %s: %v", path, err)
		return
	}
	for _, api := range set.apis {
		if api.cfg.EdgeModule != "" {
			checkEdgeModule(api, table, path, report)
		}
	}
}

func checkEdgeModule(api *apiSpec, table edgeRoutes, path string, report *problems) {
	prefix := api.cfg.EdgePrefix
	for _, m := range table.Modules {
		if m.Name != api.cfg.EdgeModule {
			continue
		}
		if m.Prefix != prefix {
			report.add("edge routes: module %s is served at %s, but public.yaml says %s", m.Name, m.Prefix, prefix)
		}
		scopes := map[string]string{}
		for _, r := range m.Routes {
			scopes[strings.ToUpper(r.Method)+" "+r.Path] = r.Scope
		}
		for _, op := range api.ops {
			scope, ok := scopes[op.Method+" "+strings.TrimPrefix(op.Path, prefix)]
			switch {
			case !strings.HasPrefix(op.Path, prefix+"/"):
				report.add("%s: path %s does not start with the edge prefix %s", op.ID, op.Path, prefix)
			case !ok:
				report.add("%s (%s %s) is in the docs but the edge does not route it", op.ID, op.Method, op.Path)
			case scope != op.Scope:
				report.add("%s: the docs say scope %s, the edge asks for %s", op.ID, op.Scope, scope)
			}
		}
		return
	}
	report.add("edge routes: module %s not found in %s", api.cfg.EdgeModule, path)
}

func checkLeaks(cfg siteConfig, report *problems) {
	files, err := siteFiles(cfg)
	if err != nil {
		report.add("read the site: %v", err)
		return
	}
	patterns := make([]*regexp.Regexp, 0, len(cfg.ForbiddenRegex))
	for _, p := range cfg.ForbiddenRegex {
		re, err := regexp.Compile(p)
		if err != nil {
			report.add("public.yaml: forbidden pattern %q: %v", p, err)
			return
		}
		patterns = append(patterns, re)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			report.add("read %s: %v", f, err)
			continue
		}
		for _, leak := range findLeaks(string(data), cfg, patterns) {
			report.add("%s: %s", f, leak)
		}
	}
}

func findLeaks(content string, cfg siteConfig, patterns []*regexp.Regexp) []string {
	leaks := []string{}
	for _, m := range urlHost.FindAllStringSubmatch(content, -1) {
		if !hostAllowed(m[1], cfg.AllowedHosts) {
			leaks = append(leaks, fmt.Sprintf("host %s is not in allowed_hosts", m[1]))
		}
	}
	for _, d := range domainName.FindAllString(content, -1) {
		if !hostAllowed(d, cfg.AllowedHosts) {
			leaks = append(leaks, fmt.Sprintf("host %s is not in allowed_hosts", d))
		}
	}
	for _, ip := range append(ipv4.FindAllString(content, -1), ipv6.FindAllString(content, -1)...) {
		leaks = append(leaks, fmt.Sprintf("IP address %s", ip))
	}
	lower := strings.ToLower(content)
	for _, term := range cfg.ForbiddenTerms {
		if strings.Contains(lower, strings.ToLower(term)) {
			leaks = append(leaks, fmt.Sprintf("forbidden term %q", term))
		}
	}
	for _, re := range patterns {
		if m := re.FindString(content); m != "" {
			leaks = append(leaks, fmt.Sprintf("forbidden pattern %q matched %q", re, m))
		}
	}
	return append(leaks, unprefixedPaths(content, cfg.edgePrefixes())...)
}

func unprefixedPaths(content string, prefixes []string) []string {
	leaks := []string{}
	for i := strings.Index(content, "/v1/"); i >= 0; {
		if !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasSuffix(content[:i], p) }) {
			end := min(i+40, len(content))
			leaks = append(leaks, fmt.Sprintf("path without an edge prefix (%s): %q", strings.Join(prefixes, ", "), content[i:end]))
		}
		next := strings.Index(content[i+1:], "/v1/")
		if next < 0 {
			break
		}
		i += next + 1
	}
	return leaks
}

func hostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return slices.ContainsFunc(allowed, func(a string) bool {
		a = strings.ToLower(a)
		return host == a || (strings.HasPrefix(a, "*.") && strings.HasSuffix(host, a[1:]))
	})
}
