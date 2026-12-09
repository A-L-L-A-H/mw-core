# Changelog

> **What this release contains:** v1.3.0 adds local chat history and UI polish, opt-in Windows balloon notifications, expanded installer preparation, instance guarding, a Doctor page, and stronger release provenance. No installer `.exe` is published in v1.3.0 because Windows signing secrets are absent; install from the verified archives.

### Breaking changes / migration

- None for configuration; schema v2 is unchanged.
- v1.3.0 wrote chat history to `%LOCALAPPDATA%\AGY Host\state\chat-history.jsonl`; later builds use `%LOCALAPPDATA%\agy-host\state\chat-history.jsonl` and migrate the old file without deleting it.

## [1.3.4](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.3.3...v1.3.4) (2026-12-07)


### Bug Fixes

* **ci:** lowercase runner label Linux to linux ([90b51ab](https://github.com/A-L-L-A-H/mw-agyhost/commit/90b51abf6913ba71d63d8efb30d52da591d96038))
* **security:** add commitlint config ([4d28bc2](https://github.com/A-L-L-A-H/mw-agyhost/commit/4d28bc2594f0f356d406b3501802528a6735d167))

## [1.3.1](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.3.0...v1.3.1) (2026-12-07)


### Bug Fixes

* **chat:** derive history path from config.BaseDir, migrate legacy spaced dir ([3618539](https://github.com/A-L-L-A-H/mw-agyhost/commit/3618539aa0a509874c0c78601234f206fae281d9))
* **ci:** allow brand commit type in commitlint ([64faaa1](https://github.com/A-L-L-A-H/mw-agyhost/commit/64faaa1665d377c4bc6cda24f7b65b3e184173de))
* **ci:** allow manual CI dispatch ([712e828](https://github.com/A-L-L-A-H/mw-agyhost/commit/712e8282e4349ce282bec67614657536c1ef9cb5))
* **discovery:** validate isLoopbackPort against actual host resolution ([755e52f](https://github.com/A-L-L-A-H/mw-agyhost/commit/755e52f88bfac93b454f134538b68c83c6667c52))
* **install:** drop kill-switch pre-check blocking fresh-profile launch ([1b3935b](https://github.com/A-L-L-A-H/mw-agyhost/commit/1b3935bde84f8db4ae23b15f6d6d78e621909cc4))
* **release:** regenerate social preview from brand SVG ([ae16b83](https://github.com/A-L-L-A-H/mw-agyhost/commit/ae16b838033d0a4bc094cf2dbcb36a5e27c6fe2c))
* **tray:** bind GetModuleHandleW to kernel32, resolve all procs before init ([727fdde](https://github.com/A-L-L-A-H/mw-agyhost/commit/727fddee38cedf96326b0f73a5c830511ec6d96a))
* **webhost:** normalize discovery services so the integrations page renders ([8b782d0](https://github.com/A-L-L-A-H/mw-agyhost/commit/8b782d08289664cb918468b56be5aaf29b733bba))

## [1.3.0](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.2...v1.3.0) (2026-12-07)

### Features — 1.3.0

- **approvals:** add diff summary and risk tier preview ([a7055c9](https://github.com/A-L-L-A-H/mw-agyhost/commit/a7055c9a73c6f87475da35a6a45595eeefab228f))
- **branding:** add local logo and banner assets ([a40b6e7](https://github.com/A-L-L-A-H/mw-agyhost/commit/a40b6e7e84476bdde7ec061da19b51ef36bc9869))
- **chat:** add persistence via JSONL history, expand settings UI, and delete dead SQLite store ([d47d46c](https://github.com/A-L-L-A-H/mw-agyhost/commit/d47d46cab59903c9e87259ae330f7413bb6a006f))
- **chat:** expose chat history API and wire settings list UI ([92585b9](https://github.com/A-L-L-A-H/mw-agyhost/commit/92585b98ba4dfd94a4b2746c18fc695d9ad757d8))
- **installer:** add arm64 installers, signing gate, immutable upload, and cosign ([a34dd71](https://github.com/A-L-L-A-H/mw-agyhost/commit/a34dd71bcac44560856caa2ebf851adee5083e1a))
- **installer:** add opt-in per-user PATH task for `agy-hostctl` ([eddf401](https://github.com/A-L-L-A-H/mw-agyhost/commit/eddf401479423faa9a044244652fedaaa6ba38f8))
- **instance:** enforce single running tray host ([57e7675](https://github.com/A-L-L-A-H/mw-agyhost/commit/57e7675837d8afeb1448589608d5255422d04bf9))
- **notify:** raise native Windows toast notifications ([d0d48f4](https://github.com/A-L-L-A-H/mw-agyhost/commit/d0d48f4855fea548aa5b274d1b90a828b5ddfc33))
- **release:** build Windows installer (`.exe`) via Inno Setup in CI/CD ([#19](https://github.com/A-L-L-A-H/mw-agyhost/issues/19)) ([cdd63da](https://github.com/A-L-L-A-H/mw-agyhost/commit/cdd63dacbef5bab36c31bf3bbc01a10378c73fe9))
- **tray:** encode status in icon shape and badge count ([066144d](https://github.com/A-L-L-A-H/mw-agyhost/commit/066144d121c8447bf81a7d9d103a790a3dc899a8))
- **ux:** chat model picker and streaming, report sections and export, integrations TaskOS metadata and refresh ([#22](https://github.com/A-L-L-A-H/mw-agyhost/issues/22)) ([720bf9a](https://github.com/A-L-L-A-H/mw-agyhost/commit/720bf9ac844f105a8943f100bfeb37bb0f5c8bac))
- **webhost:** add light theme, reduced-motion, and forced-colors support ([a9f17d0](https://github.com/A-L-L-A-H/mw-agyhost/commit/a9f17d068a1f7117918f6a2c225fd56f4ec40c0c))
- **webhost:** add read-only Doctor page ([30ef23a](https://github.com/A-L-L-A-H/mw-agyhost/commit/30ef23a23fda9a31eecf1b6c894c67d3f89111e7))
- **webhost:** complete report rendering and chat history ([1092fac](https://github.com/A-L-L-A-H/mw-agyhost/commit/1092fac680c330249b2ada1334382e0c147414d2))

### Bug Fixes — 1.3.0

- **ci:** allow 120-char commit headers for squash merges ([#23](https://github.com/A-L-L-A-H/mw-agyhost/issues/23)) ([da7d343](https://github.com/A-L-L-A-H/mw-agyhost/commit/da7d343770aa4b23fccc35fb3585bd79933092fd))
- **ci:** use correct runner labels (Linux, X64 case-sensitive) ([c6080e7](https://github.com/A-L-L-A-H/mw-agyhost/commit/c6080e7f116e5720949532105f212945fdbf04c2), [408c5d2](https://github.com/A-L-L-A-H/mw-agyhost/commit/408c5d20e98143e6d1c6e626366f44de9aa7f649), [0422328](https://github.com/A-L-L-A-H/mw-agyhost/commit/0422328b3ac82f2f7e808a92ee6cbeab823c7241))
- **discovery:** decode service identity and model catalogues correctly ([4233b62](https://github.com/A-L-L-A-H/mw-agyhost/commit/4233b6209a538e119cf0cd70c15ee667d7747a82))
- **installer:** make SignTool opt-in so unsigned CI builds compile ([#21](https://github.com/A-L-L-A-H/mw-agyhost/issues/21)) ([42c0aad](https://github.com/A-L-L-A-H/mw-agyhost/commit/42c0aad82b32bcf323952170fc0d7b854423f734))
- **lint:** apply De Morgan's law for staticcheck QF1001 ([3cf5b9e](https://github.com/A-L-L-A-H/mw-agyhost/commit/3cf5b9e297b0e8568fb0de09fb16c2af8987fdec))
- **notify:** honor disabled toasts on non-Windows and implement read-only config endpoint ([f8c8b3f](https://github.com/A-L-L-A-H/mw-agyhost/commit/f8c8b3f2ce9accdb73d18f4c4ca47a9515ef5ae6))

## [1.2.2](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.1...v1.2.2) (2026-12-06)

### Bug Fixes — 1.2.2

- **security:** canonical kill-switch approval path, CSRF gate, durable replay, fail-closed audit ([a5994c8](https://github.com/A-L-L-A-H/mw-agyhost/commit/a5994c8ded37949267e692262877d66bf03cd4e1), [63cd74d](https://github.com/A-L-L-A-H/mw-agyhost/commit/63cd74ddc9c23393bfc95d1eb4148a0f9cafa060))

## [1.2.1](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.0...v1.2.1) (2026-12-06)

### Bug Fixes — 1.2.1

- **release:** always cut a patch release from promoted commits ([77970b7](https://github.com/A-L-L-A-H/mw-agyhost/commit/77970b7896a6b4691c401781205f2a6f72c15e8b), [2c3cd0e](https://github.com/A-L-L-A-H/mw-agyhost/commit/2c3cd0e22bb1b0fde23f71410679f1f136fefff3))

## [1.3.0](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.2...v1.3.0) (2026-12-07)


### Features

* **approvals:** add diff summary and risk tier preview ([a7055c9](https://github.com/A-L-L-A-H/mw-agyhost/commit/a7055c9a73c6f87475da35a6a45595eeefab228f))
* **branding:** add local logo and banner assets ([a40b6e7](https://github.com/A-L-L-A-H/mw-agyhost/commit/a40b6e7e84476bdde7ec061da19b51ef36bc9869))
* **chat:** add persistence via JSONL history + expand settings UI + delete dead sqlite store ([d47d46c](https://github.com/A-L-L-A-H/mw-agyhost/commit/d47d46cab59903c9e87259ae330f7413bb6a006f))
* **chat:** expose chat history API and wire settings list UI ([92585b9](https://github.com/A-L-L-A-H/mw-agyhost/commit/92585b98ba4dfd94a4b2746c18fc695d9ad757d8))
* **installer:** add arm64 installers, signing gate, immutable upload and cosign ([a34dd71](https://github.com/A-L-L-A-H/mw-agyhost/commit/a34dd71bcac44560856caa2ebf851adee5083e1a))
* **installer:** add opt-in per-user PATH task for agy-hostctl ([eddf401](https://github.com/A-L-L-A-H/mw-agyhost/commit/eddf401479423faa9a044244652fedaaa6ba38f8))
* **instance:** enforce single running tray host ([57e7675](https://github.com/A-L-L-A-H/mw-agyhost/commit/57e7675837d8afeb1448589608d5255422d04bf9))
* **notify:** raise native Windows toast notifications ([d0d48f4](https://github.com/A-L-L-A-H/mw-agyhost/commit/d0d48f4855fea548aa5b274d1b90a828b5ddfc33))
* **release:** build and publish Windows installer (.exe) via Inno Setup in CI/CD ([#19](https://github.com/A-L-L-A-H/mw-agyhost/issues/19)) ([cdd63da](https://github.com/A-L-L-A-H/mw-agyhost/commit/cdd63dacbef5bab36c31bf3bbc01a10378c73fe9))
* remove agy-host-elevated scaffold from release artifacts and docs ([27c49bb](https://github.com/A-L-L-A-H/mw-agyhost/commit/27c49bbfee88c6564ad7094b1300a41e2302a8e9))
* **tray:** encode status in icon shape and badge count ([066144d](https://github.com/A-L-L-A-H/mw-agyhost/commit/066144d121c8447bf81a7d9d103a790a3dc899a8))
* **ux:** chat model picker + streaming, report sections + export, integrations TaskOS metadata + refresh ([#22](https://github.com/A-L-L-A-H/mw-agyhost/issues/22)) ([720bf9a](https://github.com/A-L-L-A-H/mw-agyhost/commit/720bf9ac844f105a8943f100bfeb37bb0f5c8bac))
* **webhost:** add light theme, reduced-motion and forced-colors support ([a9f17d0](https://github.com/A-L-L-A-H/mw-agyhost/commit/a9f17d068a1f7117918f6a2c225fd56f4ec40c0c))
* **webhost:** add read-only Doctor page ([30ef23a](https://github.com/A-L-L-A-H/mw-agyhost/commit/30ef23a23fda9a31eecf1b6c894c67d3f89111e7))
* **webhost:** complete report rendering and chat history ([1092fac](https://github.com/A-L-L-A-H/mw-agyhost/commit/1092fac680c330249b2ada1334382e0c147414d2))


### Bug Fixes

* **ci:** allow 120-char commit headers for squash merges ([#23](https://github.com/A-L-L-A-H/mw-agyhost/issues/23)) ([da7d343](https://github.com/A-L-L-A-H/mw-agyhost/commit/da7d343770aa4b23fccc35fb3585bd79933092fd))
* **ci:** use correct runner labels (Linux, X64 case-sensitive) ([c6080e7](https://github.com/A-L-L-A-H/mw-agyhost/commit/c6080e7f116e5720949532105f212945fdbf04c2))
* **ci:** use correct runner labels (Linux, X64 case-sensitive) ([408c5d2](https://github.com/A-L-L-A-H/mw-agyhost/commit/408c5d20e98143e6d1c6e626366f44de9aa7f649))
* **ci:** use correct runner labels (Linux, X64 case-sensitive) ([0422328](https://github.com/A-L-L-A-H/mw-agyhost/commit/0422328b3ac82f2f7e808a92ee6cbeab823c7241))
* **discovery:** decode service identity and model catalogues correctly ([4233b62](https://github.com/A-L-L-A-H/mw-agyhost/commit/4233b6209a538e119cf0cd70c15ee667d7747a82))
* **installer:** make SignTool opt-in so unsigned CI builds compile ([#21](https://github.com/A-L-L-A-H/mw-agyhost/issues/21)) ([42c0aad](https://github.com/A-L-L-A-H/mw-agyhost/commit/42c0aad82b32bcf323952170fc0d7b854423f734))
* **lint:** apply De Morgan's law for staticcheck QF1001 ([3cf5b9e](https://github.com/A-L-L-A-H/mw-agyhost/commit/3cf5b9e297b0e8568fb0de09fb16c2af8987fdec))
* **notify:** honor disabled toasts on non-Windows + implement read-only config endpoint ([f8c8b3f](https://github.com/A-L-L-A-H/mw-agyhost/commit/f8c8b3f2ce9accdb73d18f4c4ca47a9515ef5ae6))

## [1.2.2](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.1...v1.2.2) (2026-12-06)


### Bug Fixes

* **security:** canonical kill-switch approval path, CSRF gate, durable replay, fail-closed audit ([a5994c8](https://github.com/A-L-L-A-H/mw-agyhost/commit/a5994c8ded37949267e692262877d66bf03cd4e1))
* **security:** canonical kill-switch approval path, CSRF gate, durable replay, fail-closed audit ([63cd74d](https://github.com/A-L-L-A-H/mw-agyhost/commit/63cd74ddc9c23393bfc95d1eb4148a0f9cafa060))

## [1.2.1](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.2.0...v1.2.1) (2026-12-06)


### Bug Fixes

* **release:** always cut a patch release from promoted commits ([77970b7](https://github.com/A-L-L-A-H/mw-agyhost/commit/77970b7896a6b4691c401781205f2a6f72c15e8b))
* **release:** always cut a patch release from promoted commits ([2c3cd0e](https://github.com/A-L-L-A-H/mw-agyhost/commit/2c3cd0e22bb1b0fde23f71410679f1f136fefff3))

## [1.2.0](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.1.0...v1.2.0) (2026-12-06)

### Features — 1.2.0

- **tray:** wire actions and automate dev-to-main flow ([#11](https://github.com/A-L-L-A-H/mw-agyhost/issues/11)) ([8651ce2](https://github.com/A-L-L-A-H/mw-agyhost/commit/8651ce2db73b708100090e6c5596e90b45ee64f0))

### Bug Fixes — 1.2.0

- **ci:** automate dev-to-main PR, merge, and release without approvals ([6df74db](https://github.com/A-L-L-A-H/mw-agyhost/commit/6df74db82cfda6b31bda41090e19d3d0e6bf8447))
- **ci:** use gh api compare in promote-dev-to-main ([2a7511e](https://github.com/A-L-L-A-H/mw-agyhost/commit/2a7511e2576384e95b8236305b202a894572f79f))
- **release:** backfill sanitize-only and fix allowlist injection ([b9e212f](https://github.com/A-L-L-A-H/mw-agyhost/commit/b9e212f6f8b0049c0a4de23c1ea3dea459436dad))
- **release:** import canonical goreleaser config in backfill and tag allowlist ([50b9e13](https://github.com/A-L-L-A-H/mw-agyhost/commit/50b9e13fd51964e72a5852a49a45568642857430))

## [1.1.0](https://github.com/A-L-L-A-H/mw-agyhost/compare/v1.0.0...v1.1.0) (2026-12-06)

### Features — 1.1.0

- **chat:** model catalogue and provider endpoint fallback ladder ([bdd7573](https://github.com/A-L-L-A-H/mw-agyhost/commit/bdd7573cb0dd309d3bdd6b47b90e3b8fe6db2cf8))
- **discovery:** schema v1 discovery state and loopback identity handshakes ([1950828](https://github.com/A-L-L-A-H/mw-agyhost/commit/19508281c673c0d7809111c20e3ef27666174620))

### Bug Fixes — 1.1.0

- **ci:** make commitlint PR-safe and ignore sbom artifacts ([819f6e8](https://github.com/A-L-L-A-H/mw-agyhost/commit/819f6e84387fef8c2b78f744441e5cc21329fe0a))
- **ci:** re-gate release on release-please outputs ([197a6e5](https://github.com/A-L-L-A-H/mw-agyhost/commit/197a6e5578620c7606f524a74d290d8523bbca87))
- **ci:** remove invalid Add-Item from e2e PATH step ([26dc032](https://github.com/A-L-L-A-H/mw-agyhost/commit/26dc032beda5f45ec4fcd95e1be7afc0d8ea2910))
- **release:** drop legacy title key from goreleaser config ([c6a2edf](https://github.com/A-L-L-A-H/mw-agyhost/commit/c6a2edf393d814b2df46cf6e54ac378cfb8900d8))
- **release:** make backfill tag-safe and verifiable ([9bc184d](https://github.com/A-L-L-A-H/mw-agyhost/commit/9bc184d7fcf570a9b369f747c76c9ccd87624d09))
- **release:** make GitHub attestation step advisory ([e434d91](https://github.com/A-L-L-A-H/mw-agyhost/commit/e434d913d449f69cf65a444e7e31b5317f935bb3))
- **release:** use `name` instead of `project_name` for GoReleaser v2 compatibility ([728dce0](https://github.com/A-L-L-A-H/mw-agyhost/commit/728dce0f83c53fdcc480e0856013a28d66d7ab88))
- **update:** prune backups by count instead of timestamp group ([676048d](https://github.com/A-L-L-A-H/mw-agyhost/commit/676048d324623ee94510f560b970e22556d51b95))

## 1.0.0 (2026-12-06)

### Features — 1.0.0

- add accessible WebHost pages and adversarial test suites ([c6ce321](https://github.com/A-L-L-A-H/mw-agyhost/commit/c6ce3219c3fafadefc3713f9bf4eb30e4a34dec8))
- harden capability broker replay protection and fuzz coverage ([2c9c869](https://github.com/A-L-L-A-H/mw-agyhost/commit/2c9c8695c594af3ec3485911bca48d96340a0d1e))
- harden chat, discovery, integrations, and command entrypoints ([8bca7a5](https://github.com/A-L-L-A-H/mw-agyhost/commit/8bca7a5652a40b50ad8fd751567c5c77ce1040d2))
- harden scheduler, daemon, and report subsystems ([353302b](https://github.com/A-L-L-A-H/mw-agyhost/commit/353302bf7cce4bbd18a8149ca63346566666b1d0))
- strengthen approvals, mesh persistence, and architecture guards ([acf321a](https://github.com/A-L-L-A-H/mw-agyhost/commit/acf321aa3bf66327427c7c29a4df38563353f479))

### Bug Fixes — 1.0.0

- **ci:** add build tags to integration and e2e jobs; fix determinism job output path ([ddce91e](https://github.com/A-L-L-A-H/mw-agyhost/commit/ddce91e467d8d62f08b54d0dbb81f15c79de239b))
- **ci:** land format, gosec, commitlint, and golangci-lint fixes ([278d498](https://github.com/A-L-L-A-H/mw-agyhost/commit/278d4983af8e25e02eafac945539742fb5fa076a))
- **ci:** repair gitleaks TOML config and pin cyclonedx-gomod ([7f3182e](https://github.com/A-L-L-A-H/mw-agyhost/commit/7f3182e85354ba85b1ef739026806265c33c6e8d))
- **ci:** replace blocked golangci-lint/gitleaks actions with inline go install and expose tagged test files ([c507472](https://github.com/A-L-L-A-H/mw-agyhost/commit/c5074728bcae22194915dacb5bd1c75263570ffe))
- **ci:** stop SARIF upload from failing without Advanced Security ([be25f6c](https://github.com/A-L-L-A-H/mw-agyhost/commit/be25f6cba09386817e97a06ae6f88564ddda2a15))
