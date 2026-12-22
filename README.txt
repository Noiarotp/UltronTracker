3.1.2 — Sync review: Skip match stores a separate account-scoped skipped ID (not a fake saved match); Save & next and Skip advance through remaining free review candidates. Cancel returns to sync without marking the match skipped. Reset skipped in Account sync permits eligible skipped matches to appear on a later sync; existing chronological limits remain. Saved match history is unchanged.

3.1.1: Reserve space for the radar legend and lower axis label at the minimum window size.

3.1.0 — TOP 10 ULTRONS / PERFORMANCE HEXAGON
The Top Ultrons page now shows a six-axis radar chart (win rate, damage, healing, survival, final hits, accuracy), your actual statistics, arithmetic mean and first listed player, with gaps and sample counts. Select last 10/20/50/all matches. Built-in sources: RivalsTracker and RivalsData hero top-ten leaderboard snapshots (Season 11.5, retrieved Dec 22 2026, platform unknown). They use different ranking methods, are not official worldwide standings, and include only tracked players. RivalsTracker provides damage/heal per minute and rounded deaths and hours (estimated deaths/10); RivalsData provides deaths/game and win rate. Missing metrics are not invented or drawn. The middle ring represents 100% of the selected mean, the outer ring 150%; deaths are inverted and zero deaths capped. These are not percentiles or absolute performance scores. CSV reference uses first ten valid rows in supplied order, not a verified #1. Old local matches and sync are unchanged. Native desktop appearance and end-to-end update still require Windows verification.

3.0.3: Free sync checks up to 20 matches on the first returned page. Sync now offers an optional profile refresh. Disable and re-enable hourly sync to opt into hourly refresh. At most one refresh attempt per hour per configured UID, including failures; cached reads still work. The unofficial endpoint may queue updates; success is not a guarantee of fresh data. Single-hero competitive Ultron validation, historical ordering and manual review remain unchanged. No live refresh verification yet.

3.0.2: Free sync shows explicit skip reasons without relaxing competitive Ultron-only or duplicate/chronology checks. No historical backfill is added.

ULTRON TRACKER 3.0.1 — TOP ULTRONS AND MATCH TABLE
Four primary sections: Overview, Matches, Top Ultrons, Settings. Coaching is hidden from navigation, but previously saved challenges and replay notes are retained. Top Ultrons opens directly to the Eternity+ comparison, using the existing dated leaderboard snapshot (only one Eternity player in the built-in sample; not a population benchmark). My trends and Insights remain secondary. Match history has shared, scrollbar-aware header and row columns including final hits. Unknown values remain unknown. Native Windows visual alignment requires testing on the user's PC.

ULTRON TRACKER 3.0.0 — FIVE-SECTION INTERFACE
============================================
Overview: rank, win rate, personal performance, accuracy, recorded points trend and recent matches.
Matches: history, manual logging, screenshot import and CSV export.
Performance: analytics, insights (including screenshot queue and rank-point entry), benchmarks.
Coaching: fixed five-match challenge and replay observations.
Settings: account sync and updates. Use the contextual buttons in the page header to reach these tools.
Dark native Win32 UI, color-coded matches, comparison bars and challenge progress. Detailed reports remain available. Missing measurements are not replaced with invented values. Existing data and the 2.6.2 sync hotfix are retained. No new UI framework, portraits, or hover charts in this release. Native Windows appearance and interactions require desktop validation.

ULTRON TRACKER 2.6.0 — ROAD TO ETERNITY
=====================================
Portable native Windows desktop application, Windows 10/11 64-bit Intel/AMD.
For the initial 2.1.0 upgrade, close the old tracker, extract the ZIP into a
writable folder and run UltronTracker.exe. Keep only one tracker running.
After this initial upgrade, use the Updates tab instead of replacing files.

YOUR EXISTING DATA
The app uses the same %APPDATA%\UltronTracker\matches.json as version 1.
Existing match history is retained; a fresh installation starts empty.
Your in-game name is saved locally via the Dashboard. Back up the JSON before upgrading. Version 2 adds optional
fields to the existing format; avoid editing the same save using version 1.
No telemetry, game login or game memory reading. Network requests occur only
when checking or downloading updates or when you explicitly configure the optional account sync.

UPDATES (NEW IN 2.1.0)
In the Updates tab, select Install release ZIP and choose a newer release ZIP.
It must contain release.json and UltronTracker.exe; do not extract it. The app
checks the version, executable SHA-256 and 64-bit Windows executable format.
After confirmation it backs up matches.json to %APPDATA%\UltronTracker\backups,
waits for the old tracker to exit, saves the previous EXE to UltronTracker-backups
next to the application, installs the new EXE and restarts. If the install or
process creation fails, it attempts to restore the old EXE. A crash after a
successful process launch is not automatically detected. To restore manually,
close the tracker and copy the previous EXE back to the app folder with the
original executable name. The existing matches.json is not replaced by updates.
A small .ultron-update-* directory containing the helper may remain after use;
it can be deleted after all tracker and helper processes have exited.
The default GitHub feed checks automatically at startup. You can also enter a trusted HTTPS feed manifest URL and click Check for updates.
The feed JSON contains product (UltronTracker), version (e.g. 2.2.0), url (HTTPS
release ZIP URL) and sha256 (SHA-256 of the ZIP, not the executable). The ZIP
contains its own release.json with the executable SHA-256. The default release server is GitHub. Offline ZIP installation remains available.
No code signatures or verified publisher identity. Hashes
check integrity only. Only install releases from a source you trust.
To package a future release, update appVersion, build the executable and run
python package_release.py VERSION UltronTracker.exe release.zip. An optional
--url HTTPS_URL creates a matching online feed manifest for hosting.

SCREENSHOT IMPORT (FROM 2.0)
1. Take a PNG or JPG screenshot of the English end-of-match scoreboard, keeping
   the full table and column headings visible. BMP and WebP may also work
   if supported by the installed Windows image codecs.
2. Click Import screenshot and choose your file. The app looks for your
   in-game name (set on the Dashboard), and uses Windows' built-in English OCR.
3. Confirm Win or Loss, then REVIEW every value and the MVP/SVP award before
   saving. If the importer cannot recognise a particular number, that field
   is blank and must be filled in manually. The date defaults to today.
4. Optionally record map, team-up, support count, replay code, rank point
   change, duration and notes. These cannot reliably be read from the supplied
   scoreboards. Click Save match.
The importer rejects identical previously imported image files and warns about
identical scoreboard statistics . Cropped/resized
copies are not guaranteed to be detected. A full player name and at least two
recognised column headers are needed. If import fails, use Log match instead.
English OCR must be installed; Windows Settings > Time & language > Language &
region > English language options. The importer invokes Windows PowerShell to
access the Windows Runtime OCR API locally; the command is embedded in the
executable and is also provided as ocr.ps1 in the source. No execution-policy
bypass is used. Some managed Windows devices may block PowerShell or OCR.
An import can take up to 35 seconds. Very large screenshots may need cropping
around the full scoreboard to fit the Windows OCR dimension limit.

ANALYTICS / COACH (FROM 2.0)
Rolling 20-match win rate, final hits / eliminations (not an aim metric), rank
point changes, wins vs losses (deaths, final hits, accuracy), coaching prompts
based on your recorded results, recent accuracy trend and losing streak,
and win rates by team-up, number of Strategists, and map. Small samples are
not reliable benchmarks. Replay codes are stored for manual review; video
analysis and high-rank online benchmarking are not included. Ally/enemy hero
names can be written in notes; automated hero recognition and detailed hero
synergy statistics are not included. No automatic online match syncing. The application uses the locally configured player name.

HISTORY / EXPORT
Select a match to view, edit or delete it. CSV export includes the new fields.
Open data folder to back up your JSON. Use one app instance at a time.

BUILD AND TEST STATUS
Written in Go using native Win32 controls and GDI. Source is included separately.
Build on Windows with Go 1.23 or newer:
  go test ./...
  go build -trimpath -ldflags="-H=windowsgui -s -w" -o UltronTracker.exe .
The data, export, OCR parsing, coaching, update version comparison, package
validation, backup and rollback unit tests passed on Linux. The real release
ZIP passed package validation against the previous version. The Windows EXE
cross-compiled successfully. Windows GUI, actual Windows OCR and the full
Windows self-update/restart sequence were NOT run in this build environment. Recognition may need tuning
on your PC. The executable is unsigned; a Windows SmartScreen or Defender
warning is possible. Do not disable security protections; inspect the warning
and source and scan the executable before running it.

INTELLIGENT TRACKING (2.3.0)
Open Insights to configure a screenshot folder (absolute path, non-recursive).
Only new/changed images while running are scanned; initial files are ignored.
Two stable polls are required; OCR runs in the background. Up to 10 pending
scoreboards are queued in memory. Review next, confirm result and check all
fields before saving. Unsaved pending entries are lost on exit/reset. Failed
OCR can be retried using manual Import screenshot. No game memory access.
Record comma-separated ally/enemy hero names manually in the match form; OCR
does not identify heroes. Hero win-rate associations are descriptive, not causal.
Record match duration for personal rating: equal-weight percentile of deaths
(inverted), final hits, damage and healing per 10 minutes and accuracy against
up to 50 prior logged matches (minimum 8 timed). Win/loss is not used.
Enter current division points (0–99) in Insights. Projections assume 100 points
per division, use recent logged point changes, and omit non-positive climb
projections. Points advance only when the same division and arithmetic agree;
otherwise enter them again. Session grouping uses logged date/time, not game
server times. A 60-minute gap splits sessions when both timestamps exist.
Next-five-match goals are suggestions that refresh with new matches.

ULTRON COACH (2.4.0)
Open the Ultron coach tab. Choose Survival, Finishing, Drone coverage or Aim.
A fixed five-match block uses up to 15 prior matches at the current logged rank
(at least five eligible). The goal is 10% fewer deaths, 10% more final hits or
healing per 10 minutes, or two percentage points more accuracy (capped at 100).
Zero or capped baselines may be maintenance targets. Rate metrics require
duration. Each newly logged match counts toward the block; missing durations
prevent a completed verdict until corrected. Editing/deleting baseline match
data invalidates the block; review notes do not. Changing rank is flagged.
Review any of the latest 30 matches, compare to prior same-rank metrics, and
save a manually observed review category and next-match action. Review tags
and actions persist locally and are exported with the match CSV. Suggested
focus is based on same-rank win/loss associations, with at least three eligible
wins and losses, not a diagnosis. Healing is only a proxy for drone coverage.
No automated replay viewing, drone uptime, aim telemetry or causal analysis.
Matches are assumed to be Ultron games; the app does not identify the hero.
Only one challenge is retained. Review and export before replacing it.

HIGH-RANK BENCHMARKS (2.5.0)
Choose Benchmarks. The bundled reference is a dated Season 11.5 sample of
13 Grandmaster-or-higher player aggregates from https://rivalstracker.com/heroes/ultron
(retrieved 2026-12-21; visible leaderboard rows only; platform unconfirmed).
The players' profile ranks may not describe every game in their sample.
Each player is weighted equally for the median; not a population percentile.
One Eternity player is included, not a representative Eternity average.
Damage and healing are reported per minute, displayed per 10 minutes. Deaths
per 10 minutes are estimates from rounded public play time and average deaths.
Accuracy and final hits are absent in this snapshot; no targets are fabricated.
Personal rates use total stats / total logged minutes * 10, excluding untimed
matches. Select a personal window and check the displayed sample dates.
Compare only similar game modes, hero usage, patches and platforms. Your logged
match data is assumed to describe Ultron in competitive matches.
Separate PC competitive rank win rates from the official Hero Hot List
(2026-11-13 through 2026-12-08), rank breakdown via rivalsmaster.com/heroes/ultron,
are historical context, not live metrics or the leaderboard median.
Import reference CSV replaces only the local reference dataset. Use the exact
header from Save CSV template. Each row is one unique reference player ID, a
tracker rank (e.g. Grandmaster II), matches (>=10), wins (0 to matches),
damage_per_min, healing_per_min, deaths_per_10, accuracy_pct, final_hits_per_10,
season, platform (PC/Console/Unknown), as_of (YYYY-MM-DD), public HTTPS source.
The five metric fields may be blank; use the same source, date, season and
platform for all rows; up to 500 players. Restore built-in removes the override.
No network request is made to reference sites. Snapshot refresh is manual via
CSV or later software releases. All imported reference data stays local.

ACCOUNT MATCH SYNC (2.6.0 BETA)
Uses the third-party RivalsIsland documented detailed-match-history endpoint.
https://api.rivalsisland.com/docs/detailed-match-history
Create your own API key via https://api.rivalsisland.com/ (Discord login).
No Marvel Rivals password is required. Set your own numeric game UID and key
in Account sync. Key is masked and saved separately using Windows DPAPI,
bound to your Windows user. Do not send it in chat. Key is never saved to
match history or backups. Clear the key and Save settings to remove it.
Other programs running under your Windows user may be able to decrypt it.
Sync now asks before each request. Enable hourly sync is opt-in and checks
at most hourly while the application is open, with last attempt persisted.
Manual requests are separately confirmed. The service charges credits: 100
per started 20 returned records, 10 if a filtered request finds none, and
possible additional search credits. Review provider pricing and quota before
enabling. Automatic sync stops on HTTP/network/response errors. No subscription
or provider credentials are included.
Initial sync checks the newest 20 competitive records; subsequent sync requests
use a timestamp filter with 10-minute overlap. No full historical backfill.
Imports completed, non-draw, single-hero Ultron competitive games with complete
required stats and recognised rank. Mixed hero games or missing stats are skipped.
Damage taken is not blocked damage: blocked damage is unknown, not zero;
CSV leaves it blank. The API does not establish team-up activation. Allies and
enemies represent recorded hero appearances, not simultaneous compositions.
Remote match ID plus player UID prevents repeated imports, including deleted
API matches; matching date/result/KDA/final hits/damage/healing (within one)
protects against likely duplicate manual entries. New records append in
chronological order within the batch; older dates and records older than
the newest synced timestamp are skipped to preserve coaching challenge history.
Delayed matches outside the overlap or beyond the latest 20 may be missed.
Rank points are rounded to integers and current rank follows newest imported
Ultron match, not every played match. Match history is backed up before adding.
Tests use a synthetic fixture based on provider's documented match schema;
actual API response with a valid key and native Windows UI have NOT been tested.
If live schema differs, import safely rejects/ skips records instead of guessing.

FREE MATCH REVIEW (2.6.2 EXPERIMENTAL)
Leave the optional API key blank and enter your own numeric UID. Sync now
queries previously documented RivalsTracker public read-only endpoints;
up to 20 history rows and 5 newest match details per request. No paid credits,
no automatic refresh of provider data. Hourly mode retries free requests on
failure while open. Paid mode requires explicit consent; after an error it
attempts free review and pauses paid polling. No free-to-paid fallback.
Free results are in-memory review candidates, not automatic saved matches.
Check rank, result and award, and fill missing accuracy and final hits from
your scoreboard. No assumed conversions of ambiguous provider fields. Only
single-hero competitive Ultron records with matching player UID are proposed.
Manual/screenshot logging remains available. Public endpoint contract is
unofficial; source: https://github.com/GS-Rionnag/rivals-api/blob/main/docs/RIVALSTRACKER_API.md
Live responses could not be obtained from the development environment;
this adapter is experimental and uses mocked tests. Windows UI untested.

2.6.2: Free match detail decoding isolates the requested player, accepts explicit numeric-string and binary outcome encodings, and reports bounded field diagnostics. Live provider compatibility is unverified. Review remains mandatory.
