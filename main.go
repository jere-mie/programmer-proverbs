package main

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultVersion = "0.1.0"

var version = defaultVersion

//go:embed proverbs.txt
var proverbData embed.FS

type proverb struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type apiError struct {
	Error      string `json:"error"`
	Version    string `json:"version"`
	APIVersion string `json:"api_version"`
}

type apiInfo struct {
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	APIVersion string   `json:"api_version"`
	Endpoints  []string `json:"endpoints,omitempty"`
}

type proverbEnvelope struct {
	Version    string    `json:"version"`
	APIVersion string    `json:"api_version"`
	Proverb    proverb   `json:"proverb"`
	Count      int       `json:"count"`
	Requested  string    `json:"requested"`
	SelectedAt time.Time `json:"selected_at"`
}

type proverbListEnvelope struct {
	Version    string    `json:"version"`
	APIVersion string    `json:"api_version"`
	Count      int       `json:"count"`
	Proverbs   []proverb `json:"proverbs"`
}

type app struct {
	proverbs []string
	now      func() time.Time
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("programmer-proverbs %s\n", version)
		return
	}

	proverbs, err := loadProverbs()
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           newApp(proverbs),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("programmer-proverbs %s listening on %s", version, *addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func newApp(proverbs []string) http.Handler {
	return &app{proverbs: proverbs, now: time.Now}
}

func loadProverbs() ([]string, error) {
	data, err := fs.ReadFile(proverbData, "proverbs.txt")
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(data), "\n")
	proverbs := make([]string, 0, len(lines))
	for _, line := range lines {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		proverbs = append(proverbs, text)
	}

	if len(proverbs) == 0 {
		return nil, errors.New("no proverbs found in embedded data")
	}

	return proverbs, nil
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{Error: "method not allowed", Version: version, APIVersion: "v1"})
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}

	switch {
	case path == "/":
		writeJSON(w, http.StatusOK, apiInfo{
			Name:       "programmer-proverbs",
			Version:    version,
			APIVersion: "v1",
			Endpoints: []string{
				"GET /api/v1/proverbs",
				"GET /api/v1/proverbs/{id}",
				"GET /api/v1/proverbs/random",
				"GET /api/v1/proverbs/today",
				"GET /healthz",
				"GET /version",
			},
		})
	case path == "/version":
		writeJSON(w, http.StatusOK, apiInfo{
			Name:       "programmer-proverbs",
			Version:    version,
			APIVersion: "v1",
		})
	case path == "/healthz":
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	case path == "/api/v1/proverbs":
		a.handleProverbList(w, r)
	case path == "/api/v1/proverbs/random":
		a.handleRandom(w)
	case path == "/api/v1/proverbs/today":
		a.handleToday(w)
	case strings.HasPrefix(path, "/api/v1/proverbs/"):
		a.handleProverbByID(w, strings.TrimPrefix(path, "/api/v1/proverbs/"))
	default:
		writeJSON(w, http.StatusNotFound, apiError{Error: "not found", Version: version, APIVersion: "v1"})
	}
}

func (a *app) handleProverbList(w http.ResponseWriter, r *http.Request) {
	limit := len(a.proverbs)
	offset := 0

	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, apiError{Error: "limit must be a non-negative integer", Version: version, APIVersion: "v1"})
			return
		}
		limit = parsed
	}

	if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, apiError{Error: "offset must be a non-negative integer", Version: version, APIVersion: "v1"})
			return
		}
		offset = parsed
	}

	if offset >= len(a.proverbs) || limit == 0 {
		writeJSON(w, http.StatusOK, proverbListEnvelope{Version: version, APIVersion: "v1", Count: len(a.proverbs), Proverbs: []proverb{}})
		return
	}

	end := offset + limit
	if end > len(a.proverbs) {
		end = len(a.proverbs)
	}

	proverbs := make([]proverb, 0, end-offset)
	for i := offset; i < end; i++ {
		proverbs = append(proverbs, proverb{ID: i + 1, Text: a.proverbs[i]})
	}

	writeJSON(w, http.StatusOK, proverbListEnvelope{Version: version, APIVersion: "v1", Count: len(a.proverbs), Proverbs: proverbs})
}

func (a *app) handleRandom(w http.ResponseWriter) {
	idx, err := randomIndex(len(a.proverbs))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "failed to choose a proverb", Version: version, APIVersion: "v1"})
		return
	}

	now := a.now().UTC()
	writeJSON(w, http.StatusOK, proverbEnvelope{
		Version:    version,
		APIVersion: "v1",
		Proverb:    proverb{ID: idx + 1, Text: a.proverbs[idx]},
		Count:      len(a.proverbs),
		Requested:  "random",
		SelectedAt: now,
	})
}

func (a *app) handleToday(w http.ResponseWriter) {
	now := a.now().UTC()
	dayIndex := int(now.Unix() / 86400)
	idx := dayIndex % len(a.proverbs)
	if idx < 0 {
		idx += len(a.proverbs)
	}

	writeJSON(w, http.StatusOK, proverbEnvelope{
		Version:    version,
		APIVersion: "v1",
		Proverb:    proverb{ID: idx + 1, Text: a.proverbs[idx]},
		Count:      len(a.proverbs),
		Requested:  now.Format("2006-01-02"),
		SelectedAt: now,
	})
}

func (a *app) handleProverbByID(w http.ResponseWriter, rawID string) {
	id, err := strconv.Atoi(rawID)
	if err != nil || id < 1 || id > len(a.proverbs) {
		writeJSON(w, http.StatusNotFound, apiError{Error: "proverb not found", Version: version, APIVersion: "v1"})
		return
	}

	now := a.now().UTC()
	writeJSON(w, http.StatusOK, proverbEnvelope{
		Version:    version,
		APIVersion: "v1",
		Proverb:    proverb{ID: id, Text: a.proverbs[id-1]},
		Count:      len(a.proverbs),
		Requested:  strconv.Itoa(id),
		SelectedAt: now,
	})
}

func randomIndex(max int) (int, error) {
	if max <= 0 {
		return 0, errors.New("max must be positive")
	}

	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}

	return int(n.Int64()), nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}
