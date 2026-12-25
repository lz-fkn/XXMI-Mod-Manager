//go:build windows && amd64

package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
	"github.com/nfnt/resize"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"xxmimm/internal"
	"xxmimm/internal/gamebanana"
	"xxmimm/internal/xxmi"
)

func NewApp() *App {
	return &App{root: "XXMIMM", status: -999}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.initStorage()

	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		if len(paths) == 0 {
			return
		}
		runtime.EventsEmit(ctx, "xxmi:file-drop", paths)
	})
}

func (a *App) initStorage() {
	os.MkdirAll(a.root, 0755)
	dbPath := filepath.Join(a.root, "mods.db")
	var err error
	a.db, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		panic(err)
	}

	if err := migrateModsTable(a.db, dbPath); err != nil {
		fmt.Printf("[db] migration failed: %v\n", err)
		if _, createErr := a.db.Exec(modsTableSchema); createErr != nil {
			fmt.Printf("[db] failed to create mods table: %v\n", createErr)
		}
	}

	a.ensureCharactersCache()
}

func (a *App) SelectFolder() string {
	res, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Select Mod Folder"})
	if err != nil {
		return ""
	}
	return res
}

func (a *App) sanitizePath(name string) string {
	badChars := []string{" ", "|", ".", "/", "\\", ":", "*", "?", "\"", "<", ">"}
	sanitized := name
	for _, char := range badChars {
		sanitized = strings.ReplaceAll(sanitized, char, "_")
	}
	return strings.Trim(sanitized, "_")
}

func (a *App) GetStats() CollectionStats {
	stats := CollectionStats{Characters: []CharacterStat{}}
	if a.db == nil {
		return stats
	}

	rows, err := a.db.Query(`
		SELECT COALESCE(character, ''),
			COUNT(*),
			COALESCE(SUM(CASE WHEN installed = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN is_nsfw = 1 THEN 1 ELSE 0 END), 0)
		FROM mods
		GROUP BY COALESCE(character, '')
		ORDER BY COUNT(*) DESC, COALESCE(character, '') COLLATE NOCASE ASC`)
	if err != nil {
		return stats
	}
	defer rows.Close()

	for rows.Next() {
		var cs CharacterStat
		if err := rows.Scan(&cs.Character, &cs.Total, &cs.Enabled, &cs.NSFW); err != nil {
			continue
		}
		stats.Characters = append(stats.Characters, cs)
		stats.TotalMods += cs.Total
		stats.EnabledMods += cs.Enabled
		stats.NSFWMods += cs.NSFW
	}
	stats.DisabledMods = stats.TotalMods - stats.EnabledMods
	return stats
}

func (a *App) GetMods() []Mod {
	rows, err := a.db.Query(`
		SELECT uuid, name, description, source_url,
			CASE WHEN preview IS NOT NULL AND length(preview) > 0 THEN 1 ELSE 0 END,
			installed, COALESCE(character, ''), COALESCE(is_nsfw, 0)
		FROM mods ORDER BY rowid`)
	if err != nil {
		return []Mod{}
	}
	defer rows.Close()

	mods := make([]Mod, 0)
	for rows.Next() {
		var m Mod
		var hasPreview int
		var inst int
		var nsfw int
		if err := rows.Scan(&m.UUID, &m.Name, &m.Description, &m.SourceURL, &hasPreview, &inst, &m.Character, &nsfw); err != nil {
			continue
		}
		m.HasPreview = hasPreview == 1
		m.Installed = inst == 1
		m.IsNSFW = nsfw == 1
		mods = append(mods, m)
	}
	return mods
}

func (a *App) GetModPreview(uuid string) string {
	var preview []byte
	if err := a.db.QueryRow("SELECT preview FROM mods WHERE uuid = ?", uuid).Scan(&preview); err != nil {
		return ""
	}
	if len(preview) == 0 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(preview)
}

func buildPreviewBytes(data []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return nil
	}

	var newW, newH int
	if w > h {
		newW = 512
		newH = (h * 512) / w
	} else {
		newH = 512
		newW = (w * 512) / h
	}

	resizedImg := resize.Resize(uint(newW), uint(newH), img, resize.Lanczos3)
	buf := new(bytes.Buffer)
	if err := jpeg.Encode(buf, resizedImg, &jpeg.Options{Quality: 85}); err != nil {
		return nil
	}
	return buf.Bytes()
}

func processPreview(previewB64 string) []byte {
	if strings.Contains(previewB64, ",") {
		raw := previewB64[strings.Index(previewB64, ",")+1:]
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil
		}
		return buildPreviewBytes(decoded)
	}

	if previewB64 != "" && !strings.HasPrefix(previewB64, "http") {
		fileBytes, err := os.ReadFile(previewB64)
		if err != nil {
			return nil
		}
		return buildPreviewBytes(fileBytes)
	}

	return nil
}

func (a *App) AddMod(name, desc, srcPath, previewB64, sourceURL, character string, isNSFW bool) string {
	if name == "" || srcPath == "" {
		return "Missing Required Info"
	}

	id := uuid.New().String()
	dest := filepath.Join(a.root, id)
	os.MkdirAll(dest, 0755)

	if err := copyDirectory(srcPath, dest); err != nil {
		return err.Error()
	}

	imgBytes := processPreview(previewB64)
	nsfw := 0
	if isNSFW {
		nsfw = 1
	}

	_, err := a.db.Exec(
		"INSERT INTO mods (uuid, name, description, source_url, preview, installed, character, is_nsfw) VALUES (?,?,?,?,?,0,?,?)",
		id, name, desc, sourceURL, imgBytes, strings.TrimSpace(character), nsfw,
	)
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func (a *App) UpdateMod(uuid, name, desc, previewB64, sourceURL, character string, isNSFW bool) string {
	if uuid == "" || name == "" {
		return "Missing Required Info"
	}

	query := "UPDATE mods SET name=?, description=?, source_url=?, character=?, is_nsfw=?"
	nsfw := 0
	if isNSFW {
		nsfw = 1
	}
	args := []interface{}{name, desc, sourceURL, strings.TrimSpace(character), nsfw}

	if previewB64 != "" {
		if imgBytes := processPreview(previewB64); imgBytes != nil {
			query += ", preview=?"
			args = append(args, imgBytes)
		}
	}

	query += " WHERE uuid=?"
	args = append(args, uuid)

	_, err := a.db.Exec(query, args...)
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func copyDirectory(srcPath, dest string) error {
	copyCmd := exec.Command("robocopy", srcPath, dest, "/E", "/MT", "/R:0", "/W:0")
	copyCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}

	if err := copyCmd.Run(); err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			if exitError.ExitCode() >= 8 {
				return fmt.Errorf("robocopy failed with exit code %d", exitError.ExitCode())
			}
			return nil
		}
		return fmt.Errorf("failed to run robocopy: %w", err)
	}

	return nil
}

func (a *App) SaveChanges(states map[string]bool) {
	tx, err := a.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()

	names := make(map[string]string)
	rows, err := tx.Query("SELECT uuid, name FROM mods")
	if err == nil {
		for rows.Next() {
			var id, name string
			if rows.Scan(&id, &name) == nil {
				names[id] = name
			}
		}
		rows.Close()
	}

	targetDir, _ := filepath.Abs(modsFolderName)
	stmt, err := tx.Prepare("UPDATE mods SET installed = ? WHERE uuid = ?")
	if err != nil {
		return
	}
	defer stmt.Close()

	for id, active := range states {
		modName, ok := names[id]
		if !ok {
			continue
		}

		safeName := a.sanitizePath(modName)
		if safeName == "" {
			safeName = id
		}

		modDir, _ := filepath.Abs(filepath.Join(a.root, id))
		fullTarget := filepath.Join(targetDir, safeName)

		if active {
			a.mklink(modDir, fullTarget)
		} else {
			os.Remove(fullTarget)
		}

		status := 0
		if active {
			status = 1
		}
		stmt.Exec(status, id)
	}

	tx.Commit()
}

func (a *App) OpenBrowser(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

func (a *App) mklink(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	_, err := os.Stat(src)
	if err != nil {
		return err
	}

	if _, err := os.Lstat(dst); err == nil {
		return nil
	}

	err = os.Symlink(src, dst)
	if err != nil {
		return fmt.Errorf("failed to create symlink: %w", err)
	}

	return nil
}

func (a *App) DeleteMod(id string) string {
	_, err := a.db.Exec("DELETE FROM mods WHERE uuid = ?", id)
	if err != nil {
		return err.Error()
	}
	err = os.RemoveAll(filepath.Join(a.root, id))
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func (a *App) GetParentFolderName() string {
	if a.spoofName != "" {
		return a.spoofName
	}

	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Base(filepath.Dir(exe))
}

func (a *App) StartGameWithMods(loader string) string {
	launcherPath, err := xxmi.GetLauncherFilepath()
	if err != nil {
		return err.Error()
	}
	cmd := exec.Command(launcherPath, "--nogui", "--xxmi", loader)
	cmd.Dir = filepath.Dir(launcherPath)
	err = cmd.Start()
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func (a *App) StartGameWithoutMods(loader string) string {
	gameDir, gameExe, err := xxmi.GetGameFilepath(loader)
	if err != nil {
		return err.Error()
	}
	fullPath := filepath.Join(gameDir, gameExe)
	cmd := exec.Command(fullPath)
	cmd.Dir = gameDir
	err = cmd.Start()
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func (a *App) OpenModFolder(uuid string) string {
	fullPath, err := filepath.Abs(filepath.Join(a.root, uuid))
	if err != nil {
		return err.Error()
	}
	// i dunno if it should be selected or nah
	// cmd := exec.Command("explorer.exe", "/select,", fullPath)
	cmd := exec.Command("explorer.exe", fullPath)
	if err := cmd.Start(); err != nil {
		return err.Error()
	}
	return "Success"
}

type exploreScanCache struct {
	mu       sync.Mutex
	entries  map[string][]gamebanana.ListedMod
	scanned  map[string]int
	complete map[string]bool
	total    map[string]int
}

var exploreScanState = &exploreScanCache{
	entries:  make(map[string][]gamebanana.ListedMod),
	scanned:  make(map[string]int),
	complete: make(map[string]bool),
	total:    make(map[string]int),
}

func (a *App) scanExploreByCharacter(loader, sort, characterName string, targetCount int) ([]gamebanana.ListedMod, int, bool, error) {

	key := loader + "|" + sort + "|" + strings.ToLower(characterName)
	state := exploreScanState
	state.mu.Lock()
	defer state.mu.Unlock()

	matches := append([]gamebanana.ListedMod{}, state.entries[key]...)
	page := state.scanned[key]
	complete := state.complete[key]
	total := state.total[key]

	const maxPagesPerCall = 25
	scannedThisCall := 0

	for len(matches) < targetCount && !complete && scannedThisCall < maxPagesPerCall {
		page++
		scannedThisCall++
		scan, err := gamebanana.ScanModListPage(page, loader, sort)
		if err != nil {
			return nil, 0, false, err
		}
		if scan.Total > 0 {
			total = scan.Total
		}
		if len(scan.Mods) == 0 || !scan.HasMore {
			complete = true
		}
		for _, item := range scan.Mods {
			resolved := a.resolveCharacter(
				loader,
				item.CategoryID,
				item.CategoryName,
				item.SuperCategoryName,
			)
			if strings.EqualFold(resolved, characterName) {
				matches = append(matches, item)
			}
		}
	}

	state.entries[key] = matches
	state.scanned[key] = page
	state.complete[key] = complete
	state.total[key] = total

	matchCount := len(state.entries[key])
	if len(matches) > targetCount {
		matches = matches[:targetCount]
	}
	return matches, matchCount, !complete || matchCount > targetCount, nil
}

func (a *App) FetchExploreMods(page int, loader, sort, search string, categoryID int, characterName string) string {
	if page < 1 {
		page = 1
	}
	characterName = strings.TrimSpace(characterName)
	const pageSize = 30
	targetCount := page * pageSize

	var (
		list gamebanana.ModListPage
		err  error
	)
	if characterName != "" && categoryID == 0 && strings.TrimSpace(search) == "" {
		items, matchCount, hasMore, scanErr := a.scanExploreByCharacter(loader, sort, characterName, targetCount)
		if scanErr != nil {
			return scanErr.Error()
		}
		start := (page - 1) * pageSize
		if start > len(items) {
			start = len(items)
		}
		end := start + pageSize
		if end > len(items) {
			end = len(items)
		}
		selected := items[start:end]
		selected = gamebanana.HydrateMods(selected, loader)
		list = gamebanana.ModListPage{
			Mods:    selected,
			Page:    page,
			Total:   matchCount,
			HasMore: hasMore,
		}
	} else {
		list, err = gamebanana.FetchModList(page, loader, sort, search, categoryID)
		if err != nil {
			return err.Error()
		}
	}

	mods := make([]ExploreMod, 0, len(list.Mods))
	for _, item := range list.Mods {
		mods = append(mods, ExploreMod{
			ID:          item.ID,
			Name:        item.Name,
			Description: item.Description,
			SourceURL:   item.SourceURL,
			ImageURL:    item.ImageURL,
			ThumbURL:    item.ThumbURL,
			Character: a.resolveCharacter(
				loader,
				item.CategoryID,
				item.CategoryName,
				item.SuperCategoryName,
			),
			IsNSFW:        item.IsNSFW,
			FileCount:     item.FileCount,
			LikeCount:     item.LikeCount,
			DownloadCount: item.DownloadCount,
			ViewCount:     item.ViewCount,
		})
	}

	result := ExploreResult{
		Mods:    mods,
		Page:    list.Page,
		Total:   list.Total,
		HasMore: list.HasMore,
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf("[explore] result marshal error: %v", err)
	}
	return string(jsonBytes)
}

func (a *App) FetchQuickModInfo(url string, loader string) string {
	atomic.StoreInt32(&a.status, -1)
	defer atomic.StoreInt32(&a.status, -999)

	data, errStr := gamebanana.FetchModInfo(url, loader)
	if errStr != "" {
		return errStr
	}

	var modData gamebanana.ModData

	if ptr, ok := data.(*gamebanana.ModData); ok {
		modData = *ptr
	} else if val, ok := data.(gamebanana.ModData); ok {
		modData = val
	} else {
		return fmt.Sprintf("[quickimport] invalid data type: %T", data)
	}

	if len(modData.Files) == 0 {
		return fmt.Sprintf("[debug] Type: %T, Name: %s, Files count: %d, Raw files: %+v", data, modData.Name, len(modData.Files), modData.Files)
	}

	files := make([]QuickModFile, 0, len(modData.Files))
	for _, f := range modData.Files {
		files = append(files, QuickModFile{
			ID:          f.ID,
			Name:        f.Name,
			Description: f.Description,
			Size:        f.Size,
			MD5:         f.MD5,
			DirectURL:   f.DirectURL,
		})
	}

	info := QuickModInfo{
		Name:        modData.Name,
		Description: modData.Description,
		ImageURL:    modData.ImageURL,
		Character:   a.resolveCharacter(loader, modData.CategoryID, modData.CategoryName, modData.SuperCategoryName),
		IsNSFW:      modData.IsNSFW,
		Files:       files,
	}

	jsonBytes, err := json.Marshal(info)
	if err != nil {
		return fmt.Sprintf("[quickimport] json marshal error: %v", err)
	}

	return string(jsonBytes)
}

func (pp *progressProxy) Write(p []byte) (int, error) {
	n, err := pp.Writer.Write(p)
	if n > 0 {
		pp.download += int64(n)
		if pp.total > 0 {
			percentage := int32((float64(pp.download) / float64(pp.total)) * 100)
			if percentage > 100 {
				percentage = 100
			}
			atomic.StoreInt32(&pp.app.status, percentage)
		}
	}
	return n, err
}

func (a *App) DownloadAndExtract(fileID int, directURL string, size int64, md5hash, imageURL, modName, modDesc, sourceURL string) string {
	atomic.StoreInt32(&a.status, 0)
	defer atomic.StoreInt32(&a.status, -999)

	result := map[string]string{
		"name":        modName,
		"description": modDesc,
		"source_url":  sourceURL,
	}

	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	hexStr := hex.EncodeToString(randBytes)

	downloadDir := filepath.Join(os.TempDir(), fmt.Sprintf("xxmimmD-%s", hexStr))
	extractDir := filepath.Join(os.TempDir(), fmt.Sprintf("xxmimmE-%s", hexStr))

	os.MkdirAll(downloadDir, 0755)
	os.MkdirAll(extractDir, 0755)

	fileName := filepath.Base(directURL)
	if fileName == "" || fileName == "." {
		fileName = "modfile.zip"
	}
	fileName = strings.Split(fileName, "?")[0]

	client := &http.Client{Timeout: 10 * time.Minute}

	supportsRange := false
	actualSize := size

	headReq, err := http.NewRequest("HEAD", directURL, nil)
	if err == nil {
		headResp, err := client.Do(headReq)
		if err == nil {
			if headResp.Header.Get("Accept-Ranges") == "bytes" {
				supportsRange = true
			}
			if actualSize <= 0 && headResp.ContentLength > 0 {
				actualSize = headResp.ContentLength
			}
			headResp.Body.Close()
		}
	}

	if !supportsRange {
		rangeReq, err := http.NewRequest("GET", directURL, nil)
		if err == nil {
			rangeReq.Header.Set("Range", "bytes=0-0")
			rangeResp, err := client.Do(rangeReq)
			if err == nil {
				if rangeResp.StatusCode == http.StatusPartialContent {
					supportsRange = true
				}
				if actualSize <= 0 {
					if cr := rangeResp.Header.Get("Content-Range"); cr != "" {
						parts := strings.Split(cr, "/")
						if len(parts) == 2 {
							var parsed int64
							if _, err := fmt.Sscanf(parts[1], "%d", &parsed); err == nil && parsed > 0 {
								actualSize = parsed
							}
						}
					}
				}
				rangeResp.Body.Close()
			}
		}
	}

	filePath := filepath.Join(downloadDir, fileName)
	out, err := os.Create(filePath)
	if err != nil {
		os.RemoveAll(downloadDir)
		return fmt.Sprintf("[download] create file failed: %v", err)
	}

	if actualSize > 0 {
		_ = out.Truncate(actualSize)
	}

	proxy := &progressProxy{Writer: io.Discard, total: actualSize, app: a}
	var proxyMu sync.Mutex

	reportProgress := func(n int) {
		if n <= 0 {
			return
		}
		proxyMu.Lock()
		proxy.Write(make([]byte, n))
		proxyMu.Unlock()
	}

	type chunk struct {
		id    int
		start int64
		end   int64
	}

	const chunkSize int64 = 2 * 1024 * 1024 // 2MB
	const maxThreads = 8

	var chunks []chunk
	if supportsRange && actualSize > 0 {
		var offset int64 = 0
		chunkID := 0
		for offset < actualSize {
			end := offset + chunkSize - 1
			if end >= actualSize {
				end = actualSize - 1
			}
			chunks = append(chunks, chunk{
				id:    chunkID,
				start: offset,
				end:   end,
			})
			chunkID++
			offset = end + 1
		}
	} else {
		chunks = append(chunks, chunk{
			id:    0,
			start: 0,
			end:   actualSize - 1,
		})
	}

	numWorkers := maxThreads
	if len(chunks) < numWorkers {
		numWorkers = len(chunks)
	}
	if numWorkers < 1 {
		numWorkers = 1
	}

	chunkChan := make(chan chunk, len(chunks))
	for _, c := range chunks {
		chunkChan <- c
	}
	close(chunkChan)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var downloadedTotal int64
	var downloadErr error
	var errOnce sync.Once
	var wg sync.WaitGroup

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for {
				select {
				case <-ctx.Done():
					return
				case chk, ok := <-chunkChan:
					if !ok {
						return
					}

					var chunkSuccess bool
					var lastErr string

					for attempt := 0; attempt < 3; attempt++ {
						select {
						case <-ctx.Done():
							return
						default:
						}

						req, err := http.NewRequestWithContext(ctx, "GET", directURL, nil)
						if err != nil {
							lastErr = err.Error()
							continue
						}

						if supportsRange && chk.end >= 0 {
							req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", chk.start, chk.end))
						}

						resp, err := client.Do(req)
						if err != nil {
							lastErr = err.Error()
							time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
							continue
						}

						if supportsRange && chk.end >= 0 && resp.StatusCode != http.StatusPartialContent {
							resp.Body.Close()
							lastErr = fmt.Sprintf("server returned status: %d (expected 206)", resp.StatusCode)
							time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
							continue
						} else if (!supportsRange || chk.end < 0) && resp.StatusCode != http.StatusOK {
							resp.Body.Close()
							lastErr = fmt.Sprintf("server returned status: %d", resp.StatusCode)
							time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
							continue
						}

						buf := make([]byte, 32*1024)
						var currOffset int64 = chk.start
						var chunkDownloaded int64
						var readErr error

						for {
							n, rErr := resp.Body.Read(buf)
							if n > 0 {
								var wErr error
								if supportsRange && chk.end >= 0 {
									_, wErr = out.WriteAt(buf[:n], currOffset)
								} else {
									_, wErr = out.Write(buf[:n])
								}

								if wErr != nil {
									readErr = wErr
									break
								}

								currOffset += int64(n)
								chunkDownloaded += int64(n)
								atomic.AddInt64(&downloadedTotal, int64(n))
								reportProgress(n)
							}

							if rErr != nil {
								if rErr != io.EOF {
									readErr = rErr
								}
								break
							}
						}
						resp.Body.Close()

						if readErr == nil {
							expectedLen := chk.end - chk.start + 1
							if supportsRange && chk.end >= 0 && chunkDownloaded != expectedLen {
								atomic.AddInt64(&downloadedTotal, -chunkDownloaded)
								lastErr = fmt.Sprintf("chunk size mismatch: got %d, expected %d", chunkDownloaded, expectedLen)
								time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
								continue
							}

							chunkSuccess = true
							break
						}

						atomic.AddInt64(&downloadedTotal, -chunkDownloaded)
						lastErr = readErr.Error()
						time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
					}

					if !chunkSuccess {
						errOnce.Do(func() {
							downloadErr = fmt.Errorf("chunk download failed after 3 retries: %s", lastErr)
							cancel()
						})
						return
					}
				}
			}
		}()
	}

	wg.Wait()
	out.Close()

	if downloadErr != nil {
		os.RemoveAll(downloadDir)
		return fmt.Sprintf("[download] write failed: %v", downloadErr)
	}

	written := atomic.LoadInt64(&downloadedTotal)
	expectedSize := size
	if expectedSize <= 0 {
		expectedSize = actualSize
	}

	if expectedSize > 0 && written != expectedSize {
		os.RemoveAll(downloadDir)
		return fmt.Sprintf("[verify] size mismatch: got %d bytes, expected %d", written, expectedSize)
	}

	if md5hash != "" {
		file, err := os.Open(filePath)
		if err != nil {
			os.RemoveAll(downloadDir)
			return fmt.Sprintf("[verify] open for hash failed: %v", err)
		}

		hasher := md5.New()
		if _, err := io.Copy(hasher, file); err != nil {
			file.Close()
			os.RemoveAll(downloadDir)
			return fmt.Sprintf("[verify] hash computation failed: %v", err)
		}
		file.Close()

		computedHash := hex.EncodeToString(hasher.Sum(nil))
		if computedHash != md5hash {
			os.RemoveAll(downloadDir)
			return fmt.Sprintf("[verify] hash mismatch: got %s, expected %s", computedHash, md5hash)
		}
	}

	atomic.StoreInt32(&a.status, 999)
	if err := internal.Extract(filePath, extractDir); err != nil {
		os.RemoveAll(downloadDir)
		os.RemoveAll(extractDir)
		return fmt.Sprintf("[extract] failed (not a valid archive?): %v", err)
	}

	result["extract_path"] = extractDir
	result["temp_download_dir"] = downloadDir

	if imageURL != "" {
		imgResp, err := client.Get(imageURL)
		if err == nil && imgResp.StatusCode == http.StatusOK {
			imgPath := filepath.Join(downloadDir, "XXMIMM-Preview.jpg")
			imgOut, err := os.Create(imgPath)
			if err == nil {
				_, copyErr := io.Copy(imgOut, imgResp.Body)
				imgOut.Close()
				if copyErr == nil {
					result["preview_path"] = imgPath
					fmt.Printf("%s", imgPath)
					if _, err := os.Stat(imgPath); err != nil {
						fmt.Printf("[DownloadAndExtract] WARNING: Image file does not exist after save: %v\n", err)
					}
				}
			}
			imgResp.Body.Close()
		}
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf("[quickimport] result marshal error: %v", err)
	}

	return string(jsonBytes)
}

func (a *App) CleanupTempDirs(dirs []string) {
	for _, dir := range dirs {
		os.RemoveAll(dir)
	}
}

func (a *App) QMIStatus() int {
	return int(atomic.LoadInt32(&a.status))
}

func (a *App) GetModDirInfo(uuid string) ModDirInfoResult {
	modDir := filepath.Join(a.root, uuid)

	dirInfo, err := os.Stat(modDir)
	if err != nil {
		return ModDirInfoResult{Status: fmt.Sprintf("Failed to stat directory: %v", err)}
	}

	var totalSize int64
	lastModTime := dirInfo.ModTime()

	err = filepath.Walk(modDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			totalSize += info.Size()
		}
		if info.ModTime().After(lastModTime) {
			lastModTime = info.ModTime()
		}
		return nil
	})

	if err != nil {
		return ModDirInfoResult{Status: fmt.Sprintf("Failed to calculate folder info: %v", err)}
	}

	return ModDirInfoResult{
		Status:     "Success",
		LastEdited: lastModTime.Format("2006-01-02 15:04:05"),
		FolderSize: totalSize,
	}
}
