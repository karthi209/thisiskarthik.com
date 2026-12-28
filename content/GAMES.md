# Games: facts and memories

The routine is small:

1. Play normally; Steam and Lutris track playtime.
2. Run `go run ./cmd/games-sync` (or `make games-sync`) from the repository root.
3. Review `git diff -- content/game-stats.json`, run `make check`, commit/publish.
4. Edit `content/games.json` only when a status changes or there is something to remember.

Run `make games-artwork` when new provider games are imported. It downloads reviewed
Steam portrait art, resizes it to a small local WebP, records the local `portrait`
path, and updates `content/images/games/SOURCES.md`. Ambiguous or unavailable titles
are reported rather than guessed. Shelf covers are lazy-loaded; explicitly saved artifacts appear in the detail card when a game opens.

Run `make games-sync` to reconcile the entire visible Steam library and local Lutris
database. Completed statuses and entered years remain authoritative. Steam is
authoritative when the same title exists in both providers; Lutris adds only local
titles absent from Steam. Games played within 14 days are `playing`; positive
playtime without a usable date is `played`; zero
playtime or a last-played date older than 14 days goes to `content/games-backlog.json`. Explicitly completed records
and their manually entered years never move. Hours remain available
in `content/game-stats.json`. Preview a different threshold without writing:

```bash
set -a; source .env; set +a
go run ./cmd/games-sync --import-steam-library --stale-days 14 --dry-run
```

## Two files, two owners

- `content/games.json`: human-owned titles, status, dates, personal labels,
  return notes, memories, artwork, and provider mappings. Sync preserves these
  fields when a provider moves a game between Playing and Backlog.
- `content/game-stats.json`: optional observations keyed by stable game ID:
  provider, hours, and last-played timestamp when available. `additional_hours`
  records playtime from another source and is added to the displayed total without
  replacing provider hours. Sync only writes this file and preserves that addition.

Deleting stats never deletes a memory or changes status. Missing or malformed stats
are omitted from the site; malformed stats also produce a build warning. The sync
tool refuses to replace an unreadable cache. Initial supplied playtimes are kept
as `provider: "snapshot"` until a matching provider supplies fresh data. These
snapshots remain recoverable through version control; they are not live measurements.

```json
{
  "games": [
    {
      "id": "elden-ring",
      "title": "Elden Ring",
      "status": "playing",
      "platform": "PC",
      "started": "2026-09-23",
      "label": "beautiful mess",
      "resume_note": "Meet Takemura at the diner; relearn the quickhacks.",
      "artifact": "images/games/cyberpunk-cover.jpg",
      "artifact_alt": "Cyberpunk 2077 cover art",
      "tracking": {"provider": "steam", "app_id": 1245620}
    },
    {"id": "old-memory", "title": "A childhood game", "status": "played"}
  ]
}
```

Keep explicit stable IDs when adding tracked games. Title-only records can render
with a derived ID, but sync requires explicit unique IDs so renaming a game cannot
break the join. Use `trialled`, `playing`, `paused`, `dropped`, `completed` or
`want-to-play`. Existing `played` memories do not imply completion. Mark a
trial in the record or set its status in games-manual.json to keep it out of
the public archive. A launcher cannot establish intent from elapsed time.

Optional personal fields: `platform`, `source`, `started`, `finished`, `played`,
`label` (a personal phrase), `resume_note` (where to continue),
`notes` (a lasting memory), `favorite` (boolean), `artifact` and `artifact_alt`,
`cover` (landscape), `portrait` (portrait), and `tracking`. Images use local
`images/games/...` paths backed by files in `content/images/games/`. An artifact,
or existing portrait when no artifact is set, appears only after opening a game.
The shelf view displays these covers in a grid. The older numeric `rating` field remains
supported for existing records, but personal labels are preferred.
Provider/source is not shown repeatedly in public metadata.

Dates accept `YYYY`, `YYYY-MM`, or `YYYY-MM-DD`. Only a completed
playthrough with a known finish belongs in Year. A legacy game with both
`status: "completed"` and `finished` supplies one completion unless already
represented by a matching run. If converting a legacy game, include its original
completion in the array. The generator flags conflicting dates for review.
Never use last activity, hours, release dates or an approximate sort key as a finish.

Detailed pages, screenshots, reviews, choices, and tags can later attach to these
IDs. New supported fields should be added deliberately; the generator rejects
misspellings rather than silently discarding personal facts.

The backlog lives separately in `content/games-backlog.json`. It appears as a quiet,
name-only list after the played history and is excluded from the played-game count
and stats synchronization.

## Steam

Set `STEAM_API_KEY` and your numeric SteamID64 (`STEAM_ID`) in your shell or private
environment manager. Obtain a personal key from https://steamcommunity.com/dev/apikey.
Do not commit it. `.env` is ignored by Git. `make games-sync` loads it when present;
`go run ./cmd/games-sync` uses only the current shell environment.

```bash
export STEAM_ID='your-numeric-steamid64'
read -rs -p 'Steam API key: ' STEAM_API_KEY
export STEAM_API_KEY
go run ./cmd/games-sync --provider steam --dry-run
```

The official [GetOwnedGames endpoint](https://partner.steamgames.com/doc/webapi/iplayerservice)
is called through `api.steampowered.com`, with an AppID filter. Game details must be
visible to the key/account. The sync imports only explicitly mapped archive games,
never the whole owned collection. Minutes become hours rounded to two decimals;
`rtime_last_played`, when present and positive, becomes UTC RFC3339. An absent
last-played value does not clear an earlier observation from the same provider.

Live Steam access was verified on 2026-09-26 and returned observations for nine
mapped games. Elden Ring and The Blood of Dawnwalker were absent from the response;
their existing data was preserved. Missing/private responses, HTTP failures and
transport errors are also covered by fixtures. Provider observations can change
between syncs; tests assert personal facts independently of those mutable totals.

## Lutris (read only)

Inspection of this machine on 2026-09-26 found:

- Flatpak Lutris **0.5.22**.
- Database: `~/.var/app/net.lutris.Lutris/data/lutris/pga.db`.
- `games.id` is the local integer primary key; `name` and `slug` identify the entry.
- `playtime` is a nullable REAL measured in **hours**.
- `lastplayed` is a nullable Unix timestamp. Installed `lutris/game.py` increments
  playtime by `timer.duration / 3600` and sets lastplayed from `time.time()`.
- Ghost of Tsushima: local ID **2**, slug `ghost-of-tsushima`, mapped in the archive.
- SOMA was **not present**. Its provider remains Lutris without an invented ID.
- Elden Ring also exists locally (ID 1), but retains your explicit Steam mapping.
  The historical Lutris playtime is retained in `additional_hours`; Steam playtime is tracked separately and added to it.

The Go CLI invokes a small embedded Python 3 script using the standard-library
SQLite module. Python 3 is required for Lutris reads and the tests; the static site
and Steam reader remain Go-only. No additional Go SQLite/CGO dependency is needed.
The connection uses a file URI with `mode=ro`, `PRAGMA query_only=ON`, and a read
transaction. It queries only id/name/slug/playtime/lastplayed. There is no database
migration, repair, or write operation. Tests verify the source DB is unchanged.

Discovery checks compatible `.db` files in the Flatpak and native Lutris data
folders and `$XDG_DATA_HOME/lutris`, verifies required columns, and rejects ambiguous
matches. A custom Lutris `pga_path` is supported through an explicit override:

```bash
go run ./cmd/games-sync --list-lutris
go run ./cmd/games-sync --provider lutris --dry-run
go run ./cmd/games-sync --lutris-db /path/to/pga.db
# Or set LUTRIS_DB.
```

Once SOMA is installed/registered, use `--list-lutris` and record its real integer
`game_id`. After replacing a Lutris database, recheck IDs before syncing; they are
stable within that local database, not global game identifiers.

## Failure behaviour

A missing credential, network failure, private Steam library, unavailable Lutris
DB, unmatched game, or absent playtime preserves previous stats. Successful games
can update even when the other provider fails. Provider failures return exit status
1 after saving successful updates; warnings name unmatched games. Dry run never
writes. Cache output is deterministic and replaced atomically after a complete
write and flush. Unchanged syncs do not rewrite it.

Optional flags: `--games`, `--stats`, `--provider all|steam|lutris`, `--lutris-db`,
`--list-lutris`, `--dry-run`. Output cannot alias the personal archive.
Run only one sync at a time; no background scheduler or daemon is installed.

## Release dates and personal dates

`original_release` is catalogue information, separate from `started`, `finished`,
`played`, and `approxYear`. It never changes archive ordering. Use `YYYY`,
`YYYY-MM`, or `YYYY-MM-DD` according to the precision supported by the source.
`original_release_source` stores the HTTPS reference internally.
`original_release_note` explains edition differences or limited precision internally.
Cards display only the release year, without source links or explanatory notes.

Use the original game's first standard/full release across platforms, rather than
its later PC port or GOTY/remastered reissue. Treat distinct remakes, VR adaptations,
and multi-game collections as their own releases and explain that in the note.
For games with early access, the date is the full release; note early access
separately. Leave an uncertain release unset instead of guessing the game version.
An undated personal entry remains undated even when its release date is known.

## The remembered years

Games can also carry optional `memory`, `approxYear`, `machine`, `source`, and
`hoursNote` fields. `approxYear` is displayed verbatim; it is never parsed into an
exact date. Set a separate integer `sortYear` to place an approximate era among
the dated year groups. Without it, the game remains in Earlier. A `hoursNote`
such as “hundreds of hours, probably” replaces numerical telemetry for that record
and excludes it from the playtime ranking. Do not turn memories into measured hours.
`unidentified` is a supported status; these entries participate in rediscovery
without guessed titles. Art is optional, and Currently playing has no portrait art.

The top-level `milestones` array contains hardware annotations: `id`, `date`
(display text or an exact ISO date), `sortYear`, `title`, `hardware`, and optional
`memory`. A game's `machine` references a milestone ID. Exact milestone dates
join the matching year; approximate labels remain visibly approximate. Steam/Lutris
imports preserve milestones and personal records without provider mappings.

Keep the earliest computer entry text-only unless a suitable real photograph is
available. Prefer the computer itself, with no recognizable people or identifying
surroundings. A childhood portrait is not automatically approved for public use.
Do not substitute stock or generated imagery that implies it depicts the actual
computer. Optional `photo`, `photoAlt`, and `photoCaption` support a small photograph
only after reviewing that specific image under the site privacy guidance.

## Shelf and detail cards

Games open as a cover shelf, with a separate playtime ranking. Clicking an entry
opens a shared detail dialog with its cover, metadata, rating, and personal notes.
Escape, the close button, or a backdrop tap dismisses it and restores focus.
Hash links reveal the appropriate view and open the matching entry. Without
JavaScript or dialog support, native disclosures still expose the same details.

`rating` accepts 0 to 5 in half-star steps; omit it for an unrated entry.
Only an explicit `artifact` adds another image. Cover art is never duplicated as
an artifact. Collection behavior lives in `static/js/collections.js`.

## Statistics

The overview is generated from unique game records in the personal archive and
backlog. Played includes completed, played, paused, dropped, and unidentified memories;
Completed is a subset of Played. Playing and Backlog are separate counts.
Recorded hours sum available measured totals, excluding unknown or remembered
playtimes. The year chart uses the archive's personal date groups, preserving
approximate eras. The rating histogram counts assigned ratings, including zero,
in half-star bins. Empty ratings remain empty. No chart library or external
statistics service is loaded.

The statistics use recorded personal years, not first-play dates or release years.
`franchise` optionally groups a game into a named series; franchise averages
include series with at least two rated entries. Favourite cover cards use the explicit `favorite` flag, independently of ratings
and shelf status. Tied latest completion dates are shown together. Revisit counts require explicit history
and are not inferred from playtime.

Game quick views prioritise the cover, current rating, status and personal dates.
`thoughts` holds a short reflection; existing `notes` are used when it is absent.
`memory` is a separate recollection, and `favourite_moment` is optional. Empty
sections are omitted. These fields are plain text and can contain line breaks.
`developer` is optional supporting information; do not guess missing metadata.

`journal_entry` can link to an existing local essay, for example
`/essays/a-game-memory`. It adds a “View journal entry” link only when supplied.
Use the actual essay slug. Screenshots or other saved images can use the existing
`artifact` and `artifact_alt` fields, subject to the image review rules in AGENTS.md.
A completion year never implies a first-play year; record `played` or `started`
separately only when known.

### Recording a replay

Keep one game ID, rating and cover. Append playthroughs in chronological order.
The most recent run supplies the current state unless manually overridden.
The Witcher 3 has two known completions, without a known split of its total hours.

```json
"playthroughs": [
  {"status": "completed", "finished": "2024"},
  {"status": "completed", "finished": "2026"}
]
```

Each run can include `started`, `finished`, `platform`, `edition`, `hours` and
`notes`. Omit unknown values. Legacy `date` and `kind` are notes only. Two
finishes in the same year remain separate entries. An undated completion stays
out of the calendar. Tier and Hours use one record per game.

Use `platform_hours` for cumulative totals by distinct platform. The tracked
platform is the game’s `platform`. For each platform we take the greater of
the launcher total, manual platform total and sum of its known run hours.
The combined total is at least the existing cached total including
`additional_hours`, or the sum of known run hours. Treat unnamed contributions
as overlapping until a platform is known. Avoid adding a second copy of the
same time under a different platform name. `year_hours` is a separate breakdown,
never inferred from finishes. Use `estimated` for known historical estimates.

See [records to review](GAME-REVIEW.md) for existing uncertain entries.

The seven hardware notes live in `milestones` in `content/games.json`. Their names
appear under the relevant year or remembered period, with specifications and
memories inside a collapsed disclosure. They appear only in the unfiltered year
view. A sort year orders approximate periods internally; the visible date remains
approximate. A machine note does not assign every game in that year to that
computer, and machine-only years do not affect gaming counts or the first recorded
playing year. These notes use text only, not reference photographs of other machines.

## Intentions

`content/games-manual.json` is a manually maintained layer. Sync reads it to match
planned games, but never writes it. Existing game IDs remain canonical; provider
IDs stay in internal tracking data. No provider response establishes legal ownership:
the imported collection records availability, and absent rows retain their last
record and playtime observation.

Games default to `finite`. Set `play_style` to `continuous` for a game without a finish line, `dropped`
to stop carrying a game in the backlog, or `completed_at` to record a personal
finish date (a year or month is fine). Existing ratings and notes remain in the
human-owned game records. Existing completed statuses continue to work.

```json
{
  "games": {
    "assetto-corsa": {"play_style": "continuous"},
    "a-story": {"completed_at": "2026-11"}
  },
  "planned": [{"id": "a-future-game", "title": "A future game"}]
}
```

The example IDs above are illustrative. Add real plans to `planned` with a stable
ID and title; no artwork or purchase is needed. `wanted: true` can also mark an
untracked, undated record with no source or playtime. When sync matches a plan by
provider mapping or title, it reuses its ID and its library record takes precedence
over the planned stub. For differing provider titles, put an existing Steam or
Lutris `tracking` mapping on the planned record to make the match explicit.

Recent activity within 14 days can put unfinished games in Playing now.
Completed games remain in history unless an actual replay is documented.
Imported games with positive time are part of Played, even if their source
file is games-backlog.json. Backlogged lists remaining unstarted library
entries. Want to play lists separate plans. Recent activity alone does not
supply a first play or completion date.

Use `excluded_titles` in `games-manual.json` for games that should never be
tracked. Sync matches these titles without case or surrounding whitespace,
removes any existing imported record and statistics, and skips future imports.

The optional `childhood` flag puts a game in the Childhood filter without changing
its rating or inventing a date. `archived_copy` records a personal archival copy,
separately from `ownership` and `format`. Use `unknown` when a copy is known but
its play status is not. Existing `started`, `played`, `finished`, `playthroughs`,
`notes`, `platform`, `favorite`, and tracked playtime fields remain optional.

Game records may contain an optional `archive` list. Each entry has a `kind`
(`note`, `screenshot`, `photo`, `build`, `choice`, `save`, `soundtrack`, or
`hardware`) and optional `title` and `text`. Screenshot and photo entries use
an `images/` file and descriptive `alt` text. Save entries may link to a local
`game-files/` file under `static/`. These files are published with the site, so
review their contents before adding them. Review each personal photograph and
follow the image privacy instructions in AGENTS.md before publishing it.
Soundtrack entries are text notes, not audio uploads. Empty entries are rejected.

To keep a game log, add an item to that game's `archive` list in
`content/games.json` or `content/games-backlog.json`. For example, the shape is
`{"kind":"log", "date":"2026-12-27", "title":"A title", "text":"Your own notes", "spoiler":true}`.
The date, title and spoiler flag are optional. Write about a boss, a build,
a choice, or whatever you want to remember. A spoiler entry stays closed until
opened. Add screenshots as separate `screenshot` archive items after reviewing
and preparing the image under the site privacy guidance. These examples are
instructions only and do not create public entries.
