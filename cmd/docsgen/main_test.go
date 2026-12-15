package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRoutesFor(t *testing.T, cfg siteConfig, path string) {
	t.Helper()
	set, err := loadAPIs(cfg, cfg.publicSpecPath)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("modules:\n")
	for _, api := range set.apis {
		prefix := api.cfg.EdgePrefix
		b.WriteString("  - name: " + api.cfg.EdgeModule + "\n    prefix: " + prefix + "\n    routes:\n")
		for _, op := range api.ops {
			b.WriteString("      - {method: " + op.Method + ", path: \"" + strings.TrimPrefix(op.Path, prefix) + "\", scope: " + op.Scope + "}\n")
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copySite(t *testing.T) (string, siteConfig) {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "site"), os.DirFS("site")); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig("public.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Site = filepath.Join(dir, "site")
	return dir, cfg
}

func writeConfig(t *testing.T, dir string, cfg siteConfig) string {
	t.Helper()
	data, err := os.ReadFile("public.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "public.yaml")
	text := strings.Replace(string(data), "site: site\n", "site: "+cfg.Site+"\n", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckAcceptsTheRepositorySite(t *testing.T) {
	t.Chdir("../..")
	dir, cfg := copySite(t)
	routes := filepath.Join(dir, "routes.yaml")
	writeRoutesFor(t, cfg, routes)
	if err := runCheck(options{config: writeConfig(t, dir, cfg), routes: routes}); err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedReferenceHasEveryOperationAtItsPublicPath(t *testing.T) {
	t.Chdir("../..")
	cfg, err := loadConfig("public.yaml")
	if err != nil {
		t.Fatal(err)
	}
	files, err := generateFiles(cfg)
	if err != nil {
		t.Fatal(err)
	}
	set, err := loadAPIs(cfg, func(a apiConfig) string { return a.Spec })
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range set.ops {
		stub := files["referencia/"+op.Tag+"/"+kebab(op.ID)+".mdx"]
		if !strings.Contains(stub, `openapi: "`+op.Method+" /ledger"+op.Path+`"`) {
			t.Errorf("%s: stub %q", op.ID, stub)
		}
	}
	spec := files[cfg.APIs[0].PublicSpec]
	for _, unwanted := range []string{"x-kumi-surface", "x-kumi-block", "x-kumi-release", "\n  /v1/", "url: https://api.kumi.dev/ledger"} {
		if strings.Contains(spec, unwanted) {
			t.Errorf("public spec has %q", unwanted)
		}
	}
	if !strings.Contains(spec, "Error codes this operation can return: `KUMI-0001`") {
		t.Error("public spec does not list the error codes in the descriptions")
	}
}

func TestCheckReportsEveryProblemAtOnce(t *testing.T) {
	t.Chdir("../..")
	dir, cfg := copySite(t)
	guide := "---\ntitle: x\n---\n\nVeja [x](/referencia/ledgers/archive-ledger), custa R$ 1,00 e R$ 2,00.\n\n{/* op: createLedger request */}\n```json\n{\"name\": \"\"}\n```\n"
	if err := os.WriteFile(filepath.Join(cfg.Site, "extra.mdx"), []byte(guide), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cfg.Site, "referencia", "ledgers", "get-ledger.mdx")); err != nil {
		t.Fatal(err)
	}
	err := runCheck(options{config: writeConfig(t, dir, cfg)})
	if err == nil {
		t.Fatal("expected problems")
	}
	for _, want := range []string{
		"referencia/ledgers/get-ledger.mdx is not what the bundle generates",
		"links to /referencia/ledgers/archive-ledger, which does not exist",
		"page extra is not in the docs.json navigation",
		"an example of createLedger request does not match the schema",
		"unescaped $ outside code",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

const secondSpec = `openapi: 3.1.0
info: {title: Events, version: 0.1.0}
tags: [{name: subscriptions}]
paths:
  /v1/subscriptions:
    post:
      operationId: createSubscription
      summary: Create a subscription
      tags: [subscriptions]
      security: [{bearerAuth: ["events:subscriptions:write"]}]
      responses:
        "201": {description: Created}
`

func TestGenerateWritesEverySpecOfASecondAPI(t *testing.T) {
	t.Chdir("../..")
	cfg, err := loadConfig("public.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(t.TempDir(), "events.v1.yaml")
	if err = os.WriteFile(spec, []byte(secondSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.APIs = append(cfg.APIs, apiConfig{
		Name: "events", Spec: spec, PublicSpec: "openapi/events.yaml", ReferenceDir: "eventos",
		EdgePrefix: "/events", Server: "https://api.kumi.dev", Description: "Events.",
	})
	if err = cfg.validate(); err != nil {
		t.Fatal(err)
	}
	files, err := generateFiles(cfg)
	if err != nil {
		t.Fatal(err)
	}
	stub := files["eventos/subscriptions/create-subscription.mdx"]
	if !strings.Contains(stub, `openapi: "POST /events/v1/subscriptions"`) {
		t.Errorf("stub %q", stub)
	}
	if !strings.Contains(files["openapi/events.yaml"], "/events/v1/subscriptions:") {
		t.Errorf("public spec of the second API: %q", files["openapi/events.yaml"])
	}
	if files["openapi/kura.yaml"] == "" || files["referencia/ledgers/create-ledger.mdx"] == "" {
		t.Error("the first API is no longer generated")
	}
}

func TestLoadAPIsRefusesAnOperationIDInTwoAPIs(t *testing.T) {
	t.Chdir("../..")
	cfg, err := loadConfig("public.yaml")
	if err != nil {
		t.Fatal(err)
	}
	twin := cfg.APIs[0]
	twin.Name, twin.ReferenceDir, twin.EdgePrefix, twin.PublicSpec = "twin", "gemeo", "/twin", "openapi/twin.yaml"
	cfg.APIs = append(cfg.APIs, twin)
	if _, err := loadAPIs(cfg, func(a apiConfig) string { return a.Spec }); err == nil || !strings.Contains(err.Error(), "is in both kura and twin") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadConfigRefusesWhatCannotBePublished(t *testing.T) {
	api := "apis:\n  - {name: kura, spec: s, public_spec: p, reference_dir: r, edge_prefix: %s, server: https://api.kumi.dev, description: d}\n"
	cases := map[string]string{
		"no api":               "site: site\ncatalog: c\napis: []\n",
		"missing site":         "catalog: c\n" + fmt.Sprintf(api, "/ledger"),
		"edge prefix slash":    "site: site\ncatalog: c\n" + fmt.Sprintf(api, "/ledger/"),
		"unknown key":          "site: site\ncatalog: c\nspec: s\n" + fmt.Sprintf(api, "/ledger"),
		"same prefix twice":    "site: site\ncatalog: c\n" + fmt.Sprintf(api, "/ledger") + strings.Replace(strings.Replace(fmt.Sprintf(api, "/ledger"), "apis:\n", "", 1), "kura", "other", 1),
		"nested reference dir": "site: site\ncatalog: c\n" + strings.Replace(fmt.Sprintf(api, "/ledger"), "reference_dir: r", "reference_dir: a/b", 1),
		"missing api field":    "site: site\ncatalog: c\n" + strings.Replace(fmt.Sprintf(api, "/ledger"), "server: https://api.kumi.dev, ", "", 1),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "public.yaml")
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfig(path); err == nil {
				t.Fatalf("accepted:\n%s", text)
			}
		})
	}
}
