//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"

	flag "github.com/spf13/pflag"
)

var version = "dev"

func versionString() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func convertFile(inputPath, outputDir string) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	out, err := convertBytes(data)
	if err != nil {
		return err
	}

	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	outPath := filepath.Join(outputDir, base+".jpg")

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	if err := os.WriteFile(outPath, out.JPEG, 0o644); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	fmt.Printf("OK  %-40s -> %s  [%s]\n", filepath.Base(inputPath), outPath, out.Ratio)
	return nil
}

func collectInputs(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		entries, err := os.ReadDir(arg)
		if err != nil {
			return nil, err
		}
		found := false
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
				files = append(files, filepath.Join(arg, e.Name()))
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("no .bin files in directory %s", arg)
		}
	}
	return files, nil
}

func main() {
	outputDir := flag.StringP("output", "o", "", "output directory (default: same as input file)")
	showVersion := flag.BoolP("version", "V", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: brawl-screenshot-converter [-o dir] <file.bin|directory> ...\n\n")
		fmt.Fprintf(os.Stderr, "Converts Super Smash Bros. Brawl screenshot .bin files to JPEG.\n")
		fmt.Fprintf(os.Stderr, "Directories are scanned for .bin files.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("brawl-screenshot-converter", versionString())
		return
	}

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(1)
	}

	files, err := collectInputs(flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR %v\n", err)
		os.Exit(1)
	}

	var failed atomic.Int64
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))

	for _, f := range files {
		dir := *outputDir
		if dir == "" {
			dir = filepath.Dir(f)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := convertFile(f, dir); err != nil {
				fmt.Fprintf(os.Stderr, "ERROR %s: %v\n", filepath.Base(f), err)
				failed.Add(1)
			}
		}()
	}
	wg.Wait()

	if n := failed.Load(); n > 0 {
		fmt.Fprintf(os.Stderr, "%d file(s) failed\n", n)
		os.Exit(1)
	}
}
