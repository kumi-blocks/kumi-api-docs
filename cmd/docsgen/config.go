package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type siteConfig struct {
	Site           string      `yaml:"site"`
	Catalog        string      `yaml:"catalog"`
	APIs           []apiConfig `yaml:"apis"`
	ErrorPrefixes  []string    `yaml:"error_prefixes"`
	AllowedHosts   []string    `yaml:"allowed_hosts"`
	ForbiddenTerms []string    `yaml:"forbidden_terms"`
	ForbiddenRegex []string    `yaml:"forbidden_patterns"`
	ScanSkip       []string    `yaml:"scan_skip"`
}

type apiConfig struct {
	Name         string `yaml:"name"`
	Spec         string `yaml:"spec"`
	PublicSpec   string `yaml:"public_spec"`
	ReferenceDir string `yaml:"reference_dir"`
	EdgeModule   string `yaml:"edge_module"`
	EdgePrefix   string `yaml:"edge_prefix"`
	Server       string `yaml:"server"`
	Description  string `yaml:"description"`
}

func loadConfig(path string) (siteConfig, error) {
	cfg := siteConfig{}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func (c siteConfig) validate() error {
	missing := missingFields(map[string]string{"site": c.Site, "catalog": c.Catalog})
	if len(missing) > 0 {
		return fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	if len(c.APIs) == 0 {
		return fmt.Errorf("apis lists no API")
	}
	seen := map[string]string{}
	for i, a := range c.APIs {
		if err := a.validate(); err != nil {
			return fmt.Errorf("apis[%d] %s: %w", i, a.Name, err)
		}
		for key, value := range map[string]string{
			"name": a.Name, "public_spec": a.PublicSpec, "reference_dir": a.ReferenceDir, "edge_prefix": a.EdgePrefix,
		} {
			if other, dup := seen[key+"="+value]; dup {
				return fmt.Errorf("apis %s and %s have the same %s %s", other, a.Name, key, value)
			}
			seen[key+"="+value] = a.Name
		}
	}
	return nil
}

func (a apiConfig) validate() error {
	missing := missingFields(map[string]string{
		"name": a.Name, "spec": a.Spec, "public_spec": a.PublicSpec, "reference_dir": a.ReferenceDir,
		"edge_prefix": a.EdgePrefix, "server": a.Server, "description": a.Description,
	})
	if len(missing) > 0 {
		return fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	if !strings.HasPrefix(a.EdgePrefix, "/") || strings.HasSuffix(a.EdgePrefix, "/") {
		return fmt.Errorf("edge_prefix %q must start with / and not end with /", a.EdgePrefix)
	}
	if strings.Contains(a.ReferenceDir, "/") || strings.Contains(a.ReferenceDir, "..") {
		return fmt.Errorf("reference_dir %q must be one folder of the site", a.ReferenceDir)
	}
	return nil
}

func missingFields(fields map[string]string) []string {
	missing := []string{}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if fields[name] == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func (c siteConfig) publicSpecPath(a apiConfig) string {
	return c.Site + "/" + a.PublicSpec
}

func (c siteConfig) edgePrefixes() []string {
	prefixes := make([]string, 0, len(c.APIs))
	for _, a := range c.APIs {
		prefixes = append(prefixes, a.EdgePrefix)
	}
	return prefixes
}
