# Changelog

All notable changes to the ÁGORA app are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
While the version is 0.x, a new feature bumps the minor number and a fix bumps the
patch number. Version 1.0.0 ships with ÁGORA v1.0 Lite. The first release is 0.1.0.

Each release is the content promoted from `development` to `main`. The version in
`VERSION` must match the newest release below; `0.0.0` means nothing has been
released yet. The `changelog` check verifies both. Each entry names its pull
request.

## [Unreleased]

### Added

- Repository scaffolding: `ios/` and `android/` placeholders, documentation in
  `docs/`, per-platform CI that builds only when its platform changes, security
  scanning (CodeQL, zizmor, Trivy, OpenSSF Scorecard, dependency review),
  Dependabot, CodeRabbit and the push-triggered release workflow (initial
  commit).
- Go core (`core/`) shared by the apps: opens the identity card over NFC (PACE)
  or in a contact reader, presents the PIN once and has the card sign an ÁGORA
  authentication challenge. Includes a desktop test tool with a simulated card,
  and CI that builds the iOS xcframework and the Android AAR
  ([#11](https://github.com/felicabrera/agora-app/pull/11)).

### Changed

- Dependabot moves the parts of `github/codeql-action` together in one pull
  request, and groups the minor and patch bumps of the other actions
  ([#4](https://github.com/felicabrera/agora-app/pull/4)).
- Documentation, configuration comments and issue templates revised
  ([#7](https://github.com/felicabrera/agora-app/pull/7)).
- The Scorecard workflow also runs on Dependabot pull requests, so the code
  scanning rule finds its result
  ([#13](https://github.com/felicabrera/agora-app/pull/13)).
- The Trivy and zizmor workflows also upload their results on Dependabot pull
  requests, so the code scanning rule finds them
  ([#14](https://github.com/felicabrera/agora-app/pull/14)).
- The README and `docs/ci.md` state when a pull request builds a platform
  ([#10](https://github.com/felicabrera/agora-app/pull/10)).

### Fixed

- Go core: the log tests also look for the PIN as plain text, and a card that
  reports a file size larger than the real one no longer makes the core discard
  a certificate that arrived complete
  ([#15](https://github.com/felicabrera/agora-app/pull/15)).

### Security

- CodeQL Action updated to 4.39.7 by Dependabot, which fixes GHSA-r4rr-x8p7-qv2x:
  tokens given to `codeql-action/init` could be exposed through later steps,
  debug artifacts or the Actions cache
  ([#5](https://github.com/felicabrera/agora-app/pull/5)).
