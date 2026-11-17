// Package metadata fetches posters, backdrops, descriptions and cast from
// TMDB, caches images on the drive, and keeps titles fresh (TMDB's terms
// allow caching for at most six months; DriveFlix refreshes after 150 days).
package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultAPIBase   = "https://api.themoviedb.org/3"
	DefaultImageBase = "https://image.tmdb.org/t/p"
)

// Client is a small TMDB v3 client with rate limiting and retries.
type Client struct {
	APIKey    string // v3 API key, or a v4 read access token (starts with "eyJ")
	APIBase   string
	ImageBase string
	Language  string
	HTTP      *http.Client
	// MinInterval spaces requests out; TMDB allows roughly 40-50 per
	// second, DriveFlix stays far below that.
	MinInterval time.Duration

	mu    sync.Mutex
	last  time.Time
	keyMu sync.RWMutex
}

// ErrNoKey is returned when no TMDB API key is configured.
var ErrNoKey = errors.New("no TMDB API key configured")

// ErrNotFound is returned for unknown TMDB ids.
var ErrNotFound = errors.New("not found on TMDB")

// NewClient returns a client with sensible defaults.
func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:      strings.TrimSpace(apiKey),
		APIBase:     DefaultAPIBase,
		ImageBase:   DefaultImageBase,
		Language:    "en-US",
		HTTP:        &http.Client{Timeout: 20 * time.Second},
		MinInterval: 100 * time.Millisecond,
	}
}

func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	next := c.last.Add(c.MinInterval)
	now := time.Now()
	if next.Before(now) {
		next = now
	}
	c.last = next
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(next)):
		return nil
	}
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	key := c.Key()
	if key == "" {
		return ErrNoKey
	}
	if q == nil {
		q = url.Values{}
	}
	if c.Language != "" {
		q.Set("language", c.Language)
	}
	bearer := strings.HasPrefix(key, "eyJ")
	if !bearer {
		q.Set("api_key", key)
	}
	u := strings.TrimRight(c.APIBase, "/") + path + "?" + q.Encode()

	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if err := c.wait(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		if bearer {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			sleep(ctx, backoff(attempt, ""))
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusOK:
			return json.Unmarshal(body, out)
		case resp.StatusCode == http.StatusNotFound:
			return ErrNotFound
		case resp.StatusCode == http.StatusUnauthorized:
			return errors.New("TMDB rejected the API key; check tmdb.api_key in config/driveflix.yaml")
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			lastErr = fmt.Errorf("TMDB returned %d", resp.StatusCode)
			sleep(ctx, backoff(attempt, resp.Header.Get("Retry-After")))
		default:
			return fmt.Errorf("TMDB returned %d", resp.StatusCode)
		}
	}
	return lastErr
}

func backoff(attempt int, retryAfter string) time.Duration {
	if s, err := strconv.Atoi(retryAfter); err == nil && s > 0 && s < 60 {
		return time.Duration(s) * time.Second
	}
	return time.Duration(1<<attempt) * 500 * time.Millisecond
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// SearchResult is one hit from a TMDB search.
type SearchResult struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	Year       int     `json:"year,omitempty"`
	Overview   string  `json:"overview,omitempty"`
	PosterPath string  `json:"poster_path,omitempty"`
	Popularity float64 `json:"popularity"`
}

type searchResp struct {
	Results []struct {
		ID           int     `json:"id"`
		Title        string  `json:"title"`
		Name         string  `json:"name"`
		ReleaseDate  string  `json:"release_date"`
		FirstAirDate string  `json:"first_air_date"`
		Overview     string  `json:"overview"`
		PosterPath   string  `json:"poster_path"`
		Popularity   float64 `json:"popularity"`
	} `json:"results"`
}

// Search looks up a movie ("movie") or show ("show") by name and optional year.
func (c *Client) Search(ctx context.Context, kind, query string, year int) ([]SearchResult, error) {
	path, yearKey := "/search/movie", "year"
	if kind == "show" {
		path, yearKey = "/search/tv", "first_air_date_year"
	}
	q := url.Values{"query": {query}, "include_adult": {"false"}}
	if year > 0 {
		q.Set(yearKey, strconv.Itoa(year))
	}
	var r searchResp
	if err := c.get(ctx, path, q, &r); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(r.Results))
	for _, x := range r.Results {
		name, date := x.Title, x.ReleaseDate
		if kind == "show" {
			name, date = x.Name, x.FirstAirDate
		}
		out = append(out, SearchResult{ID: x.ID, Name: name, Year: yearOf(date),
			Overview: x.Overview, PosterPath: x.PosterPath, Popularity: x.Popularity})
	}
	return out, nil
}

func yearOf(date string) int {
	if len(date) >= 4 {
		y, _ := strconv.Atoi(date[:4])
		return y
	}
	return 0
}

// CastMember is one credited actor.
type CastMember struct {
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
}

// Details is the metadata DriveFlix stores for a title.
type Details struct {
	ID            int
	Name          string
	Year          int
	Overview      string
	Tagline       string
	Rating        float64
	Genres        []string
	PosterPath    string
	BackdropPath  string
	RuntimeMin    int
	Cast          []CastMember
	Seasons       []int  // season numbers, shows only
	Certification string // US rating, e.g. "G", "PG-13", "TV-Y7"; "" if unknown
}

type detailsResp struct {
	ID             int                     `json:"id"`
	Title          string                  `json:"title"`
	Name           string                  `json:"name"`
	ReleaseDate    string                  `json:"release_date"`
	FirstAirDate   string                  `json:"first_air_date"`
	Overview       string                  `json:"overview"`
	Tagline        string                  `json:"tagline"`
	VoteAverage    float64                 `json:"vote_average"`
	PosterPath     string                  `json:"poster_path"`
	BackdropPath   string                  `json:"backdrop_path"`
	Runtime        int                     `json:"runtime"`
	EpisodeRunTime []int                   `json:"episode_run_time"`
	Genres         []struct{ Name string } `json:"genres"`
	Seasons        []struct {
		SeasonNumber int `json:"season_number"`
	} `json:"seasons"`
	Credits struct {
		Cast []struct {
			Name      string `json:"name"`
			Character string `json:"character"`
		} `json:"cast"`
	} `json:"credits"`
	ReleaseDates struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Dates   []struct {
				Certification string `json:"certification"`
				Type          int    `json:"type"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	ContentRatings struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Rating  string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
}

// Details fetches a movie or show with its top billed cast.
func (c *Client) Details(ctx context.Context, kind string, id int) (*Details, error) {
	path, extra := "/movie/"+strconv.Itoa(id), "credits,release_dates"
	if kind == "show" {
		path, extra = "/tv/"+strconv.Itoa(id), "credits,content_ratings"
	}
	var r detailsResp
	if err := c.get(ctx, path, url.Values{"append_to_response": {extra}}, &r); err != nil {
		return nil, err
	}
	d := &Details{ID: r.ID, Overview: r.Overview, Tagline: r.Tagline, Rating: r.VoteAverage,
		PosterPath: r.PosterPath, BackdropPath: r.BackdropPath, RuntimeMin: r.Runtime,
		Genres: []string{}, Cast: []CastMember{}}
	if kind == "show" {
		d.Name, d.Year = r.Name, yearOf(r.FirstAirDate)
		if len(r.EpisodeRunTime) > 0 {
			d.RuntimeMin = r.EpisodeRunTime[0]
		}
		for _, s := range r.Seasons {
			d.Seasons = append(d.Seasons, s.SeasonNumber)
		}
	} else {
		d.Name, d.Year = r.Title, yearOf(r.ReleaseDate)
	}
	for _, g := range r.Genres {
		d.Genres = append(d.Genres, g.Name)
	}
	d.Certification = usCertification(r)
	for i, cm := range r.Credits.Cast {
		if i == 10 {
			break
		}
		d.Cast = append(d.Cast, CastMember{Name: cm.Name, Character: cm.Character})
	}
	return d, nil
}

// EpisodeInfo is TMDB data for one episode.
type EpisodeInfo struct {
	Number    int
	Name      string
	Overview  string
	StillPath string
	AirDate   string
}

// Season fetches the episode list of one season of a show.
func (c *Client) Season(ctx context.Context, showID, season int) ([]EpisodeInfo, error) {
	var r struct {
		Episodes []struct {
			EpisodeNumber int    `json:"episode_number"`
			Name          string `json:"name"`
			Overview      string `json:"overview"`
			StillPath     string `json:"still_path"`
			AirDate       string `json:"air_date"`
		} `json:"episodes"`
	}
	if err := c.get(ctx, fmt.Sprintf("/tv/%d/season/%d", showID, season), nil, &r); err != nil {
		return nil, err
	}
	out := make([]EpisodeInfo, 0, len(r.Episodes))
	for _, e := range r.Episodes {
		out = append(out, EpisodeInfo{Number: e.EpisodeNumber, Name: e.Name, Overview: e.Overview,
			StillPath: e.StillPath, AirDate: e.AirDate})
	}
	return out, nil
}

// Image downloads an image at the given TMDB size ("w500", "w1280"...).
func (c *Client) Image(ctx context.Context, size, path string) ([]byte, error) {
	if path == "" {
		return nil, ErrNotFound
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.ImageBase, "/") + "/" + size + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image download returned %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 10<<20))
}

// usCertification picks the US rating: for movies the theatrical (type 3)
// certification if present, else any non-empty US one; for shows the US
// content rating.
func usCertification(r detailsResp) string {
	for _, c := range r.ContentRatings.Results {
		if c.Country == "US" && c.Rating != "" {
			return strings.TrimSpace(c.Rating)
		}
	}
	for _, c := range r.ReleaseDates.Results {
		if c.Country != "US" {
			continue
		}
		fallback := ""
		for _, d := range c.Dates {
			cert := strings.TrimSpace(d.Certification)
			if cert == "" {
				continue
			}
			if d.Type == 3 {
				return cert
			}
			if fallback == "" {
				fallback = cert
			}
		}
		if fallback != "" {
			return fallback
		}
	}
	return ""
}

// Key returns the API key in use.
func (c *Client) Key() string {
	c.keyMu.RLock()
	defer c.keyMu.RUnlock()
	return c.APIKey
}

// SetKey changes the API key while DriveFlix runs (admin settings page).
func (c *Client) SetKey(k string) {
	c.keyMu.Lock()
	c.APIKey = strings.TrimSpace(k)
	c.keyMu.Unlock()
}
