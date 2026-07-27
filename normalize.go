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
	removed int
	renamed int
}

func normalizeRoot(root string, dryRun bool) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}

	entries, err := collectEntries(absRoot)
	if err != nil {
		return fmt.Errorf("scan filesystem: %w", err)
	}

	result, err := processEntries(entries, dryRun)
	if err != nil {
		return fmt.Errorf("process entries: %w", err)
	}

	mode := "applied"
	if dryRun {
		mode = "planned"
	}
	fmt.Printf("%s changes under %s\n", mode, absRoot)
	fmt.Printf("removed junk files: %d\n", result.removed)
	fmt.Printf("renamed files/directories: %d\n", result.renamed)
	return nil
}

func collectEntries(root string) ([]entry, error) {
	entries := make([]entry, 0, 128)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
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
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].depth != entries[j].depth {
			return entries[i].depth > entries[j].depth
		}
		return entries[i].path > entries[j].path
	})
	return entries, nil
}

func processEntries(entries []entry, dryRun bool) (summary, error) {
	var result summary

	for _, item := range entries {
		base := filepath.Base(item.path)
		if isMacOSJunk(base) {
			if dryRun {
				fmt.Printf("remove %s\n", item.path)
			} else if err := os.RemoveAll(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return result, err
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
				return result, statErr
			}
			if os.SameFile(sourceInfo, targetInfo) {
				if err := renameViaTemp(item.path, target); err != nil {
					return result, err
				}
				result.renamed++
				continue
			}

			same, compareErr := sameFileContents(item.path, target)
			if compareErr != nil {
				return result, compareErr
			}
			if same {
				if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return result, err
				}
				result.renamed++
				continue
			}
			return result, fmt.Errorf("rename collision: %s -> %s", item.path, target)
		} else if !errors.Is(err, os.ErrNotExist) {
			return result, err
		}

		if err := os.Rename(item.path, target); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return result, err
		}
		result.renamed++
	}

	return result, nil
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
