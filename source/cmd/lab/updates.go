package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type updateInfo struct {
	Version, Available, Previous, Message string
	Auto                                  bool
}

var updatesState updateInfo
var updatesHome, updatesBundle, bundleVersion string
var catalogVersionPattern = regexp.MustCompile("^[0-9a-f]{16}$")
var updateFiles = strings.Fields("ability_recipes.json battle_recipes.json campaign_rosters.json characters.json consume_tables.json custom_heroes.json fortify_tables.json gear.json hero_auras.json hero_pool.json intrinsic_passives.json nexus_game_changers.json nexus_rosters.json pvp_rules.json runes.json stat_budget.json stat_budget_heroes.json")

const updateURL = "https://codeload.github.com/jealous-sound/hoda-custom-backend/zip/refs/heads/main"
const maxUpdateBytes = 48 << 20

func hashCatalog(dir string) (string, error) {
	h := sha256.New()
	for _, name := range updateFiles {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %d\n", name, len(raw))
		h.Write(raw)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8]), nil
}

func dataForVersion(version string) string {
	if version == bundleVersion || !catalogVersionPattern.MatchString(version) {
		return updatesBundle
	}
	return filepath.Join(updatesHome, version)
}

func ActiveData() (string, string) { return dataForVersion(updatesState.Version), updatesState.Version }

func InitUpdates(home, bundled string) error {
	updatesHome = filepath.Join(home, "catalogs")
	updatesBundle = bundled
	var err error
	bundleVersion, err = hashCatalog(bundled)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(updatesHome, 0700); err != nil {
		return err
	}
	updatesState = updateInfo{Version: bundleVersion, Message: "Using bundled combat data."}
	raw, err := os.ReadFile(filepath.Join(updatesHome, "versions.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var state updateInfo
	if json.Unmarshal(raw, &state) != nil || !catalogVersionPattern.MatchString(state.Version) {
		updatesState.Message = "Invalid update settings. Using bundled combat data."
		return nil
	}
	v, e := hashCatalog(dataForVersion(state.Version))
	if e != nil || v != state.Version {
		updatesState.Message = "Selected catalog is missing or changed. Using bundled combat data."
		return nil
	}
	updatesState = state
	return nil
}

func saveUpdate(s updateInfo) (any, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(updatesHome, "state-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(updatesHome, "versions.json"))
	}
	if err != nil {
		return nil, err
	}
	updatesState = s
	return s, nil
}

func validateCatalog(dir string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("incompatible game data, simulator update required")
		}
	}()
	engine, err := LoadEngine(dir)
	if err != nil {
		return fmt.Errorf("incompatible game data: %w", err)
	}
	if len(engine.Cards) < 5 {
		return errors.New("incomplete hero catalog")
	}
	return nil
}

func stageUpdate(body io.Reader) (string, error) {
	if body == nil {
		return "", errors.New("choose a game data ZIP")
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxUpdateBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxUpdateBytes {
		return "", errors.New("archive exceeds 48 MiB")
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", errors.New("expected a game data ZIP")
	}
	dir, err := os.MkdirTemp(updatesHome, "staging-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	files := map[string]bool{}
	for _, k := range updateFiles {
		files[k] = false
	}
	remaining := int64(maxUpdateBytes)
	prefix := ""
	for _, file := range zr.File {
		name := path.Base(file.Name)
		seen, ok := files[name]
		if !ok {
			continue
		}
		folder := path.Dir(file.Name)
		if folder != "." && folder != "data" && !strings.HasSuffix("/"+folder, "/internal/catalog/data") {
			continue
		}
		if seen || (prefix != "" && prefix != folder) {
			return "", errors.New("multiple catalogs in archive")
		}
		prefix = folder
		if !file.Mode().IsRegular() || file.UncompressedSize64 > uint64(remaining) {
			return "", errors.New("invalid entry or expanded catalog exceeds 48 MiB")
		}
		r, err := file.Open()
		if err != nil {
			return "", err
		}
		contents, err := io.ReadAll(io.LimitReader(r, remaining+1))
		r.Close()
		if err != nil {
			return "", err
		}
		remaining -= int64(len(contents))
		if remaining < 0 || !json.Valid(contents) {
			return "", fmt.Errorf("invalid data in %s", name)
		}
		if err = os.WriteFile(filepath.Join(dir, name), contents, 0600); err != nil {
			return "", err
		}
		files[name] = true
	}
	for _, name := range updateFiles {
		if !files[name] {
			return "", fmt.Errorf("missing %s. Use a full backend ZIP or a ZIP of internal/catalog/data", name)
		}
	}
	v, err := hashCatalog(dir)
	if err != nil {
		return "", err
	}
	dest := dataForVersion(v)
	if saved, e := hashCatalog(dest); e == nil && saved == v {
		return v, nil
	}
	if err = validateCatalog(dir); err != nil {
		return "", err
	}
	if err = os.Rename(dir, dest); err != nil {
		return "", err
	}
	return v, nil
}

func downloadCatalog() (string, error) {
	client := http.Client{Timeout: 35 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != "codeload.github.com" || len(via) > 3 {
			return errors.New("unexpected update redirect")
		}
		return nil
	}}
	resp, err := client.Get(updateURL)
	if err != nil {
		return "", fmt.Errorf("GitHub update unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("GitHub update unavailable (%s)", resp.Status)
	}
	return stageUpdate(resp.Body)
}

func Updates(action string, body io.Reader) (any, error) {
	s := updatesState
	var err error
	var next string
	switch action {
	case "status":
		return s, nil
	case "enable", "disable":
		s.Auto = action == "enable"
		s.Message = "Automatic catalog updates disabled."
		if s.Auto {
			s.Message = "Automatic catalog updates enabled on launch."
		}
		return saveUpdate(s)
	case "auto", "check":
		if action == "auto" && !s.Auto {
			return s, nil
		}
		next, err = downloadCatalog()
	case "install":
		next = s.Available
	case "rollback":
		next = s.Previous
		s.Auto = false
	case "import":
		next, err = stageUpdate(body)
		s.Auto = false
	default:
		return nil, errors.New("unknown update action")
	}
	if err != nil {
		updatesState.Message = "Keeping current catalog. " + err.Error()
		return nil, err
	}
	if !catalogVersionPattern.MatchString(next) {
		return nil, errors.New("no matching catalog available")
	}
	if next == s.Version {
		s.Available = ""
		s.Message = "Catalog already matches this version."
		return saveUpdate(s)
	}
	if action == "check" {
		s.Available = next
		s.Message = "Game data downloaded. Install to activate."
		return saveUpdate(s)
	}
	dir := dataForVersion(next)
	v, err := hashCatalog(dir)
	if err != nil || v != next {
		return nil, errors.New("catalog missing or changed. Check for updates again")
	}
	if err = validateCatalog(dir); err != nil {
		return nil, err
	}
	s.Previous, s.Version, s.Available = s.Version, next, ""
	s.Message = "Combat data updated. Engine code is unchanged."
	if action == "rollback" {
		s.Message = "Previous catalog restored. Automatic updates disabled."
	}
	return saveUpdate(s)
}
