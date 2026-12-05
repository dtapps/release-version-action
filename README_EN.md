# release-version-action (GitHub Action)

[![GitHub visits](https://visitor-badge.laobi.icu/badge?page_id=github/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![GitHub latest release](https://img.shields.io/github/v/release/dtapps/release-version-action?style=flat)](https://github.com/dtapps/release-version-action/releases) [![GitHub time since last release](https://img.shields.io/github/release-date/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![GHCR pulls](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fghcr-badge.elias.eu.org%2Fapi%2Fdtapps%2Frelease-version-action%2Frelease-version-action&query=downloadCount&label=ghcr%20pulls&logo=docker&logoColor=white&color=2496ed)](https://github.com/dtapps/release-version-action/pkgs/container/release-version-action) [![Repository age](https://img.shields.io/github/created-at/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![Go version](https://img.shields.io/github/go-mod/go-version/dtapps/release-version-action?style=flat)](https://go.dev/) [![License](https://img.shields.io/github/license/dtapps/release-version-action?style=flat)](LICENSE)

Resolves release versions in GitHub Actions, derives nightly versions, and validates versions against Git tags. Uses the same version rules as the [CNB release-version plugin](https://cnb.cool/dtapp/plugins/release-version), with parameters passed via `with` instead of `settings` and outputs exposed through step `outputs`.

## Features

- Parses stable versions and `rc`, `beta`, `alpha`, and `nightly` prereleases
- Derives a nightly version when the version is empty; uses `default_nightly` to select nightly or generates a `vYYYYMMDDHHmmss` timestamp version by default
- Derives nightly versions from the latest stable tag or an explicitly specified base version
- Validates duplicate tags and stable-version ordering, with an option to allow re-running the same nightly on the same day
- Outputs the version, channel, packaging version, and commit information
- Does not create, delete, or move Releases or Git tags

## Quick start

```yaml
name: Resolve version

on:
  workflow_dispatch:

permissions:
  contents: read

jobs:
  resolve:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Resolve version
        id: version
        uses: dtapps/release-version-action@main
        with:
          mode: parse
          version: '1.2.3-rc.1'

      - name: Use resolved version
        env:
          VERSION_TAG: ${{ steps.version.outputs.tag }}
        run: printf '%s\n' "$VERSION_TAG"
```

In production, replace `@main` with a verified version tag or commit SHA.

## Inputs

GitHub Actions converts `with` parameters into `INPUT_*` environment variables inside the container. Booleans use `true` / `false`.

| Parameter                | Type    | Default                       | Description                                                                                                                                                                                                                                                                         |
|--------------------------|---------|-------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `mode`                   | string  | Required, no default          | `parse` / `validate`                                                                                                                                                                                                                                                                |
| `version`                | string  | Auto-generated                | Version to parse or validate. When empty or all whitespace: with `default_nightly: false` (default), generates `vYYYYMMDDHHmmss` in the local timezone (e.g. `v20260407144938`); with `default_nightly: true`, derives a nightly version (equivalent to setting `version: nightly`) |
| `commit`                 | string  | `${{ github.sha }}`           | `parse` only: pass-through commit, accepts only a 40-character lowercase hex SHA; invalid values output an empty string                                                                                                                                                             |
| `default_nightly`        | boolean | `false`                       | Only affects an empty version: when `true`, an empty version is treated as `version: nightly`; a non-empty version is parsed as-is and is not affected by this flag                                                                                                                 |
| `nightly_base_version`   | string  | `""`                          | Nightly base version `X.Y.Z`; when set, Git tags are not read and the patch number is incremented                                                                                                                                                                                   |
| `nightly_date`           | string  | `""`                          | Overrides the nightly date in `YYYYMMDD` format; otherwise the date is taken from `nightly.YYYYMMDD`, falling back to the current day                                                                                                                                               |
| `nightly_fallback`       | string  | `zero`                        | Strategy when no stable tag is found; see below                                                                                                                                                                                                                                     |
| `fetch_tags`             | boolean | `true`                        | Whether to attempt `git fetch --tags --quiet --force`; failures only produce a warning and local tags are still used                                                                                                                                                                |
| `allow_existing_nightly` | boolean | `false`                       | During validation, whether to allow an existing nightly tag of the same name; has no effect on other channels                                                                                                                                                                       |
| `config_file`            | string  | `.github/release-version.yml` | Config file path. If the file does not exist, defaults are used; if it exists but is invalid, the action fails                                                                                                                                                                      |

Booleans follow Go's `strconv.ParseBool` rules; `true` / `false` are the common forms.

### Configuration file

Use `config_file` to specify a config file path, defaulting to `.github/release-version.yml`. If the file is missing, it is skipped and defaults apply; if it exists but contains invalid content (unknown keys or unparseable lines), the action fails. Configuration has two layers: top-level global parameters, and `parse:` / `validate:` sections that apply only to the corresponding mode using the same keys as global ones.

Priority (highest to lowest, each overriding the next):

1. `with` parameters (from `INPUT_*` environment variables)
2. Config file `mode` section (`parse:` / `validate:`)
3. Config file global section
4. Built-in defaults

The config file supports the same keys as `with` parameters: `version`, `commit`, `default_nightly`, `nightly_base_version`, `nightly_date`, `nightly_fallback`, `fetch_tags`, `allow_existing_nightly`. `mode` cannot be set in the config file; the Git repository path is determined by the `actions/checkout` location (`GITHUB_WORKSPACE`) and the `workspace` key is not supported. Booleans and `nightly_fallback` values are validated the same way as `with` parameters. The repository root includes three examples: `release-version.example.yml` (all parameters), `release-version.nightly.example.yml` (scheduled nightly), and `release-version.timestamp.example.yml` (empty-version timestamp).

```yaml
# .github/release-version.yml
default_nightly: true
fetch_tags: true

parse:
  fetch_tags: true

validate:
  allow_existing_nightly: true
```

### nightly_fallback

Only takes effect when `nightly_base_version` is not set and the repository has no stable tag strictly matching `vX.Y.Z` / `VX.Y.Z`.

| Value                | Behavior                                                                                                                               |
|----------------------|----------------------------------------------------------------------------------------------------------------------------------------|
| `zero`               | Starts from `0.0.0`, increments the patch number, and produces `v0.0.1-nightly.YYYYMMDD`                                               |
| `prerelease`         | Takes the numerically largest prerelease core without bumping the patch number; falls back to `zero` if no prerelease tag exists       |
| `prerelease_bump`    | Takes the numerically largest prerelease core and increments the patch number; falls back to `zero` if no prerelease tag exists        |
| `prerelease_or_zero` | Prefers the numerically largest prerelease core without bumping the patch number; uses `0.0.0` without bumping if no prerelease exists |
| `error`              | Fails immediately to avoid producing an incorrect nightly version without a base                                                       |

## Version rules

- Removes all whitespace from the input. If the result is empty: with `default_nightly: false` (default), generates `vYYYYMMDDHHmmss` in the local timezone; with `default_nightly: true`, derives a nightly version.
- `default_nightly` only affects an empty version; a non-empty version is parsed as-is.
- Only letters, digits, and `.`, `_`, `+`, `-` are allowed.
- If the input does not start with `v` or `V`, a lowercase `v` is prepended; an existing uppercase `V` is preserved.
- The channel is detected from the trailing `-rc`, `-beta`, `-alpha`, or `-nightly` suffix, case-insensitively.
- Versions not matching the above suffixes are treated as stable, e.g. `v1.2.3-hotfix` has `channel` `stable`.
- This is a whitelist rule compatible with existing release scripts, not a strict SemVer validator.

| Input                     | Output tag                  | prerelease          | channel             |
|---------------------------|-----------------------------|---------------------|---------------------|
| Empty or all whitespace   | See `default_nightly`       | Depends on the flag | Depends on the flag |
| `1.2.3`                   | `v1.2.3`                    | `false`             | `stable`            |
| `V1.2.3-RC.1`             | `V1.2.3-RC.1`               | `true`              | `rc`                |
| `v1.2.3-beta.2`           | `v1.2.3-beta.2`             | `true`              | `beta`              |
| `v1.2.3-alpha.1.2`        | `v1.2.3-alpha.1.2`          | `true`              | `alpha`             |
| `v1.2.3-nightly.20261128` | `v1.2.3-nightly.20261128`   | `true`              | `nightly`           |
| `v1.2.3-hotfix`           | `v1.2.3-hotfix`             | `false`             | `stable`            |
| `nightly`                 | Derived automatically       | `true`              | `nightly`           |
| `nightly.20261128`        | Derived with the given date | `true`              | `nightly`           |

Plain version parsing does not require a Git repository. A Git repository is only needed when the input is `nightly` / `nightly.YYYYMMDD` and `nightly_base_version` is not set. When no nightly date is specified, `TZ` is used first, then the runtime's local timezone, falling back to UTC if neither is available.

## Outputs

Read with `${{ steps.<step-id>.outputs.<output-name> }}`.

Before execution, every mode prints the resolved input parameters to standard error (including `config_file` and its load status) so `with` injection can be verified; standard output is reserved for parse or validation results. An empty version is shown as its resolved default (timestamp or `nightly`).

### parse

| Output         | Description                                                                                |
|----------------|--------------------------------------------------------------------------------------------|
| `tag`          | Normalized Git tag / release version                                                       |
| `version`      | Version without the `v` / `V` prefix                                                       |
| `prerelease`   | `true` / `false`                                                                           |
| `version_type` | `正式版` / `预发布` (stable / prerelease)                                                  |
| `channel`      | `stable` / `rc` / `beta` / `alpha` / `nightly`                                             |
| `version_base` | Three-part numeric packaging base version                                                  |
| `version_pkg`  | Packaging version with `-` replaced by `~`                                                 |
| `pre_note`     | Human-readable version summary                                                             |
| `commit`       | Upstream `commit` input; only a 40-character lowercase hex SHA is accepted, otherwise `""` |
| `head_commit`  | Full SHA of the current `HEAD`, when the workspace can read Git HEAD                       |
| `commit_full`  | Same as `head_commit`                                                                      |
| `commit_short` | Short SHA of the current `HEAD`, when the workspace can read Git HEAD                      |
| `nightly_base` | Only for automatic nightly derivation; the incremented base version                        |

### validate

Outputs are produced only when validation succeeds.

| Output          | Description                                                                       |
|-----------------|-----------------------------------------------------------------------------------|
| `validated`     | Always `true`                                                                     |
| `tag`           | Normalized tag                                                                    |
| `prerelease`    | `true` / `false`                                                                  |
| `tag_exists`    | Whether a tag of the same name exists; `true` in the overridable nightly scenario |
| `latest_stable` | Numerically largest stable tag, or `""` if none                                   |
| `tag_commit`    | Full commit SHA the tag points to, or `""` if the tag does not exist              |
| `head_commit`   | Full SHA of the current `HEAD`                                                    |

## Configuration examples

### Parse and validate a stable version

```yaml
permissions:
  contents: read

steps:
  - uses: actions/checkout@v4
    with:
      fetch-depth: 0

  - name: Resolve version
    id: resolve
    uses: dtapps/release-version-action@main
    with:
      mode: parse
      version: '1.2.3'
      fetch_tags: false

  - name: Validate version and tag
    id: validate
    uses: dtapps/release-version-action@main
    with:
      mode: validate
      version: ${{ steps.resolve.outputs.tag }}
      fetch_tags: true
```

### Empty version generates a timestamp version

When `version` is unset or empty, `parse` generates `vYYYYMMDDHHmmss` in the local timezone by default; set `default_nightly: true` to derive a nightly instead. The subsequent `validate` step must use the tag from `parse`; do not leave it empty.

```yaml
- name: Resolve version
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: ${{ inputs.version }}
    fetch_tags: false

- name: Validate version and tag
  id: validate
  uses: dtapps/release-version-action@main
  with:
    mode: validate
    version: ${{ steps.resolve.outputs.tag }}
    fetch_tags: true
```

For example, when the local time is `2026-04-07 14:49:38`, `steps.resolve.outputs.tag` is `v20260407144938`.

### Explicit nightly

To derive a nightly, set `version: nightly` explicitly in the `parse` step; for scheduled workflows, set `default_nightly: true` so an empty version automatically uses nightly.

```yaml
- name: Resolve nightly
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: nightly
    fetch_tags: true
    nightly_fallback: error

- name: Validate nightly
  id: validate
  uses: dtapps/release-version-action@main
  with:
    mode: validate
    version: ${{ steps.resolve.outputs.tag }}
    fetch_tags: true
    allow_existing_nightly: true
```

`nightly_fallback: error` refuses to derive a nightly when there is no strict stable tag. `allow_existing_nightly: true` only allows validation to pass. The action itself never deletes or recreates Releases / tags.

### Fixed nightly base version and date

```yaml
- name: Resolve fixed nightly
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: nightly
    nightly_base_version: '1.2.9'
    nightly_date: '20261128'
    fetch_tags: false
```

The output is `v1.2.10-nightly.20261128` with `nightly_base` of `1.2.10`.

## Validation rules

- Fails if a stable, `rc`, `beta`, or `alpha` tag of the same name already exists.
- Fails if a nightly tag of the same name already exists, unless `allow_existing_nightly: true`.
- Stable versions are compared numerically by major / minor / patch, not by string sorting.
- "Latest stable" only recognizes strict `vX.Y.Z` / `VX.Y.Z` tags, ignoring prereleases, four-part versions, and malformed historical tags.
- Prereleases are not compared against stable versions for ordering.
- Auto-generated timestamp versions are treated as stable; since they are not strict `vX.Y.Z`, they are not compared against the latest stable version.
- Invalid parameters, Git command failures, duplicate tags, and older stable versions all end with a non-zero exit code.

## Permissions and troubleshooting

- Declare `permissions: contents: read` and do not grant unnecessary write permissions.
- When `version` is empty or all whitespace, `vYYYYMMDDHHmmss` is generated by default; nightly is derived only with `default_nightly: true` or an explicit `version: nightly`. If you see "no stable tag found, cannot derive nightly version", the repository has no strict stable tag for nightly derivation. The validation step should pass the tag from `parse`; leaving it empty triggers the empty-version logic again.
- Automatic nightly derivation and `validate` require a Git repository. It is recommended to use `actions/checkout@v4` with `fetch-depth: 0`.
- `fetch_tags: true` reuses the checked-out repository's Git credentials to fetch remote tags; set it to `false` for offline scenarios.
- A tag fetch failure only produces a warning and local tags are used; if a complete base is needed, check credentials, remote access, and local tags.
- Once `nightly_base_version` is set, tags are not read, which suits pure parsing without a Git repository.
- The action does not modify Releases / tags; publishing or overwriting is handled by later steps.

## Local development

Requires Go 1.27.4 or later.

```bash
go build -o release-version-action .
go test ./...
```

A Docker Action injects `with` parameters as `INPUT_*` environment variables and writes step outputs to the file specified by `GITHUB_OUTPUT`. For local runs, simulate these two variables and set `GITHUB_WORKSPACE` to point to a Git repository.

### Using as a Go library

The core version parsing and validation logic is extracted into `pkg/version`. The package does not read `INPUT_*` environment variables or config files and can be imported directly by other Go programs:

```go
import (
	"os"

	"github.com/dtapps/release-version-action/pkg/version"
)

// Parse a plain version; no Git repository required
resolved, err := version.ResolveVersion("v1.2.3-rc.1", version.ResolveOptions{}, nil)

// Validate a version and tag in a Git repository
repo := version.NewGitRepository("/path/to/repository")
result, err := version.ValidateVersion("v1.2.4", version.ValidateOptions{
	FetchTags: true,
}, repo, os.Stderr)
```

- `ResolveVersion`: normalizes the version, detects the channel, and derives nightly; with empty input, generates a timestamp version in the local timezone.
- `ValidateVersion`: validates duplicate tags and stable-version ordering. Passing bare `nightly` fails; resolve a concrete tag first.
- `NewGitRepository`: a `Repository` implementation backed by local `git` commands; you can also implement `Repository` / `TagReader` to connect other data sources.
- `IsNightlyKeyword`: checks whether the input is `nightly` / `nightly.YYYYMMDD`.
- `LocalLocation` / `FormatTimestampVersion`: timezone and timestamp-version utilities.
- `ParseCreatedAt` / `DisplayTime`: parse times and format them as dates in a specified timezone.

`parse` / `validate` mode selection, `INPUT_*` environment variables, config file reading, and `GITHUB_OUTPUT` output remain in the `main` package as the Action shell.

## License

MIT License

## Star history

[![Star history](https://api.star-history.com/chart?repos=dtapps/release-version-action&type=date&legend=top-left)](https://www.star-history.com/?repos=dtapps%2Fskills&type=date&legend=top-left)

## Downloads chart

[![Downloads chart](https://release-monitor.com/chart/dtapps/release-version-action.svg?stable=5)](https://release-monitor.com/#/dtapps/release-version-action)
