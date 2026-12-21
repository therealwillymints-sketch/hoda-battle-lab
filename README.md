# HoDA Battle Lab

Independent, original desktop analytical utility for Windows 11, integrating the existing community combat engine. It is not the game client.

## Application update channel

Current release: **1.3.0**. Download the private full 1.3 bootstrap distribution from the ChatGPT conversation once. Extract into a writable folder and run BattleLab.exe. The App updates button checks this public repository. If a later version is available, it verifies the ZIP size and SHA-256, asks for confirmation, preserves the local data and previous binaries, and relaunches. No GitHub token or paid service is required.

- `updates/latest.json` is the update manifest.
- `releases/v1.3.0/part-000` through `part-023` form the application ZIP when concatenated in binary order.
- Public payloads contain only application binaries. Game-data JSON, personal roster imports, checkpoints and simulation results are deliberately not published.
- This repository is the trusted publisher. SHA-256 checks integrity, not Authenticode identity.

## Source

Readable Go, HTML, CSS and JS source is under `source/`. The original backend combat code is under AGPL-3.0. The corresponding source bundle (including pinned vendored WebView2 dependencies, desktop icon resources, licenses and build command) is split into the `source-000` through `source-002` files in the release directory. Concatenate in order to reconstruct source.zip; verify against source-manifest.json. For example, from a checkout on Linux or Git Bash: `cat releases/v1.3.0/source-[0-9]* > source.zip`.

The original user-supplied game-data and archived replay fixtures are intentionally not distributed through this public repo. Use the local installation's game-data directory and archived test data for full integration testing. The update package requires an existing working Battle Lab installation.

Current validation: desktop update transaction tests (corrupt download, archive path rejection, preservation and rollback), archived combat tests and Windows x64 cross-compilation passed. Native Windows/WebView2 operation must be verified on Windows.
