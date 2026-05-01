# metalhead Agent Guide

## Scope

These instructions apply to AI coding agents working in this repository.

## Read First

1. [README.md](README.md)
2. [.github/instructions/go.instructions.md](.github/instructions/go.instructions.md)
3. [Taskfile.yml](Taskfile.yml)
4. [.golangci.yaml](.golangci.yaml)

## Project Shape

- [cmd/mh/main.go](cmd/mh/main.go): CLI entrypoint only
- [internal/app](internal/app): command wiring and orchestration
- [internal/archive](internal/archive): Metal Archives HTTP client and parsing
- [internal/storage](internal/storage): favorites persistence
- [internal/domain](internal/domain): domain types
- [internal/ui](internal/ui): interactive selection prompts

Keep business logic in internal packages and keep the entrypoint thin.

## Preferred Commands

Use Task targets first when possible:

- Build: `task build`
- Test: `task test`
- Lint: `task lint`
- Format: `task fmt`

Direct equivalents are defined in [Taskfile.yml](Taskfile.yml).

## Code Rules

- Follow [.github/instructions/go.instructions.md](.github/instructions/go.instructions.md) for Go style and design constraints.
- Add GoDoc comments for every function and method (public and private).
- Prefer dependency injection over new globals.
- Keep imports compatible with gci ordering rules from [.golangci.yaml](.golangci.yaml).

## Validation Expectations

- After Go code changes, run relevant tests.
- Run lint before finishing substantial changes.
- If lint fails because of unrelated pre-existing issues, do not revert unrelated code; report clearly what is pre-existing vs introduced.

## Git Hooks

The pre-commit hook is expected at `.git/hooks/pre-commit`.

Keep it executable:

`chmod +x .git/hooks/pre-commit`

