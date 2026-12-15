package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var (
	pageLink      = regexp.MustCompile(`\]\((/[^)\s#?]*)[^)]*\)|href="(/[^"#?]*)[^"]*"`)
	exampleMarker = regexp.MustCompile("(?s)\\{/\\*\\s*op:\\s*(\\w+)\\s+(request|response\\s+\\d{3})\\s*\\*/\\}\\s*\n+```json[^\n]*\n(.*?)\n```")
	looseMarker   = regexp.MustCompile(`\{/\*\s*op:`)
	fencedCode    = regexp.MustCompile("(?s)```.*?```")
	inlineCode    = regexp.MustCompile("`[^`\n]*`")
)

func readSitePages(site string) (map[string]string, error) {
	pages := map[string]string{}
	err := filepath.WalkDir(site, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".mdx" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(site, path)
		if err != nil {
			return err
		}
		pages[strings.TrimSuffix(filepath.ToSlash(rel), ".mdx")] = string(data)
		return nil
	})
	return pages, err
}

func sortedPages(pages map[string]string) []string {
	names := make([]string, 0, len(pages))
	for n := range pages {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func checkNavigation(cfg siteConfig, set *apiSet, pages map[string]string, report *problems) {
	data, err := os.ReadFile(filepath.Join(cfg.Site, "docs.json"))
	if err != nil {
		report.add("docs.json: %v", err)
		return
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		report.add("docs.json: %v", err)
		return
	}
	listed := map[string]bool{}
	collectPages(doc, false, listed)
	for page := range listed {
		if _, ok := pages[page]; !ok {
			report.add("docs.json lists page %s, which does not exist", page)
		}
	}
	for _, op := range set.ops {
		if !listed[op.Page] {
			report.add("operation %s: page %s is not in the docs.json navigation", op.ID, op.Page)
		}
	}
	for _, page := range sortedPages(pages) {
		if !listed[page] {
			report.add("page %s is not in the docs.json navigation", page)
		}
	}
}

func collectPages(n any, inPages bool, out map[string]bool) {
	switch v := n.(type) {
	case map[string]any:
		for k, child := range v {
			collectPages(child, k == "pages", out)
		}
	case []any:
		for _, child := range v {
			collectPages(child, inPages, out)
		}
	case string:
		if inPages {
			out[v] = true
		}
	}
}

func checkGuides(set *apiSet, pages map[string]string, report *problems) {
	byPage := map[string]string{}
	for _, op := range set.ops {
		byPage[op.Page] = op.ID
	}
	valid := map[*apiSpec]*validator{}
	for _, api := range set.apis {
		v, err := newValidator(api)
		if err != nil {
			report.add("load the public spec of %s into the schema validator: %v", api.cfg.Name, err)
			return
		}
		valid[api] = v
	}
	cited := map[string]bool{}
	for _, name := range sortedPages(pages) {
		if set.isReferencePage(name) {
			continue
		}
		content := pages[name]
		for _, m := range pageLink.FindAllStringSubmatch(content, -1) {
			target := strings.TrimPrefix(m[1]+m[2], "/")
			if _, ok := pages[target]; !ok {
				report.add("%s.mdx links to /%s, which does not exist", name, target)
			}
			if id, ok := byPage[target]; ok && name+".mdx" != catalogPage {
				cited[id] = true
			}
		}
		checkExamples(name, content, set, valid, report)
		checkMathDelimiters(name, content, report)
	}
	for _, op := range set.ops {
		if !cited[op.ID] {
			report.add("operation %s is not cited by any guide; link /%s where a client learns to use it", op.ID, op.Page)
		}
	}
}

func checkExamples(page, content string, set *apiSet, validators map[*apiSpec]*validator, report *problems) {
	matches := exampleMarker.FindAllStringSubmatch(content, -1)
	if loose := len(looseMarker.FindAllString(content, -1)); loose != len(matches) {
		report.add("%s.mdx: %d example markers, but only %d are followed by a ```json block", page, loose, len(matches))
	}
	for _, m := range matches {
		id, what, body := m[1], strings.Fields(m[2]), m[3]
		op, ok := set.byID[id]
		if !ok {
			report.add("%s.mdx: an example names operation %s, which the contract does not have", page, id)
			continue
		}
		valid := validators[op.api]
		var media media
		var found bool
		if what[0] == "request" {
			media, found = valid.requestMedia(op)
		} else {
			media, found = valid.responseMedia(op, what[1])
		}
		if !found {
			report.add("%s.mdx: an example of %s names %q, which the operation does not have", page, id, strings.Join(what, " "))
			continue
		}
		instance, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(body)))
		if err != nil {
			report.add("%s.mdx: an example of %s is not valid JSON: %v", page, id, err)
			continue
		}
		if err := valid.validate(media, instance); err != nil {
			report.add("%s.mdx: an example of %s %s does not match the schema: %s", page, id, strings.Join(what, " "), oneLine(err))
		}
	}
}

func siteFiles(cfg siteConfig) ([]string, error) {
	files := []string{}
	err := filepath.WalkDir(cfg.Site, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(cfg.Site, path)
		if slices.Contains(cfg.ScanSkip, filepath.ToSlash(rel)) {
			return nil
		}
		files = append(files, path)
		return nil
	})
	return files, err
}

func checkMathDelimiters(page, content string, report *problems) {
	prose := inlineCode.ReplaceAllString(fencedCode.ReplaceAllString(content, ""), "")
	for i := strings.IndexByte(prose, '$'); i >= 0; {
		if i == 0 || prose[i-1] != '\\' {
			end := min(i+30, len(prose))
			report.add("%s.mdx: unescaped $ outside code starts math in Mintlify; write \\$ (%q)", page, prose[i:end])
		}
		next := strings.IndexByte(prose[i+1:], '$')
		if next < 0 {
			break
		}
		i += next + 1
	}
}
