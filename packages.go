//go:build windows && amd64

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"xxmimm/internal"
)

const (
	packageFormatName    = "xxmimm-package"
	packageFormatVersion = 1

	packageKindCollection = "collection"
	packageKindMod        = "mod"

	packageExtension = ".mmp"
)

type PackageMod struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SourceURL   string `json:"source_url"`
	Character   string `json:"character"`
	IsNSFW      bool   `json:"is_nsfw"`
	PreviewPath string `json:"preview_path,omitempty"`
}

type PackageManifest struct {
	Format     string       `json:"format"`
	Version    int          `json:"version"`
	AppVersion string       `json:"app_version"`
	Loader     string       `json:"loader"`
	GameName   string       `json:"game_name"`
	Kind       string       `json:"kind"`
	CreatedAt  string       `json:"created_at"`
	Mods       []PackageMod `json:"mods"`
}

type PackageInspectResult struct {
	Path          string `json:"path"`
	Format        string `json:"format"`
	Version       int    `json:"version"`
	AppVersion    string `json:"app_version"`
	Loader        string `json:"loader"`
	GameName      string `json:"game_name"`
	Kind          string `json:"kind"`
	ModCount      int    `json:"mod_count"`
	CurrentLoader string `json:"current_loader"`
	LoaderMatches bool   `json:"loader_matches"`
	Error         string `json:"error,omitempty"`
}

type packageModRecord struct {
	UUID        string
	Name        string
	Description string
	SourceURL   string
	Character   string
	Preview     []byte
	IsNSFW      bool
}

func gameNameForLoader(loader string) string {
	for _, game := range knownGames {
		if strings.EqualFold(game.Loader, loader) {
			return game.Name
		}
	}
	return loader
}

func (a *App) savePackageDialog(defaultName string) string {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save XXMI Mod Manager Package",
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "XXMI Mod Manager Package (*.mmp)", Pattern: "*.mmp"},
		},
	})
	if err != nil {
		return ""
	}
	if path != "" && !strings.EqualFold(filepath.Ext(path), packageExtension) {
		path += packageExtension
	}
	return path
}

func (a *App) ReassociatePackages() string {
	ensurePackageAssociation()
	return "Success"
}

func (a *App) SelectPackageFile() string {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select XXMI Mod Manager Package",
		Filters: []runtime.FileFilter{
			{DisplayName: "XXMI Mod Manager Package (*.mmp)", Pattern: "*.mmp"},
		},
	})
	if err != nil {
		return ""
	}
	return path
}

func (a *App) packageMods(onlyUUID string) ([]packageModRecord, error) {
	query := `SELECT uuid, COALESCE(name, ''), COALESCE(description, ''),
			COALESCE(source_url, ''), COALESCE(character, ''), preview,
			COALESCE(is_nsfw, 0)
		FROM mods`
	args := []interface{}{}
	if onlyUUID != "" {
		query += " WHERE uuid = ?"
		args = append(args, onlyUUID)
	}
	query += " ORDER BY rowid"

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]packageModRecord, 0)
	for rows.Next() {
		var record packageModRecord
		var nsfw int
		if err := rows.Scan(
			&record.UUID,
			&record.Name,
			&record.Description,
			&record.SourceURL,
			&record.Character,
			&record.Preview,
			&nsfw,
		); err != nil {
			return nil, err
		}
		record.IsNSFW = nsfw == 1
		records = append(records, record)
	}
	return records, rows.Err()
}

func (a *App) ExportCollection() string {
	records, err := a.packageMods("")
	if err != nil {
		return err.Error()
	}

	loader := a.loaderName()
	if loader == "" {
		loader = "unknown"
	}
	defaultName := fmt.Sprintf("%s-collection%s", loader, packageExtension)
	return a.exportPackage(packageKindCollection, records, defaultName)
}

func (a *App) ExportMod(modUUID string) string {
	records, err := a.packageMods(modUUID)
	if err != nil {
		return err.Error()
	}
	if len(records) == 0 {
		return "Mod not found"
	}

	name := a.sanitizePath(records[0].Name)
	if name == "" {
		name = "mod"
	}
	return a.exportPackage(packageKindMod, records, name+packageExtension)
}

func (a *App) exportPackage(kind string, records []packageModRecord, defaultName string) string {
	destPath := a.savePackageDialog(defaultName)
	if destPath == "" {
		return "Cancelled"
	}
	return a.exportPackageTo(kind, records, destPath)
}

func (a *App) exportPackageTo(kind string, records []packageModRecord, destPath string) string {
	if strings.TrimSpace(destPath) == "" {
		return "No destination selected"
	}

	staging, err := os.MkdirTemp("", "xxmimm-package-*")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(staging)

	modsDir := filepath.Join(staging, "mods")
	previewsDir := filepath.Join(staging, "previews")
	if err := os.MkdirAll(modsDir, 0755); err != nil {
		return err.Error()
	}
	if err := os.MkdirAll(previewsDir, 0755); err != nil {
		return err.Error()
	}

	loader := a.loaderName()
	manifest := PackageManifest{
		Format:     packageFormatName,
		Version:    packageFormatVersion,
		AppVersion: currentAppVersion,
		Loader:     loader,
		GameName:   gameNameForLoader(loader),
		Kind:       kind,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		Mods:       make([]PackageMod, 0, len(records)),
	}

	for _, record := range records {
		entry := PackageMod{
			UUID:        record.UUID,
			Name:        record.Name,
			Description: record.Description,
			SourceURL:   record.SourceURL,
			Character:   record.Character,
			IsNSFW:      record.IsNSFW,
		}

		if record.UUID != "" {
			srcDir := filepath.Join(a.root, record.UUID)
			if info, err := os.Stat(srcDir); err == nil && info.IsDir() {
				dstDir := filepath.Join(modsDir, record.UUID)
				if err := os.MkdirAll(dstDir, 0755); err == nil {
					if err := copyDirectory(srcDir, dstDir); err != nil {
						return fmt.Sprintf("failed to pack mod %s: %v", record.Name, err)
					}
				}
			}
		}

		if len(record.Preview) > 0 {
			previewName := fmt.Sprintf("previews/%s.jpg", record.UUID)
			previewPath := filepath.Join(staging, "previews", record.UUID+".jpg")
			if err := os.WriteFile(previewPath, record.Preview, 0644); err == nil {
				entry.PreviewPath = previewName
			}
		}

		manifest.Mods = append(manifest.Mods, entry)
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err.Error()
	}
	if err := os.WriteFile(filepath.Join(staging, "manifest.json"), manifestBytes, 0644); err != nil {
		return err.Error()
	}

	if err := internal.Compress(staging, destPath); err != nil {
		return err.Error()
	}

	return "Success"
}

func (a *App) readPackageManifest(path string) (PackageManifest, error) {
	var manifest PackageManifest

	if strings.TrimSpace(path) == "" {
		return manifest, fmt.Errorf("no package selected")
	}

	data, err := internal.ExtractFile(path, "manifest.json")
	if err != nil {
		return manifest, err
	}
	if len(data) == 0 {
		return manifest, fmt.Errorf("package does not contain manifest.json")
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("invalid package manifest: %v", err)
	}
	if manifest.Format != packageFormatName {
		return manifest, fmt.Errorf("not an XXMI Mod Manager package")
	}
	if manifest.Version <= 0 || manifest.Version > packageFormatVersion {
		return manifest, fmt.Errorf("unsupported package version: %d", manifest.Version)
	}
	return manifest, nil
}

func (a *App) InspectPackage(path string) PackageInspectResult {
	result := PackageInspectResult{
		Path:          path,
		CurrentLoader: a.loaderName(),
	}

	manifest, err := a.readPackageManifest(path)
	if err != nil {
		result.Error = err.Error()
		return result
	}

	result.Format = manifest.Format
	result.Version = manifest.Version
	result.AppVersion = manifest.AppVersion
	result.Loader = manifest.Loader
	result.GameName = manifest.GameName
	result.Kind = manifest.Kind
	result.ModCount = len(manifest.Mods)
	result.LoaderMatches = strings.EqualFold(manifest.Loader, result.CurrentLoader)

	for _, mod := range manifest.Mods {
		if _, err := uuid.Parse(mod.UUID); err != nil {
			result.Error = fmt.Sprintf("package contains an invalid mod id: %s", mod.UUID)
			return result
		}
	}

	return result
}

func (a *App) ImportPackage(path, mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "merge" && mode != "replace" {
		return "Invalid import mode"
	}

	inspect := a.InspectPackage(path)
	if inspect.Error != "" {
		return inspect.Error
	}

	if !inspect.LoaderMatches {
		return fmt.Sprintf(
			"package is for %s, but this manager is for %s",
			inspect.Loader,
			inspect.CurrentLoader,
		)
	}

	if inspect.Kind == packageKindMod {
		mode = "merge"
	}

	staging, err := os.MkdirTemp("", "xxmimm-import-*")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(staging)

	if err := internal.Extract(path, staging); err != nil {
		return err.Error()
	}

	manifestBytes, err := os.ReadFile(filepath.Join(staging, "manifest.json"))
	if err != nil {
		return err.Error()
	}

	var manifest PackageManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return err.Error()
	}
	if manifest.Format != packageFormatName {
		return "not an XXMI Mod Manager package"
	}
	if manifest.Version <= 0 || manifest.Version > packageFormatVersion {
		return fmt.Sprintf("unsupported package version: %d", manifest.Version)
	}
	if !strings.EqualFold(manifest.Loader, a.loaderName()) {
		return fmt.Sprintf(
			"package is for %s, but this manager is for %s",
			manifest.Loader,
			a.loaderName(),
		)
	}

	type importMod struct {
		manifest PackageMod
		id       string
		preview  []byte
	}
	imports := make([]importMod, 0, len(manifest.Mods))
	seen := make(map[string]bool)

	for _, entry := range manifest.Mods {
		parsed, err := uuid.Parse(entry.UUID)
		if err != nil {
			return fmt.Sprintf("package contains an invalid mod id: %s", entry.UUID)
		}
		id := parsed.String()
		if seen[id] {
			return fmt.Sprintf("package contains duplicate mod id: %s", id)
		}
		seen[id] = true

		preview, _ := os.ReadFile(filepath.Join(staging, "previews", id+".jpg"))
		if len(preview) == 0 {
			preview, _ = os.ReadFile(filepath.Join(staging, "previews", entry.UUID+".jpg"))
		}

		imports = append(imports, importMod{
			manifest: entry,
			id:       id,
			preview:  preview,
		})
	}

	existingInstalled := make(map[string]bool)
	rows, err := a.db.Query("SELECT uuid, installed FROM mods")
	if err != nil {
		return err.Error()
	}
	for rows.Next() {
		var id string
		var installed int
		if rows.Scan(&id, &installed) == nil {
			existingInstalled[id] = installed == 1
		}
	}
	rows.Close()

	if mode == "replace" {
		if err := a.backupDatabase(); err != nil {
			return fmt.Sprintf("could not back up database: %v", err)
		}

		a.clearManagedSymlinks()
		a.removeManagedModDirs()
	}

	for _, item := range imports {
		srcDir := filepath.Join(staging, "mods", item.id)
		info, statErr := os.Stat(srcDir)
		if statErr != nil || !info.IsDir() {
			continue
		}

		destDir := filepath.Join(a.root, item.id)
		if _, err := os.Stat(destDir); err == nil {
			if err := os.RemoveAll(destDir); err != nil {
				return err.Error()
			}
		}
		if err := os.MkdirAll(destDir, 0755); err != nil {
			return err.Error()
		}

		if err := copyDirectory(srcDir, destDir); err != nil {
			return fmt.Sprintf("failed to import %s: %v", item.manifest.Name, err)
		}
	}

	tx, err := a.db.Begin()
	if err != nil {
		return err.Error()
	}
	defer tx.Rollback()

	if mode == "replace" {
		if _, err := tx.Exec("DELETE FROM mods"); err != nil {
			return err.Error()
		}
	}

	for _, item := range imports {
		nsfw := 0
		if item.manifest.IsNSFW {
			nsfw = 1
		}

		if mode == "merge" {
			if _, exists := existingInstalled[item.id]; exists {
				query := `UPDATE mods SET name=?, description=?, source_url=?, character=?, is_nsfw=? WHERE uuid=?`
				args := []interface{}{
					item.manifest.Name,
					item.manifest.Description,
					item.manifest.SourceURL,
					strings.TrimSpace(item.manifest.Character),
					nsfw,
					item.id,
				}
				if len(item.preview) > 0 {
					query = `UPDATE mods SET name=?, description=?, source_url=?, character=?, is_nsfw=?, preview=? WHERE uuid=?`
					args = []interface{}{
						item.manifest.Name,
						item.manifest.Description,
						item.manifest.SourceURL,
						strings.TrimSpace(item.manifest.Character),
						nsfw,
						item.preview,
						item.id,
					}
				}
				if _, err := tx.Exec(query, args...); err != nil {
					return err.Error()
				}
				continue
			}
		}

		if _, err := tx.Exec(
			`INSERT INTO mods (uuid, name, description, source_url, preview, installed, character, is_nsfw)
				VALUES (?,?,?,?,?,0,?,?)`,
			item.id,
			item.manifest.Name,
			item.manifest.Description,
			item.manifest.SourceURL,
			nullIfEmpty(item.preview),
			strings.TrimSpace(item.manifest.Character),
			nsfw,
		); err != nil {
			return err.Error()
		}
	}

	if err := tx.Commit(); err != nil {
		return err.Error()
	}

	return "Success"
}

func nullIfEmpty(data []byte) interface{} {
	if len(data) == 0 {
		return nil
	}
	return data
}

func (a *App) backupDatabase() error {
	dbPath := filepath.Join(a.root, "mods.db")
	backupPath := fmt.Sprintf("%s.bak-%s", dbPath, time.Now().Format("20060102-150405"))
	return copyFile(dbPath, backupPath)
}

func (a *App) removeManagedModDirs() {
	rows, err := a.db.Query("SELECT uuid FROM mods")
	if err != nil {
		return
	}

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()

	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		os.RemoveAll(filepath.Join(a.root, id))
	}
}

func (a *App) clearManagedSymlinks() {
	rows, err := a.db.Query("SELECT name FROM mods")
	if err != nil {
		return
	}

	names := make([]string, 0)
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			names = append(names, name)
		}
	}
	rows.Close()

	targetDir, err := filepath.Abs(modsFolderName)
	if err != nil {
		return
	}

	for _, name := range names {
		safeName := a.sanitizePath(name)
		if safeName == "" {
			continue
		}
		os.Remove(filepath.Join(targetDir, safeName))
	}
}
