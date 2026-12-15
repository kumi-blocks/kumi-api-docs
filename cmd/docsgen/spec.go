package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

var methodOrder = []string{"get", "post", "put", "patch", "delete"}

type apiSet struct {
	apis []*apiSpec
	ops  []*operation
	byID map[string]*operation
}

type apiSpec struct {
	cfg  apiConfig
	doc  map[string]any
	ops  []*operation
	tags []string
	byID map[string]*operation
}

type operation struct {
	ID          string
	Method      string
	Path        string
	Tag         string
	Summary     string
	Description string
	Scope       string
	ErrorCodes  []string
	Page        string
	api         *apiSpec
	node        map[string]any
	pointer     string
}

func loadAPIs(cfg siteConfig, specPath func(apiConfig) string) (*apiSet, error) {
	set := &apiSet{byID: map[string]*operation{}}
	for _, a := range cfg.APIs {
		api, err := loadSpec(specPath(a))
		if err != nil {
			return nil, err
		}
		api.cfg = a
		for _, op := range api.ops {
			if other, dup := set.byID[op.ID]; dup {
				return nil, fmt.Errorf("operationId %s is in both %s and %s", op.ID, other.api.cfg.Name, a.Name)
			}
			op.api = api
			op.Page = a.ReferenceDir + "/" + op.Tag + "/" + kebab(op.ID)
			set.byID[op.ID] = op
			set.ops = append(set.ops, op)
		}
		set.apis = append(set.apis, api)
	}
	return set, nil
}

func (s *apiSet) isReferencePage(page string) bool {
	return slices.ContainsFunc(s.apis, func(a *apiSpec) bool {
		return strings.HasPrefix(page, a.cfg.ReferenceDir+"/")
	})
}

func loadSpec(path string) (*apiSpec, error) {
	doc, err := readYAMLAsJSON(path)
	if err != nil {
		return nil, err
	}
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: not an OpenAPI document", path)
	}
	api := &apiSpec{doc: root, byID: map[string]*operation{}}
	for _, t := range asSlice(root["tags"]) {
		api.tags = append(api.tags, asString(asMap(t)["name"]))
	}
	if err := api.collectOperations(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return api, nil
}

func readYAMLAsJSON(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw any
	if err = yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
}

func (a *apiSpec) collectOperations() error {
	paths := asMap(a.doc["paths"])
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, path := range keys {
		item := asMap(paths[path])
		for _, method := range methodOrder {
			node, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			op, err := newOperation(path, method, node)
			if err != nil {
				return err
			}
			if _, dup := a.byID[op.ID]; dup {
				return fmt.Errorf("operationId %s repeated", op.ID)
			}
			if !slices.Contains(a.tags, op.Tag) {
				return fmt.Errorf("%s: tag %q is not declared", op.ID, op.Tag)
			}
			a.byID[op.ID] = op
			a.ops = append(a.ops, op)
		}
	}
	return nil
}

func newOperation(path, method string, node map[string]any) (*operation, error) {
	op := &operation{
		ID:          asString(node["operationId"]),
		Method:      strings.ToUpper(method),
		Path:        path,
		Summary:     asString(node["summary"]),
		Description: asString(node["description"]),
		node:        node,
		pointer:     "/paths/" + escapePointer(path) + "/" + method,
	}
	if op.ID == "" {
		return nil, fmt.Errorf("%s %s has no operationId", op.Method, path)
	}
	tags := asSlice(node["tags"])
	if len(tags) == 0 {
		return nil, fmt.Errorf("%s: has no tag", op.ID)
	}
	op.Tag = asString(tags[0])
	for _, req := range asSlice(node["security"]) {
		for _, scope := range asSlice(asMap(req)["bearerAuth"]) {
			op.Scope = asString(scope)
		}
	}
	if op.Scope == "" {
		return nil, fmt.Errorf("%s: has no bearerAuth scope", op.ID)
	}
	for _, code := range asSlice(node["x-kumi-error-codes"]) {
		op.ErrorCodes = append(op.ErrorCodes, asString(code))
	}
	return op, nil
}

func (a *apiSpec) resolve(node map[string]any) (map[string]any, string) {
	ref := asString(node["$ref"])
	if ref == "" {
		return node, ""
	}
	pointer := strings.TrimPrefix(ref, "#")
	return asMap(a.at(pointer)), pointer
}

func (a *apiSpec) at(pointer string) any {
	var cur any = a.doc
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		cur = asMap(cur)[unescapePointer(part)]
	}
	return cur
}

func escapePointer(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

func unescapePointer(s string) string {
	return strings.NewReplacer("~1", "/", "~0", "~").Replace(s)
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
