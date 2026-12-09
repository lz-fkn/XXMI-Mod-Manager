package main

import (
	"context"
	"database/sql"
	"io"
)

type QuickModFile struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Size        int64  `json:"size"`
	MD5         string `json:"md5"`
	DirectURL   string `json:"direct_url"`
}

type QuickModInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	ImageURL    string         `json:"image_url"`
	Character   string         `json:"character"`
	IsNSFW      bool           `json:"is_nsfw"`
	Files       []QuickModFile `json:"files"`
}

type App struct {
	ctx       context.Context
	db        *sql.DB
	root      string
	spoofName string
	status    int32
}

type Mod struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SourceURL   string `json:"source_url"`
	HasPreview  bool   `json:"has_preview"`
	Installed   bool   `json:"installed"`
	Character   string `json:"character"`
	IsNSFW      bool   `json:"is_nsfw"`
}

type CharacterStat struct {
	Character string `json:"character"`
	Total     int    `json:"total"`
	Enabled   int    `json:"enabled"`
	NSFW      int    `json:"nsfw"`
}

type CollectionStats struct {
	TotalMods    int             `json:"total_mods"`
	EnabledMods  int             `json:"enabled_mods"`
	DisabledMods int             `json:"disabled_mods"`
	NSFWMods     int             `json:"nsfw_mods"`
	Characters   []CharacterStat `json:"characters"`
}

const (
	modsFolderName   = "Mods"
	otherFXCharacter = "Other/FX"
)

type progressProxy struct {
	io.Writer
	total    int64
	download int64
	app      *App
}

type ModDirInfoResult struct {
	Status     string `json:"status"`
	LastEdited string `json:"last_edited"`
	FolderSize int64  `json:"folder_size"`
}

type GameMapping struct {
	Loader string
	GBID   int
	Name   string
}

var knownGames = []GameMapping{
	{"ZZMI", 19567, "Zenless Zone Zero"},
	{"GIMI", 8552, "Genshin Impact"},
	{"HIMI", 10349, "Honkai Impact 3rd"},
	{"SRMI", 18366, "Honkai Star Rail"},
	{"WWMI", 20357, "Wuthering Waves"},
	{"EFMI", 21842, "Arknights Endfield"},
}

type QuickModExtractResult struct {
	ExtractPath     string `json:"extract_path"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	SourceURL       string `json:"source_url"`
	PreviewPath     string `json:"preview_path"`
	TempDownloadDir string `json:"temp_download_dir"`
	Character       string `json:"character"`
	IsNSFW          bool   `json:"is_nsfw"`
}
