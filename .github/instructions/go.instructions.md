---
applyTo: "**/*.go"
description: "Use these instructions when modifying Go code in this repository: standard library first, GoDoc comments on all functions and methods, dependency injection preferred over globals, canonical Go practices, and validation with golangci-lint. Use English for code and documentation."
---

# Go Instructions

## Style and Dependencies

- Prefer the standard library when it already provides a clear and maintainable solution.
- Introduce new external dependencies only when the standard library does not reasonably cover the use case.
- Keep imports ordered in a way that is compatible with the gci formatter configured in .golangci.yaml.
- Code and documentation must be in English, even if the project is mainly for personal or internal use.

## Documentation

- Every function and method, public or private, must have a GoDoc comment immediately above its declaration.
- Comments must describe behavior, relevant effects, and constraints; avoid tautological comments.
- Comments must be in English.

## API and Design

- Avoid new global variables, especially mutable ones. Prefer dependency injection through parameters, struct fields, or package-local helpers.
- If you must keep a global for compatibility with the existing architecture, do not reuse it as a shortcut for new code.
- Prefer small function signatures and clear responsibilities, consistent with boundaries between cmd/app, internal/dmn, internal/db, and pkg/myq.
- Use concurrency and parallelism idiomatically with goroutines and channels when appropriate, but avoid unnecessary complexity or advanced concurrency patterns unless explicitly justified by requirements.
- Export only what is needed for external use; keep the rest package-private to reduce surface area and improve encapsulation.
- For public APIs, provide a clear and consistent interface, with function and type names that clearly reflect their purpose and behavior.
- Use context.Context to propagate deadlines, cancellation, and request-scoped values, especially in functions involving I/O or long-running operations.
- Use memory efficiently by avoiding unnecessary allocations and choosing data types suited to specific use cases.
- For functions that accept or return errors, follow the convention of returning an error as the last value and use well-defined, documented errors for specific error conditions.

## Go Idioms

- Use modern Go constructs supported by the module version, while staying aligned with canonical language idioms.
- Handle errors explicitly and close to the point where they become meaningful.
- Structure the project using idiomatic cmd, internal, and pkg directories, maintaining clear boundaries between orchestration, domain logic, and reusable types/utilities as described at https://go.dev/doc/effective_go.
- Before adding custom utilities, verify whether suitable functions already exist in standard packages such as cmp, maps, slices, errors, context, or net/http.
- Use Cobra and Viper for CLI and configuration management, but keep business logic separate from orchestration and parsing concerns.
- Follow Cobra conventions for commands, flags, and arguments, but do not sacrifice API clarity or simplicity for strict convention adherence.
- Variable names must follow Go conventions: short, descriptive names for local variables and longer, clear names for exported values; avoid non-standard or ambiguous abbreviations. A variable representing an error should be named err, even when it is a specific error type; a variable representing a context should be named ctx, even when it is a specific context type.

## Lint and Verification

- Treat golangci-lint as a project constraint, not an optional check.
- If you add a nolint directive, always include a specific and defensible explanation.
- When modifying Go code, run at least the lint task; also run tests if the change touches logic, parsing, data access, or bootstrap code.

## Test

- Write tests for any new feature or significant behavior.
- For unit tests, prefer table-driven tests and subtests to cover scenarios clearly and maintainably.
- For integration tests, ensure they are reliable, isolated, and do not depend on external resources that are not mocked or controlled.
- Use common testing libraries such as testify or go-cmp for more expressive assertions and better failure diagnostics.