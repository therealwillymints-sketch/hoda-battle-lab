# Battle Lab 1.4.0 (candidate)

- Latest community engine source pinned to `c2aa7160e531d5c7c01f89e7e7d7f7c7352c5283` (2026-12-30).
- Manual gear and star ranks (0–15) on exact squads, automatic eligible gear for search candidates, attack-oriented rankings and separate rates.
- Matchup lab: save squads locally, compare an attack/defence matrix, run bounded coordinate equipment search, and choose a switching portfolio using independent validation seeds.
- Copy-count enforcement for selected squads and duplicate counts required by the selected portfolio.
- Data update and binary rollback remain independent. Pre-1.4 checkpoints are preserved as legacy files rather than resumed under a different combat engine.
- Heuristic gear profiles and coordinate search are finite; not a global optimality claim. Hero-copy ownership is supported; gear ownership is not enforced. Portfolio duplicate counts are not a universal retention audit. No user roster or simulation data is published.
- Existing 1.3.0 update remains active until a build is tested and a new payload manifest is published. Native Windows/WebView2 must still be checked on Windows.
