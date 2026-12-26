# for later, when i forget

a small static journal by karthik.

the homepage selects recent essays, current games, photos and maps. the complete writing archive is at /essays/. journal source files are retained in source and are no longer rendered as a public timeline.

## the shape

- `content/journal/` retains earlier notes; the generator no longer renders them.
- `content/posts/` holds longer essays.
- `content/books.json` holds the reading log at `/books`.
- `content/games.json` holds the personal game archive at `/games`; optional `content/game-stats.json` holds provider observations (workflow in `content/GAMES.md`).
- `content/photos/` holds photograph records and captions.
- `content/images/` holds images used across the site.
- `templates/` holds the go html templates.
- `static/` holds the few permanent assets: one stylesheet, local fonts, the favicon, and small notebook illustrations.
- `public/` is generated output and is safe to rebuild.

The generator minifies published CSS and JavaScript with a pinned Go build
dependency; files under `static/` stay readable. Only fonts referenced by CSS are
published. Essay openings use the regular body font. `preferences.js` applies saved
settings before paint; `reading.js` is deferred. No Node build or browser runtime
dependency is required.


## writing

make a new small note:

```bash
make note
```

the smallest useful note looks like this:

```markdown
---
date: 2026-07-25
---

something i want to remember.
```

optional fields:

```yaml
title: kept this moment
time: 22:10
mood: content enough
tags: life, chennai
draft: false
```

longer pieces go in `content/posts/`. they appear in the essay archive at both `/` and `/essays/`.

the game archive and photographs have their own small formats documented in
`content/GAMES.md` and `content/photos/README.md`. The reading log lives in `content/books.json`; optional reading dates, page counts,
ratings, and statistics are documented in `content/BOOKS.md`.

## design

the site is a dark, compact notebook informed by [Gwern's typography and monochrome design](https://gwern.net/design). Source Serif 4 carries the writing and headings; IBM Plex Sans handles controls and marginal contents, and Plex Mono handles dates and archival metadata. Color-e-ink-inspired neutral surfaces, brick-red links, muted teal annotations and reading controls, small-cap headings, and thin rules keep the focus on the words and real book and game covers. Prose follows a 20px desktop / 18px mobile scale with responsive leading. Timeline photos stay small and open in a keyboard-accessible viewer. The reading panel offers Book, Compact, and Large print presets, a live type sample, size/spacing/measure controls, saved theme preferences, reset, and a quiet view that hides navigation and contents; essays with several sections gain a collapsible contents list and section links. The timeline groups entries by month, tracks the current month in its margin, and folds long notes with native disclosures. Photos sit as small muted previews; their viewer offers previous/next, keyboard navigation, and zoom without altering the originals. Essays have a slim reading-progress rule and alternating sunburst, asterism, and three-star section breaks. The essays index is a compact list with inline dates and stationary excerpt previews on hover or keyboard focus. About uses a centered 64ch text measure and an opening initial; prose uses first-line indents rather than blank lines between paragraphs, with widow/orphan controls for print. Existing author asides are Markdown footnotes, enhanced into margin notes on wide screens and inline disclosures on phones. Related-memory links are manually curated at the end of essays. Elements remain straight and stationary on hover. Fonts are local, with their licenses in `static/fonts/`.

The muted palette also draws on [Kobo’s colour-screen examples](https://help.kobo.com/hc/en-us/articles/18025082610071-About-the-colour-screen): neutral reading ink, softly coloured cover art, brick for links, and teal for annotation and selection states. Light and dark themes have separate contrast-checked inks; images are never inverted.

`static/css/site.css` is the single stylesheet, shared through `site-styles` in `templates/partials.html`. Timeline notes, essays, books, games, photos, and prose pages use the same design. Games opens with all-time totals, current games and favourites, followed by the diary, tier list and playtime views. Content keeps its original capitalization.

## responsive behavior

every page shares the same outer frame and horizontal small-cap masthead. Page titles are centered; desktop timeline months and essay contents occupy a sticky margin column. On smaller screens contents collapse above the text. Reading-heavy pages keep a narrower inner column inside it; collections and photo grids can use the full frame. On mobile every section uses the same gutter, dates narrow to the margin, navigation remains a single row, and catalogue shelves settle into three columns (two on the narrowest screens). Expanded collection entries span the shelf at every size. Keyboard focus and reduced-motion preferences are supported.

`make check` validates generated pages, local fonts, navigation, assets, rss, and removal of obsolete CSS and legacy routes.

## commands

```bash
make build      # generate public/
make check      # tests, build, and generated-site validation
make test       # go tests for timeline parsing and ordering
make games-sync # reconcile Steam + Lutris; completed records stay manual
make games-import # alias for games-sync
make note       # create a source-only note (not published on the site)
make preview    # local dev server on port 5174
make serve      # same as preview
make clean      # remove public/
make optimize   # optimize content/images to webp
make deploy     # build and deploy to github pages
```

manual equivalents:

```bash
go run generate.go
go run serve.go
```

## deploy checklist

```bash
make check
make deploy
```

the deploy target builds the static site and publishes `public/`.

### Threads

Edit `content/threads.json` to link entries by hand. Each group has a short
`title` and an ordered list of at least two distinct `entries`. Use
`essays/<slug>`, `photos/<slug>`, `books/<id>` or `games/<id>`.
Each entry links to the others in the group. Titles and links come from the
published notebook. Remove a group to remove all its links. Quiet view hides
these connections.
