# Contributing

- Keep Ember dependency-free (Go standard library only). That is a feature for auditability and for Debian.
- Anything that widens what Ember may do (policy, classifier, broker, sandbox, units) needs a test in `internal/policy` and a note in `SECURITY.md`.
- `make test` must pass. Run `gofmt`.
- Security issues: report privately via GitHub Security Advisories, never in a public issue.
