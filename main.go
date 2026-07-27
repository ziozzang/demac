package main

import (
	"context"
	"flag"
	"fmt"
	"os"
)

var version = "dev"

const (
	updateRepo = "ziozzang/demac"
	author     = "ziozzang@gmail.com"
	projectURL = "https://github.com/ziozzang/demac"
)

func main() {
	refreshUpdateCache(os.Args[1:])
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "demac:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return cmdNormalize(args)
	}

	switch args[0] {
	case "update", "self-update":
		return cmdUpdate(ctx, args[1:])
	case "version", "--version", "-v":
		fmt.Println(version)
		return nil
	case "about":
		fmt.Printf("demac %s\nAuthor: %s\nGitHub: %s\n", version, author, projectURL)
		return nil
	case "help", "-h", "--help":
		usage()
		return nil
	}

	if looksLikeFlagOrPath(args[0]) {
		return cmdNormalize(args)
	}

	return fmt.Errorf("unknown command %q", args[0])
}

func looksLikeFlagOrPath(arg string) bool {
	if len(arg) == 0 || arg[0] == '-' || arg == "." || arg == ".." {
		return true
	}
	_, err := os.Lstat(arg)
	return err == nil
}

func usage() {
	fmt.Print(`demac - normalize macOS Hangul filenames and remove Finder junk

Usage:
  demac [--root DIR] [--dry-run] [--verbose]
  demac update [--check] [--force]
  demac version
  demac about

Examples:
  demac ~/target
  demac --dry-run --root ~/target
  demac --root ~/target
  demac update --check
`)
}

func cmdNormalize(args []string) error {
	fs := flag.NewFlagSet("demac", flag.ContinueOnError)
	root := fs.String("root", ".", "target directory to process")
	dryRun := fs.Bool("dry-run", false, "print planned changes without applying them")
	verbose := fs.Bool("verbose", false, "print each change and inaccessible entry")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("expected at most one positional path, got %d", fs.NArg())
	}
	if fs.NArg() == 1 {
		*root = fs.Arg(0)
	}
	return normalizeRoot(*root, *dryRun, *verbose)
}
