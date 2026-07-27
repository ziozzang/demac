# demac

`demac` recursively fixes macOS Hangul filename decomposition and removes common Finder junk such as `._*` and `.DS_Store`.

## Install

Download a release asset for your macOS architecture from:

`https://github.com/ziozzang/demac/releases`

## Usage

```sh
demac ~/target
demac --dry-run --root ~/target
demac --root ~/target
demac update --check
demac update
```

## Notes

- Entries are processed from the deepest path upward to avoid parent rename breakage.
- When macOS treats NFD and NFC names as the same path, `demac` forces the rename through a temporary filename.
- Interactive runs perform a non-blocking update check at most once every 24 hours.
- Set `DEMAC_NO_UPDATE_CHECK=1` to disable background update checks.
