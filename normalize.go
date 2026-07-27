package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var errNormalizeFailed = errors.New("unicode normalization failed")

type entry struct {
	path  string
	depth int
}

type summary struct {
	removed     int
	renamed     int
	skipped     int
	unconverted int
}

func normalizeRoot(root string, dryRun, verbose bool) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}

	entries, inaccessible, err := collectEntries(absRoot, verbose)
	if err != nil {
		return fmt.Errorf("scan filesystem: %w", err)
	}

	result, err := processEntries(entries, dryRun, verbose)
	if err != nil {
		return fmt.Errorf("process entries: %w", err)
	}
	result.skipped += inaccessible

	mode := "applied"
	if dryRun {
		mode = "planned"
	}
	fmt.Printf("%s changes under %s\n", mode, absRoot)
	fmt.Printf("removed junk files: %d\n", result.removed)
	fmt.Printf("renamed files/directories: %d\n", result.renamed)
	fmt.Printf("skipped inaccessible entries: %d\n", result.skipped)
	fmt.Printf("unable to store NFC names: %d\n", result.unconverted)
	if result.unconverted > 0 {
		return fmt.Errorf("%d name(s) could not be stored as NFC; this filesystem normalizes names to NFD", result.unconverted)
	}
	return nil
}

func collectEntries(root string, verbose bool) ([]entry, int, error) {
	entries := make([]entry, 0, 128)
	inaccessible := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if isPermissionError(walkErr) {
				inaccessible++
				if verbose {
					fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", path, walkErr)
				}
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		depth := strings.Count(rel, string(os.PathSeparator)) + 1
		entries = append(entries, entry{path: path, depth: depth})
		if d.IsDir() && isMacOSJunk(d.Name()) {
			// Metadata directories can be unreadable even when their parent is accessible.
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].depth != entries[j].depth {
			return entries[i].depth > entries[j].depth
		}
		return entries[i].path > entries[j].path
	})
	return entries, inaccessible, nil
}

func processEntries(entries []entry, dryRun, verbose bool) (summary, error) {
	var result summary

	for _, item := range entries {
		base := filepath.Base(item.path)
		if isMacOSJunk(base) {
			if dryRun {
				fmt.Printf("remove %s\n", item.path)
			} else if err := os.RemoveAll(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				if isPermissionError(err) {
					if verbose {
						fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, err)
					}
					result.skipped++
					continue
				}
				return result, err
			} else if verbose {
				fmt.Printf("remove %s\n", item.path)
			}
			result.removed++
			continue
		}

		normalized, err := normalizeToNFC(base)
		if err != nil {
			return result, fmt.Errorf("normalize %s: %w", item.path, err)
		}
		if normalized == base {
			continue
		}

		target := filepath.Join(filepath.Dir(item.path), normalized)
		if dryRun {
			fmt.Printf("rename %s -> %s\n", item.path, target)
			result.renamed++
			continue
		}

		if targetInfo, err := os.Stat(target); err == nil {
			sourceInfo, statErr := os.Stat(item.path)
			if statErr != nil {
				if errors.Is(statErr, os.ErrNotExist) {
					continue
				}
				if isPermissionError(statErr) {
					if verbose {
						fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, statErr)
					}
					result.skipped++
					continue
				}
				return result, statErr
			}
			if os.SameFile(sourceInfo, targetInfo) {
				if err := renameViaTemp(item.path, target); err != nil {
					if isPermissionError(err) {
						if verbose {
							fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, err)
						}
						result.skipped++
						continue
					}
					return result, err
				}
				stored, verifyErr := directoryContainsExactName(filepath.Dir(target), normalized)
				if verifyErr != nil {
					return result, verifyErr
				}
				if !stored {
					result.unconverted++
					if verbose {
						fmt.Fprintf(os.Stderr, "unable to store NFC name %s\n", target)
					}
					continue
				}
				result.renamed++
				if verbose {
					fmt.Printf("rename %s -> %s\n", item.path, target)
				}
				continue
			}

			same, compareErr := sameFileContents(item.path, target)
			if compareErr != nil {
				if isPermissionError(compareErr) {
					if verbose {
						fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, compareErr)
					}
					result.skipped++
					continue
				}
				return result, compareErr
			}
			if same {
				if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
					if isPermissionError(err) {
						if verbose {
							fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, err)
						}
						result.skipped++
						continue
					}
					return result, err
				}
				result.renamed++
				if verbose {
					fmt.Printf("remove duplicate %s\n", item.path)
				}
				continue
			}
			return result, fmt.Errorf("rename collision: %s -> %s", item.path, target)
		} else if isPermissionError(err) {
			if verbose {
				fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", target, err)
			}
			result.skipped++
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return result, err
		}

		if err := os.Rename(item.path, target); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if isPermissionError(err) {
				if verbose {
					fmt.Fprintf(os.Stderr, "skip inaccessible %s: %v\n", item.path, err)
				}
				result.skipped++
				continue
			}
			return result, err
		}
		stored, verifyErr := directoryContainsExactName(filepath.Dir(target), normalized)
		if verifyErr != nil {
			return result, verifyErr
		}
		if !stored {
			result.unconverted++
			if verbose {
				fmt.Fprintf(os.Stderr, "unable to store NFC name %s\n", target)
			}
			continue
		}
		result.renamed++
		if verbose {
			fmt.Printf("rename %s -> %s\n", item.path, target)
		}
	}

	return result, nil
}

func isPermissionError(err error) bool {
	return errors.Is(err, fs.ErrPermission)
}

func directoryContainsExactName(dir, name string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, item := range entries {
		if item.Name() == name {
			return true, nil
		}
	}
	return false, nil
}

func renameViaTemp(source, target string) error {
	tempPath, err := makeTempRenamePath(source)
	if err != nil {
		return err
	}
	if err := os.Rename(source, tempPath); err != nil {
		return err
	}
	if err := os.Rename(tempPath, target); err != nil {
		_ = os.Rename(tempPath, source)
		return err
	}
	return nil
}

func isMacOSJunk(name string) bool {
	if strings.HasPrefix(name, "._") {
		return true
	}
	switch name {
	case ".AppleDB",
		".AppleDesktop",
		".AppleDouble",
		".com.apple.timemachine.donotpresent",
		".DocumentRevisions-V100",
		".DS_Store",
		".fseventsd",
		".LSOverride",
		".Spotlight-V100",
		".TemporaryItems",
		".Trashes",
		".Trash",
		".VolumeIcon.icns":
		return true
	default:
		return false
	}
}

func normalizeToNFC(input string) (string, error) {
	return norm.NFC.String(input), nil
}

func sameFileContents(left, right string) (bool, error) {
	leftInfo, err := os.Stat(left)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false, err
	}
	if leftInfo.IsDir() || rightInfo.IsDir() {
		return false, nil
	}
	if leftInfo.Size() != rightInfo.Size() {
		return false, nil
	}
	leftData, err := os.ReadFile(left)
	if err != nil {
		return false, err
	}
	rightData, err := os.ReadFile(right)
	if err != nil {
		return false, err
	}
	return bytes.Equal(leftData, rightData), nil
}

func makeTempRenamePath(source string) (string, error) {
	dir := filepath.Dir(source)
	base := filepath.Base(source)
	for i := range 1000 {
		candidate := filepath.Join(dir, fmt.Sprintf(".demac-tmp-%03d-%s", i, base))
		if candidate == source {
			continue
		}
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("unable to allocate temporary rename path for %s", source)
}
