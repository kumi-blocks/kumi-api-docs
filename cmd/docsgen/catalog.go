package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type errorCode struct {
	Code       string   `yaml:"code"`
	Name       string   `yaml:"name"`
	Status     int      `yaml:"status"`
	Title      string   `yaml:"title"`
	Owner      string   `yaml:"owner"`
	Operations []string `yaml:"operations"`
}

func loadCatalog(path string, prefixes []string, set *apiSet) ([]errorCode, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Errors []errorCode `yaml:"errors"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	public := []errorCode{}
	for _, e := range doc.Errors {
		if !slices.Contains(prefixes, codePrefix(e.Code)) {
			continue
		}
		ops := []string{}
		for _, id := range e.Operations {
			if _, ok := set.byID[id]; ok {
				ops = append(ops, id)
			}
		}
		e.Operations = ops
		public = append(public, e)
	}
	known := map[string]bool{}
	for _, e := range public {
		known[e.Code] = true
	}
	for _, op := range set.ops {
		for _, code := range op.ErrorCodes {
			if !known[code] {
				return nil, fmt.Errorf("%s returns %s, which is not in a public error prefix of %s", op.ID, code, path)
			}
		}
	}
	return public, nil
}

func codePrefix(code string) string {
	prefix, _, _ := strings.Cut(code, "-")
	return prefix
}
