# Contributing to go-httplib

Thanks for helping improve this library.

## Before you start

- Open an issue first for anything larger than a small fix, so the design can be agreed early.
- Security problems must **not** go through public issues; see [SECURITY.md](SECURITY.md).
- This repository is English-only for code, comments, docs and commit messages.

## Development

```bash
go build ./...
go vet ./...
go test -race -count=1 ./...
python3 scripts/check_no_han.py
python3 scripts/check_readme_headings.py
```

CI additionally runs `staticcheck`, `govulncheck` and `golangci-lint`; please run them locally when you can.

## Pull request checklist

- [ ] Tests cover the change (happy path and the relevant edge cases).
- [ ] Exported identifiers and struct fields have English godoc.
- [ ] No new third-party dependency without prior discussion in an issue.
- [ ] Behaviour or API changes are recorded in `CHANGELOG.md` under *Unreleased*.
- [ ] No secrets, tokens or real endpoints in code, tests or logs.

## Design rules

- Configuration is passed in by the caller: no environment reads, no package-level singletons, no `log.Fatal`.
- Per-request I/O takes a `context.Context`.
- Never log credentials, tokens or full request/response bodies by default.

## Commit messages

Use short, imperative subjects (for example `fix: reject redirects to private addresses`). Sign off commits with `git commit -s` to certify the [Developer Certificate of Origin](https://developercertificate.org/).

## License

By contributing you agree that your contribution is licensed under the repository's MIT license.
