package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

type options struct {
	config string
	routes string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: docsgen generate|check [flags]")
		os.Exit(2)
	}
	o := options{}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	fs.StringVar(&o.config, "config", "public.yaml", "what is public: the APIs and their specs and edge prefixes, hosts, error prefixes")
	fs.StringVar(&o.routes, "routes", "", "route table of the edge (edge-torii internal/authz/routes/routes.yaml); empty skips the edge check")
	if err := fs.Parse(os.Args[2:]); err != nil {
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "generate":
		err = runGenerate(o)
	case "check":
		err = runCheck(o)
	default:
		err = fmt.Errorf("unknown command %q, expected generate or check", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "docsgen:", err)
		os.Exit(1)
	}
}

func runGenerate(o options) error {
	cfg, err := loadConfig(o.config)
	if err != nil {
		return err
	}
	files, err := generateFiles(cfg)
	if err != nil {
		return err
	}
	if err := writeGenerated(cfg, files); err != nil {
		return err
	}
	fmt.Printf("docsgen: wrote %d files to %s\n", len(files), cfg.Site)
	return nil
}

func runCheck(o options) error {
	cfg, err := loadConfig(o.config)
	if err != nil {
		return err
	}
	var report problems
	files, err := generateFiles(cfg)
	if err != nil {
		return err
	}
	checkGenerated(cfg, files, &report)
	set, err := loadAPIs(cfg, cfg.publicSpecPath)
	if err != nil {
		report.add("%v", err)
		return report.err()
	}
	for _, api := range set.apis {
		validateContractExamples(api, &report)
	}
	if o.routes != "" {
		checkEdgeRoutes(set, o.routes, &report)
	}
	pages, err := readSitePages(cfg.Site)
	if err != nil {
		return err
	}
	checkNavigation(cfg, set, pages, &report)
	checkGuides(set, pages, &report)
	checkLeaks(cfg, &report)
	if len(report) > 0 {
		return report.err()
	}
	fmt.Printf("docsgen: %d APIs, %d operations, %d pages checked in %s\n", len(set.apis), len(set.ops), len(pages), cfg.Site)
	return nil
}

type problems []string

func (p *problems) add(format string, args ...any) {
	*p = append(*p, fmt.Sprintf(format, args...))
}

func (p problems) err() error {
	return errors.New(fmt.Sprintf("%d problems:\n  ", len(p)) + strings.Join(p, "\n  "))
}
