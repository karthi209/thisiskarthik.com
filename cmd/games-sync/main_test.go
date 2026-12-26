package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"for-later-when-i-forget/internal/gamestats"
)

func TestDryRunAndHumanOwnership(t *testing.T) {
	dir := t.TempDir()
	human := filepath.Join(dir, "games.json")
	stats := filepath.Join(dir, "game-stats.json")
	db := filepath.Join(dir, "lutris.db")
	source := []byte(`{"games":[{"id":"personal","title":"My name for it","status":"paused","notes":"Irreplaceable memory","tracking":{"provider":"lutris","game_id":2}}]}`)
	old := []byte(`{"personal":{"provider":"lutris","hours":1}}`)
	if err := os.WriteFile(human, source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stats, old, 0600); err != nil {
		t.Fatal(err)
	}
	script := `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as c:
 c.execute('create table games (id integer,name text,slug text,playtime real,lastplayed integer)')
 c.execute("insert into games values (2,'Provider title','slug',2.125,1700000000)")`
	if output, err := exec.Command("python3", "-c", script, db).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", output, err)
	}
	args := []string{"--games", human, "--stats", stats, "--provider", "lutris", "--lutris-db", db}
	if code := run(append(args, "--dry-run")); code != 0 {
		t.Fatalf("dry-run: %d", code)
	}
	after, _ := os.ReadFile(stats)
	if !bytes.Equal(after, old) {
		t.Fatal("dry run wrote cache")
	}
	if code := run(args); code != 0 {
		t.Fatalf("sync: %d", code)
	}
	after, _ = os.ReadFile(human)
	if !bytes.Equal(after, source) {
		t.Fatal("human archive changed")
	}
	after, _ = os.ReadFile(stats)
	if !bytes.Contains(after, []byte("2.13")) {
		t.Fatal("stats not updated")
	}
	if code := run([]string{"--games", human, "--stats", human}); code == 0 {
		t.Fatal("human output alias accepted")
	}
	alias := filepath.Join(dir, "alias.json")
	if err := os.Symlink(human, alias); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"--games", human, "--stats", alias}); code == 0 {
		t.Fatal("human symlink alias accepted")
	}
	if err := os.WriteFile(stats, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := run(args); code == 0 {
		t.Fatal("corrupt cache overwritten")
	}
	after, _ = os.ReadFile(stats)
	if string(after) != "broken" {
		t.Fatal("corrupt cache lost")
	}
}

func TestImportSteamLibraryClassifiesOnlyNewGames(t *testing.T) {
	dir := t.TempDir()
	gamesPath := filepath.Join(dir, "games.json")
	backlogPath := filepath.Join(dir, "games-backlog.json")
	if err := os.WriteFile(gamesPath, []byte(`{"games":[{"id":"manual","title":"My Custom Title","status":"completed","finished":"2020","tracking":{"provider":"steam","app_id":1}}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backlogPath, []byte(`[{"id":"waiting","title":"Waiting Game","label":"rainy day game","resume_note":"At the old bridge."}]`), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)
	library := []gamestats.SteamGame{
		{AppID: 1, Name: "Provider Renamed It", Minutes: 120, LastPlayed: now.Unix()},
		{AppID: 2, Name: "Recent Game", Minutes: 60, LastPlayed: now.AddDate(0, 0, -5).Unix()},
		{AppID: 3, Name: "Old Game", Minutes: 30, LastPlayed: now.AddDate(-2, 0, 0).Unix()},
		{AppID: 4, Name: "Never Played", Minutes: 0},
		{AppID: 5, Name: "Waiting Game", Minutes: 45, LastPlayed: now.Unix()},
	}
	cache, played, queued, err := importSteamLibrary(gamesPath, backlogPath, gamestats.Cache{}, library, 365, now, false)
	if err != nil {
		t.Fatal(err)
	}
	if played != 2 || queued != 2 {
		t.Fatalf("unexpected classification: %d played, %d backlog", played, queued)
	}
	var archive gameArchive
	if err := readJSON(gamesPath, &archive); err != nil {
		t.Fatal(err)
	}
	if len(archive.Games) != 3 || stringValue(archive.Games[0]["status"]) != "completed" || stringValue(archive.Games[1]["status"]) != "playing" {
		t.Fatalf("manual record changed or recent game missing: %#v", archive.Games)
	}
	if stringValue(archive.Games[2]["label"]) != "rainy day game" || stringValue(archive.Games[2]["resume_note"]) != "At the old bridge." {
		t.Fatal("personal annotations were lost when backlog game became active")
	}
	var backlog []map[string]any
	if err := readJSON(backlogPath, &backlog); err != nil {
		t.Fatal(err)
	}
	if len(backlog) != 2 || cache["old-game"].Hours == nil || cache["waiting"].Hours == nil {
		t.Fatalf("backlog hours or entries missing: %#v %#v", backlog, cache)
	}
	matching, _ := json.Marshal(archive.Games)
	if !bytes.Contains(matching, []byte(`"app_id":5`)) {
		t.Fatal("existing backlog title did not gain its Steam mapping")
	}
	if _, _, _, err := importSteamLibrary(gamesPath, backlogPath, cache, library, 365, now.AddDate(2, 0, 0), false); err != nil {
		t.Fatal(err)
	}
	if err := readJSON(gamesPath, &archive); err != nil {
		t.Fatal(err)
	}
	if len(archive.Games) != 1 || stringValue(archive.Games[0]["id"]) != "manual" {
		t.Fatalf("stale imported game did not move while manual record stayed put: %#v", archive.Games)
	}
}

func TestSteamWinsDuplicateLutrisTitle(t *testing.T) {
	dir := t.TempDir()
	gamesPath := filepath.Join(dir, "games.json")
	backlogPath := filepath.Join(dir, "games-backlog.json")
	if err := os.WriteFile(gamesPath, []byte(`{"games":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backlogPath, []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)
	providers := []providerGame{
		{Provider: "lutris", ExternalID: 9, Name: "Epic Games Store", Hours: 50, LastPlayed: now.Unix()},
		{Provider: "lutris", ExternalID: 3, Name: "Shadow of the Tomb Raider", Hours: 100, LastPlayed: now.Unix()},
		{Provider: "steam", ExternalID: 750920, Name: "Shadow of the Tomb Raider", Hours: 1, LastPlayed: now.AddDate(0, 0, -2).Unix()},
	}
	cache, _, _, err := reconcileLibraries(gamesPath, backlogPath, gamestats.Cache{}, providers, 30, now, false)
	if err != nil {
		t.Fatal(err)
	}
	if cache["shadow-of-the-tomb-raider"].Provider != "steam" {
		t.Fatalf("Steam did not win duplicate title: %#v", cache)
	}
	var archive gameArchive
	if err := readJSON(gamesPath, &archive); err != nil {
		t.Fatal(err)
	}
	if len(cache) != 1 || len(archive.Games) != 1 {
		t.Fatalf("launcher imported as a game: cache=%#v archive=%#v", cache, archive)
	}
}

func TestImportPreservesPersonalEras(t *testing.T) {
	dir := t.TempDir()
	gamesPath := filepath.Join(dir, "games.json")
	backlogPath := filepath.Join(dir, "games-backlog.json")
	source := `{"games":[{"id":"borrowed","title":"Borrowed","status":"played","approxYear":"early 2000s","memory":"A friend's computer."},{"id":"unknown","title":"Forgotten","status":"unidentified"}],"milestones":[{"id":"family","date":"~2000","sortYear":2000,"title":"Family PC","hardware":"CRT","photo":"images/family.webp"}]}`
	if err := os.WriteFile(gamesPath, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backlogPath, []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	providers := []providerGame{{Provider: "steam", ExternalID: 1, Name: "Borrowed", Hours: 10}}
	if _, _, _, err := reconcileLibraries(gamesPath, backlogPath, gamestats.Cache{}, providers, 14, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	var archive gameArchive
	if err := readJSON(gamesPath, &archive); err != nil {
		t.Fatal(err)
	}
	if len(archive.Games) != 2 || stringValue(archive.Games[0]["status"]) != "played" || stringValue(archive.Games[0]["memory"]) != "A friend's computer." || len(archive.Milestones) != 1 || stringValue(archive.Milestones[0]["photo"]) != "images/family.webp" {
		t.Fatalf("personal archive lost or duplicated: %#v", archive)
	}
}

func TestImportPreservesUnmappedPlayedHoursAcrossRefreshes(t *testing.T) {
	dir := t.TempDir()
	gamesPath := filepath.Join(dir, "games.json")
	backlogPath := filepath.Join(dir, "backlog.json")
	if err := os.WriteFile(gamesPath, []byte(`{"games":[{"id":"vice-city","title":"Vice City","status":"played"},{"id":"gta-v","title":"GTA V","status":"played"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backlogPath, []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	cache := gamestats.Cache{
		"vice-city": {Provider: "snapshot", Hours: gamestats.Hours(60)},
		"gta-v":     {Provider: "snapshot", Hours: gamestats.Hours(50)},
	}
	for refresh := 0; refresh < 2; refresh++ {
		next, _, _, err := reconcileLibraries(gamesPath, backlogPath, cache, nil, 14, time.Now(), false)
		if err != nil {
			t.Fatal(err)
		}
		for id, hours := range map[string]float64{"vice-city": 60, "gta-v": 50} {
			if next[id].Hours == nil || *next[id].Hours != hours || next[id].Provider != "snapshot" {
				t.Fatalf("refresh %d lost personal playtime for %s: %#v", refresh, id, next[id])
			}
		}
		cache = next
	}
}

func TestLibraryRefreshRetainsMissingRecordsAndMatchesPlans(t *testing.T) {
	dir := t.TempDir()
	games := filepath.Join(dir, "games.json")
	backlog := filepath.Join(dir, "games-backlog.json")
	for path, raw := range map[string]string{
		games:                                   `{"games":[{"id":"missing","title":"Missing game","status":"playing","imported":true,"tracking":{"provider":"lutris","game_id":2}}]}`,
		backlog:                                 `[]`,
		filepath.Join(dir, "games-manual.json"): `{"games":{"future":{"play_style":"finite"}},"planned":[{"id":"future","title":"Future game"}]}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	old := gamestats.Cache{"missing": {Provider: "lutris", Hours: gamestats.Hours(12)}}
	cache, _, _, err := reconcileLibraries(games, backlog, old, []providerGame{{Provider: "steam", ExternalID: 123, Name: "Future game"}}, 14, now, false)
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]any
	if err := readJSON(backlog, &records); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, r := range records {
		found[stringValue(r["id"])] = true
	}
	if !found["missing"] || !found["future"] || len(records) != 2 || cache["missing"].Hours == nil || *cache["missing"].Hours != 12 {
		t.Fatalf("lost archive or duplicated plan: %#v %#v", records, cache)
	}
	lower := providerStatWithExisting(providerGame{Provider: "steam", Hours: 1}, gamestats.Stat{Provider: "steam", Hours: gamestats.Hours(12), LastPlayed: now.Format(time.RFC3339)})
	if *lower.Hours != 12 || lower.LastPlayed == "" {
		t.Fatal("lost historical observation")
	}
}

func TestExcludedTitleCannotReturnFromLibrary(t *testing.T) {
	dir := t.TempDir()
	games := filepath.Join(dir, "games.json")
	backlog := filepath.Join(dir, "games-backlog.json")
	for path, raw := range map[string]string{
		games:                                   `{"games":[]}`,
		backlog:                                 `[{"id":"vr","title":"Hellblade: Senua's Sacrifice VR Edition","tracking":{"provider":"steam","app_id":747350}}]`,
		filepath.Join(dir, "games-manual.json"): `{"excluded_titles":["Hellblade: Senua's Sacrifice VR Edition"]}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cache, _, _, err := reconcileLibraries(games, backlog, gamestats.Cache{"vr": {Hours: gamestats.Hours(2)}}, []providerGame{{Provider: "steam", ExternalID: 747350, Name: "Hellblade: Senua's Sacrifice VR Edition", Hours: 2}}, 14, time.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]any
	if err := readJSON(backlog, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 || len(cache) != 0 {
		t.Fatal("excluded game returned to records or statistics")
	}
}

func TestSyncCannotCompleteGamesOrReplaceCuratedRuns(t *testing.T) {
	dir := t.TempDir()
	games, backlog := filepath.Join(dir, "games.json"), filepath.Join(dir, "games-backlog.json")
	if err := os.WriteFile(games, []byte(`{"games":[{"id":"story","title":"Story","status":"paused","imported":true,"playthroughs":[{"status":"completed","finished":"2024"},{"status":"paused"}],"tracking":{"provider":"steam","app_id":1}},{"id":"trial","title":"Trial","status":"trialled","imported":true}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backlog, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	library := []gamestats.SteamGame{{AppID: 1, Name: "Story", Minutes: 12000, LastPlayed: now.Unix()}, {AppID: 2, Name: "Trial", Minutes: 30, LastPlayed: now.Unix()}, {AppID: 3, Name: "New", Minutes: 30000, LastPlayed: now.Unix()}}
	cache, _, _, err := importSteamLibrary(games, backlog, nil, library, 14, now, false)
	if err != nil {
		t.Fatal(err)
	}
	var archive gameArchive
	if err := readJSON(games, &archive); err != nil {
		t.Fatal(err)
	}
	if len(archive.Games) != 3 || archive.Games[0]["status"] != "paused" || len(archive.Games[0]["playthroughs"].([]any)) != 2 || archive.Games[1]["status"] != "trialled" || archive.Games[2]["status"] == "completed" || archive.Games[2]["playthroughs"] != nil || *cache["story"].Hours != 200 {
		t.Fatal("sync changed curated history or did not refresh hours")
	}
}

func TestProviderChangeDoesNotRelabelOldHours(t *testing.T) {
	old := gamestats.Stat{Provider: "lutris", Hours: gamestats.Hours(5.12), AdditionalHours: gamestats.Hours(5.12)}
	fresh := providerStatWithExisting(providerGame{Provider: "steam", Hours: 1.83}, old)
	if fresh.Provider != "steam" || *fresh.Hours != 1.83 || *fresh.TotalHours() != 6.95 {
		t.Fatalf("provider observations were mixed: %+v", fresh)
	}
}
