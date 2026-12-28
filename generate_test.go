package main

import (
	"bytes"
	"for-later-when-i-forget/internal/gamestats"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProcessJournalFileNeedsNoTitle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "2026-07-25.md")
	source := `---
title: Evening light
date: 2026-07-25
time: 18:30
mood: hopeful
tags: chennai, small-win
---

Noticed the evening light staying a little longer.`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	entry, err := processJournalFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if entry.DateISO != "2026-07-25" || entry.TimeLabel != "6:30 pm" {
		t.Fatalf("unexpected date labels: %s, %s", entry.DateISO, entry.TimeLabel)
	}
	if entry.Weekday != "saturday" || entry.WeekdayShort != "sat" {
		t.Fatalf("unexpected weekday labels: %s, %s", entry.Weekday, entry.WeekdayShort)
	}
	if entry.Mood != "hopeful" || len(entry.Tags) != 2 {
		t.Fatalf("optional metadata was not preserved: %#v", entry)
	}
	if entry.Title != "Evening light" {
		t.Fatalf("entry title was not preserved: %q", entry.Title)
	}
	if !strings.Contains(string(entry.Content), "evening light") {
		t.Fatalf("markdown body was not rendered: %s", entry.Content)
	}
}

func TestJournalMonthDateDoesNotInventDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old-stories.md")
	if err := os.WriteFile(path, []byte("---\ntitle: Old stories\ndate: 2026-07\n---\n\nA memory."), 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := processJournalFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if entry.DateISO != "2026-07" || entry.Day != "" || entry.Month != "Jul" {
		t.Fatalf("month-only date acquired an invented day: %#v", entry)
	}
}

func TestBuildTimelineContainsOnlyJournalNotes(t *testing.T) {
	noteDate := time.Date(2026, 7, 25, 18, 30, 0, 0, time.UTC)
	entries := []JournalEntry{{
		Title: "A small thing", Date: noteDate, DateISO: "2026-07-25", Day: "25", Month: "Jul", Year: 2026,
	}}

	years, entriesCount, daysCount, firstYear := buildTimeline(entries)
	if len(years) != 1 || len(years[0].Items) != 1 {
		t.Fatalf("unexpected timeline grouping: %#v", years)
	}
	if years[0].Items[0].Kind != "note" || years[0].Items[0].Title != "A small thing" {
		t.Fatalf("timeline note was not preserved: %#v", years[0].Items)
	}
	if entriesCount != 1 || daysCount != 1 || firstYear != 2026 {
		t.Fatalf("unexpected timeline stats: %d %d %d", entriesCount, daysCount, firstYear)
	}
}

func TestProcessAndGroupPhotos(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "desk.md")
	first := `---
title: My desk before leaving
date: 2026-07-24
image: /images/photos/desk.webp
image_alt: A desk with a notebook and keys
caption: Everything where I left it.
---`
	if err := os.WriteFile(firstPath, []byte(first), 0600); err != nil {
		t.Fatal(err)
	}
	secondPath := filepath.Join(dir, "rain.md")
	second := `---
title: Evening rain
date: 2026-06-19
image: /images/photos/rain.webp
image_alt: Rain falling outside a window
---`
	if err := os.WriteFile(secondPath, []byte(second), 0600); err != nil {
		t.Fatal(err)
	}

	firstPhoto, err := processPhotoFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	secondPhoto, err := processPhotoFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	if firstPhoto.Slug != "my-desk-before-leaving" || firstPhoto.Caption == "" {
		t.Fatalf("photo fields were not preserved: %#v", firstPhoto)
	}

	groups := groupPhotos([]PhotoEntry{firstPhoto, secondPhoto})
	if len(groups) != 1 || len(groups[0].Months) != 2 {
		t.Fatalf("unexpected photo grouping: %#v", groups)
	}
	if groups[0].Months[0].Name != "July" || groups[0].Months[1].Name != "June" {
		t.Fatalf("photo months are not chronological: %#v", groups[0].Months)
	}
}

func TestPhotoYearOnlyDoesNotInventMonthOrDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "year-only.md")
	source := "---\ntitle: The clock tower\ndate: 2023\nimage: /images/photos/2023/clock.webp\nimage_alt: A clock tower\n---"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	photo, err := processPhotoFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if photo.Year != 2023 || photo.DateISO != "2023" || photo.DateLabel != "2023" || photo.Day != "" || photo.MonthNumber != 0 || photo.MonthLong != "" {
		t.Fatalf("year-only photo gained invented precision: %#v", photo)
	}
	groups := groupPhotos([]PhotoEntry{photo})
	if len(groups) != 1 || len(groups[0].Months) != 1 || groups[0].Months[0].Name != "" {
		t.Fatalf("year-only photo gained a month heading: %#v", groups)
	}
}

func TestProcessPhotoFileRequiresAltText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-alt.md")
	source := `---
title: Missing alt
date: 2026-07-24
image: /images/photos/missing.webp
---`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := processPhotoFile(path); err == nil {
		t.Fatal("expected a photo without alt text to be rejected")
	}
}

func TestProcessPhotoFileRejectsUnsafeSlug(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unsafe-slug.md")
	source := `---
title: Unsafe slug
date: 2026-07-24
slug: ../outside
image: /images/photos/unsafe.webp
image_alt: A test photograph
---`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := processPhotoFile(path); err == nil {
		t.Fatal("expected an unsafe photo slug to be rejected")
	}
}

func TestNewContentTemplatesRenderPopulatedEntries(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}

	photoData := PhotoPageData{
		PageType: "photos",
		BasePath: "/",
		Photo: PhotoEntry{
			Title:     "Evening rain",
			DateISO:   "2026-07-24",
			DateLabel: "24 Jul 2026",
			Image:     "/images/photos/rain.webp",
			ImageAlt:  "Rain outside a window",
			Caption:   "The rain stayed for an hour.",
		},
	}
	var photoOutput bytes.Buffer
	if err := templates.ExecuteTemplate(&photoOutput, "photo.html", photoData); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(photoOutput.String(), "Rain outside a window") || !strings.Contains(photoOutput.String(), "The rain stayed for an hour.") {
		t.Fatalf("photo detail template did not render its image and caption: %s", photoOutput.String())
	}
}

func TestGamesArchive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "games.json")
	source := `{"games":[
 {"id":"old","title":"Childhood game"},
 {"id":"year","title":"Year only","status":"paused","played":"2026"},
 {"id":"now","title":"Now <game>","status":"playing","started":"2026-09","label":"strange and lovely","resume_note":"Return to the red room.","artifact":"images/memory.webp","artifact_alt":"A red room","cover":"images/cover.webp"},
 {"id":"done","title":"Done","status":"completed","finished":"2026-08-08","rating":0,"favorite":true,"portrait":"images/portrait.jpg"}]}`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	stats := `{"now":{"provider":"steam","hours":0},"done":{"provider":"snapshot","hours":12.4},"not-curated":{"hours":999}}`
	if err := os.WriteFile(filepath.Join(dir, "game-stats.json"), []byte(stats), 0600); err != nil {
		t.Fatal(err)
	}
	originalBase := basePath
	basePath = "/test/"
	t.Cleanup(func() { basePath = originalBase })
	data, err := loadGames(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Playing) != 1 || len(data.Undated) != 1 || len(data.Years) != 1 || len(data.Years[0].Games) != 2 {
		t.Fatalf("incorrect lifecycle grouping: %#v", data)
	}
	if data.Years[0].Games[0].ID != "done" || data.Years[0].Games[1].DateLabel != "2026" {
		t.Fatal("chronology or date precision lost")
	}
	if data.Undated[0].Hours != nil || data.Undated[0].HoursLabel != "" || data.Playing[0].HoursLabel != "0h 0m" {
		t.Fatal("unknown vs zero lost")
	}
	if data.Years[0].Summary != "2 games" {
		t.Fatal(data.Years[0].Summary)
	}
	if data.Years[0].Games[0].ArtifactURL != "" {
		t.Fatal("cover must not become a second artifact image")
	}
	if data.Playing[0].ArtifactURL != "/test/images/memory.webp" {
		t.Fatal("explicit saved artifact was lost")
	}
	if len(data.Playtime) != 1 || data.Playtime[0].ID != "done" {
		t.Fatalf("playtime view includes zero-hour games: %#v", data.Playtime)
	}
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{"playing now", "Earlier", "most played", `id="game-arrange"`, `value="rating"`, `data-game-panel="years"`, "game-chronology-grid", "game-card", "game-personal-label", "strange and lovely", "Where I left off", "Return to the red room.", `src="/test/images/memory.webp"`, `alt="A red room"`, "Now &lt;game&gt;", "Playtime", "12h 24m", "All-time favourite"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"unknown", "N/A", "snapshot", "lifetime", "Steam", "999"} {
		if strings.Contains(html, bad) {
			t.Errorf("unwanted public text %q", bad)
		}
	}
	if strings.Count(html, `id="now-now"`) != 1 {
		t.Fatal("current game duplicated")
	}
	playingIndex := strings.Index(html, `id="playing-heading"`)
	statsIndex := strings.Index(html, `id="game-stats-heading"`)
	panelIndex := strings.Index(html, `data-game-panel="years"`)
	if statsIndex < 0 || statsIndex >= playingIndex || playingIndex >= panelIndex {
		t.Fatal("playing now must be a standalone section between stats and collection panels")
	}
	// Changing only personal status moves a game from now into history.
	source = strings.Replace(source, `"status":"playing"`, `"status":"completed"`, 1)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	data, err = loadGames(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Playing) != 0 || len(data.Years[0].Games) != 3 {
		t.Fatal("completion did not move game into history")
	}
}

func TestGamesPlaytimeIncludesBacklog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "games.json"), []byte(`{"games":[{"id":"archive","title":"Archive game"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "games-backlog.json"), []byte(`[{"id":"queued","title":"Queued game"},{"id":"unplayed","title":"Unplayed game"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "game-stats.json"), []byte(`{"archive":{"hours":2},"queued":{"hours":4.5},"unplayed":{"hours":0}}`), 0600); err != nil {
		t.Fatal(err)
	}

	data, err := loadGames(filepath.Join(dir, "games.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Playtime) != 2 || data.Playtime[0].ID != "queued" || data.Playtime[1].ID != "archive" {
		t.Fatalf("backlog playtime missing or incorrectly sorted: %#v", data.Playtime)
	}
}

func TestGamesOptionalStats(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "games.json")
	if err := os.WriteFile(path, []byte(`{"games":[{"id":"memory","title":"A memory"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", `{"broken":`, `{"memory":{"hours":-4}}`} {
		if raw != "" {
			if err := os.WriteFile(filepath.Join(dir, "game-stats.json"), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
		}
		data, err := loadGames(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(data.Undated) != 1 || data.Undated[0].Hours != nil || data.Undated[0].Status != "played" {
			t.Fatal("missing stats damaged personal record")
		}
	}
}

func TestGamesRejectInvalidRecords(t *testing.T) {
	for _, source := range []string{
		`[{"title":"A","status":"backlog"}]`,
		`[{"title":"A","rating":6}]`,
		`[{"title":"A","hours":4}]`,
		`[{"title":"A","started":"2026-09","finished":"2026-08"}]`,
		`[{"title":"A","finshed":"2026"}]`,
		`[{"title":"A","started":"2026-02-30"}]`,
		`[{"id":"same","title":"A"},{"id":"same","title":"B"}]`,
		`[{"title":"A","portrait":"https://example.com/a.jpg"}]`,
	} {
		path := filepath.Join(t.TempDir(), "games.json")
		if err := os.WriteFile(path, []byte(`{"games":`+source+`}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadGames(path); err == nil {
			t.Errorf("accepted invalid record %s", source)
		}
	}
}

func TestGamesStarterFacts(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Playing) < 2 {
		t.Fatal("expected the manually recorded current games")
	}
	records := map[string]Game{}
	for _, g := range data.Playing {
		records[g.ID] = g
	}
	for _, g := range data.Undated {
		records[g.ID] = g
	}
	for _, year := range data.Years {
		for _, g := range year.Games {
			if g.Status == "playing" {
				t.Fatal("active game in history")
			}
			records[g.ID] = g
		}
	}
	if len(records) < 31 {
		t.Fatalf("personal history was lost; got %d records", len(records))
	}
	for _, g := range data.Backlog {
		records[g.ID] = g
	}
	witcher := records["the-witcher-3"]
	if witcher.Finished != "2026" || witcher.Status != "completed" {
		t.Fatal("Witcher personal record changed")
	}
	if records["red-dead-redemption-2"].Finished != "2024" {
		t.Fatal("Red Dead Redemption 2 year changed")
	}
	if records["icy-tower"].Played != "2006" || records["icy-tower"].ApproxYear != "" || records["firewatch"].Finished != "2020" {
		t.Fatal("expanded game history changed")
	}
	if len(data.Backlog) == 0 {
		t.Fatal("provider-derived backlog is empty")
	}
	for _, g := range data.Backlog {
		records[g.ID] = g
	}
	for _, g := range records {
		if g.Status == "playing" && g.ArtifactURL != "" {
			t.Fatalf("%s currently playing has cover art", g.Title)
		}
		if g.Portrait != "" && g.PortraitURL == "" {
			t.Fatalf("%s portrait was not prepared for rendering", g.Title)
		}
		if g.Artifact == "" && g.ArtifactURL != "" {
			t.Fatalf("%s cover was duplicated as an artifact", g.Title)
		}
		for _, art := range []string{g.Cover, g.Portrait, g.Artifact} {
			if art != "" {
				if _, err := os.Stat(filepath.Join(contentDir, art)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestBooksStarterFacts(t *testing.T) {
	data, err := loadBooks("content/books.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Read) != 3 || data.Read[0].Title != "The Last Wish" {
		t.Fatalf("unexpected read books: %#v", data.Read)
	}
	if len(data.Reading) != 4 || data.Reading[0].Title != "The Left Hand of Darkness" {
		t.Fatalf("unexpected current books: %#v", data.Reading)
	}
	if data.Reading[0].Author != "Ursula K. Le Guin" || data.Reading[0].CoverURL != "/images/books/the-left-hand-of-darkness.webp" {
		t.Fatalf("book presentation metadata was not prepared: %#v", data.Reading[0])
	}
	if len(data.Planned) != 16 || data.Planned[0].Title != "Hyperion" {
		t.Fatalf("unexpected planned books: %#v", data.Planned)
	}
}

func TestGamesRememberedEras(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "games.json")
	source := `{"games":[{"id":"borrowed","title":"Borrowed game","approxYear":"early 2000s","sortYear":2001,"machine":"family","source":"friend's CD","hoursNote":"hundreds of hours, probably","memory":"Driving around."},{"id":"unknown","title":"Forgotten shooter","status":"unidentified","approxYear":"childhood"}],"milestones":[{"id":"family","title":"Family PC","date":"~2000","sortYear":2000,"hardware":"CRT; specs unknown","photo":"images/family.webp","photoAlt":"Childhood computer"}]}`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "game-stats.json"), []byte(`{"borrowed":{"provider":"snapshot","hours":150}}`), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := loadGames(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Years) != 2 || data.Years[0].Year != "early 2000s" || data.Years[1].Year != "~2000" || len(data.Undated) != 1 {
		t.Fatalf("uncertain chronology lost: %#v", data)
	}
	g := data.Years[0].Games[0]
	if g.Date != "" || g.Hours != nil || len(data.Playtime) != 0 || g.MachineLabel != "Family PC" {
		t.Fatalf("memory acquired false precision: %#v", g)
	}
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hundreds of hours, probably", "Driving around.", "unidentified", "early 2000s"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(out.String(), "150h") {
		t.Fatal("fabricated childhood telemetry rendered")
	}
}

func TestCollectionPresentations(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	books, err := loadBooks("content/books.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := templates.ExecuteTemplate(&out, "books.html", books); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`class="games-page books-page collection-page collection-page--books"`, "collection-shelf", "shelf-entry", `alt="Cover of The Left Hand of Darkness"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("books missing %q", want)
		}
	}
	out.Reset()
	games, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := templates.ExecuteTemplate(&out, "games.html", games); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{`data-game-scope="history" aria-pressed="true"`, `id="game-arrange"`, `data-game-panel="years">`, `data-game-panel="playtime" hidden`, `class="games-page collection-page collection-page--games"`, `class="collection-shelf game-chronology-grid"`, `id="game-road-rash"`, "year by year"} {
		if !strings.Contains(html, want) {
			t.Errorf("games missing %q", want)
		}
	}
	if strings.Contains(html, `data-game-view="shelf"`) || strings.Contains(html, `data-random-game`) {
		t.Error("removed game controls still rendered")
	}
	out.Reset()
	fixture := PhotosPageData{PageType: "photos", BasePath: "/preview/", Years: groupPhotos([]PhotoEntry{{Title: "A quiet object", Slug: "quiet-object", Year: 2026, MonthNumber: 10, MonthLong: "October", Day: "04", DateISO: "2026-10-04", Image: "/preview/images/test.webp", ImageAlt: "An object on a plain surface"}})}
	if err := templates.ExecuteTemplate(&out, "photos.html", fixture); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`class="photo-contact-sheet"`, `href="/preview/photos/quiet-object"`, `alt="An object on a plain surface"`, `src="/preview/images/test.webp"`, `id="photo-year-2026"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("photos missing %q", want)
		}
	}
}

func TestHalfStarRatings(t *testing.T) {
	for _, value := range []float64{0, 0.5, 2.5, 4.5, 5} {
		if !validRating(&value) {
			t.Errorf("rejected valid rating %v", value)
		}
	}
	for _, value := range []float64{-0.5, 2.3, 5.5} {
		if validRating(&value) {
			t.Errorf("accepted invalid rating %v", value)
		}
	}
	value := 2.5
	stars := ratingStars(&value)
	want := []string{"full", "full", "half", "empty", "empty"}
	for i := range want {
		if stars[i] != want[i] {
			t.Errorf("star %d = %s; want %s", i, stars[i], want[i])
		}
	}
	if !validRating(nil) {
		t.Fatal("unrated entries should be valid")
	}
}

func TestOriginalReleaseAndPersonalHistoryStaySeparate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "games.json")
	source := `{"games":[
 {"id":"older-game","title":"Older game","status":"completed","finished":"2026","original_release":"2001-12-22","original_release_source":"https://example.com/release"},
 {"id":"newer-game","title":"Newer game","status":"completed","finished":"2024","original_release":"2020"},
 {"id":"remembered","title":"Remembered","status":"completed","approxYear":"early 2000s","sortYear":2001,"original_release":"1994"}]}`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := loadGames(path)
	if err != nil {
		t.Fatal(err)
	}
	if data.Years[0].Year != "2026" || data.Years[0].Games[0].ID != "older-game" {
		t.Fatal("release dates changed the personal archive order")
	}
	game := data.Years[0].Games[0]
	if game.OriginalReleaseLabel() != "2001" || game.PersonalDateLabel() != "2026" || game.PersonalDateHeading() != "Completed" {
		t.Fatalf("date semantics lost: %#v", game)
	}
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`aria-label="Released 2001"`, `datetime="2001-12-22"`, `<strong>Completed</strong>`, `Completed (approx.) · early 2000s`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing distinct date display %q", want)
		}
	}
	// Backlogged records receive the same catalogue metadata without invented play dates.
	backlog := `[{"id":"waiting","title":"Waiting","original_release":"2010-05"}]`
	if err := os.WriteFile(filepath.Join(dir, "games-backlog.json"), []byte(backlog), 0600); err != nil {
		t.Fatal(err)
	}
	data, err = loadGames(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Backlog) != 1 || data.Backlog[0].OriginalReleaseLabel() != "2010" || data.Backlog[0].PersonalDateLabel() != "Not dated" {
		t.Fatal("backlog dates lost or invented")
	}
}

func TestOriginalReleaseValidation(t *testing.T) {
	for _, date := range []string{"", "1994", "2002-09", "2020-07-17"} {
		if err := validateGameRelease(Game{OriginalRelease: date}); err != nil {
			t.Errorf("valid precision %q: %v", date, err)
		}
	}
	for _, game := range []Game{
		{OriginalRelease: "2020-02-30"},
		{OriginalRelease: "circa 2000"},
		{OriginalRelease: "2020", OriginalReleaseSource: "javascript:alert(1)"},
		{OriginalRelease: "2020", OriginalReleaseSource: "https:///missing-host"},
		{OriginalReleaseSource: "https://example.com/release"},
	} {
		if err := validateGameRelease(game); err == nil {
			t.Errorf("accepted invalid release: %#v", game)
		}
	}
}

func TestGameStatsCountUniqueRecordsAndHalfStars(t *testing.T) {
	hours, rating, zero := 12.5, 4.5, 0.0
	done := Game{ID: "done", Status: "completed", Hours: &hours, Rating: &rating, OriginalRelease: "1990"}
	playing := Game{ID: "now", Status: "playing", Rating: &zero}
	data := GamesPageData{
		Playing:  []Game{playing},
		Years:    []GameYear{{Year: "2026", Games: []Game{done}}, {Year: "2007", Games: []Game{{ID: "old", Status: "played", HoursNote: "many hours"}}}},
		Backlog:  []Game{{ID: "queued", Status: "backlog"}},
		Playtime: []Game{done},
	}
	stats := summarizeGames(data)
	if stats.Played != 2 || stats.Completed != 1 || stats.Playing != 1 || stats.Backlog != 1 || stats.Rated != 2 || stats.HoursLabel != "12h 30m" {
		t.Fatalf("incorrect statistics: %#v", stats)
	}
	if stats.Ratings[9].Count != 1 || stats.Ratings[0].Count != 1 || stats.Ratings[10].Count != 0 {
		t.Fatal("half stars or zero rating lost")
	}
	if stats.Years[0].Label != "2007" || stats.Years[1].Label != "2026" {
		t.Fatal("chart used release dates or lost personal years")
	}
	empty := summarizeGames(GamesPageData{})
	if empty.Rated != 0 || empty.HoursLabel != "0h 0m" {
		t.Fatal("empty archive invented statistics")
	}
	for _, bar := range empty.Ratings {
		if bar.Count != 0 || bar.Percent != 0 {
			t.Fatal("empty rating histogram invented bars")
		}
	}
}

func TestGameArchiveRoadRashUpdate(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, year := range data.Years {
		for _, g := range year.Games {
			if g.ID == "brainsbreaker" {
				t.Fatal("removed game remains in archive")
			}
			if g.ID == "road-rash" {
				found = true
				if year.Year != "2007" || g.Played != "2007" || g.PortraitURL == "" {
					t.Fatal("Road Rash year or cover missing")
				}
			}
		}
	}
	if !found {
		t.Fatal("Road Rash missing from dated archive")
	}
}

func TestBookStatsUseOnlyRecordedReadingData(t *testing.T) {
	four, half, zero, pages := 4.0, 4.5, 0.0, 250
	data := BooksPageData{
		Read:    []Book{{ID: "first", Author: "An author", Status: "read", Rating: &four, Finished: "2024", Pages: &pages}, {ID: "second", Author: "An author", Status: "read", Rating: &half, Finished: "2026-02"}, {ID: "undated", Author: "Another author", Status: "read"}},
		Reading: []Book{{ID: "current", Author: "Third author", Status: "reading"}},
		Planned: []Book{{ID: "waiting", Author: "An author", Status: "planned", Rating: &zero, Pages: &pages, Finished: "2027"}},
	}
	stats := summarizeBooks(data)
	if stats.Read != 3 || stats.Reading != 1 || stats.Planned != 1 || stats.Authors != 3 || stats.Rated != 3 || stats.AverageLabel != "2.83" {
		t.Fatalf("incorrect book summary: %#v", stats)
	}
	if stats.PagesRead != 250 || stats.BooksWithPages != 1 {
		t.Fatal("unfinished books or unknown pages counted as read")
	}
	if len(stats.Years) != 2 || stats.Years[0].Label != "2024" || stats.Years[1].Label != "2026" {
		t.Fatal("undated or unfinished books gained a reading year")
	}
	if stats.Ratings[9].Count != 1 || stats.Ratings[0].Count != 1 {
		t.Fatal("half-star or zero rating missing")
	}
	if stats.AuthorCounts[0].Label != "An author" || stats.AuthorCounts[0].Count != 3 {
		t.Fatal("author chart doesn't reflect all shelves")
	}
	empty := summarizeBooks(BooksPageData{})
	if empty.AverageLabel != "—" || empty.Rated != 0 || len(empty.Years) != 0 || empty.BooksWithPages != 0 {
		t.Fatal("empty reading data invented statistics")
	}
}

func TestBooksRejectInvalidOptionalReadingData(t *testing.T) {
	for _, fields := range []string{`"pages":0`, `"pages":-5`, `"finished":"2026-02-30"`, `"started":"2026-05","finished":"2026-04"`, `"rating":3.7`} {
		path := filepath.Join(t.TempDir(), "books.json")
		if err := os.WriteFile(path, []byte(`{"books":[{"id":"test","title":"Test","author":"An author","status":"read",`+fields+`}]}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadBooks(path); err == nil {
			t.Errorf("accepted invalid book fields: %s", fields)
		}
	}
}

func TestBooksOverviewPreservesUndatedHistory(t *testing.T) {
	data, err := loadBooks("content/books.json")
	if err != nil {
		t.Fatal(err)
	}
	if data.Stats.Read != 3 || data.Stats.Reading != 4 || data.Stats.Planned != 16 || data.Stats.Rated != 0 || len(data.Stats.Years) != 0 {
		t.Fatalf("incorrect recorded book statistics: %#v", data.Stats)
	}
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "books.html", data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"My books", "Authors", "Ratings", "No ratings yet.", "Find on Goodreads", `aria-label="Reading shelves"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing book overview feature: %s", want)
		}
	}
	for _, bad := range []string{"Read by year", "Pages recorded", "on the nightstand", "the reading pile"} {
		if strings.Contains(out.String(), bad) {
			t.Errorf("unrecorded or decorative book text: %s", bad)
		}
	}
}

func TestPersonalGameHighlightsUseRatingsAndRecordedHistory(t *testing.T) {
	four, five, hours := 4.0, 5.0, 24.0
	first := Game{ID: "first", Title: "First", Status: "completed", Franchise: "A series", Rating: &four, Hours: &hours, Finished: "2019", Date: "2019", OriginalRelease: "1990"}
	second := Game{ID: "second", Title: "Second", Status: "completed", Franchise: "A series", Rating: &five, Finished: "2024", Date: "2024"}
	tie := Game{ID: "tie", Title: "Tie", Status: "completed", Rating: &five, Finished: "2024", Date: "2024"}
	stats := summarizeGames(GamesPageData{Years: []GameYear{{Year: "2024", Games: []Game{second, tie}}, {Year: "2019", Games: []Game{first, first}}}, Playtime: []Game{first}})
	if stats.AverageLabel != "4.67" || stats.Rated != 3 || len(stats.HighestRated) != 2 || len(stats.MostPlayed) != 1 || stats.MostPlayed[0].ID != "first" || len(stats.Recent) != 2 {
		t.Fatalf("incorrect personal highlights: %#v", stats)
	}
	if len(stats.Franchises) != 1 || stats.Franchises[0].Average != "4.50" || stats.Franchises[0].Count != 2 {
		t.Fatalf("series averages must use unique rated games: %#v", stats.Franchises)
	}
	empty := summarizeGames(GamesPageData{})
	if empty.AverageLabel != "" || len(empty.HighestRated) != 0 || len(empty.Recent) != 0 || len(empty.Franchises) != 0 {
		t.Fatal("empty history invented highlights")
	}
}

func TestGamePersonalEntryIsOptionalAndEscaped(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	game := Game{ID: "personal", Title: "Personal", Thoughts: "A <quiet> adventure.", Memory: "A borrowed CD.", FavoriteMoment: "The last scene.", JournalEntry: "/essays/a-game-memory", Started: "2020", Finished: "2021", OriginalRelease: "2016"}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "game-entry-details", game); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"My thoughts", "A &lt;quiet&gt; adventure.", "A memory", "A borrowed CD.", "Favourite moment", "The last scene.", "Released"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing personal entry field %q", want)
		}
	}
	out.Reset()
	if err := templates.ExecuteTemplate(&out, "game-entry-details", Game{ID: "minimal", Title: "Minimal"}); err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"My thoughts", "A memory", "Favourite moment", "Read review", "First played"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("invented empty section %q", unwanted)
		}
	}
	for _, path := range []string{"https://example.com", "javascript:alert(1)", "/essays/../private", "//example.com"} {
		if validateGameRelease(Game{JournalEntry: path}) == nil {
			t.Errorf("accepted invalid journal link %q", path)
		}
	}
}

func TestGameGenresCountUniquePlayedRecords(t *testing.T) {
	a := Game{ID: "a", Status: "completed", Genre: "FPS"}
	b := Game{ID: "b", Status: "playing", Genre: "RPG"}
	data := GamesPageData{Playing: []Game{b}, Years: []GameYear{{Games: []Game{a, a}}}, Undated: []Game{{ID: "c", Status: "played"}}, Backlog: []Game{{ID: "d", Status: "backlog", Genre: "Racing"}}}
	stats := summarizeGames(data)
	counts := map[string]int{}
	for _, bar := range stats.Genres {
		counts[bar.Label] = bar.Count
	}
	if len(counts) != 3 || counts["FPS"] != 1 || counts["RPG"] != 1 || counts["Unknown"] != 1 || counts["Racing"] != 0 {
		t.Fatalf("genres double-counted or included backlog: %#v", counts)
	}
}

func TestGenreCountsIncludeUnclassifiedGames(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	games := append(append([]Game{}, data.Playing...), data.Undated...)
	for _, year := range data.Years {
		games = append(games, year.Games...)
	}
	games = append(games, data.Dropped...)
	games = append(games, data.OpenEnded...)
	unique := map[string]bool{}
	for _, game := range games {
		unique[game.ID] = true
	}
	played := len(unique)
	total := 0
	for _, bar := range data.Stats.Genres {
		total += bar.Count
	}
	if total != played {
		t.Fatalf("genre total %d differs from played/current history %d", total, played)
	}
}

func TestGamesPageProvidesStatsAndBrowseControls(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	data := GamesPageData{Stats: GameStats{
		Rated: 1, AverageLabel: "4.50",
	}}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, removed := range []string{`id="game-status"`, `data-game-scope="playing"`, `data-game-scope="completed"`, `data-game-scope="regulars"`, `data-game-scope="open-ended"`, `data-game-scope="wanted"`, `data-game-scope="dropped"`, `data-layout="index"`, `class="shelf-pick"`, `id="series-heading"`} {
		if strings.Contains(html, removed) {
			t.Errorf("removed control still rendered: %s", removed)
		}
	}
	for _, want := range []string{`data-game-scope="history"`, `data-game-scope="backlog"`, `value="years"`, `value="rating"`, `value="hours"`, `id="game-collection-heading"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing tracking context or control %q", want)
		}
	}
	if strings.Index(html, `id="game-stats-heading"`) >= strings.Index(html, `id="game-collection-heading"`) {
		t.Fatal("summary must precede collection browsing")
	}
}

func TestGameBrowserKeepsZeroAndUnknownMetadataDistinct(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	zero := 0.0
	games := []Game{{ID: "zero", Title: "Zero", Status: "played", Genre: "RPG", Rating: &zero, Hours: &zero}, {ID: "unknown", Title: "Unknown", Status: "backlog"}}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "game-cards", games); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-game-rating="0"`, `data-game-hours="0"`, `data-game-rating=""`, `data-game-hours=""`, `data-game-genre="RPG"`, `class="game-arranged-value" hidden`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing arrangement metadata %q", want)
		}
	}
}

func TestRatingBoardHasOneTokenPerGame(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var counts [11]int
	counts[4], counts[7] = 2, 11
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "collection-tier-chart", GameStats{Rated: 13, Tiers: gameTierHistogram(counts[:])}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), `class="rating-token"`); got != 13 {
		t.Fatalf("got %d tokens for 13 games", got)
	}
	if !strings.Contains(out.String(), `C — Had a good time: 11 games`) {
		t.Fatal("rating board lost accessible count")
	}
}

func TestGameDetailsPrioritizePersonalNotes(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	game := Game{Title: "A game", Status: "playing", Thoughts: "My own thoughts", ResumeNote: "Continue here", Developer: "A studio"}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "game-entry-details", game); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	thoughts := strings.Index(html, "My own thoughts")
	resume := strings.Index(html, "Continue here")
	if thoughts < 0 || resume < 0 || strings.Contains(html, `class="game-catalogue-line"`) {
		t.Fatal("personal notes missing or catalogue content present")
	}
}

func TestGameHeartRatingPreservesHalfZeroAndUnknown(t *testing.T) {
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		score             float64
		full, half, empty int
	}{{4.5, 4, 1, 0}, {0, 0, 0, 5}, {5, 5, 0, 0}} {
		var out bytes.Buffer
		if err := templates.ExecuteTemplate(&out, "game-heart-rating", Game{Rating: &tc.score}); err != nil {
			t.Fatal(err)
		}
		html := out.String()
		if strings.Count(html, "rating-heart--full") != tc.full || strings.Count(html, "rating-heart--half") != tc.half || strings.Count(html, "rating-heart--empty") != tc.empty {
			t.Fatalf("incorrect hearts for %v", tc.score)
		}
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "game-heart-rating", Game{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Not rated yet") || strings.Contains(out.String(), "rating-heart--") {
		t.Fatal("unknown rating must not become zero hearts")
	}
}

func TestGameTierClassification(t *testing.T) {
	for _, tc := range []struct {
		score        float64
		grade, label string
	}{{5, "S", "The GOAT"}, {4.5, "A", "Lives rent-free"}, {4, "B", "Certified banger"}, {3.5, "C", "Had a good time"}, {3, "C", "Had a good time"}, {2.5, "D", "It sure was a game"}, {2, "D", "It sure was a game"}, {1.5, "F", "Uninstall immediately"}, {0, "F", "Uninstall immediately"}} {
		got := gameTier(&tc.score)
		if got.Grade != tc.grade || got.Label != tc.label {
			t.Fatalf("%v: got %#v", tc.score, got)
		}
	}
	if gameTier(nil).Grade != "" {
		t.Fatal("unrated must not become F")
	}
}

func TestBooksUseSharedTiersAndKeepReadingSeparate(t *testing.T) {
	score := 4.5
	if tier := (Book{Rating: &score}).Tier(); tier.Grade != "A" || tier.Label != "Lives rent-free" {
		t.Fatalf("book tier differs from game tier: %#v", tier)
	}
	if tier := (Book{}).Tier(); tier.Grade != "" {
		t.Fatal("unrated book invented a tier")
	}
	data := BooksPageData{PageType: "books", Reading: []Book{{ID: "current", Title: "Current", Author: "An author", Status: "reading"}}, Read: []Book{{ID: "finished", Title: "Finished", Author: "Another author", Status: "read", Rating: &score}}}
	data.Stats = summarizeBooks(data)
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "books.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{`id="game-search"`, `data-game-filter-rating="A"`, `A — Lives rent-free: 1 book`, `1 book`, `data-game-tier="A"`, `aria-label="Reading shelves"`, `id="book-current"`, `class="game-hover-preview"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing shared book collection feature %q", want)
		}
	}
	if strings.Index(html, `id="book-current"`) >= strings.Index(html, `data-game-panel="years"`) {
		t.Fatal("reading now must stay outside rearranged panels")
	}
	if strings.Count(html, `id="book-current"`) != 1 || strings.Count(html, `id="book-finished"`) != 1 {
		t.Fatal("book cards duplicated")
	}
	if strings.Contains(html, "out of 5 stars") || strings.Contains(html, "rating-star--") {
		t.Fatal("book page still exposes old star ratings")
	}
}

func TestMachineContextPreservesUncertaintyAndGameCounts(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, year := range data.Years {
		for _, machine := range year.Milestones {
			count++
			if machine.PhotoURL != "" {
				t.Fatal("hardware context must not invent photographs")
			}
		}
	}
	if count != 0 {
		t.Fatalf("got %d machine notes, want 0", count)
	}
	if data.Stats.Since != "2006" {
		t.Fatalf("machine history changed first recorded gaming year: %q", data.Stats.Since)
	}
	templates, err := template.ParseGlob("templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, removed := range []string{"<dt>Computer</dt>", "RX 9070 XT", "ROG Zephyrus G14", "Lenovo IdeaPad 520", "the custom desktop", "HP Pavilion", "the HP office desktop", `data-game-year-context`, `id="games-year-2023"`} {
		if strings.Contains(html, removed) {
			t.Errorf("removed machine context still rendered: %q", removed)
		}
	}
	for _, year := range data.Stats.Years {
		if year.Count == 0 {
			t.Fatal("machine-only years leaked into gaming statistics")
		}
	}
}

func TestEssayFootnotesAndLocalLinks(t *testing.T) {
	originalBase := basePath
	basePath = "/notebook/"
	t.Cleanup(func() { basePath = originalBase })
	path := filepath.Join(t.TempDir(), "essay.md")
	source := "---\ntitle: A small memory\ndate: 2026-01-01\n---\n\nAn ordinary day.[^aside]\n\n## Links\n\n[Another note](/#note-2026-01-24)\n\n[Another essay](/essays/another/)\n\n[External](//example.com/page)\n\n[^aside]: A borrowed watch.\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	post, err := processPostFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`class="footnote-ref"`, `role="doc-endnotes"`, "A borrowed watch.", `href="#fn:1"`, `href="/notebook/#note-2026-01-24"`, `href="/notebook/essays/another/"`, `href="//example.com/page"`} {
		if !strings.Contains(post.Content, want) {
			t.Errorf("missing footnote or correctly based link %q", want)
		}
	}
}

func TestEssayLayoutPreparedBeforePaint(t *testing.T) {
	post := prepareEssay(PostTemplateData{Content: template.HTML(`<p>A quiet beginning.</p><h2 id="first">First section</h2><p>Text.</p><h2 id="second">Second section</h2><h3 id="detail">A detail</h3><p><img src="/images/example.jpg" alt="A photograph"></p>`)})
	if len(post.Outline) != 3 || !post.Outline[2].Subsection {
		t.Fatalf("incorrect outline: %#v", post.Outline)
	}
	for _, expected := range []string{`class="essay-opening"`, `class="printer-divider"`, `class="essay-figure"`, `class="essay-photo-link"`} {
		if !strings.Contains(string(post.Content), expected) {
			t.Errorf("missing initial layout element %s", expected)
		}
	}
	if strings.Count(string(post.Content), `class="printer-divider"`) != 1 {
		t.Fatal("expected one section ornament")
	}
}

func TestEssayContentsAppearsForAnyHeadings(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, content string
		wantContents  bool
	}{
		{"no headings", "<p>Words.</p>", false},
		{"one heading", `<h2 id="first">First</h2><p>Words.</p>`, true},
		{"two headings", `<h2 id="first">First</h2><h2 id="second">Second</h2>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			post := prepareEssay(PostTemplateData{Title: "Test", Content: template.HTML(tc.content)})
			var out bytes.Buffer
			if err := templates.ExecuteTemplate(&out, "post.html", PostPageData{PageType: "post", BasePath: "/", Post: post}); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), "On this page"); got != tc.wantContents {
				t.Fatalf("contents visible = %t, want %t", got, tc.wantContents)
			}
			if tc.wantContents && !strings.Contains(out.String(), `href="#first"`) {
				t.Fatal("contents does not link to the heading")
			}
		})
	}
}

func TestImageDimensionsReservedForPublishedPhotographs(t *testing.T) {
	oldBase := basePath
	basePath = "/preview/"
	defer func() { basePath = oldBase }()
	for _, path := range []string{"images/2026/01/anayirangal-reservoir.webp", "images/games/elden-ring.jpg"} {
		html := string(reserveImageSpace([]byte(`<img src="/preview/` + path + `" alt="Photo" loading="lazy">`)))
		if !strings.Contains(html, ` width="`) || !strings.Contains(html, ` height="`) {
			t.Errorf("no reserved space: %s", html)
		}
	}
	for _, unchanged := range []string{`<img src="https://example.com/photo.jpg">`, `<img src="//example.com/photo.jpg">`, `<img src="/preview/../private.jpg">`, `<img src="/preview/images/missing.jpg">`, `<img src="/preview/images/games/elden-ring.jpg" width="60" height="90">`} {
		if actual := string(reserveImageSpace([]byte(unchanged))); actual != unchanged {
			t.Errorf("unexpected rewrite: %s", actual)
		}
	}
}

func TestStaticAssetsPublishOnlyReferencedFonts(t *testing.T) {
	previousStatic, previousOutput := staticDir, outputDir
	staticDir, outputDir = t.TempDir(), t.TempDir()
	t.Cleanup(func() { staticDir, outputDir = previousStatic, previousOutput })
	for _, dir := range []string{"css", "js", "fonts"} {
		if err := os.MkdirAll(filepath.Join(staticDir, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"css/site.css":      `/* editable source */ @font-face { font-family: Print; src: url("../fonts/print.woff2"); } @view-transition { navigation: auto; } .page { transition: opacity 140ms ease; padding: 0.123456789px; }`,
		"js/example.js":     "// source comment\nconst label = `Hello ${name?.trim() ?? 'reader'}`;\nconsole.log(label);",
		"fonts/print.woff2": "used font",
		"fonts/unused.ttf":  "original font",
		"fonts/LICENSE.md":  "font license",
	}
	for path, content := range files {
		if err := os.WriteFile(filepath.Join(staticDir, path), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(outputDir, "fonts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, "fonts/unused.ttf"), []byte("stale build"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := copyStaticFiles(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fonts/print.woff2", "fonts/LICENSE.md"} {
		if _, err := os.Stat(filepath.Join(outputDir, path)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(outputDir, "fonts/unused.ttf")); !os.IsNotExist(err) {
		t.Fatal("unused font remains in publication")
	}
	for _, path := range []string{"css/site.css", "js/example.js"} {
		source, _ := os.ReadFile(filepath.Join(staticDir, path))
		published, err := os.ReadFile(filepath.Join(outputDir, path))
		if err != nil {
			t.Fatal(err)
		}
		if string(source) != files[path] {
			t.Fatal("optimization changed editable source")
		}
		if len(published) >= len(source) {
			t.Errorf("%s was not reduced", path)
		}
	}
	css, _ := os.ReadFile(filepath.Join(outputDir, "css/site.css"))
	for _, feature := range []string{"@view-transition", "140ms", ".123456789px"} {
		if !bytes.Contains(css, []byte(feature)) {
			t.Errorf("lost browser feature or precision: %s", feature)
		}
	}
}

func TestRootHighlightsRecentEssaysAndKeepsArchive(t *testing.T) {
	previousOutput, previousBase := outputDir, basePath
	outputDir, basePath = t.TempDir(), "/notebook/"
	t.Cleanup(func() { outputDir, basePath = previousOutput, previousBase })
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	posts := []PostTemplateData{
		{Title: "Earlier essay", Year: 2025, Slug: "earlier", DateISO: "2025-01-01", CreatedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Title: "Recent essay", Year: 2026, Description: "A short introduction.", Slug: "recent", DateISO: "2026-01-01", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	if err := generateEssaysPage(templates, posts, groupPostsByYear(posts), nil, nil); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	source := string(html)
	archive, err := os.ReadFile(filepath.Join(outputDir, "essays", "index.html"))
	if err != nil || !strings.Contains(string(archive), "essay-timeline") || !strings.Contains(source, "front-page") {
		t.Fatalf("missing archive or homepage: %v", err)
	}
	if strings.Contains(source, "A short introduction.") || strings.Contains(string(archive), "A short introduction.") {
		t.Fatal("essay descriptions should not appear in listings")
	}
	_, nav, ok := strings.Cut(source, `<nav class="site-nav"`)
	nav, _, _ = strings.Cut(nav, "</nav>")
	if !ok || strings.Count(nav, "<a ") != 6 || !strings.Contains(nav, `href="/notebook/" aria-current="page">home`) || strings.Contains(nav, `aria-current="page">essays`) {
		t.Fatalf("unexpected navigation: %s", nav)
	}
	for _, section := range []string{"essays", "games", "books", "photos"} {
		if !strings.Contains(nav, `href="/notebook/`+section+`"`) {
			t.Errorf("missing section: %s", section)
		}
	}
	for _, expected := range []string{`href="/notebook/essays/recent"`, `href="/notebook/essays/earlier"`, `href="/notebook/rss.xml"`, `href="/notebook/about"`} {
		if !strings.Contains(source, expected) {
			t.Errorf("missing root content: %s", expected)
		}
	}
	if strings.Index(source, "Recent essay") > strings.Index(source, "Earlier essay") {
		t.Fatal("root essays not ordered newest first")
	}
	for _, retired := range []string{`id="note-`, `class="timeline-index"`, `>timeline</a>`} {
		if strings.Contains(source, retired) {
			t.Errorf("retired timeline leaked: %s", retired)
		}
	}
	if posts[0].Slug != "earlier" {
		t.Fatal("root changed archive source ordering")
	}
}

func TestGameIntentionsKeepReplayCompletionAndSeparateShelves(t *testing.T) {
	dir := t.TempDir()
	raw := `{"games":{"racer":{"play_style":"continuous"},"story":{"completed_at":"2025-11"},"stop":{"dropped":true}},"planned":[{"id":"future","title":"Future game"}]}`
	if err := os.WriteFile(filepath.Join(dir, "games-manual.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	data := GamesPageData{Backlog: []Game{{ID: "racer", Title: "Racer", Status: "backlog"}, {ID: "story", Title: "Story", Status: "backlog"}, {ID: "stop", Title: "Stop", Status: "backlog"}}}
	cache := gamestats.Cache{"story": {LastPlayed: now.AddDate(0, 0, -1).Format(time.RFC3339)}}
	if err := applyGameIntentions(&data, dir, cache, now); err != nil {
		t.Fatal(err)
	}
	if len(data.Undated) != 0 || len(data.Wanted) != 1 || len(data.Dropped) != 1 || len(data.Backlog) != 0 || len(data.OpenEnded) != 1 {
		t.Fatalf("incorrect shelves: %#v", data)
	}
	if len(data.Playing) != 0 || len(data.Years) != 1 || data.Years[0].Games[0].Finished != "2025-11" {
		t.Fatal("recent activity must not imply a replay or erase completion")
	}
	stats := summarizeGames(data)
	if stats.Completed != 1 || stats.Played != 3 {
		t.Fatalf("replay counted twice or wanted counted as played: %#v", stats)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "games-manual.json"))
	if string(after) != raw {
		t.Fatal("manual file was rewritten")
	}
}

func TestPlayedShelfKeepsDatedMemoriesAndCompletedGames(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	history := append([]Game{}, data.Undated...)
	for _, year := range data.Years {
		history = append(history, year.Games...)
	}
	for _, g := range history {
		if g.Status != "completed" && g.Status != "played" && g.Status != "unknown" {
			t.Errorf("unrecorded unfinished game in Played: %s (%s)", g.Title, g.Status)
		}
	}
	remembered := map[string]string{
		"icy-tower": "2006", "glace": "2007", "midnight-racing": "2007",
		"road-rash": "2007", "dirt-track-racing-2": "2008",
		"harry-potter-sorcerers-stone": "2009", "grand-theft-auto-vice-city": "2012",
		"igi-2": "2014", "dead-space-3": "2015", "grand-theft-auto-v": "2018",
	}
	for _, year := range data.Years {
		for _, g := range year.Games {
			if want, ok := remembered[g.ID]; ok {
				status := "played"
				if want < "2014" {
					status = "completed"
				}
				if year.Year != want || g.Status != status {
					t.Errorf("changed memory %s: year=%s status=%s", g.ID, year.Year, g.Status)
				}
				delete(remembered, g.ID)
			}
		}
	}
	if len(remembered) > 0 {
		t.Errorf("memories missing from chronology: %v", remembered)
	}
	locations := map[string]string{}
	for _, year := range data.Years {
		for _, g := range year.Games {
			if g.Status == "played" {
				locations[g.ID] = "played"
			}
		}
	}
	for _, g := range data.Playing {
		locations[g.ID] = "playing"
	}
	for _, g := range data.Backlog {
		locations[g.ID] = "backlog"
	}
	for _, g := range data.OpenEnded {
		locations[g.ID] = "open-ended"
	}
	for _, id := range []string{"assetto-corsa", "control-ultimate-edition", "ea-sports-fc-26", "hades", "hollow-knight", "resident-evil-2", "the-blood-of-dawnwalker", "the-last-of-us-part-ii", "tom-clancy-s-rainbow-six-siege"} {
		if locations[id] == "" {
			t.Errorf("unfinished game missing from archive: %s", id)
		}
	}
}

func TestThreadsLinkOnlyPublishedEntries(t *testing.T) {
	previous := basePath
	basePath = "/notebook/"
	t.Cleanup(func() { basePath = previous })
	posts := []PostTemplateData{{Slug: "review", Title: "Review"}, {Slug: "draft", IsDraft: true}}
	games := GamesPageData{
		Playing: []Game{{ID: "story", DisplayID: "now-story"}},
		Years:   []GameYear{{Games: []Game{{ID: "story", Title: "Story"}}}},
	}
	books := BooksPageData{Read: []Book{{ID: "novel", Title: "Novel"}}}
	photos := []PhotoEntry{{Slug: "sky", Title: "Sky"}}
	raw := []byte(`[{"title":"A thread","entries":["essays/review","games/story","books/novel","photos/sky"]}]`)
	if err := connectThreads(raw, posts, games, books, photos); err != nil {
		t.Fatal(err)
	}
	for _, threads := range [][]Thread{posts[0].Threads, games.Playing[0].Threads, games.Years[0].Games[0].Threads, books.Read[0].Threads, photos[0].Threads} {
		if len(threads) != 1 || len(threads[0].Links) != 3 {
			t.Fatalf("missing connections: %#v", threads)
		}
	}
	for i, want := range []string{"/notebook/games/#game-story", "/notebook/books/#book-novel", "/notebook/photos/sky/"} {
		if got := posts[0].Threads[0].Links[i].URL; got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	for _, key := range []string{"essays/draft", "essays/review", "games/missing"} {
		raw := []byte(`[{"title":"Invalid","entries":["essays/review","` + key + `"]}]`)
		if err := connectThreads(raw, posts, games, books, photos); err == nil {
			t.Errorf("accepted %s", key)
		}
	}
}

func TestOfflinePlayingWithoutProviderActivity(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "games-manual.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	data := GamesPageData{Playing: []Game{
		{ID: "disc", Status: "playing", Platform: "PS4"},
		{ID: "import", Status: "playing", Imported: true},
	}}
	if err := applyGameIntentions(&data, dir, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(data.Playing) != 1 || data.Playing[0].ID != "disc" || data.Playing[0].Recent || data.Playing[0].Hours != nil {
		t.Fatalf("unexpected offline shelf: %+v", data.Playing)
	}
	if len(data.Backlog) != 1 || data.Backlog[0].ID != "import" {
		t.Fatal("imported game should still follow the recency rule")
	}
}

func TestDiarySeparatesActivityFromPlaythroughs(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"games.json":         `{"games":[{"id":"story","title":"Story","status":"completed","finished":"2014","rating":0,"playthroughs":[{"kind":"First play","date":"2013"},{"kind":"Replay","date":"2025-06"}],"year_hours":{"2025":3},"platform_hours":{"PC":18},"estimated":true}]}`,
		"games-backlog.json": `[{"id":"started","title":"Started"},{"id":"untouched","title":"Untouched"}]`,
		"game-stats.json":    `{"story":{"provider":"snapshot","hours":18},"started":{"provider":"steam","hours":0.5,"last_played":"2020-09-01T10:00:00Z"},"untouched":{"provider":"steam","hours":0}}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := loadGames(filepath.Join(dir, "games.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Backlog) != 1 || data.Backlog[0].ID != "untouched" || len(data.Years) != 2 || data.Stats.HoursLabel != "18h 30m" || data.Stats.Rated != 1 {
		t.Fatal("wrong totals or shelves")
	}
	recent := data.Years[0].Games[0]
	if recent.ActivityYear != "2020" || recent.Played != "" || recent.Finished != "" || recent.Started != "" {
		t.Fatal("tracking inferred a personal milestone")
	}
	story := data.Years[1].Games[0]
	if story.Date != "2014" || story.HoursOrigin != "Estimated" || story.YearHours["2025"] != 3 || story.Tier().Grade != "F" {
		t.Fatal("lost historical data")
	}
}

func TestCompletedDiaryAndUniqueGames(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"games.json": `{"games":[
 {"id":"story","title":"Story","platform":"PC","rating":5,"platform_hours":{"PC":20,"Console":8},"playthroughs":[
 {"status":"completed","finished":"2024","platform":"PC","hours":12},
 {"status":"completed","started":"2025","finished":"2026","platform":"Console","edition":"Second","notes":"Another ending."},
 {"status":"completed","finished":"2026","platform":"PC","hours":7},
 {"status":"paused","started":"2026"}]},
 {"id":"partial","title":"Partial","status":"played","played":"2010"},
 {"id":"test","title":"Private trial","status":"trialled","rating":4},
 {"id":"later","title":"Later","status":"want-to-play"},
 {"id":"ambiguous","title":"Old note","playthroughs":[{"date":"2004","kind":"Replay"}]}]}`,
		"games-backlog.json": `[{"id":"launcher","title":"Launch"}]`,
		"game-stats.json":    `{"story":{"provider":"steam","hours":20,"additional_hours":8},"test":{"provider":"steam","hours":9},"launcher":{"provider":"steam","hours":1,"last_played":"2022-02-01T00:00:00Z"}}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := loadGames(filepath.Join(dir, "games.json"))
	if err != nil {
		t.Fatal(err)
	}
	years := data.CompletionYears()
	if len(years) != 2 || years[0].Year != "2026" || len(years[0].Entries) != 2 || !years[0].Entries[0].Replay || years[1].Year != "2024" || years[1].Entries[0].Replay {
		t.Fatalf("incorrect completion history: %+v", years)
	}
	if data.Stats.Completed != 1 || data.Stats.CompletedRuns != 3 || data.Stats.Rated != 1 || data.Stats.HoursLabel != "29h 0m" || len(data.Playtime) != 2 || len(data.Wanted) != 1 {
		t.Fatalf("records counted more than once: %+v", data.Stats)
	}
	story := data.Playtime[0]
	if story.Status != "paused" || story.Playthroughs[1].Hours != nil || *story.Hours != 28 {
		t.Fatal("current status or per-run hours changed")
	}
	tmpl, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "games.html", data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Private trial") || !strings.Contains(out.String(), "Another ending.") {
		t.Fatal("incorrect public playthrough details")
	}
}

func TestChildhoodAndArchivedCopies(t *testing.T) {
	data, err := loadGames("content/games.json")
	if err != nil {
		t.Fatal(err)
	}
	games := map[string]Game{}
	for _, shelf := range [][]Game{data.Playing, data.Undated, data.Backlog, data.OpenEnded, data.Dropped} {
		for _, g := range shelf {
			games[g.ID] = g
		}
	}
	for _, year := range data.Years {
		for _, g := range year.Games {
			games[g.ID] = g
		}
	}
	for _, id := range []string{"road-rash", "glace", "icy-tower", "dx-ball", "midnight-racing", "harry-potter-sorcerers-stone"} {
		if !games[id].Childhood {
			t.Errorf("missing childhood flag: %s", id)
		}
	}
	for _, id := range []string{"bloodborne", "prey", "metro-2033-redux", "blasphemous", "alan-wake"} {
		if games[id].ArchivedCopy != "Optical disc" {
			t.Errorf("missing archive note: %s", id)
		}
	}
	if games["blasphemous"].Status != "unknown" || games["tomb-raider"].Tier().Grade != "B" {
		t.Fatal("unexpected game status or rating")
	}
}

func TestGameArchiveItemsAreOptionalAndLocal(t *testing.T) {
	games := []Game{{ID: "example", Archive: []GameArchiveItem{
		{Kind: "note", Title: "A memory", Text: "A <quiet> evening"},
		{Kind: "screenshot", File: "images/games/example.webp", Alt: "A castle"},
		{Kind: "save", Title: "Old save", File: "game-files/example.zip"},
		{Kind: "soundtrack", Text: "A favourite track"},
	}}}
	if err := prepareHistory(games, nil); err != nil {
		t.Fatal(err)
	}
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = templates.ExecuteTemplate(&out, "game-entry-details", games[0]); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{"A &lt;quiet&gt; evening", `alt="A castle"`, `game-files/example.zip`, "A favourite track"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing archive item %q", want)
		}
	}
	for _, bad := range []string{"game-ticket-chart", "IGDB", "Worlds in games", "Not rated yet"} {
		if strings.Contains(html, bad) {
			t.Errorf("unwanted content %q", bad)
		}
	}
	for _, file := range []string{"https://example.com/save.zip", "game-files/%2e%2e/private.zip", "game-files/../private.zip"} {
		invalid := []Game{{ID: "unsafe", Archive: []GameArchiveItem{{Kind: "save", File: file}}}}
		if err := prepareHistory(invalid, nil); err == nil {
			t.Errorf("accepted unsafe file %q", file)
		}
	}
}

func TestGameLogDateAndSpoilerDisclosure(t *testing.T) {
	games := []Game{{ID: "example", Archive: []GameArchiveItem{{Kind: "log", Date: "2026-05", Title: "A boss", Text: "My own notes", Spoiler: true}}}}
	if err := prepareHistory(games, nil); err != nil {
		t.Fatal(err)
	}
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = templates.ExecuteTemplate(&out, "game-entry-details", games[0]); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{`<details class="game-spoiler">`, `datetime="2026-05"`, "may 2026", "A boss", "My own notes"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, `<details class="game-spoiler" open`) {
		t.Fatal("spoiler must start closed")
	}
	games[0].Archive[0].Date = "2026-13"
	if err := prepareHistory(games, nil); err == nil {
		t.Fatal("accepted invalid log date")
	}
}

func TestHomePlaylistsRenderOnlySelectedLinks(t *testing.T) {
	previousContent, previousOutput := contentDir, outputDir
	contentDir, outputDir = t.TempDir(), t.TempDir()
	t.Cleanup(func() { contentDir, outputDir = previousContent, previousOutput })

	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	renderHome := func() string {
		t.Helper()
		if err := generateEssaysPage(templates, nil, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if strings.Contains(renderHome(), "front-playlists") {
		t.Fatal("unconfigured home renders a playlist shelf")
	}

	path := filepath.Join(contentDir, "playlists.json")
	if err := os.WriteFile(path, []byte(`[{"title":"Night drive","url":"https://open.spotify.com/playlist/Example123?si=example"}]`), 0644); err != nil {
		t.Fatal(err)
	}
	page := renderHome()
	if !strings.Contains(page, `href="https://open.spotify.com/playlist/Example123">Night drive`) || strings.Contains(page, "si=example") {
		t.Fatal("homepage should render a clean link for the selected playlist")
	}
}
