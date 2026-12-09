//go:build windows && amd64

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"xxmimm/internal/gamebanana"
)

const charactersCacheTTL = 24 * time.Hour

type CharacterInfo struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	IconURL string `json:"icon_url"`
	Custom  bool   `json:"custom"`
}

type LoaderCharacterOverrides struct {
	Added   []CharacterInfo   `json:"added"`
	Renamed map[string]string `json:"renamed"`
	Hidden  []string          `json:"hidden"`
}

type characterOverridesFile struct {
	Version int                                  `json:"version"`
	Loaders map[string]*LoaderCharacterOverrides `json:"loaders"`
}

type charactersCacheFile struct {
	Loader     string                      `json:"loader"`
	FetchedAt  time.Time                   `json:"fetched_at"`
	Characters []gamebanana.CharacterEntry `json:"characters"`
}

var charactersMu sync.Mutex

func (a *App) loaderName() string {
	name := a.spoofName
	if name == "" {
		exe, err := os.Executable()
		if err != nil {
			return ""
		}
		name = filepath.Dir(exe)
	}

	name = filepath.Base(filepath.Clean(name))
	if name == "." || name == string(filepath.Separator) {
		return ""
	}
	return name
}

func (a *App) charactersCachePath(loader string) string {
	return filepath.Join(a.root, "cache", fmt.Sprintf("characters-%s.json", strings.ToLower(loader)))
}

func (a *App) charactersOverridesPath() string {
	return filepath.Join(a.root, "characters.json")
}

func (a *App) readCharactersCache(loader string) (*charactersCacheFile, error) {
	data, err := os.ReadFile(a.charactersCachePath(loader))
	if err != nil {
		return nil, err
	}

	var cache charactersCacheFile
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}
	return &cache, nil
}

func (a *App) writeCharactersCache(loader string, entries []gamebanana.CharacterEntry) error {
	path := a.charactersCachePath(loader)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	cache := charactersCacheFile{
		Loader:     loader,
		FetchedAt:  time.Now(),
		Characters: entries,
	}

	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (a *App) refreshCharacters(loader string) error {
	entries, err := gamebanana.FetchCharacters(loader)
	if err != nil {
		return err
	}
	return a.writeCharactersCache(loader, entries)
}

func (a *App) ensureCharactersCache() {
	loader := a.loaderName()
	if loader == "" {
		return
	}

	cache, err := a.readCharactersCache(loader)
	if err == nil && time.Since(cache.FetchedAt) < charactersCacheTTL && len(cache.Characters) > 0 {
		return
	}

	go func() {
		charactersMu.Lock()
		defer charactersMu.Unlock()

		if cache, cacheErr := a.readCharactersCache(loader); cacheErr == nil &&
			time.Since(cache.FetchedAt) < charactersCacheTTL &&
			len(cache.Characters) > 0 {
			return
		}

		if err := a.refreshCharacters(loader); err != nil {
			fmt.Printf("[characters] refresh failed for %s: %v\n", loader, err)
		}
	}()
}

func (a *App) fetchedCharacters(loader string) []gamebanana.CharacterEntry {
	cache, err := a.readCharactersCache(loader)
	if err == nil && len(cache.Characters) > 0 {
		return cache.Characters
	}

	entries, err := gamebanana.FetchCharacters(loader)
	if err != nil {
		return nil
	}
	_ = a.writeCharactersCache(loader, entries)
	return entries
}

func (a *App) readCharacterOverrides() characterOverridesFile {
	overrides := characterOverridesFile{
		Version: 1,
		Loaders: map[string]*LoaderCharacterOverrides{},
	}

	data, err := os.ReadFile(a.charactersOverridesPath())
	if err != nil {
		return overrides
	}

	if err := json.Unmarshal(data, &overrides); err != nil {
		return characterOverridesFile{
			Version: 1,
			Loaders: map[string]*LoaderCharacterOverrides{},
		}
	}

	if overrides.Loaders == nil {
		overrides.Loaders = map[string]*LoaderCharacterOverrides{}
	}
	if overrides.Version == 0 {
		overrides.Version = 1
	}
	return overrides
}

func (a *App) writeCharacterOverrides(overrides characterOverridesFile) error {
	path := a.charactersOverridesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(overrides, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (a *App) loaderOverrides(loader string) LoaderCharacterOverrides {
	all := a.readCharacterOverrides()
	if ov, ok := all.Loaders[loader]; ok && ov != nil {
		out := *ov
		if out.Renamed == nil {
			out.Renamed = map[string]string{}
		}
		if out.Added == nil {
			out.Added = []CharacterInfo{}
		}
		if out.Hidden == nil {
			out.Hidden = []string{}
		}
		return out
	}

	return LoaderCharacterOverrides{
		Added:   []CharacterInfo{},
		Renamed: map[string]string{},
		Hidden:  []string{},
	}
}

func (a *App) GetCharacters() []CharacterInfo {
	loader := a.loaderName()
	if loader == "" {
		return []CharacterInfo{}
	}

	charactersMu.Lock()
	defer charactersMu.Unlock()

	return a.buildCharacterList(loader)
}

func canonicalCharacterName(renamed map[string]string, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if to, ok := renamed[name]; ok {
		return strings.TrimSpace(to)
	}
	for from, to := range renamed {
		if strings.EqualFold(strings.TrimSpace(from), name) {
			return strings.TrimSpace(to)
		}
	}
	return name
}

func (a *App) buildCharacterList(loader string) []CharacterInfo {
	fetched := a.fetchedCharacters(loader)
	overrides := a.loaderOverrides(loader)

	hidden := make(map[string]bool, len(overrides.Hidden))
	for _, name := range overrides.Hidden {
		hidden[strings.ToLower(strings.TrimSpace(name))] = true
	}

	renamed := make(map[string]string, len(overrides.Renamed))
	for from, to := range overrides.Renamed {
		from = strings.ToLower(strings.TrimSpace(from))
		to = strings.TrimSpace(to)
		if from != "" && to != "" {
			renamed[from] = to
		}
	}

	seen := make(map[string]bool)
	result := make([]CharacterInfo, 0, len(fetched)+len(overrides.Added))

	appendCharacter := func(info CharacterInfo, originalNames ...string) {
		info.Name = strings.TrimSpace(info.Name)
		if info.Name == "" || strings.EqualFold(info.Name, otherFXCharacter) {
			return
		}
		key := strings.ToLower(info.Name)
		if hidden[key] {
			return
		}
		for _, original := range originalNames {
			original = strings.ToLower(strings.TrimSpace(original))
			if original != "" && hidden[original] {
				return
			}
		}
		if seen[key] {
			return
		}
		seen[key] = true
		result = append(result, info)
	}

	for _, entry := range fetched {
		originalName := strings.TrimSpace(entry.Name)
		name := canonicalCharacterName(renamed, originalName)
		appendCharacter(CharacterInfo{
			ID:      entry.ID,
			Name:    name,
			IconURL: entry.IconURL,
		}, originalName)
	}

	for _, entry := range overrides.Added {
		originalName := strings.TrimSpace(entry.Name)
		name := canonicalCharacterName(renamed, originalName)
		entry.Custom = true
		entry.Name = name
		appendCharacter(entry, originalName)
	}

	if a.db != nil {
		rows, err := a.db.Query("SELECT DISTINCT COALESCE(character, '') FROM mods")
		if err == nil {
			for rows.Next() {
				var name string
				if rows.Scan(&name) == nil {
					name = strings.TrimSpace(name)
					if name == "" || strings.EqualFold(name, otherFXCharacter) {
						continue
					}
					appendCharacter(CharacterInfo{Name: name})
				}
			}
			rows.Close()
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result
}

func (a *App) resolveCharacter(loader string, categoryID int, categoryName, superCategoryName string) string {
	if loader == "" {
		return otherFXCharacter
	}

	charactersMu.Lock()
	defer charactersMu.Unlock()

	fetched := a.fetchedCharacters(loader)
	overrides := a.loaderOverrides(loader)

	canonical := func(name string) string {
		return canonicalCharacterName(overrides.Renamed, name)
	}

	if categoryID > 0 {
		for _, entry := range fetched {
			if entry.ID == categoryID && strings.TrimSpace(entry.Name) != "" {
				return canonical(strings.TrimSpace(entry.Name))
			}
		}
	}

	categoryName = strings.TrimSpace(categoryName)
	if categoryName != "" {
		for _, entry := range fetched {
			if strings.EqualFold(strings.TrimSpace(entry.Name), categoryName) {
				return canonical(strings.TrimSpace(entry.Name))
			}
		}
		for _, entry := range overrides.Added {
			if strings.EqualFold(strings.TrimSpace(entry.Name), categoryName) {
				return canonical(strings.TrimSpace(entry.Name))
			}
		}
	}

	return otherFXCharacter
}

func (a *App) GetCharacterOverrides() LoaderCharacterOverrides {
	loader := a.loaderName()
	charactersMu.Lock()
	defer charactersMu.Unlock()
	return a.loaderOverrides(loader)
}

func (a *App) SaveCharacterOverrides(payload LoaderCharacterOverrides) string {
	loader := a.loaderName()
	if loader == "" {
		return "Unknown loader"
	}

	charactersMu.Lock()
	defer charactersMu.Unlock()

	clean := LoaderCharacterOverrides{
		Added:   []CharacterInfo{},
		Renamed: map[string]string{},
		Hidden:  []string{},
	}

	seen := make(map[string]bool)
	for _, entry := range payload.Added {
		entry.Name = strings.TrimSpace(entry.Name)
		if entry.Name == "" || strings.EqualFold(entry.Name, otherFXCharacter) {
			continue
		}
		key := strings.ToLower(entry.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		entry.Custom = true
		entry.IconURL = strings.TrimSpace(entry.IconURL)
		clean.Added = append(clean.Added, entry)
	}

	for from, to := range payload.Renamed {
		from = strings.TrimSpace(from)
		to = strings.TrimSpace(to)
		if from == "" || to == "" || strings.EqualFold(from, to) {
			continue
		}
		clean.Renamed[from] = to
	}

	for _, name := range payload.Hidden {
		name = strings.TrimSpace(name)
		if name != "" {
			clean.Hidden = append(clean.Hidden, name)
		}
	}

	overrides := a.readCharacterOverrides()
	oldLoader := LoaderCharacterOverrides{Renamed: map[string]string{}}
	if previous, ok := overrides.Loaders[loader]; ok && previous != nil && previous.Renamed != nil {
		oldLoader.Renamed = previous.Renamed
	}

	overrides.Loaders[loader] = &clean

	if err := a.writeCharacterOverrides(overrides); err != nil {
		return err.Error()
	}

	a.migrateCharacterRenames(oldLoader.Renamed, clean.Renamed)
	return "Success"
}

func (a *App) migrateCharacterRenames(oldRenamed, newRenamed map[string]string) {
	if a.db == nil || len(newRenamed) == 0 {
		return
	}

	type renameTarget struct {
		to      string
		sources map[string]bool
	}

	targets := make([]renameTarget, 0, len(newRenamed))
	for from, to := range newRenamed {
		sources := map[string]bool{
			strings.ToLower(strings.TrimSpace(from)): true,
		}
		if previous := canonicalCharacterName(oldRenamed, from); previous != "" {
			sources[strings.ToLower(strings.TrimSpace(previous))] = true
		}
		targets = append(targets, renameTarget{to: to, sources: sources})
	}

	rows, err := a.db.Query("SELECT uuid, COALESCE(character, '') FROM mods")
	if err != nil {
		return
	}

	type pendingUpdate struct {
		id   string
		name string
	}
	updates := make([]pendingUpdate, 0)

	for rows.Next() {
		var id, character string
		if rows.Scan(&id, &character) != nil {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(character))
		if key == "" {
			continue
		}
		for _, target := range targets {
			if target.sources[key] {
				updates = append(updates, pendingUpdate{id: id, name: target.to})
				break
			}
		}
	}
	rows.Close()

	for _, item := range updates {
		if _, err := a.db.Exec("UPDATE mods SET character = ? WHERE uuid = ?", item.name, item.id); err != nil {
			fmt.Printf("[characters] could not update mod %s: %v\n", item.id, err)
		}
	}
}

func (a *App) RefreshCharacters() string {
	loader := a.loaderName()
	if loader == "" {
		return "Unknown loader"
	}

	charactersMu.Lock()
	defer charactersMu.Unlock()

	if err := a.refreshCharacters(loader); err != nil {
		return err.Error()
	}
	return "Success"
}
