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
	Preview     string `json:"preview"`
	Loader      string `json:"loader"`
	InstallCmd  string `json:"install_cmd"`
	Installed   bool   `json:"installed"`
}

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
}
