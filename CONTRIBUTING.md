# Contributing

Thank you for helping improve Media Exporter. Keep changes small, reviewable, and compatible with the existing metrics and configuration contract.

## Before Opening a Pull Request

1. Open or reference an issue for behavior changes and new provider probes.
2. Never include credentials, cookies, account identifiers, private endpoints, or copied code with an incompatible license.
3. Prefer public, low-impact endpoints and deterministic response signals.
4. A provider probe must distinguish service blocking from network, parsing, rate-limit, and WAF failures.
5. Update English and Chinese documentation when user-visible behavior changes.

## Local Checks

```bash
gofmt -w cmd internal
go vet ./...
go test -race ./...
bash -n scripts/install.sh
bash scripts/install_test.sh
```

If ShellCheck is available:

```bash
shellcheck scripts/install.sh scripts/install_test.sh
```

## Probe Changes

Provider behavior is volatile. Include sanitized evidence for every new classification rule and explain how the result differs between an allowed and blocked region. If the response cannot be classified safely, return `parse_error` or `unexpected` rather than guessing.

Do not add endpoints that require user credentials, evade access controls, or produce abusive traffic. The default 30-minute interval must remain safe for public services.

## Commit Style

Use concise, imperative commit messages. Conventional Commit prefixes such as `feat:`, `fix:`, `docs:`, and `test:` are preferred.
