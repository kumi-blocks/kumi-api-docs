package main

import (
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const specURL = "spec.json"

type validator struct {
	api      *apiSpec
	compiler *jsonschema.Compiler
	cache    map[string]*jsonschema.Schema
}

func newValidator(api *apiSpec) (*validator, error) {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	if err := c.AddResource(specURL, api.doc); err != nil {
		return nil, err
	}
	return &validator{api: api, compiler: c, cache: map[string]*jsonschema.Schema{}}, nil
}

type media struct {
	pointer string
	node    map[string]any
}

func (v *validator) requestMedia(op *operation) (media, bool) {
	return v.mediaAt(op.pointer + "/requestBody")
}

func (v *validator) responseMedia(op *operation, status string) (media, bool) {
	return v.mediaAt(op.pointer + "/responses/" + status)
}

func (v *validator) mediaAt(pointer string) (media, bool) {
	node, refPointer := v.api.resolve(asMap(v.api.at(pointer)))
	if node == nil {
		return media{}, false
	}
	if refPointer != "" {
		pointer = refPointer
	}
	content := asMap(node["content"])
	types := sortedKeys(content)
	if len(types) == 0 {
		return media{}, false
	}
	return media{pointer: pointer + "/content/" + escapePointer(types[0]), node: asMap(content[types[0]])}, true
}

func (v *validator) validate(m media, instance any) error {
	ptr := m.pointer + "/schema"
	schema, ok := v.cache[ptr]
	if !ok {
		var err error
		schema, err = v.compiler.Compile(specURL + "#" + ptr)
		if err != nil {
			return err
		}
		v.cache[ptr] = schema
	}
	return schema.Validate(instance)
}

func (v *validator) examples(m media) map[string]any {
	out := map[string]any{}
	if ex, ok := m.node["example"]; ok {
		out["example"] = ex
	}
	for name, raw := range asMap(m.node["examples"]) {
		resolved, _ := v.api.resolve(asMap(raw))
		if value, ok := resolved["value"]; ok {
			out[name] = value
		}
	}
	return out
}

func validateContractExamples(api *apiSpec, report *problems) {
	v, err := newValidator(api)
	if err != nil {
		report.add("load the contract into the schema validator: %v", err)
		return
	}
	for _, op := range api.ops {
		if m, ok := v.requestMedia(op); ok {
			v.checkExamples(op.ID+" request", m, report)
		}
		for _, status := range sortedKeys(asMap(op.node["responses"])) {
			if m, ok := v.responseMedia(op, status); ok {
				v.checkExamples(op.ID+" response "+status, m, report)
			}
		}
	}
}

func (v *validator) checkExamples(where string, m media, report *problems) {
	for name, value := range v.examples(m) {
		if err := v.validate(m, value); err != nil {
			report.add("contract example %q of %s does not match its schema: %s", name, where, oneLine(err))
		}
	}
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(fmt.Sprint(err)), " ")
}
