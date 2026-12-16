# Changelog

## [0.4.0](https://github.com/dak2/golemma/compare/v0.3.0...v0.4.0) (2026-12-16)


### Features

* carry Lean doc comments into golemma gen output ([#36](https://github.com/dak2/golemma/issues/36)) ([4bb45f5](https://github.com/dak2/golemma/commit/4bb45f56bab73e5d01a995e3515e592cb56b4b88))
* print generated inductive types as their JSON ([#35](https://github.com/dak2/golemma/issues/35)) ([f7fae9e](https://github.com/dak2/golemma/commit/f7fae9e5f8f928dbeae4babb37ec0d109e8b3184))

## [0.3.0](https://github.com/dak2/golemma/compare/v0.2.0...v0.3.0) (2026-12-13)


### Features

* add BindBatch1 to BindBatch4 to evaluate many inputs in one call ([#33](https://github.com/dak2/golemma/issues/33)) ([291340e](https://github.com/dak2/golemma/commit/291340e5eda12df29e86379a52d4b7983dde923d))
* generate batch variants of Funcs with golemma gen ([#34](https://github.com/dak2/golemma/issues/34)) ([fa43c63](https://github.com/dak2/golemma/commit/fa43c635e17b7cdde90d08d1bb7dc6bc85475b5e))


### Bug Fixes

* resolve user names outside golemma's open Lean namespaces ([#30](https://github.com/dak2/golemma/issues/30)) ([6a5d90d](https://github.com/dak2/golemma/commit/6a5d90d810b8d34dc26cc729541e6d40376be6e9))

## [0.2.0](https://github.com/dak2/golemma/compare/v0.1.0...v0.2.0) (2026-12-12)


### Features

* add goals and check to the CLI ([#12](https://github.com/dak2/golemma/issues/12)) ([470ae4e](https://github.com/dak2/golemma/commit/470ae4e4ad11092be9e821f8d2163d01aa772e19))
* add golemma gen -bignat and -bigint for unbounded Nat and Int ([#28](https://github.com/dak2/golemma/issues/28)) ([5f43f06](https://github.com/dak2/golemma/commit/5f43f0686b148535caba5c151bd7a54cd0ce572a))
* add golemma gen -check to catch stale generated files in CI ([#27](https://github.com/dak2/golemma/issues/27)) ([6be3f9e](https://github.com/dak2/golemma/commit/6be3f9ee547d8b60efa99caea3d0ceb3c9773cfd))
* add lean package types for Pair, UInt64, USize, Nat and Int ([#18](https://github.com/dak2/golemma/issues/18)) ([95a3806](https://github.com/dak2/golemma/commit/95a38064ad03664aa521e3a05bbfbd21ad9c298b))
* bind Lean functions as typed Go functions ([#13](https://github.com/dak2/golemma/issues/13)) ([0ebc712](https://github.com/dak2/golemma/commit/0ebc712daec37d8edd05d943e76b61b03c90da98))
* detect stale generated types with LeanShape ([#26](https://github.com/dak2/golemma/issues/26)) ([1dca0d8](https://github.com/dak2/golemma/commit/1dca0d8a2dd2651da78f0a9c17dc5677bd06f8d1))
* generate Go types for Lean inductive types ([#24](https://github.com/dak2/golemma/issues/24)) ([f2662f4](https://github.com/dak2/golemma/commit/f2662f4b79e90f4d2f76149d703dda92652ea1b1))
* generate Go types for Lean structures with golemma gen ([#23](https://github.com/dak2/golemma/issues/23)) ([48886dd](https://github.com/dak2/golemma/commit/48886dd343ce3b7f2911204db042425043b146c3))
* generate typed Lean function calls with golemma gen -funcs ([#25](https://github.com/dak2/golemma/issues/25)) ([a4138a3](https://github.com/dak2/golemma/commit/a4138a3969beb359e59b287b36a836acc90c8239))
* round-trip Float exactly in Eval ([#10](https://github.com/dak2/golemma/issues/10)) ([b2b5e1e](https://github.com/dak2/golemma/commit/b2b5e1ec9e1a030a2c8cb0f78202921d9b3a9334))


### Bug Fixes

* encode Float zero as valid JSON ([#21](https://github.com/dak2/golemma/issues/21)) ([06f60ee](https://github.com/dak2/golemma/commit/06f60eec514559f21d8c0ff2c0b29021bf0532c3))

## 0.1.0 (2026-12-08)


### Features

* add golemma CLI with axioms and version ([#9](https://github.com/dak2/golemma/issues/9)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* elaborate Lean source and return diagnostics ([#2](https://github.com/dak2/golemma/issues/2)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* elaborate once with lean --json ([#4](https://github.com/dak2/golemma/issues/4)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* evaluate Lean terms into Go values ([#8](https://github.com/dak2/golemma/issues/8)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* report the axioms declarations depend on ([#5](https://github.com/dak2/golemma/issues/5)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* return goals at a position ([#6](https://github.com/dak2/golemma/issues/6)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* run lake check ([#7](https://github.com/dak2/golemma/issues/7)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
* start and stop the Lean language server ([#1](https://github.com/dak2/golemma/issues/1)) ([6dc9e7f](https://github.com/dak2/golemma/commit/6dc9e7f1e6ad6ce9ce5f3c970571bd12d7e9a7d4))
