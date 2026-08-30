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
	"strconv"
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
	os.MkdirAll(a.root, 0755)
	var err error
	a.db, err = sql.Open("sqlite3", filepath.Join(a.root, "mods.db"))
	if err != nil {
		panic(err)
	}

	a.db.Exec(`CREATE TABLE IF NOT EXISTS mods (
		uuid TEXT PRIMARY KEY, name TEXT, description TEXT, 
		source_url TEXT, preview BLOB, loader TEXT, install_cmd TEXT, installed INTEGER DEFAULT 0
	);`)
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

func (a *App) GetMods(loader string) []Mod {
	rows, _ := a.db.Query("SELECT uuid, name, description, source_url, preview, loader, install_cmd, installed FROM mods WHERE loader = ?", loader)
	defer rows.Close()
	var mods []Mod
	for rows.Next() {
		var m Mod
		var preview []byte
		var inst int
		rows.Scan(&m.UUID, &m.Name, &m.Description, &m.SourceURL, &preview, &m.Loader, &m.InstallCmd, &inst)
		if len(preview) > 0 {
			m.Preview = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(preview)
		} else {
			m.Preview = "assets/images/no_preview.jpg"
		}
		m.Installed = inst == 1
		mods = append(mods, m)
	}
	return mods
}

func (a *App) AddMod(name, desc, cmd, srcPath, previewB64, sourceURL, loader string) string {
	fmt.Printf("[AddMod] previewB64/path received: %s\n", previewB64)

	if name == "" || srcPath == "" {
		return "Missing Required Info"
	}

	id := uuid.New().String()
	dest := filepath.Join(a.root, id)
	os.MkdirAll(dest, 0755)

	copyCmd := exec.Command("robocopy", srcPath, dest, "/E", "/MT", "/R:0", "/W:0")
	copyCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}

	err := copyCmd.Run()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			if exitError.ExitCode() >= 8 {
				return "Robocopy failed with exit code: " + strconv.Itoa(exitError.ExitCode())
			}
		} else {
			return "Failed to run robocopy: " + err.Error()
		}
	}

	var imgBytes []byte

	if strings.Contains(previewB64, ",") {
		fmt.Printf("[AddMod] Processing as base64 data URL\n")
		raw := previewB64[strings.Index(previewB64, ",")+1:]
		unprocBytes, _ := base64.StdEncoding.DecodeString(raw)

		img, _, err := image.Decode(bytes.NewReader(unprocBytes))
		if err == nil {
			bounds := img.Bounds()
			w, h := bounds.Dx(), bounds.Dy()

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
			jpeg.Encode(buf, resizedImg, &jpeg.Options{Quality: 85})
			imgBytes = buf.Bytes()
		}
	} else if previewB64 != "" && !strings.HasPrefix(previewB64, "http") {
		fmt.Printf("[AddMod] Processing as file path: %s\n", previewB64)
		unprocBytes, err := os.ReadFile(previewB64)
		if err != nil {
			fmt.Printf("[AddMod] Failed to read file: %v\n", err)
		} else {
			img, _, err := image.Decode(bytes.NewReader(unprocBytes))
			if err != nil {
				fmt.Printf("[AddMod] Failed to decode image: %v\n", err)
			} else {
				bounds := img.Bounds()
				w, h := bounds.Dx(), bounds.Dy()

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
				jpeg.Encode(buf, resizedImg, &jpeg.Options{Quality: 85})
				imgBytes = buf.Bytes()
				fmt.Printf("[AddMod] Successfully processed image from path\n")
			}
		}
	}

	_, err = a.db.Exec("INSERT INTO mods VALUES (?,?,?,?,?,?,?,0)", id, name, desc, sourceURL, imgBytes, loader, cmd)
	if err != nil {
		return err.Error()
	}
	return "Success"
}

func (a *App) UpdateMod(uuid, name, desc, cmd, previewB64, sourceURL string) string {
	if uuid == "" || name == "" {
		return "Missing Required Info"
	}

	query := "UPDATE mods SET name=?, description=?, install_cmd=?, source_url=?"
	args := []interface{}{name, desc, cmd, sourceURL}

	if strings.Contains(previewB64, ",") {
		raw := previewB64[strings.Index(previewB64, ",")+1:]
		unprocBytes, err := base64.StdEncoding.DecodeString(raw)
		if err == nil {
			img, _, err := image.Decode(bytes.NewReader(unprocBytes))
			if err == nil {
				bounds := img.Bounds()
				w, h := bounds.Dx(), bounds.Dy()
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
				jpeg.Encode(buf, resizedImg, &jpeg.Options{Quality: 85})

				query += ", preview=?"
				args = append(args, buf.Bytes())
			}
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

func (a *App) SaveChanges(states map[string]bool) {
	for id, active := range states {
		var cmdStr string
		var modName string
		a.db.QueryRow("SELECT name, install_cmd FROM mods WHERE uuid = ?", id).Scan(&modName, &cmdStr)

		modDir, _ := filepath.Abs(filepath.Join(a.root, id))
		safeModName := a.sanitizePath(modName)
		lines := strings.Split(cmdStr, ";")

		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			if strings.HasPrefix(strings.ToLower(line), "link folder to ") {
				targetDir := strings.TrimSpace(line[15:])
				fullTarget, _ := filepath.Abs(filepath.Join(targetDir, safeModName))

				if active {
					a.mklink(modDir, fullTarget)
				} else {
					os.Remove(fullTarget)
				}
				continue
			}

			if strings.HasPrefix(strings.ToLower(line), "link files to ") {
				targetDir := strings.TrimSpace(line[14:])
				fullTargetDir, _ := filepath.Abs(targetDir)

				entries, _ := os.ReadDir(modDir)
				for _, e := range entries {
					srcFile := filepath.Join(modDir, e.Name())
					dstFile := filepath.Join(fullTargetDir, e.Name())

					if active {
						a.mklink(srcFile, dstFile)
					} else {
						os.Remove(dstFile)
					}
				}
				continue
			}
		}

		status := 0
		if active {
			status = 1
		}
		a.db.Exec("UPDATE mods SET installed = ? WHERE uuid = ?", status, id)
	}
}

func (a *App) OpenBrowser(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

func (a *App) installLink(src, dst string, wildcard bool) {
	if wildcard {
		entries, _ := os.ReadDir(src)
		for _, e := range entries {
			a.mklink(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()))
		}
	} else {
		a.mklink(src, dst)
	}
}

func (a *App) removeLink(src, dst string, wildcard bool) {
	if wildcard {
		entries, _ := os.ReadDir(src)
		for _, e := range entries {
			os.Remove(filepath.Join(dst, e.Name()))
		}
	} else {
		os.Remove(dst)
	}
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
	const maxThreads = 64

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
