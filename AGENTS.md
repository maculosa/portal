# AGENTS.md

Portal is a pure-Go (zero cgo) macOS/Linux/Windows desktop app built on
[`github.com/egoist/mygo`](https://github.com/egoist/mygo). The UI uses mygo's native
`ui` package (declarative Go view functions); there is no JS/TS frontend, bundler, or npm
toolchain. Entrypoint: `cmd/portal/main.go`.

## Commands

- `make check` — gofmt check + `go vet` + full tests. Pre-commit runs fmt-check + vet.
- `make ci` — fmt-check + vet + `make deps` (depguard) + golangci-lint + coverage gate.
  `make check` does **not** run lint, depguard, or coverage; run `make ci` before handing off.
- Single test: `go test -count=1 -run TestName ./internal/ui/shell/` (packages match directories).
- `make test-race` for concurrency changes (slow); `make dev` for mygo hot reload.
- `make deps` / `make lint` use golangci-lint **v2**, which is not vendored and currently not
  on PATH here: `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`.
- `go tool mygo` is pinned by `go.mod`; do not install mygo separately.
- `make build` writes `bin/portal` and codesigns on macOS; `make run` builds then launches.

## Architecture and boundaries

- Direction: `cmd` → `internal/ui/shell` → `service` → `storage` → `domain`.
  `internal/platform/*` holds system capabilities and must not import storage/service/ui.
- `internal/ui/pages/*` are pure views and `internal/ui/*state` hold per-page state/controllers.
  Neither may import `internal/ui/shell`; access the shell through the `Host` interfaces
  implemented by `*App` (`internal/ui/shell/contracts.go`, `*viewhost.go`).
- New page work: state in `internal/ui/<module>state`, view in `internal/ui/pages/<module>`,
  routing/adapters left in `shell`. Do not add new page files to the `shell` root.
- `.golangci.yml` depguard enforces these rules (`make deps` fails on violations). When adding
  packages or layers, update depguard **and** `docs/architecture.md` / `CONTRIBUTING.md`.
- Keep `CGO_ENABLED=0`. Platform-specific code uses build tags (`darwin`, `linux`, `windows`,
  `unix`) as in `platform/keychain`, `platform/exec`, `shell/notify_*`.

## Data and secrets

- App data is `portal.json` under `mygo.PathUserData`, owned by `storage.Store`; after any
  mutation call `persist()`. Data is versioned: add migrations in `storage` when changing
  `internal/domain`, with round-trip tests for empty and older-version input.
- Passwords live in the OS keychain or the Argon2id-encrypted vault. Backups upload ciphertext
  only; never write plaintext credentials to disk or test fixtures.

## Testing

- Tests sit beside packages. UI behavior is tested headlessly with mygo's `ui.Tester`
  (render → click/type → assert text/state), not screenshots.
- Inject fakes for the outside world (picker, opener, git, exec, ssh/rsync, keychain, WebDAV,
  clipboard); tests must not touch real Finder/git/ssh/notifications.
- Process tests use temporary fake scripts and poll for conditions instead of sleeping.
- `internal/ui/shell/deploy_real_test.go` deliberately runs real `ssh`/`rsync` against
  `nope.invalid` and is excluded under `-race`; it needs those binaries installed.
- `webview_integration`-tagged tests are excluded by default.
- Coverage is measured with `-coverpkg=./internal/...` and must stay ≥ 85%
  (`make cover-check COVER_MIN=...`). Untested new code can break CI.

## UI

- Follow the Graphite v2 system: read `docs/ui-design-system.md` and the relevant screen in
  `docs/prototypes/*.html` before changing UI; use tokens from `internal/ui/design`, not ad-hoc
  colors or sizes.
- `cmd/uishot` (darwin only) launches the real shell with isolated temp data and mygo automation
  for screenshot verification: `python3 cmd/uishot/client.py <socket> .mygo`. It must never read
  the real user data directory.

## Conventions

- `gofmt -s` formats Go (tabs); Makefile uses tabs; text/shell 4 spaces; YAML/JSON/Markdown 2
  spaces (see `.editorconfig`). Max 120 chars per line.
- New files start with a 文件/功能/作者/日期 comment header; exported identifiers need Chinese
  doc comments covering parameters, returns, and error sources.
- Commit messages: `<type>: <description>` with types `feat|fix|refactor|test|docs|chore|ci`.
- Version comes only from `mygo.json`; `make bump` edits `mygo.json` + `CHANGELOG.md` without
  committing and requires a clean tree. Keep the CHANGELOG section matching the version, since
  update notes are read from it.
- `make release` requires tag `v<version>`, `GITCODE_TOKEN` (or `~/.config/gitcode/token`), `gh`
  installed and logged in (`gh auth login`), the updater signing private key (`MYGO_UPDATER_PRIVATE_KEY`
  or `updates.privateKey`), and macOS codesigning in an **interactive** terminal (background sessions
  fail with `errSecInternalComponent`). Missing `makensis` downgrades Windows output to a portable `.exe`.
- Auto-update feed is GitHub Releases `maculosa/portal` (`mygo.json` `updates.github`); GitCode
  `maculosa/portal-mygo` hosts downloadable installers only. Keep the updater private key out of the repo.
- CI is GitCode-first (`.gitcode/workflows/ci.yml`, self-hosted macOS arm64 runner);
  `.github/workflows/ci.yml` is the mirror. GitHub's Windows job only compiles and vets.

## References

- `CONTRIBUTING.md` — page-module split plan and dependency table.
- `docs/architecture.md` — layering, state model, subsystems, extension recipes.
- `docs/build-and-release.md` — packaging, signing, publishing.
- `docs/code-wiki.md` — long-form walkthrough of commands, startup, and persistence.
