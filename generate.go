package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"sort"
	"strconv"
	"strings"
	"time"

	"for-later-when-i-forget/internal/gamestats"
	"for-later-when-i-forget/internal/imageprivacy"

	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
)

// Game records are manually maintained; nil hours and ratings mean unknown.
// Date and Kind retain older play notes. Neither implies a completion.
type Playthrough struct {
	Date     string   `json:"date,omitempty"`
	Kind     string   `json:"kind,omitempty"`
	Started  string   `json:"started,omitempty"`
	Finished string   `json:"finished,omitempty"`
	Status   string   `json:"status,omitempty"`
	Platform string   `json:"platform,omitempty"`
	Edition  string   `json:"edition,omitempty"`
	Hours    *float64 `json:"hours,omitempty"`
	Notes    string   `json:"notes,omitempty"`
	Replay   bool     `json:"-"`
}

func (p Playthrough) Label() string {
	if p.Finished != "" {
		return gameDateLabel(p.Finished)
	}
	if p.Date != "" {
		return gameDateLabel(p.Date)
	}
	return gameDateLabel(p.Started)
}
func (p Playthrough) StartedLabel() string { return gameDateLabel(p.Started) }
func (p Playthrough) Duration() string {
	if p.Hours == nil {
		return ""
	}
	return formatPlaytime(*p.Hours)
}
func (p Playthrough) Heading() string {
	if p.Status == "completed" {
		if p.Replay {
			return "Completed replay"
		}
		return "Completed"
	}
	if p.Kind != "" {
		return p.Kind
	}
	return p.Status
}

type Completion struct {
	ID, Title, Finished, Target string
	Replay                      bool
}
type CompletionYear struct {
	Year    string
	Entries []Completion
}

// The archive keeps partial memories, while the Year index only contains dated finishes.
func (data GamesPageData) CompletionYears() []CompletionYear {
	var entries []Completion
	seen := map[string]bool{}
	shelves := [][]Game{data.Undated, data.Dropped, data.OpenEnded, data.Backlog, data.Playing, data.Wanted}
	for _, year := range data.Years {
		shelves = append(shelves, year.Games)
	}
	for _, shelf := range shelves {
		for _, g := range shelf {
			if seen[g.ID] {
				continue
			}
			seen[g.ID] = true
			target := g.DisplayID
			if target == "" {
				target = "game-" + g.ID
			}
			for _, p := range g.Playthroughs {
				if p.Status == "completed" && p.Finished != "" {
					entries = append(entries, Completion{g.ID, g.Title, p.Finished, target, p.Replay})
				}
			}
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Finished == b.Finished {
			return a.Title < b.Title
		}
		return a.Finished > b.Finished
	})
	var years []CompletionYear
	for _, e := range entries {
		year := e.Finished[:4]
		if len(years) == 0 || years[len(years)-1].Year != year {
			years = append(years, CompletionYear{Year: year})
		}
		y := &years[len(years)-1]
		y.Entries = append(y.Entries, e)
	}
	return years
}

func normalizeRuns(g *Game) error {
	// A legacy finished date is a single explicit completion. Never infer one from a launch.
	matched := false
	hasCompletion := false
	for i := range g.Playthroughs {
		p := &g.Playthroughs[i]
		switch p.Status {
		case "":
			if p.Kind != "First play" && p.Kind != "Replay" {
				return fmt.Errorf("%s: missing playthrough status", g.ID)
			}
		case "trialled", "playing", "paused", "dropped", "completed", "want-to-play":
		default:
			return fmt.Errorf("%s: invalid playthrough status", g.ID)
		}
		for _, v := range []string{p.Started, p.Finished, p.Date} {
			if _, err := gameDate(v); err != nil {
				return fmt.Errorf("%s: %w", g.ID, err)
			}
		}
		n := min(len(p.Started), len(p.Finished))
		if p.Started[:n] > p.Finished[:n] || p.Hours != nil && *p.Hours < 0 {
			return fmt.Errorf("%s: invalid playthrough dates or hours", g.ID)
		}
		if p.Finished != "" && p.Status != "completed" {
			return fmt.Errorf("%s: review finish on an incomplete playthrough", g.ID)
		}
		if p.Status == "completed" {
			hasCompletion = true
		}
		if p.Status == "completed" && p.Finished == "" {
			fmt.Fprintf(os.Stderr, "review %s: completed playthrough has no completion year\n", g.ID)
		}
		if p.Status == "completed" && p.Finished == g.Finished {
			matched = true
		}
	}
	if g.Status == "completed" && !matched {
		if g.Finished == "" && hasCompletion {
			// Explicit runs supply the dates.
		} else if g.Finished == "" {
			fmt.Fprintf(os.Stderr, "review %s: completion has no date\n", g.ID)
		} else {
			for _, p := range g.Playthroughs {
				if p.Status == "completed" {
					return fmt.Errorf("%s: reconcile legacy finish with playthroughs", g.ID)
				}
			}
			g.Playthroughs = append([]Playthrough{{Status: "completed", Started: g.Started, Finished: g.Finished}}, g.Playthroughs...)
		}
	} else if g.Finished != "" && !matched {
		fmt.Fprintf(os.Stderr, "review %s: finish without completed status\n", g.ID)
	}
	var first string
	for i := range g.Playthroughs {
		p := &g.Playthroughs[i]
		if p.Status != "completed" || p.Finished == "" {
			continue
		}
		if first == "" || p.Finished < first {
			first = p.Finished
		}
	}
	seen := false
	for i := range g.Playthroughs {
		p := &g.Playthroughs[i]
		if p.Status != "completed" || p.Finished == "" {
			continue
		}
		p.Replay = p.Kind == "Replay" || p.Finished != first || seen
		if p.Finished == first {
			seen = true
		}
	}
	return nil
}

type GameArchiveItem struct {
	Kind    string `json:"kind"`
	Date    string `json:"date,omitempty"`
	Spoiler bool   `json:"spoiler,omitempty"`
	Title   string `json:"title,omitempty"`
	Text    string `json:"text,omitempty"`
	File    string `json:"file,omitempty"`
	Alt     string `json:"alt,omitempty"`
	URL     string `json:"-"`
}

func (a GameArchiveItem) DateLabel() string { return gameDateLabel(a.Date) }

func (a GameArchiveItem) IsImage() bool { return a.Kind == "screenshot" || a.Kind == "photo" }

type Game struct {
	Archive      []GameArchiveItem `json:"archive,omitempty"`
	Childhood    bool              `json:"childhood,omitempty"`
	ArchivedCopy string            `json:"archived_copy,omitempty"`
	Ownership    string            `json:"ownership,omitempty"`
	Estimated    bool              `json:"estimated,omitempty"`

	Edition       string             `json:"edition,omitempty"`
	Format        string             `json:"format,omitempty"`
	Playthroughs  []Playthrough      `json:"playthroughs,omitempty"`
	YearHours     map[string]float64 `json:"year_hours,omitempty"`
	PlatformHours map[string]float64 `json:"platform_hours,omitempty"`
	HoursOrigin   string             `json:"-"`
	ActivityYear  string             `json:"-"`

	Threads               []Thread            `json:"-"`
	DisplayID             string              `json:"-"`
	Recent                bool                `json:"-"`
	PlayStyle             string              `json:"-"`
	Genre                 string              `json:"genre,omitempty"`
	Thoughts              string              `json:"thoughts,omitempty"`
	FavoriteMoment        string              `json:"favourite_moment,omitempty"`
	JournalEntry          string              `json:"journal_entry,omitempty"`
	Developer             string              `json:"developer,omitempty"`
	Franchise             string              `json:"franchise,omitempty"`
	OriginalRelease       string              `json:"original_release,omitempty"`
	OriginalReleaseSource string              `json:"original_release_source,omitempty"`
	OriginalReleaseNote   string              `json:"original_release_note,omitempty"`
	Memory                string              `json:"memory,omitempty"`
	ApproxYear            string              `json:"approxYear,omitempty"`
	SortYear              int                 `json:"sortYear,omitempty"`
	Machine               string              `json:"machine,omitempty"`
	MachineLabel          string              `json:"-"`
	HoursNote             string              `json:"hoursNote,omitempty"`
	ID                    string              `json:"id,omitempty"`
	Title                 string              `json:"title"`
	Status                string              `json:"status,omitempty"`
	Platform              string              `json:"platform,omitempty"`
	Source                string              `json:"source,omitempty"`
	Hours                 *float64            `json:"-"`
	Started               string              `json:"started,omitempty"`
	Finished              string              `json:"finished,omitempty"`
	Played                string              `json:"played,omitempty"`
	Rating                *float64            `json:"rating,omitempty"`
	Favorite              bool                `json:"favorite,omitempty"`
	FavoriteRank          int                 `json:"favorite_rank,omitempty"`
	TierRank              int                 `json:"tier_rank,omitempty"`
	Label                 string              `json:"label,omitempty"`
	Notes                 string              `json:"notes,omitempty"`
	ResumeNote            string              `json:"resume_note,omitempty"`
	Artifact              string              `json:"artifact,omitempty"`
	ArtifactAlt           string              `json:"artifact_alt,omitempty"`
	Cover                 string              `json:"cover,omitempty"`
	Portrait              string              `json:"portrait,omitempty"`
	Tracking              *gamestats.Tracking `json:"tracking,omitempty"`
	Imported              bool                `json:"imported,omitempty"`
	PortraitURL           string              `json:"-"`
	Date                  string              `json:"-"`
	DateLabel             string              `json:"-"`
	StartedLabel          string              `json:"-"`
	HoursLabel            string              `json:"-"`
	CoverURL              string              `json:"-"`
	ArtifactURL           string              `json:"-"`
}

type GameCollection struct {
	Games      []Game          `json:"games"`
	Milestones []GameMilestone `json:"milestones,omitempty"`
}

type GameMilestone struct {
	ID           string `json:"id"`
	Date         string `json:"date"`
	SortYear     int    `json:"sortYear"`
	Title        string `json:"title"`
	Hardware     string `json:"hardware"`
	Memory       string `json:"memory,omitempty"`
	Photo        string `json:"photo,omitempty"`
	PhotoAlt     string `json:"photoAlt,omitempty"`
	PhotoCaption string `json:"photoCaption,omitempty"`
	PhotoURL     string `json:"-"`
}

type GameYear struct {
	ID         string
	SortYear   int
	Milestones []GameMilestone
	Year       string
	Games      []Game
	Summary    string
}

type CollectionChartBar struct {
	Label          string
	Count, Percent int
}

// Tokens gives each rated game one visible mark in the rating board.
func (b CollectionChartBar) Tokens() []struct{} {
	return make([]struct{}, max(0, b.Count))
}

type GameRatingGroup struct {
	Label, Average string
	Count          int
}

type GameTier struct {
	Grade, Label string
	Count        int
}

func (t GameTier) Tokens() []struct{} { return make([]struct{}, max(0, t.Count)) }
func gameTier(rating *float64) GameTier {
	if rating == nil {
		return GameTier{}
	}
	switch {
	case *rating == 5:
		return GameTier{Grade: "S", Label: "The GOAT"}
	case *rating == 4.5:
		return GameTier{Grade: "A", Label: "Lives rent-free"}
	case *rating == 4:
		return GameTier{Grade: "B", Label: "Certified banger"}
	case *rating >= 3:
		return GameTier{Grade: "C", Label: "Had a good time"}
	case *rating >= 2:
		return GameTier{Grade: "D", Label: "It sure was a game"}
	default:
		return GameTier{Grade: "F", Label: "Uninstall immediately"}
	}
}
func (g Game) CompletionLabel() string {
	n := 0
	for _, run := range g.Playthroughs {
		if run.Status == "completed" {
			n++
		}
	}
	if g.Status != "completed" {
		return ""
	}
	if n == 2 {
		return "Completed twice"
	}
	if n > 2 {
		return fmt.Sprintf("Completed %d times", n)
	}
	return "Completed"
}

func (g Game) Tier() GameTier        { return gameTier(g.Rating) }
func (b Book) Tier() GameTier        { return gameTier(b.Rating) }
func (GameStats) RatingUnit() string { return "games" }
func (GameStats) RatingItem() string { return "game" }
func (BookStats) RatingUnit() string { return "books" }
func (BookStats) RatingItem() string { return "book" }
func gameTierHistogram(ratings []int) []GameTier {
	tiers := []GameTier{{Grade: "S", Label: "The GOAT"}, {Grade: "A", Label: "Lives rent-free"}, {Grade: "B", Label: "Certified banger"}, {Grade: "C", Label: "Had a good time"}, {Grade: "D", Label: "It sure was a game"}, {Grade: "F", Label: "Uninstall immediately"}}
	for i, count := range ratings {
		score := float64(i) / 2
		grade := gameTier(&score).Grade
		for j := range tiers {
			if tiers[j].Grade == grade {
				tiers[j].Count += count
				break
			}
		}
	}
	return tiers
}

type GameStats struct {
	CompletedRuns                               int
	Tiers                                       []GameTier
	TrophyIcon                                  string
	AverageLabel, Since                         string
	HighestRated, MostPlayed, Recent, Favorites []Game
	Franchises                                  []GameRatingGroup
	Played, Completed, Playing, Backlog, Rated  int
	HoursLabel                                  string
	Years, Ratings, Genres                      []CollectionChartBar
}

type GameIntent struct {
	Status      string `json:"status,omitempty"`
	PlayStyle   string `json:"play_style,omitempty"`
	Wanted      bool   `json:"wanted,omitempty"`
	Dropped     bool   `json:"dropped,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
}
type GameIntentions struct {
	ExcludedTitles []string              `json:"excluded_titles,omitempty"`
	Games          map[string]GameIntent `json:"games"`
	Planned        []Game                `json:"planned,omitempty"`
}

type GamesPageData struct {
	Wanted, Dropped, OpenEnded []Game
	Stats                      GameStats
	PageType, Title, BasePath  string
	Playing, Undated, Backlog  []Game
	Playtime                   []Game
	Years                      []GameYear
}

// OnHold is a view of the unique playtime records, not a manual status change.
func (data GamesPageData) OnHold() []Game {
	active := make(map[string]bool, len(data.Playing))
	for _, g := range data.Playing {
		active[g.ID] = true
	}
	var held []Game
	for _, g := range data.Playtime {
		if active[g.ID] || g.Status == "completed" || g.Status == "dropped" || g.Status == "wanted" {
			continue
		}
		completed := false
		for _, run := range g.Playthroughs {
			if run.Status == "completed" {
				completed = true
				break
			}
		}
		if !completed {
			held = append(held, g)
		}
	}
	return held
}

type Book struct {
	Favorite bool   `json:"favorite,omitempty"`
	Edition  string `json:"edition,omitempty"`

	Threads  []Thread `json:"-"`
	Started  string   `json:"started,omitempty"`
	Finished string   `json:"finished,omitempty"`
	Pages    *int     `json:"pages,omitempty"`
	Rating   *float64 `json:"rating,omitempty"`
	ID       string   `json:"id,omitempty"`
	Title    string   `json:"title"`
	Author   string   `json:"author"`
	Status   string   `json:"status"`
	Notes    string   `json:"notes,omitempty"`
	Cover    string   `json:"cover,omitempty"`
	CoverURL string   `json:"-"`
}

type BookCollection struct {
	Books []Book `json:"books"`
}

type BookStats struct {
	Tiers                                  []GameTier
	Read, Reading, Planned, Authors, Rated int
	AverageLabel                           string
	PagesRead, BooksWithPages              int
	AuthorCounts, Years, Ratings           []CollectionChartBar
}

type BooksPageData struct {
	Stats                     BookStats
	PageType, Title, BasePath string
	Reading, Read, Planned    []Book
}

func (b BooksPageData) Favorites() (out []Book) {
	for _, shelf := range [][]Book{b.Read, b.Reading, b.Planned} {
		for _, book := range shelf {
			if book.Favorite {
				out = append(out, book)
			}
		}
	}
	return
}

func loadBooks(path string) (BooksPageData, error) {
	data := BooksPageData{PageType: "books", Title: "books", BasePath: basePath}
	raw, err := os.ReadFile(path)
	if err != nil {
		return data, err
	}
	var collection BookCollection
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&collection); err != nil {
		return data, err
	}
	seen := map[string]bool{}
	validID := regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	for i, book := range collection.Books {
		if book.ID == "" {
			book.ID = generateSlug(book.Title)
		}
		if !validID.MatchString(book.ID) || seen[book.ID] || strings.TrimSpace(book.Title) == "" {
			return data, fmt.Errorf("book %d needs a unique lowercase slug id and title", i+1)
		}
		if !validRating(book.Rating) {
			return data, fmt.Errorf("%s: rating must be 0 to 5 in half-star steps", book.ID)
		}
		if book.Pages != nil && *book.Pages <= 0 {
			return data, fmt.Errorf("%s: pages must be positive when known", book.ID)
		}
		for _, date := range []string{book.Started, book.Finished} {
			if _, err := gameDate(date); err != nil {
				return data, fmt.Errorf("%s: %w", book.ID, err)
			}
		}
		if book.Started != "" && book.Finished != "" {
			precision := min(len(book.Started), len(book.Finished))
			if book.Finished[:precision] < book.Started[:precision] {
				return data, fmt.Errorf("%s: finished precedes started", book.ID)
			}
		}
		seen[book.ID] = true
		if book.Cover != "" {
			book.CoverURL = basePath + book.Cover
		}
		switch book.Status {
		case "reading":
			data.Reading = append(data.Reading, book)
		case "read":
			data.Read = append(data.Read, book)
		case "planned":
			data.Planned = append(data.Planned, book)
		default:
			return data, fmt.Errorf("%s: invalid book status %q", book.ID, book.Status)
		}
	}
	data.Stats = summarizeBooks(data)
	return data, nil
}

func (b Book) StartedLabel() string  { return gameDateLabel(b.Started) }
func (b Book) FinishedLabel() string { return gameDateLabel(b.Finished) }

func summarizeBooks(data BooksPageData) BookStats {
	stats := BookStats{Read: len(data.Read), Reading: len(data.Reading), Planned: len(data.Planned), AverageLabel: "—"}
	authors, years := map[string]int{}, map[string]int{}
	ratings := make([]int, 11)
	ratingSum := 0.0
	for _, shelf := range [][]Book{data.Read, data.Reading, data.Planned} {
		for _, book := range shelf {
			if author := strings.TrimSpace(book.Author); author != "" {
				authors[author]++
			}
			if book.Rating != nil {
				stats.Rated++
				ratingSum += *book.Rating
				ratings[int(*book.Rating*2)]++
			}
			if book.Status == "read" {
				if book.Finished != "" {
					years[book.Finished[:4]]++
				}
				if book.Pages != nil {
					stats.PagesRead += *book.Pages
					stats.BooksWithPages++
				}
			}
		}
	}
	stats.Authors = len(authors)
	if stats.Rated > 0 {
		stats.AverageLabel = strconv.FormatFloat(ratingSum/float64(stats.Rated), 'f', 2, 64)
	}
	for author, count := range authors {
		stats.AuthorCounts = append(stats.AuthorCounts, CollectionChartBar{Label: author, Count: count})
	}
	sort.Slice(stats.AuthorCounts, func(i, j int) bool {
		a, b := stats.AuthorCounts[i], stats.AuthorCounts[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Label < b.Label
	})
	if len(stats.AuthorCounts) > 5 {
		stats.AuthorCounts = stats.AuthorCounts[:5]
	}
	if len(stats.AuthorCounts) > 0 {
		maxCount := stats.AuthorCounts[0].Count
		for i := range stats.AuthorCounts {
			stats.AuthorCounts[i].Percent = int(math.Round(float64(stats.AuthorCounts[i].Count) * 100 / float64(maxCount)))
		}
	}
	maxYear := 0
	for year, count := range years {
		stats.Years = append(stats.Years, CollectionChartBar{Label: year, Count: count})
		if count > maxYear {
			maxYear = count
		}
	}
	sort.Slice(stats.Years, func(i, j int) bool { return stats.Years[i].Label < stats.Years[j].Label })
	for i := range stats.Years {
		stats.Years[i].Percent = int(math.Round(float64(stats.Years[i].Count) * 100 / float64(maxYear)))
	}
	stats.Ratings = ratingHistogram(ratings)
	stats.Tiers = gameTierHistogram(ratings)
	return stats
}

func gameDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{"2006", "2006-01", "2006-01-02"} {
		if date, err := time.Parse(layout, value); err == nil && date.Year() > 0 {
			return date, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q: use YYYY, YYYY-MM or YYYY-MM-DD", value)
}

func gameDateLabel(value string) string {
	if value == "" {
		return ""
	}
	date, _ := gameDate(value)
	if len(value) == 4 {
		return value
	}
	if len(value) == 7 {
		return strings.ToLower(date.Format("Jan 2006"))
	}
	return strings.ToLower(date.Format("2 Jan 2006"))
}

func loadGames(path string) (GamesPageData, error) {
	data := GamesPageData{PageType: "games", Title: "games", BasePath: basePath}
	raw, err := os.ReadFile(path)
	if err != nil {
		return data, err
	}
	var collection GameCollection
	// Reject misspelled fields rather than silently losing a manually recorded fact.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&collection); err != nil {
		return data, err
	}
	if !json.Valid(raw) {
		return data, fmt.Errorf("invalid games JSON")
	}
	stats, statsErr := gamestats.Read(filepath.Join(filepath.Dir(path), "game-stats.json"))
	if statsErr != nil {
		fmt.Fprintf(os.Stderr, "warning: game stats unavailable: %v\n", statsErr)
		stats = gamestats.Cache{}
	}
	machines := map[string]string{}
	for i := range collection.Milestones {
		m := &collection.Milestones[i]
		if m.ID == "" || machines[m.ID] != "" || m.SortYear <= 0 || m.Date == "" || m.Title == "" {
			return data, fmt.Errorf("invalid hardware milestone %q", m.ID)
		}
		machines[m.ID] = m.Title
		if m.Photo != "" {
			if !strings.HasPrefix(m.Photo, "images/") || strings.Contains(m.Photo, "..") || strings.ContainsAny(m.Photo, `\?#`) {
				return data, fmt.Errorf("milestone photo must be a local images/ path")
			}
			m.PhotoURL = basePath + m.Photo
		}
	}
	seen := map[string]bool{}
	validID := regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	for i := range collection.Games {
		g := &collection.Games[i]
		if g.ID == "" {
			g.ID = generateSlug(g.Title)
		}
		if !validID.MatchString(g.ID) || seen[g.ID] || strings.TrimSpace(g.Title) == "" {
			return data, fmt.Errorf("game %d needs a unique lowercase slug id and title", i+1)
		}
		seen[g.ID] = true
		if g.Status == "" {
			g.Status = "played"
		}
		switch g.Status {
		case "playing", "completed", "paused", "dropped", "played", "unidentified", "trialled", "want-to-play", "wanted", "unknown":
		default:
			return data, fmt.Errorf("%s: invalid history status %q", g.ID, g.Status)
		}
		if err := validateGameRelease(*g); err != nil {
			return data, err
		}
		for _, value := range []string{g.Started, g.Finished, g.Played} {
			if _, err := gameDate(value); err != nil {
				return data, fmt.Errorf("%s: %w", g.ID, err)
			}
		}
		// Compare only shared precision: a year alone does not imply January 1.
		if g.Started != "" && g.Finished != "" {
			n := min(len(g.Started), len(g.Finished))
			if g.Finished[:n] < g.Started[:n] {
				return data, fmt.Errorf("%s: finished precedes started", g.ID)
			}
		}
		if g.Machine != "" {
			g.MachineLabel = machines[g.Machine]
			if g.MachineLabel == "" {
				return data, fmt.Errorf("%s: unknown machine %q", g.ID, g.Machine)
			}
		}
		if g.SortYear < 0 {
			return data, fmt.Errorf("%s: negative sort year", g.ID)
		}
		g.Hours = stats[g.ID].TotalHours()
		// A remembered duration must never become a measured total.
		if g.HoursNote != "" {
			g.Hours = nil
		}
		g.HoursLabel = ""
		if g.Hours != nil {
			if *g.Hours < 0 {
				return data, fmt.Errorf("%s: hours cannot be negative", g.ID)
			}
			g.HoursLabel = formatPlaytime(*g.Hours)
		}
		if !validRating(g.Rating) {
			return data, fmt.Errorf("%s: rating must be 0 to 5 in half-star steps", g.ID)
		}
		for _, artwork := range []string{g.Cover, g.Portrait, g.Artifact} {
			if artwork != "" && (!strings.HasPrefix(artwork, "images/") || strings.Contains(artwork, "..") || strings.ContainsAny(artwork, `\?#`)) {
				return data, fmt.Errorf("%s: artwork must be a local images/ path", g.ID)
			}
		}
		if g.Cover != "" {
			g.CoverURL = basePath + g.Cover
		}
		if g.Portrait != "" {
			g.PortraitURL = basePath + g.Portrait
		}
		if g.Artifact != "" {
			g.ArtifactURL = basePath + g.Artifact

		}

		g.Date = g.Finished
		if g.Date == "" {
			g.Date = g.Played
		}
		if g.Date == "" {
			g.Date = g.Started
		}
		g.DateLabel = gameDateLabel(g.Date)
		if g.ApproxYear != "" {
			g.DateLabel = g.ApproxYear
		}
		g.StartedLabel = gameDateLabel(g.Started)
	}
	games := collection.Games
	sort.SliceStable(games, func(i, j int) bool { return games[i].Date > games[j].Date })
	addGroup := func(label string, key int) *GameYear {
		for i := range data.Years {
			if data.Years[i].Year == label {
				return &data.Years[i]
			}
		}
		data.Years = append(data.Years, GameYear{Year: label, ID: generateSlug(label), SortYear: key})
		return &data.Years[len(data.Years)-1]
	}
	for _, g := range games {
		if g.Status == "playing" {
			data.Playing = append(data.Playing, g)
			continue
		}
		if g.ApproxYear != "" {
			if g.SortYear == 0 {
				data.Undated = append(data.Undated, g)
				continue
			}
			group := addGroup(g.ApproxYear, g.SortYear)
			group.Games = append(group.Games, g)
			continue
		}
		if g.Date == "" {
			data.Undated = append(data.Undated, g)
			continue
		}
		year := g.Date[:4]
		key, _ := strconv.Atoi(year)
		group := addGroup(year, key)
		group.Games = append(group.Games, g)
	}
	for _, m := range collection.Milestones {
		label := m.Date
		if len(m.Date) == 10 && m.Date[4] == '-' {
			label = m.Date[:4]
		}
		group := addGroup(label, m.SortYear)
		group.Milestones = append(group.Milestones, m)
	}
	sort.SliceStable(data.Years, func(i, j int) bool { return data.Years[i].SortYear > data.Years[j].SortYear })
	backlogPath := filepath.Join(filepath.Dir(path), "games-backlog.json")
	backlogRaw, err := os.ReadFile(backlogPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return data, err
	}
	if err == nil {
		var backlog []Game
		decoder := json.NewDecoder(bytes.NewReader(backlogRaw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&backlog); err != nil {
			return data, fmt.Errorf("backlog: %w", err)
		}
		for i, g := range backlog {
			if g.ID == "" {
				g.ID = generateSlug(g.Title)
			}
			if !validID.MatchString(g.ID) || seen[g.ID] || strings.TrimSpace(g.Title) == "" {
				return data, fmt.Errorf("backlog game %d needs a unique lowercase slug id and title", i+1)
			}
			seen[g.ID] = true
			if !validRating(g.Rating) {
				return data, fmt.Errorf("%s: rating must be 0 to 5 in half-star steps", g.ID)
			}
			if err := validateGameRelease(g); err != nil {
				return data, err
			}
			if g.Status == "" {
				g.Status = "backlog"
			}
			for _, artwork := range []string{g.Cover, g.Portrait, g.Artifact} {
				if artwork != "" && (!strings.HasPrefix(artwork, "images/") || strings.Contains(artwork, "..") || strings.ContainsAny(artwork, `\?#`)) {
					return data, fmt.Errorf("%s: artwork must be a local images/ path", g.ID)
				}
			}
			if g.Cover != "" {
				g.CoverURL = basePath + g.Cover
			}
			if g.Portrait != "" {
				g.PortraitURL = basePath + g.Portrait
			}
			if g.Artifact != "" {
				g.ArtifactURL = basePath + g.Artifact

			}
			g.Hours = stats[g.ID].TotalHours()
			if g.Hours != nil {
				g.HoursLabel = formatPlaytime(*g.Hours)
			}
			data.Backlog = append(data.Backlog, g)
		}
	}
	for _, shelf := range [][]Game{data.Playing, data.Undated, data.Backlog} {
		if err := prepareHistory(shelf, stats); err != nil {
			return data, err
		}
	}
	for _, year := range data.Years {
		if err := prepareHistory(year.Games, stats); err != nil {
			return data, err
		}
	}
	if err := applyGameIntentions(&data, filepath.Dir(path), stats, time.Now()); err != nil {
		return data, err
	}
	for i := range data.Years {
		year := &data.Years[i]
		if n := len(year.Games); n > 0 {
			year.Summary = fmt.Sprintf("%d game%s", n, plural(n))
		}
	}
	data.Stats = summarizeGames(data)
	data.Stats.Playing = len(data.Playing)
	for _, g := range data.Playing {
		if g.Status == "playing" {
			data.Stats.Played++
		}
	}
	return data, nil
}

// summarizeGames uses unique personal records, never release dates or provider IDs.
func summarizeGames(data GamesPageData) GameStats {
	stats := GameStats{TrophyIcon: basePath + "images/icons/laurels-trophy.svg"}
	ratingSum := 0.0
	bestRating, mostHours := -1.0, 0.0
	latest := ""
	type average struct {
		sum   float64
		count int
	}
	franchises := map[string]average{}
	genres := map[string]int{}
	seen := map[string]bool{}
	ratings := make([]int, 11)
	hours := 0.0
	add := func(g Game) {
		if seen[g.ID] {
			return
		}
		seen[g.ID] = true
		// Shelf placement must not erase the earliest remembered play date.
		year := ""
		if len(g.Date) >= 4 {
			year = g.Date[:4]
		}
		if g.SortYear > 0 {
			year = strconv.Itoa(g.SortYear)
		}
		if year != "" && (stats.Since == "" || year < stats.Since) {
			stats.Since = year
		}
		if g.Favorite {
			stats.Favorites = append(stats.Favorites, g)
		}
		completed := 0
		for _, run := range g.Playthroughs {
			if run.Status == "completed" {
				completed++
			}
		}
		if completed > 0 || g.Status == "completed" {
			stats.Completed++
		}
		stats.CompletedRuns += completed
		switch g.Status {
		case "backlog":
			stats.Backlog++
		case "playing":
			stats.Playing++
		case "completed":
			stats.Played++
		case "played", "paused", "dropped", "unidentified", "open-ended":
			stats.Played++
		}
		if g.Status != "backlog" {
			genre := strings.TrimSpace(g.Genre)
			if genre == "" {
				genre = "Unknown"
			}
			genres[genre]++
			if g.Rating != nil {
				if *g.Rating > bestRating {
					bestRating = *g.Rating
					stats.HighestRated = nil
				}
				if *g.Rating == bestRating {
					stats.HighestRated = append(stats.HighestRated, g)
				}
			}
			if g.Hours != nil && *g.Hours > 0 {
				if *g.Hours > mostHours {
					mostHours = *g.Hours
					stats.MostPlayed = nil
				}
				if *g.Hours == mostHours {
					stats.MostPlayed = append(stats.MostPlayed, g)
				}
			}
			if g.Status == "completed" && g.Finished != "" {
				comparison := g.Finished
				old := latest
				n := min(len(comparison), len(old))
				if latest == "" || comparison[:n] > old[:n] {
					latest = comparison
					stats.Recent = nil
				}
				n = min(len(comparison), len(latest))
				if comparison[:n] == latest[:n] {
					stats.Recent = append(stats.Recent, g)
				}
			}
		}
		if g.Hours != nil {
			hours += *g.Hours
		}
		if g.Rating != nil {
			ratingSum += *g.Rating
			if g.Franchise != "" {
				a := franchises[g.Franchise]
				a.sum += *g.Rating
				a.count++
				franchises[g.Franchise] = a
			}
			stats.Rated++
			ratings[int(*g.Rating*2)]++
		}
	}

	for _, year := range data.Years {
		for _, g := range year.Games {
			add(g)
		}
	}
	for _, g := range data.Undated {
		add(g)
	}
	for _, shelf := range [][]Game{data.Backlog, data.Dropped, data.OpenEnded} {
		for _, g := range shelf {
			add(g)
		}
	}
	for _, g := range data.Playing {
		add(g)
	}

	sort.SliceStable(stats.Favorites, func(i, j int) bool {
		return stats.Favorites[i].FavoriteRank < stats.Favorites[j].FavoriteRank
	})
	stats.HoursLabel = formatPlaytime(hours)
	maxYear := 0
	for i := len(data.Years) - 1; i >= 0; i-- {
		year := data.Years[i]
		count := len(year.Games)
		if count == 0 {
			continue
		}
		if count > maxYear {
			maxYear = count
		}
		stats.Years = append(stats.Years, CollectionChartBar{Label: year.Year, Count: count})
	}
	for i := range stats.Years {
		if maxYear > 0 {
			stats.Years[i].Percent = int(math.Round(float64(stats.Years[i].Count) * 100 / float64(maxYear)))
		}
	}
	stats.Ratings = ratingHistogram(ratings)
	stats.Tiers = gameTierHistogram(ratings)
	if stats.Rated > 0 {
		stats.AverageLabel = strconv.FormatFloat(ratingSum/float64(stats.Rated), 'f', 2, 64)
	}
	if stats.Since == "" && len(stats.Years) > 0 {
		stats.Since = stats.Years[0].Label
	}
	names := make([]string, 0, len(franchises))
	for name, a := range franchises {
		if a.count >= 2 {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := franchises[names[i]], franchises[names[j]]
		if a.sum/float64(a.count) == b.sum/float64(b.count) {
			return names[i] < names[j]
		}
		return a.sum/float64(a.count) > b.sum/float64(b.count)
	})
	for _, name := range names {
		a := franchises[name]
		stats.Franchises = append(stats.Franchises, GameRatingGroup{name, strconv.FormatFloat(a.sum/float64(a.count), 'f', 2, 64), a.count})
	}
	maxGenre := 0
	for label, count := range genres {
		stats.Genres = append(stats.Genres, CollectionChartBar{Label: label, Count: count})
		if count > maxGenre {
			maxGenre = count
		}
	}
	sort.Slice(stats.Genres, func(i, j int) bool {
		if stats.Genres[i].Count == stats.Genres[j].Count {
			return stats.Genres[i].Label < stats.Genres[j].Label
		}
		return stats.Genres[i].Count > stats.Genres[j].Count
	})
	for i := range stats.Genres {
		stats.Genres[i].Percent = int(math.Round(float64(stats.Genres[i].Count) * 100 / float64(maxGenre)))
	}

	return stats
}

func ratingHistogram(ratings []int) []CollectionChartBar {
	maxRating := 0
	for _, count := range ratings {
		if count > maxRating {
			maxRating = count
		}
	}
	bars := make([]CollectionChartBar, 0, len(ratings))
	for i, count := range ratings {
		bar := CollectionChartBar{Label: strconv.FormatFloat(float64(i)/2, 'f', -1, 64), Count: count}
		if maxRating > 0 {
			bar.Percent = int(math.Round(float64(count) * 100 / float64(maxRating)))
		}
		bars = append(bars, bar)
	}
	return bars
}

// Configuration
var (
	contentDir      = "content"
	postsDir        = filepath.Join(contentDir, "posts")
	journalDir      = filepath.Join(contentDir, "journal")
	photosDir       = filepath.Join(contentDir, "photos")
	imagesDir       = filepath.Join(contentDir, "images")
	outputDir       = "public"
	templatesDir    = "templates"
	staticDir       = "static"
	publicImagesDir = filepath.Join(outputDir, "images")
	basePath        = getBasePath()
)

// getBasePath returns the base path for assets and links
// Reads from BASE_PATH environment variable, defaults to "/"
// For GitHub Pages project sites, set BASE_PATH="/repo-name/"
func getBasePath() string {
	path := os.Getenv("BASE_PATH")
	if path == "" {
		return "/"
	}
	// Ensure it starts and ends with /
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path = path + "/"
	}
	return path
}

// Post represents an essay stored in content/posts.
type Post struct {
	Description string `json:"description,omitempty"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Category    string `json:"category"`
	Slug        string `json:"slug"`
	IsDraft     bool   `json:"is_draft"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// Frontmatter represents the YAML frontmatter in markdown files
type Frontmatter struct {
	Description string
	Title       string
	Category    string
	Date        string
	Slug        string
	IsDraft     bool
}

// JournalEntry is a short, title-optional note that lives directly on the timeline.
type JournalEntry struct {
	ID           string
	Title        string
	Content      template.HTML
	Date         time.Time
	DateISO      string
	Day          string
	Month        string
	Weekday      string
	WeekdayShort string
	Year         int
	TimeLabel    string
	Mood         string
	Tags         []string
	Image        string
	ImageAlt     string
	ImageCaption string
	IsDraft      bool
}

// TimelineItem lets short notes and longer essays share one chronology.
type TimelineItem struct {
	Kind         string
	Title        string
	Date         time.Time
	DateISO      string
	Day          string
	Month        string
	Weekday      string
	WeekdayShort string
	Year         int
	TimeLabel    string
	Content      template.HTML
	Mood         string
	Tags         []string
	Image        string
	ImageAlt     string
	ImageCaption string
	ArchiveNo    string
}

type TimelineMonth struct {
	ID, Label string
	Items     []TimelineItem
}

type TimelineYear struct {
	Months []TimelineMonth
	Year   int
	Items  []TimelineItem
}

type PhotoEntry struct {
	Threads     []Thread `json:"-"`
	Title       string
	Slug        string
	Date        time.Time
	DateISO     string
	DateLabel   string
	Day         string
	Month       string
	MonthLong   string
	MonthNumber int
	Year        int
	Image       string
	ImageAlt    string
	Caption     string
	ArchiveNo   string
	IsDraft     bool
}

type PhotoMonth struct {
	Name   string
	Number int
	Photos []PhotoEntry
}

type PhotoYear struct {
	Year   int
	Months []PhotoMonth
}

// Template data structures

// Threads use only published records. A reference never supplies its own URL,
// title, image or provider identifier.
type ThreadLink struct {
	Kind, Title, URL, Cover string
}

type Thread struct {
	Title string
	Links []ThreadLink
}

func connectThreads(raw []byte, posts []PostTemplateData, games GamesPageData, books BooksPageData, photos []PhotoEntry) error {
	var groups []struct {
		Title   string
		Entries []string
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return err
	}
	links := make(map[string]ThreadLink)
	targets := make(map[string][]*[]Thread)
	add := func(key string, link ThreadLink, target *[]Thread) {
		links[key] = link
		targets[key] = append(targets[key], target)
	}
	for i := range posts {
		p := &posts[i]
		if !p.IsDraft {
			key := "essays/" + p.Slug
			add(key, ThreadLink{"essay", p.Title, basePath + key + "/", ""}, &p.Threads)
		}
	}
	for i := range photos {
		p := &photos[i]
		key := "photos/" + p.Slug
		add(key, ThreadLink{"photo", p.Title, basePath + key + "/", ""}, &p.Threads)
	}
	for _, shelf := range [][]Book{books.Read, books.Reading, books.Planned} {
		for i := range shelf {
			b := &shelf[i]
			add("books/"+b.ID, ThreadLink{"book", b.Title, basePath + "books/#book-" + b.ID, b.CoverURL}, &b.Threads)
		}
	}
	// Register the temporary playing card first so the permanent card wins.
	shelves := [][]Game{games.Playing, games.Backlog, games.Wanted, games.OpenEnded, games.Dropped, games.Undated}
	for _, year := range games.Years {
		shelves = append(shelves, year.Games)
	}
	for _, shelf := range shelves {
		for i := range shelf {
			g := &shelf[i]
			id := g.DisplayID
			if id == "" {
				id = "game-" + g.ID
			}
			add("games/"+g.ID, ThreadLink{"game", g.Title, basePath + "games/#" + id, g.PortraitURL}, &g.Threads)
		}
	}
	for _, group := range groups {
		if strings.TrimSpace(group.Title) == "" || len(group.Entries) < 2 {
			return errors.New("each thread needs a title and at least two entries")
		}
		seen := map[string]bool{}
		for _, key := range group.Entries {
			if seen[key] || len(targets[key]) == 0 {
				return fmt.Errorf("%s: duplicate or unpublished entry %q", group.Title, key)
			}
			seen[key] = true
		}
		for _, key := range group.Entries {
			thread := Thread{Title: group.Title}
			for _, other := range group.Entries {
				if other != key {
					thread.Links = append(thread.Links, links[other])
				}
			}
			for _, target := range targets[key] {
				*target = append(*target, thread)
			}
		}
	}
	return nil
}

type EssaysPageData struct {
	PageType      string
	Title         string
	BasePath      string
	Essays        []PostTemplateData
	GroupedEssays []YearGroup
}

type NotesPageData struct {
	PageType string
	BasePath string
	Notes    []JournalEntry
}

type YearGroup struct {
	Year  string
	Count int
	Posts []PostTemplateData
}

type EssayHeading struct {
	ID, Label  string
	Subsection bool
}

type PostTemplateData struct {
	Threads      []Thread `json:"-"`
	Description  string
	Outline      []EssayHeading
	Title        string
	Slug         string
	DateLabel    string
	DateISO      string
	Day          string
	Month        string
	Weekday      string
	WeekdayShort string
	Year         int
	Category     string
	Content      template.HTML
	ReadingTime  int
	IsDraft      bool
	CreatedAt    time.Time
	ArchiveNo    string
}

type PostPageData struct {
	PageType string
	Title    string
	BasePath string
	Post     PostTemplateData
}

type AboutPageData struct {
	PageType string
	Title    string
	BasePath string
}

type MetaPageData struct {
	PageType  string
	Title     string
	BasePath  string
	BuildYear int
	BuildTime string
}

type PhotosPageData struct {
	PageType string
	Title    string
	BasePath string
	Years    []PhotoYear
}

type PhotoPageData struct {
	PageType string
	Title    string
	BasePath string
	Photo    PhotoEntry
}

// plural returns "s" if count is not 1, empty string otherwise
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// validateDirectories checks that required directories exist
func validateDirectories() error {
	if _, err := os.Stat(templatesDir); os.IsNotExist(err) {
		return fmt.Errorf("templates directory not found: %s", templatesDir)
	}
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		return fmt.Errorf("static directory not found: %s", staticDir)
	}
	return nil
}

func main() {
	buildStart := time.Now()
	fmt.Println("▓▓ SITE GENERATOR V1.0")
	fmt.Println("▓▓ INITIALIZING...")
	fmt.Println()

	// Validate directories exist
	if err := validateDirectories(); err != nil {
		fmt.Printf("▓▓ ERROR: %v\n", err)
		os.Exit(1)
	}

	// Ensure output directory exists and is writable
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		fmt.Printf("▓▓ ERROR: cannot prepare workspace: %v\n", err)
		os.Exit(1)
	}

	// Load templates
	templates, err := loadTemplates()
	if err != nil {
		fmt.Printf("▓▓ ERROR: template load failed: %v\n", err)
		os.Exit(1)
	}

	// Find all markdown files
	markdownFiles, err := findMarkdownFiles(postsDir)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Printf("A note: difficulty in scanning the repository: %v\n", err)
		}
		markdownFiles = []string{}
	}

	// Filter out README files and invalid paths
	var postFiles []string
	for _, file := range markdownFiles {
		if strings.Contains(file, "README.md") || strings.Contains(filepath.Base(file), "README") {
			continue
		}
		if _, err := os.Stat(file); err == nil {
			postFiles = append(postFiles, file)
		}
	}

	if len(postFiles) > 0 {
		fmt.Printf("▓▓ LOADING %d POST%s...\n", len(postFiles), strings.ToUpper(plural(len(postFiles))))
	}

	// Process all essays
	var posts []Post
	for _, filePath := range postFiles {
		post, err := processPostFile(filePath)
		if err != nil {
			continue // Silently skip invalid files
		}
		if post != nil && post.Title != "" {
			posts = append(posts, *post)
		}
	}

	// Sort by created_at descending (newest first)
	sort.Slice(posts, func(i, j int) bool {
		dateI, _ := time.Parse(time.RFC3339, posts[i].CreatedAt)
		dateJ, _ := time.Parse(time.RFC3339, posts[j].CreatedAt)
		return dateI.After(dateJ)
	})

	if len(posts) > 0 {
		fmt.Printf("▓▓ PROCESSED %d POST%s\n", len(posts), strings.ToUpper(plural(len(posts))))
	}

	// Convert essays to template data
	postTemplateData := make([]PostTemplateData, 0, len(posts))
	for _, post := range posts {
		if post.IsDraft {
			continue // Skip drafts in static site
		}
		createdAt, _ := time.Parse(time.RFC3339, post.CreatedAt)
		dateLabel := formatDate(post.CreatedAt)
		readingTime := calculateReadingTime(post.Content)
		postTemplateData = append(postTemplateData, PostTemplateData{
			Title:        post.Title,
			Description:  post.Description,
			Slug:         post.Slug,
			DateLabel:    dateLabel,
			DateISO:      createdAt.Format("2006-01-02"),
			Day:          createdAt.Format("02"),
			Month:        createdAt.Format("Jan"),
			Weekday:      strings.ToLower(createdAt.Format("Monday")),
			WeekdayShort: strings.ToLower(createdAt.Format("Mon")),
			Year:         createdAt.Year(),
			Category:     post.Category,
			Content:      template.HTML(post.Content),
			ReadingTime:  readingTime,
			IsDraft:      post.IsDraft,
			CreatedAt:    createdAt,
		})
	}
	assignPostArchiveNumbers(postTemplateData)

	// Group essays by year
	groupedEssays := groupPostsByYear(postTemplateData)

	photos, err := loadPhotos(photosDir)
	if err != nil && !os.IsNotExist(err) {
		fmt.Printf("▓▓ WARNING: photos could not be loaded: %v\n", err)
	}

	games, err := loadGames(filepath.Join(contentDir, "games.json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "games: %v\n", err)
		os.Exit(1)
	}
	books, err := loadBooks(filepath.Join(contentDir, "books.json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "books: %v\n", err)
		os.Exit(1)
	}
	if err := writeTemplate(templates, "games.html", filepath.Join(outputDir, "games", "index.html"), games); err != nil {
		fmt.Fprintf(os.Stderr, "games: %v\n", err)
		os.Exit(1)
	}
	if err := writeTemplate(templates, "books.html", filepath.Join(outputDir, "books", "index.html"), books); err != nil {
		fmt.Fprintf(os.Stderr, "books: %v\n", err)
		os.Exit(1)
	}

	maps := AboutPageData{PageType: "maps", Title: "Madras Tramways", BasePath: basePath}
	if err := writeTemplate(templates, "maps.html", filepath.Join(outputDir, "madras-tramways", "index.html"), maps); err != nil {
		fmt.Fprintf(os.Stderr, "maps: %v\n", err)
		os.Exit(1)
	}

	for _, page := range []struct{ name, path string }{{"map-library.html", "maps"}, {"chennai-transit.html", "chennai-transit"}, {"tamil-nadu-rail.html", "tamil-nadu-rail"}} {
		if err := writeTemplate(templates, page.name, filepath.Join(outputDir, page.path, "index.html"), maps); err != nil {
			fmt.Fprintf(os.Stderr, "maps: %v\n", err)
			os.Exit(1)
		}
	}

	// Generate pages
	fmt.Println("▓▓ GENERATING PAGES...")
	if err := generateEssaysPage(templates, postTemplateData, groupedEssays, games.Playing, photos); err != nil {
		fmt.Printf("▓▓ ERROR: essays page failed: %v\n", err)
	}
	if err := generateNotesPage(templates); err != nil {
		fmt.Fprintf(os.Stderr, "notes: %v\n", err)
		os.Exit(1)
	}

	for _, post := range postTemplateData {
		if err := generatePostPage(templates, post); err != nil {
			continue // Skip failed pages silently
		}
	}

	if err := generateAboutPage(templates); err != nil {
		fmt.Printf("▓▓ ERROR: about page failed: %v\n", err)
	}

	if err := generatePhotosPage(templates, photos); err != nil {
		fmt.Printf("▓▓ ERROR: photos page failed: %v\n", err)
	}
	for _, photo := range photos {
		if err := generatePhotoPage(templates, photo); err != nil {
			fmt.Printf("▓▓ ERROR: photo page %s failed: %v\n", photo.Slug, err)
		}
	}

	buildDuration := time.Since(buildStart)
	if err := generateMetaPage(templates, buildDuration); err != nil {
		fmt.Printf("▓▓ ERROR: meta page failed: %v\n", err)
	}

	if err := generateRSSFeed(postTemplateData); err != nil {
		fmt.Printf("▓▓ ERROR: RSS feed failed: %v\n", err)
	}

	// Copy static files
	fmt.Println("▓▓ COPYING ASSETS...")
	if err := copyStaticFiles(); err != nil {
		fmt.Printf("▓▓ ERROR: asset copy failed: %v\n", err)
		os.Exit(1)
	}

	// Publish sanitized copies; do not silently fall back to metadata-bearing files.
	if err := copyImages(); err != nil {
		fmt.Printf("▓▓ ERROR: image copy failed: %v\n", err)
		os.Exit(1)
	}

	// Completion message
	fmt.Println()
	if len(postTemplateData) > 0 {
		fmt.Printf("▓▓ BUILD COMPLETE: %d POST%s → %s/\n", len(postTemplateData), strings.ToUpper(plural(len(postTemplateData))), outputDir)
	} else {
		fmt.Printf("▓▓ BUILD COMPLETE → %s/\n", outputDir)
	}
	fmt.Printf("▓▓ TIME: %dms\n", buildDuration.Milliseconds())
	fmt.Println()
}

// Catalogue dates are independent of the personal dates used for archive ordering.
func validateGameRelease(g Game) error {
	if g.JournalEntry != "" && !regexp.MustCompile(`^/essays/[a-z0-9]+(?:-[a-z0-9]+)*/?$`).MatchString(g.JournalEntry) {
		return fmt.Errorf("%s: journal_entry must link to a local essay", g.ID)
	}
	if _, err := gameDate(g.OriginalRelease); err != nil {
		return fmt.Errorf("%s: original release: %w", g.ID, err)
	}
	if g.OriginalReleaseSource != "" {
		source, err := url.Parse(g.OriginalReleaseSource)
		if err != nil || source.Scheme != "https" || source.Hostname() == "" || source.User != nil {
			return fmt.Errorf("%s: original release source must be an HTTPS URL", g.ID)
		}
		if g.OriginalRelease == "" {
			return fmt.Errorf("%s: release source needs a release date", g.ID)
		}
	}
	return nil
}

func (g Game) ShortTitle() string { return strings.TrimSpace(strings.SplitN(g.Title, ":", 2)[0]) }

func (g Game) JournalURL() string  { return rewriteAssetPath(g.JournalEntry) }
func (g Game) PlayedLabel() string { return gameDateLabel(g.Played) }
func (g Game) ShortThoughts() string {
	if g.Thoughts != "" {
		return g.Thoughts
	}
	return g.Notes
}

func (g Game) OriginalReleaseLabel() string {
	if len(g.OriginalRelease) < 4 {
		return ""
	}
	return g.OriginalRelease[:4]
}

func (g Game) PersonalDateHeading() string {
	if len(g.Playthroughs) > 0 && g.Finished == "" && g.Started == "" && g.Played == "" && g.ApproxYear == "" {
		return g.Playthroughs[0].Kind
	}
	if g.ActivityYear != "" {
		return "Last active"
	}
	if g.ApproxYear != "" {
		if g.Status == "completed" {
			return "Completed (approx.)"
		}
		return "Played (approx.)"
	}
	if g.Finished != "" {
		return "Completed"
	}
	if g.Played != "" {
		return "Played"
	}
	if g.Started != "" {
		return "Started"
	}
	return "My entry"
}

func (g Game) PersonalDateLabel() string {
	if g.ActivityYear != "" {
		return g.ActivityYear
	}
	if g.ApproxYear != "" {
		return g.ApproxYear
	}
	for _, date := range []string{g.Finished, g.Played, g.Started} {
		if date != "" {
			return gameDateLabel(date)
		}
	}
	if len(g.Playthroughs) > 0 {
		return g.Playthroughs[0].Label()
	}
	return "Not dated"
}

func validRating(rating *float64) bool {
	return rating == nil || (!math.IsNaN(*rating) && !math.IsInf(*rating, 0) && *rating >= 0 && *rating <= 5 && math.Mod(*rating*2, 1) == 0)
}

func (b CollectionChartBar) RatingStars() []string {
	rating, err := strconv.ParseFloat(b.Label, 64)
	if err != nil {
		return nil
	}
	return ratingStars(&rating)
}

func (g Game) RatingStars() []string { return ratingStars(g.Rating) }
func (b Book) RatingStars() []string { return ratingStars(b.Rating) }

func ratingStars(rating *float64) []string {
	if rating == nil {
		return nil
	}
	stars := make([]string, 5)
	for i := range stars {
		stars[i] = "empty"
		if *rating >= float64(i+1) {
			stars[i] = "full"
		} else if *rating >= float64(i)+0.5 {
			stars[i] = "half"
		}
	}
	return stars
}

func loadTemplates() (*template.Template, error) {
	tmpl := template.New("base")

	// Load all template files
	files, err := filepath.Glob(filepath.Join(templatesDir, "*.html"))
	if err != nil {
		return nil, fmt.Errorf("difficulty in finding templates: %w", err)
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("no template files found in %s", templatesDir)
	}

	// Parse all templates
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("difficulty in reading template %s: %w", file, err)
		}
		if len(content) == 0 {
			continue // Skip empty templates
		}
		_, err = tmpl.New(filepath.Base(file)).Parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("difficulty in parsing template %s: %w", file, err)
		}
	}

	return tmpl, nil
}

type HomePlaylist struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	EmbedURL string `json:"-"`
}

func loadHomePlaylists(path string) ([]HomePlaylist, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var playlists []HomePlaylist
	if err := json.Unmarshal(raw, &playlists); err != nil {
		return nil, fmt.Errorf("read playlists: %w", err)
	}
	playlistPath := regexp.MustCompile(`^/playlist/[A-Za-z0-9]+$`)
	for i := range playlists {
		p := &playlists[i]
		link, err := url.Parse(strings.TrimSpace(p.URL))
		p.Title = strings.TrimSpace(p.Title)
		if err != nil || p.Title == "" || link.Scheme != "https" ||
			link.Host != "open.spotify.com" || link.User != nil || !playlistPath.MatchString(link.EscapedPath()) {
			return nil, fmt.Errorf("playlist %d needs a title and an https://open.spotify.com/playlist/ link", i+1)
		}
		p.URL = "https://open.spotify.com" + link.Path
		p.EmbedURL = "https://open.spotify.com/embed" + link.Path + "?theme=0"
	}
	return playlists, nil
}

func generateEssaysPage(templates *template.Template, posts []PostTemplateData, grouped []YearGroup, playing []Game, photos []PhotoEntry) error {
	data := EssaysPageData{
		PageType:      "essays",
		Title:         "essays",
		BasePath:      basePath,
		Essays:        posts,
		GroupedEssays: grouped,
	}

	playlists, err := loadHomePlaylists(filepath.Join(contentDir, "playlists.json"))
	if err != nil {
		return err
	}
	notes, err := loadPublicNotes()
	if err != nil {
		return err
	}
	home := struct {
		PageType, BasePath string
		Essays             []PostTemplateData
		Games              []Game
		Photos             []PhotoEntry
		Playlists          []HomePlaylist
		Notes              []JournalEntry
	}{
		PageType: "home", BasePath: basePath, Games: playing[:min(4, len(playing))],
		Photos: photos[:min(3, len(photos))], Playlists: playlists, Notes: notes[:min(2, len(notes))],
	}
	for _, year := range grouped {
		home.Essays = append(home.Essays, year.Posts...)
	}
	home.Essays = home.Essays[:min(4, len(home.Essays))]
	if err := writeTemplate(templates, "home.html", filepath.Join(outputDir, "index.html"), home); err != nil {
		return err
	}
	return writeTemplate(templates, "essays.html", filepath.Join(outputDir, "essays", "index.html"), data)
}

func loadPublicNotes() ([]JournalEntry, error) {
	notes, err := loadJournalEntries(filepath.Join(contentDir, "notes"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return notes, err
}

func generateNotesPage(templates *template.Template) error {
	notes, err := loadPublicNotes()
	if err != nil {
		return err
	}
	return writeTemplate(templates, "notes.html", filepath.Join(outputDir, "notes", "index.html"), NotesPageData{
		PageType: "notes", BasePath: basePath, Notes: notes,
	})
}

func generatePostPage(templates *template.Template, post PostTemplateData) error {
	post = prepareEssay(post)
	// Create essays/{slug}/index.html structure
	postDir := filepath.Join(outputDir, "essays", post.Slug)
	if err := os.MkdirAll(postDir, 0755); err != nil {
		return err
	}

	data := PostPageData{
		PageType: "post",
		Title:    post.Title,
		BasePath: basePath,
		Post:     post,
	}

	return writeTemplate(templates, "post.html", filepath.Join(postDir, "index.html"), data)
}

func generateAboutPage(templates *template.Template) error {
	data := AboutPageData{
		PageType: "about",
		Title:    "About",
		BasePath: basePath,
	}

	aboutDir := filepath.Join(outputDir, "about")
	if err := os.MkdirAll(aboutDir, 0755); err != nil {
		return err
	}

	return writeTemplate(templates, "about.html", filepath.Join(aboutDir, "index.html"), data)
}

func generatePhotosPage(templates *template.Template, photos []PhotoEntry) error {
	data := PhotosPageData{
		PageType: "photos",
		Title:    "photos",
		BasePath: basePath,
		Years:    groupPhotos(photos),
	}
	return writeTemplate(templates, "photos.html", filepath.Join(outputDir, "photos", "index.html"), data)
}

func generatePhotoPage(templates *template.Template, photo PhotoEntry) error {
	data := PhotoPageData{
		PageType: "photos",
		Title:    photo.Title,
		BasePath: basePath,
		Photo:    photo,
	}
	return writeTemplate(
		templates,
		"photo.html",
		filepath.Join(outputDir, "photos", photo.Slug, "index.html"),
		data,
	)
}

func formatPlaytime(hours float64) string {
	minutes := int(math.Round(hours * 60))
	return fmt.Sprintf("%dh %dm", minutes/60, minutes%60)
}

func generateMetaPage(templates *template.Template, buildDuration time.Duration) error {
	buildYear := time.Now().Year()
	buildTimeMs := buildDuration.Milliseconds()
	buildTimeStr := fmt.Sprintf("%d", buildTimeMs)

	data := MetaPageData{
		PageType:  "meta",
		Title:     "Meta",
		BasePath:  basePath,
		BuildYear: buildYear,
		BuildTime: buildTimeStr,
	}

	metaDir := filepath.Join(outputDir, "meta")
	if err := os.MkdirAll(metaDir, 0755); err != nil {
		return err
	}

	return writeTemplate(templates, "meta.html", filepath.Join(metaDir, "index.html"), data)
}

func writeTemplate(templates *template.Template, templateName, outputPath string, data interface{}) error {
	// Validate template exists
	if templates.Lookup(templateName) == nil {
		return fmt.Errorf("template %s not found", templateName)
	}

	// Ensure directory exists
	dir := filepath.Dir(outputPath)
	if dir != "." && dir != outputDir {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("could not create directory: %w", err)
		}
	}

	// Execute template to buffer first
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, templateName, data); err != nil {
		return fmt.Errorf("template execution failed: %w", err)
	}

	// Preserve template whitespace and avoid inflating pages with generated indentation.
	formattedHTML := reserveImageSpace(buf.Bytes())

	// Write formatted HTML to file
	if err := os.WriteFile(outputPath, formattedHTML, 0644); err != nil {
		os.Remove(outputPath) // Clean up on error
		return fmt.Errorf("could not write file: %w", err)
	}

	return nil
}

// formatHTML formats HTML with proper indentation using simple regex-based approach
func formatHTML(input []byte) ([]byte, error) {
	inputStr := string(input)

	// Preserve DOCTYPE
	doctype := ""
	if strings.HasPrefix(strings.TrimSpace(inputStr), "<!DOCTYPE") {
		doctypeIdx := strings.Index(inputStr, "<!DOCTYPE")
		idx := strings.Index(inputStr[doctypeIdx:], ">")
		if idx > 0 {
			doctype = inputStr[doctypeIdx:doctypeIdx+idx+1] + "\n"
			inputStr = strings.TrimSpace(inputStr[doctypeIdx+idx+1:])
		}
	}

	// Simple formatting: add newlines and indentation
	// Replace >< with >\n< (except for inline content)
	inputStr = regexp.MustCompile(`>\s*<`).ReplaceAllString(inputStr, ">\n<")

	// Add indentation
	lines := strings.Split(inputStr, "\n")
	var result []string
	indent := 0
	indentStr := "  "

	voidElements := map[string]bool{
		"area": true, "base": true, "br": true, "col": true, "embed": true,
		"hr": true, "img": true, "input": true, "link": true, "meta": true,
		"param": true, "source": true, "track": true, "wbr": true,
	}

	inlineElements := map[string]bool{
		"a": true, "span": true, "strong": true, "em": true, "code": true,
		"b": true, "i": true, "small": true, "sub": true, "sup": true,
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		// Decrease indent for closing tags
		if strings.HasPrefix(trimmed, "</") {
			indent--
			if indent < 0 {
				indent = 0
			}
		}

		// Add line with indentation
		result = append(result, strings.Repeat(indentStr, indent)+trimmed)

		// Increase indent for opening tags (not void, not self-closing, not inline-only)
		if strings.HasPrefix(trimmed, "<") && !strings.HasPrefix(trimmed, "</") {
			// Extract tag name
			tagName := strings.Fields(strings.TrimPrefix(trimmed, "<"))[0]
			tagName = strings.TrimSuffix(tagName, ">")
			tagName = strings.ToLower(tagName)

			// Check if self-closing
			isSelfClosing := strings.HasSuffix(trimmed, "/>")

			if !voidElements[tagName] && !isSelfClosing && !inlineElements[tagName] {
				indent++
			}
		}
	}

	formatted := strings.Join(result, "\n")
	if doctype != "" {
		formatted = doctype + formatted
	}

	return []byte(formatted), nil
}

func groupPostsByYear(posts []PostTemplateData) []YearGroup {
	groups := make(map[int][]PostTemplateData)
	for _, post := range posts {
		year := post.Year
		groups[year] = append(groups[year], post)
	}

	var result []YearGroup
	for year, posts := range groups {
		result = append(result, YearGroup{
			Year:  fmt.Sprintf("%d", year),
			Count: len(posts),
			Posts: posts,
		})
	}

	// Sort by year descending
	sort.Slice(result, func(i, j int) bool {
		yearI, _ := strconv.Atoi(result[i].Year)
		yearJ, _ := strconv.Atoi(result[j].Year)
		return yearI > yearJ
	})

	return result
}

func assignPostArchiveNumbers(posts []PostTemplateData) {
	for i := range posts {
		posts[i].ArchiveNo = formatArchiveNumber(len(posts) - i)
	}
}

func loadJournalEntries(dir string) ([]JournalEntry, error) {
	files, err := findMarkdownFiles(dir)
	if err != nil {
		return nil, err
	}

	entries := make([]JournalEntry, 0, len(files))
	for _, path := range files {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		entry, err := processJournalFile(path)
		if err != nil || entry.IsDraft {
			continue
		}
		entries = append(entries, entry)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Date.After(entries[j].Date)
	})
	return entries, nil
}

func processJournalFile(path string) (JournalEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return JournalEntry{}, err
	}

	meta, body := splitFrontmatter(string(raw))
	if strings.TrimSpace(body) == "" {
		return JournalEntry{}, fmt.Errorf("journal entry has no content: %s", path)
	}

	dateValue := meta["date"]
	if dateValue == "" {
		dateValue = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	entryDate, err := parseJournalDate(dateValue, meta["time"])
	if err != nil {
		return JournalEntry{}, fmt.Errorf("journal entry needs a valid date: %s", path)
	}

	htmlContent, err := renderMarkdown([]byte(strings.TrimSpace(body)))
	if err != nil {
		return JournalEntry{}, err
	}

	var tags []string
	for _, tag := range strings.Split(meta["tags"], ",") {
		tag = strings.TrimSpace(strings.TrimPrefix(tag, "#"))
		if tag != "" {
			tags = append(tags, tag)
		}
	}

	timeLabel := ""
	if meta["time"] != "" || strings.Contains(dateValue, "T") {
		timeLabel = entryDate.Format("3:04 pm")
	}

	image := rewriteAssetPath(meta["image"])
	dateISO, day := entryDate.Format("2006-01-02"), entryDate.Format("02")
	if len(dateValue) == len("2006-01") {
		dateISO, day = entryDate.Format("2006-01"), ""
	}

	return JournalEntry{
		ID:           generateSlug(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))),
		Title:        meta["title"],
		Content:      template.HTML(htmlContent),
		Date:         entryDate,
		DateISO:      dateISO,
		Day:          day,
		Month:        entryDate.Format("Jan"),
		Weekday:      strings.ToLower(entryDate.Format("Monday")),
		WeekdayShort: strings.ToLower(entryDate.Format("Mon")),
		Year:         entryDate.Year(),
		TimeLabel:    timeLabel,
		Mood:         meta["mood"],
		Tags:         tags,
		Image:        image,
		ImageAlt:     meta["image_alt"],
		ImageCaption: meta["image_caption"],
		IsDraft:      strings.EqualFold(meta["draft"], "true"),
	}, nil
}

func splitFrontmatter(raw string) (map[string]string, string) {
	meta := make(map[string]string)
	if !strings.HasPrefix(raw, "---") {
		return meta, raw
	}
	parts := strings.SplitN(raw, "---", 3)
	if len(parts) < 3 {
		return meta, raw
	}
	for _, line := range strings.Split(parts[1], "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		meta[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), "\"'")
	}
	return meta, strings.TrimSpace(parts[2])
}

func parseJournalDate(dateValue, timeValue string) (time.Time, error) {
	dateValue = strings.TrimSpace(dateValue)
	if timeValue != "" && !strings.Contains(dateValue, "T") {
		dateValue += "T" + strings.TrimSpace(timeValue)
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02", "2006-01"} {
		if parsed, err := time.Parse(layout, dateValue); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", dateValue)
}

func rewriteAssetPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || basePath == "/" || !strings.HasPrefix(path, "/") {
		return path
	}
	return basePath + strings.TrimPrefix(path, "/")
}

func renderMarkdown(content []byte) (string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(
			goldmarkhtml.WithHardWraps(),
			goldmarkhtml.WithXHTML(),
		),
	)

	var rendered strings.Builder
	if err := md.Convert(content, &rendered); err != nil {
		return "", fmt.Errorf("could not render markdown: %w", err)
	}

	htmlStr := strings.ReplaceAll(rendered.String(), "<img ", "<img loading=\"lazy\" decoding=\"async\" ")
	if basePath != "/" {
		imgSrcRegex := regexp.MustCompile(`src=["'](/images/[^"']+)["']`)
		htmlStr = imgSrcRegex.ReplaceAllStringFunc(htmlStr, func(match string) string {
			submatches := imgSrcRegex.FindStringSubmatch(match)
			if len(submatches) < 2 {
				return match
			}
			quote := `"`
			if strings.Contains(match, `'`) {
				quote = `'`
			}
			return `src=` + quote + basePath + strings.TrimPrefix(submatches[1], "/") + quote
		})
	}
	return htmlStr, nil
}

func buildTimeline(entries []JournalEntry) ([]TimelineYear, int, int, int) {
	items := make([]TimelineItem, 0, len(entries))
	days := make(map[string]bool)

	for _, entry := range entries {
		items = append(items, TimelineItem{
			Kind:         "note",
			Title:        entry.Title,
			Date:         entry.Date,
			DateISO:      entry.DateISO,
			Day:          entry.Day,
			Month:        entry.Month,
			Weekday:      entry.Weekday,
			WeekdayShort: entry.WeekdayShort,
			Year:         entry.Year,
			TimeLabel:    entry.TimeLabel,
			Content:      entry.Content,
			Mood:         entry.Mood,
			Tags:         entry.Tags,
			Image:        entry.Image,
			ImageAlt:     entry.ImageAlt,
			ImageCaption: entry.ImageCaption,
		})
		days[entry.DateISO] = true
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Date.After(items[j].Date)
	})

	for i := range items {
		items[i].ArchiveNo = formatArchiveNumber(len(items) - i)
	}

	var years []TimelineYear
	for _, item := range items {
		if len(years) == 0 || years[len(years)-1].Year != item.Year {
			years = append(years, TimelineYear{Year: item.Year})
		}
		years[len(years)-1].Items = append(years[len(years)-1].Items, item)
		source := string(item.Content)
		if len(source) > 2400 || strings.Count(source, "<p>") > 6 {
			paragraphs := regexp.MustCompile(`(?s)^<p>.*?</p>\s*<p>.*?</p>`).FindStringIndex(source)
			if paragraphs != nil {
				item.Content = template.HTML(source[:paragraphs[1]] + `<details class="note-continuation"><summary>Read the rest</summary>` + source[paragraphs[1]:] + `</details>`)
			}
		}
		year := &years[len(years)-1]
		key := item.DateISO[:7]
		if len(year.Months) == 0 || year.Months[len(year.Months)-1].ID != "month-"+key {
			year.Months = append(year.Months, TimelineMonth{ID: "month-" + key, Label: item.Date.Format("January 2006")})
		}
		year.Months[len(year.Months)-1].Items = append(year.Months[len(year.Months)-1].Items, item)
	}

	firstYear := time.Now().Year()
	if len(items) > 0 {
		firstYear = items[len(items)-1].Year
	}
	return years, len(items), len(days), firstYear
}

func loadPhotos(dir string) ([]PhotoEntry, error) {
	files, err := findMarkdownFiles(dir)
	if err != nil {
		return nil, err
	}
	photos := make([]PhotoEntry, 0, len(files))
	seenSlugs := make(map[string]bool)
	for _, path := range files {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		photo, err := processPhotoFile(path)
		if err != nil || photo.IsDraft || seenSlugs[photo.Slug] {
			continue
		}
		seenSlugs[photo.Slug] = true
		photos = append(photos, photo)
	}
	sort.SliceStable(photos, func(i, j int) bool {
		return photos[i].Date.After(photos[j].Date)
	})
	for i := range photos {
		photos[i].ArchiveNo = formatArchiveNumber(len(photos) - i)
	}
	return photos, nil
}

func processPhotoFile(path string) (PhotoEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return PhotoEntry{}, err
	}
	meta, _ := splitFrontmatter(string(raw))
	title := strings.TrimSpace(meta["title"])
	if title == "" {
		return PhotoEntry{}, fmt.Errorf("photo needs a title: %s", path)
	}
	dateText := strings.TrimSpace(meta["date"])
	yearOnly := len(dateText) == 4
	photoDate, err := parseJournalDate(dateText, "")
	if yearOnly {
		photoDate, err = time.Parse("2006", dateText)
	}
	if err != nil {
		return PhotoEntry{}, fmt.Errorf("photo needs a valid date: %s", path)
	}
	image := rewriteAssetPath(meta["image"])
	if image == "" {
		return PhotoEntry{}, fmt.Errorf("photo needs an image: %s", path)
	}
	if strings.TrimSpace(meta["image_alt"]) == "" {
		return PhotoEntry{}, fmt.Errorf("photo needs image alt text: %s", path)
	}
	slug := meta["slug"]
	if slug == "" {
		slug = generateSlug(title)
	} else if generateSlug(slug) != slug {
		return PhotoEntry{}, fmt.Errorf("photo slug must contain only lowercase letters, numbers, and hyphens: %s", path)
	}
	if slug == "" {
		return PhotoEntry{}, fmt.Errorf("photo needs a valid slug: %s", path)
	}

	photo := PhotoEntry{
		Title:       title,
		Slug:        slug,
		Date:        photoDate,
		DateISO:     photoDate.Format("2006-01-02"),
		DateLabel:   photoDate.Format("2 Jan 2006"),
		Day:         photoDate.Format("02"),
		Month:       photoDate.Format("Jan"),
		MonthLong:   photoDate.Format("January"),
		MonthNumber: int(photoDate.Month()),
		Year:        photoDate.Year(),
		Image:       image,
		ImageAlt:    meta["image_alt"],
		Caption:     meta["caption"],
		IsDraft:     strings.EqualFold(meta["draft"], "true"),
	}
	if yearOnly {
		photo.DateISO = dateText
		photo.DateLabel = dateText
		photo.Day = ""
		photo.Month = ""
		photo.MonthLong = ""
		photo.MonthNumber = 0
	}
	return photo, nil
}

func groupPhotos(photos []PhotoEntry) []PhotoYear {
	var years []PhotoYear
	for _, photo := range photos {
		if len(years) == 0 || years[len(years)-1].Year != photo.Year {
			years = append(years, PhotoYear{Year: photo.Year})
		}
		year := &years[len(years)-1]
		if len(year.Months) == 0 || year.Months[len(year.Months)-1].Number != photo.MonthNumber {
			year.Months = append(year.Months, PhotoMonth{
				Name:   photo.MonthLong,
				Number: photo.MonthNumber,
			})
		}
		month := &year.Months[len(year.Months)-1]
		month.Photos = append(month.Photos, photo)
	}
	return years
}

func formatArchiveNumber(number int) string {
	return fmt.Sprintf("%03d", number)
}

func formatDate(dateStr string) string {
	if dateStr == "" {
		return "—"
	}

	t, err := time.Parse(time.RFC3339, dateStr)
	if err != nil {
		return "—"
	}

	return t.Format("Jan 2")
}

func calculateReadingTime(content string) int {
	// Remove HTML tags
	text := strings.ReplaceAll(content, "<", " ")
	text = strings.ReplaceAll(text, ">", " ")
	words := strings.Fields(text)
	wordCount := len(words)
	readingTime := wordCount / 200
	if readingTime < 1 {
		return 1
	}
	return readingTime
}

// parseFrontmatter parses simple YAML frontmatter (only handles key: value pairs)
func parseFrontmatter(yamlContent string, fm *Frontmatter) error {
	lines := strings.Split(strings.TrimSpace(yamlContent), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Simple key: value parser
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])

		// Remove quotes if present
		value = strings.Trim(value, "\"'")

		switch strings.ToLower(key) {
		case "title":
			fm.Title = value
		case "description":
			fm.Description = value
		case "category":
			fm.Category = value
		case "date":
			fm.Date = value
		case "slug":
			fm.Slug = value
		case "draft":
			fm.IsDraft = strings.ToLower(value) == "true"
		}
	}

	return nil
}

// Copy functions from original generate-static.go
func findMarkdownFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func processPostFile(filePath string) (*Post, error) {
	// Validate file exists and is readable
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("file not accessible: %w", err)
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("file is empty")
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("difficulty in reading the manuscript: %w", err)
	}

	if len(content) == 0 {
		return nil, fmt.Errorf("file contains no content")
	}

	// Parse frontmatter
	var frontmatter Frontmatter
	rest := content

	// Check for frontmatter delimiter
	if strings.HasPrefix(string(content), "---") {
		parts := strings.SplitN(string(content), "---", 3)
		if len(parts) >= 3 {
			if len(parts[1]) == 0 {
				return nil, fmt.Errorf("frontmatter is empty")
			}
			// Parse frontmatter manually (simple YAML parser for our needs)
			if err := parseFrontmatter(parts[1], &frontmatter); err != nil {
				return nil, fmt.Errorf("difficulty in parsing the frontmatter: %w", err)
			}
			rest = []byte(strings.TrimSpace(parts[2]))
			if len(rest) == 0 {
				return nil, fmt.Errorf("manuscript has no content after frontmatter")
			}
		}
	}

	// Required fields
	if frontmatter.Title == "" {
		return nil, fmt.Errorf("the manuscript lacks a title; it shall be omitted")
	}

	// Validate title is not just whitespace
	if strings.TrimSpace(frontmatter.Title) == "" {
		return nil, fmt.Errorf("title is empty")
	}

	// Generate slug if not provided
	slug := frontmatter.Slug
	if slug == "" {
		slug = generateSlug(frontmatter.Title)
	}
	if slug == "" {
		return nil, fmt.Errorf("could not generate a valid slug from title")
	}

	// Parse date
	var createdAt time.Time
	if frontmatter.Date != "" {
		parsedDate, err := time.Parse("2006-01-02", frontmatter.Date)
		if err != nil {
			parsedDate, err = time.Parse(time.RFC3339, frontmatter.Date)
			if err != nil {
				info, _ := os.Stat(filePath)
				if info != nil {
					createdAt = info.ModTime()
				} else {
					createdAt = time.Now()
				}
			} else {
				createdAt = parsedDate
			}
		} else {
			createdAt = parsedDate
		}
	} else {
		info, err := os.Stat(filePath)
		if err == nil {
			createdAt = info.ModTime()
		} else {
			createdAt = time.Now()
		}
	}

	// Process markdown content to HTML
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			goldmarkhtml.WithHardWraps(),
			goldmarkhtml.WithXHTML(),
		),
	)

	var htmlContent strings.Builder
	if err := md.Convert(rest, &htmlContent); err != nil {
		return nil, fmt.Errorf("difficulty in converting the manuscript to print: %w", err)
	}

	// Post-process HTML to add lazy loading to images and fix image paths
	htmlStr := htmlContent.String()
	htmlStr = strings.ReplaceAll(htmlStr, "<img ", "<img loading=\"lazy\" decoding=\"async\" ")
	// Curated local links must work on subdirectory deployments as well.
	htmlStr = regexp.MustCompile(`href="(/[^"\s]*)"`).ReplaceAllStringFunc(htmlStr, func(match string) string {
		path := strings.TrimSuffix(strings.TrimPrefix(match, `href="`), `"`)
		if strings.HasPrefix(path, "//") {
			return match
		}
		return `href="` + rewriteAssetPath(path) + `"`
	})

	// Fix image src paths to include base path (for GitHub Pages compatibility)
	// Match src="/images/..." or src='/images/...' and prepend basePath
	if basePath != "/" {
		// Match src="/images/..." or src='/images/...'
		imgSrcRegex := regexp.MustCompile(`src=["'](/images/[^"']+)["']`)
		htmlStr = imgSrcRegex.ReplaceAllStringFunc(htmlStr, func(match string) string {
			// Extract the path
			pathMatch := regexp.MustCompile(`src=["'](/images/[^"']+)["']`)
			submatches := pathMatch.FindStringSubmatch(match)
			if len(submatches) > 1 {
				// Prepend basePath (which already ends with /)
				newPath := basePath + strings.TrimPrefix(submatches[1], "/")
				// Preserve the original quote style
				quote := ""
				if strings.Contains(match, `"`) {
					quote = `"`
				} else {
					quote = `'`
				}
				return `src=` + quote + newPath + quote
			}
			return match
		})
	}

	// Build post object
	post := Post{
		ID:          slug,
		Title:       frontmatter.Title,
		Description: frontmatter.Description,
		Content:     htmlStr,
		Category:    frontmatter.Category,
		Slug:        slug,
		IsDraft:     frontmatter.IsDraft,
		CreatedAt:   createdAt.Format(time.RFC3339),
		UpdatedAt:   createdAt.Format(time.RFC3339),
	}

	if post.Category == "" {
		post.Category = "life"
	}

	return &post, nil
}

func generateSlug(title string) string {
	slug := strings.ToLower(title)
	slug = strings.TrimSpace(slug)
	slug = strings.ReplaceAll(slug, " ", "-")
	slug = strings.ReplaceAll(slug, "_", "-")
	var result strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			result.WriteRune(r)
		}
	}
	slug = result.String()
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	slug = strings.Trim(slug, "-")
	return slug
}

func copyStaticFiles() error {
	// Validate static directory exists
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		return fmt.Errorf("static directory not found: %s", staticDir)
	}

	// Publish only fonts referenced by the stylesheet. Keep originals and licenses in source.
	stylesheet, err := os.ReadFile(filepath.Join(staticDir, "css", "site.css"))
	if err != nil {
		return err
	}
	fonts := make(map[string]bool)
	for _, match := range regexp.MustCompile(`url\(["']?\.\./fonts/([^\)"']+)`).FindAllSubmatch(stylesheet, -1) {
		fonts[string(match[1])] = true
	}
	// Optimize published copies; never rewrite editable source assets.
	err = filepath.Walk(staticDir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(staticDir, path)
		if err != nil {
			return err
		}

		dstPath := filepath.Join(outputDir, relPath)
		// The map pages now use the reviewed artwork in map-art. Keep the old
		// interactive assets in source without copying them into the site.
		if relPath == "chennai-transit" || relPath == "madras-tramways" {
			return nil
		}
		if strings.HasPrefix(relPath, "chennai-transit"+string(filepath.Separator)) || strings.HasPrefix(relPath, "madras-tramways"+string(filepath.Separator)) {
			if info.IsDir() {
				return nil
			}
			if err := os.Remove(dstPath); err != nil && !os.IsNotExist(err) {
				return err
			}
			return nil
		}

		if info.IsDir() {
			return os.MkdirAll(dstPath, 0755)
		}

		if filepath.Dir(relPath) == "fonts" && !fonts[filepath.Base(path)] {
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".ttf" || ext == ".otf" || ext == ".woff" || ext == ".woff2" {
				if err := os.Remove(dstPath); err != nil && !os.IsNotExist(err) {
					return err
				}
				return nil
			}
		}
		srcData, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		srcData, err = imageprivacy.Strip(srcData, filepath.Ext(path))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		srcData, err = optimizeStaticAsset(relPath, srcData)
		if err != nil {
			return fmt.Errorf("optimize %s: %w", relPath, err)
		}
		return os.WriteFile(dstPath, srcData, 0644)
	})

	return err
}

func copyImages() error {
	if _, err := os.Stat(imagesDir); os.IsNotExist(err) {
		return fmt.Errorf("no image directory found; proceeding without")
	}

	if err := os.MkdirAll(publicImagesDir, 0755); err != nil {
		return fmt.Errorf("difficulty in preparing the image directory: %w", err)
	}

	var copied int
	err := filepath.WalkDir(imagesDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		imageExts := []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg"}
		isImage := false
		for _, imgExt := range imageExts {
			if ext == imgExt {
				isImage = true
				break
			}
		}

		if !isImage {
			return nil
		}

		relPath, err := filepath.Rel(imagesDir, path)
		if err != nil {
			return err
		}

		destPath := filepath.Join(publicImagesDir, relPath)

		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return err
		}

		srcData, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		srcData, err = imageprivacy.Strip(srcData, ext)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := os.WriteFile(destPath, srcData, 0644); err != nil {
			return err
		}

		copied++
		return nil
	})

	if err != nil {
		return fmt.Errorf("difficulty in gathering images: %w", err)
	}

	if copied > 0 {
		fmt.Printf("▓▓ COPIED %d IMAGE%s\n", copied, strings.ToUpper(plural(copied)))
	}
	return nil
}

func generateRSSFeed(posts []PostTemplateData) error {
	if len(posts) == 0 {
		return nil // No essays, skip RSS generation
	}

	rssPath := filepath.Join(outputDir, "rss.xml")
	file, err := os.Create(rssPath)
	if err != nil {
		return fmt.Errorf("could not create RSS file: %w", err)
	}
	defer file.Close()

	// Get site URL from environment variable or use default
	siteURL := os.Getenv("SITE_URL")
	if siteURL == "" {
		siteURL = "https://thisiskarthik.com"
		if basePath != "/" {
			// For GitHub Pages project sites, construct URL from basePath
			path := strings.Trim(basePath, "/")
			if path != "" {
				// Try to extract username from path or use default
				username := os.Getenv("GITHUB_USERNAME")
				if username == "" {
					username = "karthi209"
				}
				siteURL = fmt.Sprintf("https://%s.github.io/%s", username, path)
			}
		}
	}
	// Ensure siteURL doesn't end with /
	siteURL = strings.TrimSuffix(siteURL, "/")

	// Get current time for feed date
	now := time.Now().UTC().Format(time.RFC1123Z)

	// Write RSS header
	rssLink := fmt.Sprintf("%s%s", siteURL, basePath)
	rssLink = strings.TrimSuffix(rssLink, "/")
	fmt.Fprintf(file, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
<channel>
<title>for later, when i forget</title>
<link>%s</link>
<description>essays and observations kept for later</description>
<language>en-us</language>
<lastBuildDate>%s</lastBuildDate>
<atom:link href="%srss.xml" rel="self" type="application/rss+xml"/>
`, rssLink, now, rssLink)

	// Write RSS items (limit to 20 most recent)
	maxItems := 20
	if len(posts) < maxItems {
		maxItems = len(posts)
	}

	for i := 0; i < maxItems; i++ {
		post := posts[i]
		postURL := fmt.Sprintf("%s%sessays/%s", siteURL, basePath, post.Slug)

		// Use CreatedAt time directly
		pubDate := post.CreatedAt.UTC().Format(time.RFC1123Z)

		// Clean HTML content for description (strip tags, limit length)
		// Simple HTML tag removal
		description := string(post.Content)
		// Remove HTML tags
		for {
			start := strings.Index(description, "<")
			if start == -1 {
				break
			}
			end := strings.Index(description[start:], ">")
			if end == -1 {
				break
			}
			description = description[:start] + " " + description[start+end+1:]
		}
		// Clean up whitespace
		description = strings.TrimSpace(description)
		// Replace HTML entities
		description = strings.ReplaceAll(description, "&nbsp;", " ")
		description = strings.ReplaceAll(description, "&amp;", "&")
		description = strings.ReplaceAll(description, "&lt;", "<")
		description = strings.ReplaceAll(description, "&gt;", ">")
		// Limit length
		if len(description) > 500 {
			description = description[:500] + "..."
		}

		fmt.Fprintf(file, `<item>
<title><![CDATA[%s]]></title>
<link>%s</link>
<guid isPermaLink="true">%s</guid>
<pubDate>%s</pubDate>
<description><![CDATA[%s]]></description>
</item>
`, post.Title, postURL, postURL, pubDate, description)
	}

	// Write RSS footer
	fmt.Fprintf(file, `</channel>
</rss>`)

	return nil
}

// Render the reading column before the browser paints, rather than moving it on load.
func prepareEssay(post PostTemplateData) PostTemplateData {
	source := string(post.Content)
	headings := regexp.MustCompile(`<h([23]) id="([^"]+)"[^>]*>(.*?)</h[23]>`)
	tags := regexp.MustCompile(`<[^>]+>`)
	for _, h := range headings.FindAllStringSubmatch(source, -1) {
		post.Outline = append(post.Outline, EssayHeading{h[2], tags.ReplaceAllString(h[3], ""), h[1] == "3"})
	}
	opening := regexp.MustCompile(`<p>([A-Z][^<]*)`)
	if loc := opening.FindStringIndex(source); loc != nil {
		source = source[:loc[0]] + strings.Replace(source[loc[0]:], "<p>", `<p class="essay-opening">`, 1)
	}
	n := 0
	source = headings.ReplaceAllStringFunc(source, func(h string) string {
		if !strings.HasPrefix(h, "<h2") {
			return h
		}
		n++
		if n == 1 {
			return h
		}
		ornament := []string{"sunburst", "asterism", "dinkus"}[(n-2)%3]
		return `<hr class="printer-divider" data-ornament="` + ornament + `" aria-hidden="true">` + h
	})
	photos := regexp.MustCompile(`<p>(<img\b[^>]+>)</p>`)
	source = photos.ReplaceAllStringFunc(source, func(p string) string {
		img := strings.TrimSuffix(strings.TrimPrefix(p, "<p>"), "</p>")
		src := regexp.MustCompile(`src="([^"]+)"`).FindStringSubmatch(img)
		if len(src) != 2 {
			return p
		}
		return `<figure class="essay-figure"><a class="essay-photo-link" href="` + src[1] + `">` + img + `</a><figcaption class="photo-invitation" aria-hidden="true">View photo</figcaption></figure>`
	})
	post.Content = template.HTML(source)
	return post
}

// Intrinsic dimensions reserve each photograph's space even when it loads lazily.
func reserveImageSpace(source []byte) []byte {
	tags := regexp.MustCompile(`<img\b[^>]*>`)
	src := regexp.MustCompile(`\bsrc="([^"]+)"`)
	width := regexp.MustCompile(`\bwidth=`)
	height := regexp.MustCompile(`\bheight=`)
	return tags.ReplaceAllFunc(source, func(tag []byte) []byte {
		if width.Match(tag) && height.Match(tag) {
			return tag
		}
		match := src.FindSubmatch(tag)
		if len(match) < 2 {
			return tag
		}
		u, err := url.Parse(string(match[1]))
		if err != nil || u.IsAbs() || u.Host != "" {
			return tag
		}
		path := strings.TrimPrefix(u.Path, basePath)
		path = strings.TrimPrefix(path, "/")
		if strings.Contains(path, "..") {
			return tag
		}
		root := staticDir
		if strings.HasPrefix(path, "images/") {
			root = contentDir
		}
		file, err := os.Open(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return tag
		}
		defer file.Close()
		config, _, err := image.DecodeConfig(file)
		if err != nil {
			// WebP's three lossless/lossy/extended headers store dimensions directly.
			file.Seek(0, 0)
			header := make([]byte, 30)
			n, _ := file.Read(header)
			if n < 30 || string(header[:4]) != "RIFF" || string(header[8:12]) != "WEBP" {
				return tag
			}
			switch string(header[12:16]) {
			case "VP8X":
				config.Width = 1 + int(header[24]) + (int(header[25]) << 8) + (int(header[26]) << 16)
				config.Height = 1 + int(header[27]) + (int(header[28]) << 8) + (int(header[29]) << 16)
			case "VP8 ":
				if string(header[23:26]) != "\x9d\x01\x2a" {
					return tag
				}
				config.Width = int(binary.LittleEndian.Uint16(header[26:28]) & 0x3fff)
				config.Height = int(binary.LittleEndian.Uint16(header[28:30]) & 0x3fff)
			case "VP8L":
				if header[20] != 0x2f {
					return tag
				}
				bits := binary.LittleEndian.Uint32(header[21:25])
				config.Width = 1 + int(bits&0x3fff)
				config.Height = 1 + int((bits>>14)&0x3fff)
			default:
				return tag
			}
		}
		if config.Width <= 0 || config.Height <= 0 {
			return tag
		}
		attrs := ""
		if !width.Match(tag) {
			attrs += fmt.Sprintf(` width="%d"`, config.Width)
		}
		if !height.Match(tag) {
			attrs += fmt.Sprintf(` height="%d"`, config.Height)
		}
		return []byte(strings.TrimSuffix(string(tag), ">") + attrs + ">")
	})
}

// Minification runs once during generation; the browser needs no build runtime.
var assetMinifier = func() *minify.M {
	m := minify.New()
	m.Add("text/css", &css.Minifier{Precision: 0})
	m.Add("application/javascript", &js.Minifier{Precision: 0, KeepVarNames: true})
	return m
}()

func optimizeStaticAsset(path string, source []byte) ([]byte, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".css":
		return assetMinifier.Bytes("text/css", source)
	case ".js":
		return assetMinifier.Bytes("application/javascript", source)
	default:
		return source, nil
	}
}

// Annual and platform figures describe parts of the total and are never added to it.
func prepareHistory(games []Game, stats gamestats.Cache) error {
	for i := range games {
		g := &games[i]
		for j := range g.Archive {
			item := &g.Archive[j]
			switch item.Kind {
			case "log", "screenshot", "photo", "note", "build", "choice", "save", "soundtrack", "hardware":
			default:
				return fmt.Errorf("%s: invalid archive item kind", g.ID)
			}
			if _, err := gameDate(item.Date); err != nil {
				return fmt.Errorf("%s: invalid archive date: %w", g.ID, err)
			}
			if strings.TrimSpace(item.Title) == "" && strings.TrimSpace(item.Text) == "" && item.File == "" {
				return fmt.Errorf("%s: empty archive item", g.ID)
			}
			if item.File != "" {
				if strings.Contains(item.File, "..") || strings.ContainsAny(item.File, `\?#%`) {
					return fmt.Errorf("%s: invalid archive file", g.ID)
				}
				if item.IsImage() && (!strings.HasPrefix(item.File, "images/") || strings.TrimSpace(item.Alt) == "") {
					return fmt.Errorf("%s: archive images require a local image and alt text", g.ID)
				}
				if !item.IsImage() && (item.Kind != "save" || !strings.HasPrefix(item.File, "game-files/")) {
					return fmt.Errorf("%s: archive downloads must be local save files", g.ID)
				}
				item.URL = basePath + item.File
			}
			if item.IsImage() && item.File == "" {
				return fmt.Errorf("%s: archive image missing", g.ID)
			}
		}
		stat := stats[g.ID]
		if stat.Provider == "snapshot" && g.Estimated {
			g.HoursOrigin = "Estimated"
		} else if stat.Provider == "snapshot" {
			g.HoursOrigin = "Historical"
		} else if stat.AdditionalHours != nil {
			g.HoursOrigin = "Tracked + manual"
		} else if stat.Hours != nil {
			g.HoursOrigin = "Tracked"
		}
		for year, h := range g.YearHours {
			if _, err := gameDate(year); err != nil || len(year) != 4 || h < 0 {
				return fmt.Errorf("%s: invalid annual hours", g.ID)
			}
		}
		// Each platform total includes its runs. The launcher observes the primary
		// platform; additional_hours is already in the combined cache total.
		platforms := map[string]float64{}
		var logged float64
		for _, p := range g.Playthroughs {
			if p.Hours == nil || p.Status == "trialled" {
				continue
			}
			logged += *p.Hours
			if p.Platform != "" {
				platforms[strings.ToLower(strings.TrimSpace(p.Platform))] += *p.Hours
			}
		}
		for platform, h := range g.PlatformHours {
			key := strings.ToLower(strings.TrimSpace(platform))
			if key == "" || h < 0 {
				return fmt.Errorf("%s: invalid platform hours", g.ID)
			}
			platforms[key] = max(platforms[key], h)
		}
		if g.HoursNote == "" && (len(platforms) > 0 || logged > 0) {
			if stat.Hours != nil && g.Platform != "" && stat.Provider != "snapshot" {
				key := strings.ToLower(strings.TrimSpace(g.Platform))
				platforms[key] = max(platforms[key], *stat.Hours)
			}
			sum := 0.0
			for _, h := range platforms {
				sum += h
			}
			total := max(sum, logged)
			if g.Hours == nil || total > *g.Hours {
				g.Hours = &total
				g.HoursLabel = formatPlaytime(total)
				g.HoursOrigin = "Manual"
				if stat.Hours != nil {
					g.HoursOrigin = "Tracked + manual"
				}
			}
		}
	}
	return nil
}

func applyGameIntentions(data *GamesPageData, dir string, cache gamestats.Cache, now time.Time) error {
	raw, err := os.ReadFile(filepath.Join(dir, "games-manual.json"))
	if errors.Is(err, os.ErrNotExist) {
		raw = []byte("{}")
	} else if err != nil {
		return err
	}
	var config GameIntentions
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return fmt.Errorf("game intentions: %w", err)
	}
	all := append([]Game{}, data.Playing...)
	all = append(all, data.Undated...)
	all = append(all, data.Backlog...)
	for _, year := range data.Years {
		all = append(all, year.Games...)
	}
	known := map[string]bool{}
	for _, g := range all {
		known[g.ID] = true
	}
	for _, g := range config.Planned {
		if !regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`).MatchString(g.ID) || g.Title == "" {
			return fmt.Errorf("planned games need id and title")
		}
		if known[g.ID] {
			continue
		}
		known[g.ID] = true
		planned := []Game{g}
		if err := prepareHistory(planned, cache); err != nil {
			return err
		}
		g = planned[0]
		g.Status = "wanted"
		all = append(all, g)
	}
	for id, intent := range config.Games {
		if !known[id] {
			return fmt.Errorf("intentions reference unknown game %q", id)
		}
		if intent.PlayStyle != "" && intent.PlayStyle != "finite" && intent.PlayStyle != "continuous" {
			return fmt.Errorf("%s: invalid play_style", id)
		}
		if intent.CompletedAt != "" {
			if _, err := gameDate(intent.CompletedAt); err != nil {
				return err
			}
		}
		if intent.Dropped && (intent.Wanted || intent.CompletedAt != "") {
			return fmt.Errorf("%s: conflicting intentions", id)
		}
	}
	data.Playing = nil
	data.Undated = nil
	data.Backlog = nil
	for i := range data.Years {
		data.Years[i].Games = nil
	}
	byID := map[string]Game{}
	for _, g := range all {
		intent := config.Games[g.ID]
		if intent.Status == "trialled" {
			continue
		}
		if intent.Status != "" && g.Status == "completed" {
			if err := normalizeRuns(&g); err != nil {
				return err
			}
		}
		if intent.Status != "" {
			g.Status = intent.Status
		}
		switch g.Status {
		case "trialled":
			continue
		case "want-to-play":
			g.Status = "wanted"
		case "playing", "played", "completed", "dropped", "paused", "unidentified", "wanted", "backlog", "unknown", "":
		default:
			return fmt.Errorf("%s: invalid state %q", g.ID, g.Status)
		}
		g.PlayStyle = intent.PlayStyle
		if g.PlayStyle == "" {
			g.PlayStyle = "finite"
		}
		last, _ := time.Parse(time.RFC3339, cache[g.ID].LastPlayed)
		g.Recent = !last.IsZero() && !last.Before(now.AddDate(0, 0, -14)) && !last.After(now)
		if intent.CompletedAt != "" {
			if g.Finished != "" && g.Finished != intent.CompletedAt {
				return fmt.Errorf("%s: conflicting completion dates, record a replay separately", g.ID)
			}
			g.Status = "completed"
			g.Finished = intent.CompletedAt
			g.ApproxYear = ""
			g.SortYear = 0
			g.Date = intent.CompletedAt
			g.DateLabel = gameDateLabel(g.Date)
		}
		if err := normalizeRuns(&g); err != nil {
			return err
		}
		visible := g.Playthroughs[:0]
		for _, p := range g.Playthroughs {
			if p.Status != "trialled" {
				visible = append(visible, p)
			}
		}
		if len(g.Playthroughs) > 0 && len(visible) == 0 && g.Status != "completed" {
			continue
		}
		g.Playthroughs = visible
		if len(g.Playthroughs) > 0 && intent.Status == "" {
			lastRun := g.Playthroughs[len(g.Playthroughs)-1]
			switch lastRun.Status {
			case "want-to-play":
				g.Status = "wanted"
			case "playing", "paused", "dropped", "completed":
				g.Status = lastRun.Status
			}
		}
		acquired := g.Status != "wanted"
		if intent.Wanted && g.Tracking == nil && g.Source == "" && g.Hours == nil && g.Finished == "" {
			acquired = false
		}
		switch {
		case intent.Dropped:
			g.Status = "dropped"
		case g.Status == "completed" || g.Status == "paused" || g.Status == "dropped":
		case g.Status == "playing" && (intent.Status != "" || len(g.Playthroughs) > 0):
		case g.PlayStyle == "continuous" && acquired:
			g.Status = "open-ended"
		case g.Status == "played" || g.Status == "unidentified" || g.Status == "unknown":
			// A dated personal memory belongs in the record without claiming completion.
		case !acquired:
			g.Status = "wanted"
		case g.Recent || (g.Status == "playing" && g.Tracking == nil && !g.Imported):
			// Offline games keep their manual status without implying recent activity.
			g.Status = "playing"
		case len(g.Playthroughs) > 0 || g.Hours != nil && *g.Hours > 0:
			g.Status = "played"
		default:
			g.Status = "backlog"
		}
		if g.Date == "" && g.ApproxYear == "" && len(g.Playthroughs) > 0 {
			g.Date = g.Playthroughs[0].Finished
			if g.Date == "" {
				g.Date = g.Playthroughs[0].Date
			}
			g.DateLabel = gameDateLabel(g.Date)
		}
		if g.Date == "" && g.ApproxYear == "" && !last.IsZero() && !last.After(now) && g.Hours != nil && *g.Hours > 0 {
			g.ActivityYear = last.In(time.FixedZone("IST", 19800)).Format("2006")
			g.Date = g.ActivityYear
			g.DateLabel = g.Date
		}
		// wanted only applies to an unacquired record; a matched library entry wins.
		byID[g.ID] = g
		if g.Status == "playing" || (g.Recent && g.Status == "open-ended") {
			copy := g
			copy.DisplayID = "now-" + g.ID
			data.Playing = append(data.Playing, copy)
		}
		switch g.Status {
		case "open-ended":
			data.OpenEnded = append(data.OpenEnded, g)
		case "playing":
			// Current unfinished games already have a card in Playing now.
			continue
		case "wanted":
			data.Wanted = append(data.Wanted, g)
		case "dropped":
			data.Dropped = append(data.Dropped, g)
		case "backlog":
			data.Backlog = append(data.Backlog, g)
		default:
			if g.Date == "" && (g.ApproxYear == "" || g.SortYear == 0) {
				data.Undated = append(data.Undated, g)
				continue
			}
			label := ""
			if len(g.Date) >= 4 {
				label = g.Date[:4]
			}
			key, _ := strconv.Atoi(label)
			if g.ApproxYear != "" {
				label = g.ApproxYear
				key = g.SortYear
			}
			index := -1
			for i := range data.Years {
				if data.Years[i].Year == label {
					index = i
					break
				}
			}
			if index < 0 {
				data.Years = append(data.Years, GameYear{Year: label, ID: generateSlug(label), SortYear: key})
				index = len(data.Years) - 1
			}
			data.Years[index].Games = append(data.Years[index].Games, g)
		}
	}
	sort.SliceStable(data.Years, func(i, j int) bool { return data.Years[i].SortYear > data.Years[j].SortYear })
	sort.SliceStable(data.Playing, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339, cache[data.Playing[i].ID].LastPlayed)
		b, _ := time.Parse(time.RFC3339, cache[data.Playing[j].ID].LastPlayed)
		return a.After(b)
	})
	data.Playtime = nil
	for _, g := range byID {
		if g.Hours != nil && *g.Hours > 0 {
			data.Playtime = append(data.Playtime, g)
		}
	}
	sort.Slice(data.Playtime, func(i, j int) bool {
		a, b := data.Playtime[i], data.Playtime[j]
		if *a.Hours == *b.Hours {
			return a.Title < b.Title
		}
		return *a.Hours > *b.Hours
	})

	return nil
}
