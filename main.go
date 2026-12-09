//go:build windows && amd64

package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"golang.org/x/sys/windows/registry"
)

//go:embed all:frontend
var assets embed.FS

func getLoaderFromID(id int) (string, bool) {
	for _, game := range knownGames {
		if game.GBID == id {
			return game.Loader, false
		}
	}
	return "", true
}

func ensureURLSchemeRegistered() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	exePath, _ = filepath.Abs(exePath)
	expectedCmd := fmt.Sprintf(`"%s" --url "%%1"`, exePath)

	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\xxmimm`, registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer key.Close()

	key.SetStringValue("", "URL:XXMI Mod Manager Protocol")
	key.SetStringValue("URL Protocol", "")

	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\xxmimm\shell\open\command`, registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer cmdKey.Close()

	val, _, err := cmdKey.GetStringValue("")
	if err != nil || val != expectedCmd {
		cmdKey.SetStringValue("", expectedCmd)
	}
}

func ensurePackageAssociation() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	exePath, _ = filepath.Abs(exePath)
	expectedCmd := fmt.Sprintf(`"%s" --mmp "%%1"`, exePath)

	extKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\.mmp`, registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer extKey.Close()

	if val, _, err := extKey.GetStringValue(""); err != nil || val != "xxmimm.mmp" {
		extKey.SetStringValue("", "xxmimm.mmp")
	}

	progKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\xxmimm.mmp`, registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer progKey.Close()

	progKey.SetStringValue("", "XXMI Mod Manager Package")

	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\xxmimm.mmp\shell\open\command`, registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer cmdKey.Close()

	if val, _, err := cmdKey.GetStringValue(""); err != nil || val != expectedCmd {
		cmdKey.SetStringValue("", expectedCmd)
	}
}

func main() {
	cleanupUpdateArtifacts()
	ensureURLSchemeRegistered()
	ensurePackageAssociation()

	if strings.Contains(filepath.Base(os.Args[0]), "wailsbindings") {
		initApp()
		return
	}

	args := os.Args[1:]

	if len(args) == 0 {
		showLauncherMenu()
		return
	}

	if args[0] == "--url" {
		if len(args) < 2 {
			walk.MsgBox(
				nil,
				"Error",
				"Missing URL parameter for --url.",
				walk.MsgBoxIconError,
			)
			return
		}
		handleURLImport(args[1])
		return
	}

	if args[0] == "--mmp" {
		if len(args) < 2 {
			walk.MsgBox(
				nil,
				"Error",
				"Missing package path for --mmp.",
				walk.MsgBoxIconError,
			)
			return
		}
		handlePackageImport(args[1])
		return
	}

	if args[0] == "--register-scheme" {
		ensureURLSchemeRegistered()
		ensurePackageAssociation()
		return
	}

	if args[0] == "--game" {
		if len(args) < 2 {
			walk.MsgBox(
				nil,
				"Error",
				"Missing folder argument for --game.",
				walk.MsgBoxIconError,
			)
			return
		}
		initApp()
		return
	}

	walk.MsgBox(
		nil,
		"Error",
		fmt.Sprintf("Unknown argument: %s", args[0]),
		walk.MsgBoxIconError,
	)
}

func handleURLImport(rawURL string) {
	u := strings.TrimPrefix(rawURL, "xxmimm://")
	u = strings.TrimSuffix(u, "/")

	parts := strings.Split(u, "/")

	if parts[0] == "test" {
		walk.MsgBox(
			nil,
			"Success",
			"If you see this, it means the scheme was successfully registered!",
			walk.MsgBoxIconInformation,
		)
		return
	}

	if len(parts) != 4 || parts[0] != "gb_import_mod" {
		walk.MsgBox(
			nil,
			"Error",
			"Invalid URL action: expected gb_import_mod/<gameid>/<modid>/<fileid>",
			walk.MsgBoxIconError,
		)
		return
	}

	gameIDStr := parts[1]
	modID := parts[2]
	fileIDStr := parts[3]

	if modID == "" {
		walk.MsgBox(
			nil,
			"Error",
			"Missing Mod ID in URL",
			walk.MsgBoxIconError,
		)
		return
	}

	if fileIDStr == "" {
		walk.MsgBox(
			nil,
			"Error",
			"Missing File ID in URL",
			walk.MsgBoxIconError,
		)
		return
	}

	var fileID int
	if _, err := fmt.Sscanf(fileIDStr, "%d", &fileID); err != nil || fileID <= 0 {
		walk.MsgBox(
			nil,
			"Error",
			fmt.Sprintf("Invalid File ID: %s", fileIDStr),
			walk.MsgBoxIconError,
		)
		return
	}

	var matchedGame *GameMapping

	for _, g := range knownGames {
		if gameIDStr == fmt.Sprintf("%d", g.GBID) ||
			strings.EqualFold(gameIDStr, g.Loader) ||
			strings.EqualFold(gameIDStr, g.Name) {
			gameCopy := g
			matchedGame = &gameCopy
			break
		}
	}

	if matchedGame == nil {
		walk.MsgBox(
			nil,
			"Error",
			fmt.Sprintf("Unknown game identifier: %s", gameIDStr),
			walk.MsgBoxIconError,
		)
		return
	}

	var dlg *walk.Dialog
	var statusLbl *walk.Label
	var pBar *walk.ProgressBar

	go func() {
		time.Sleep(100 * time.Millisecond)

		showError := func(step, msg string) {
			dlg.Synchronize(func() {
				walk.MsgBox(
					dlg,
					"Error",
					fmt.Sprintf("Error at step [%s]: %s", step, msg),
					walk.MsgBoxIconError,
				)
				dlg.Close(0)
			})
		}

		dlg.Synchronize(func() {
			statusLbl.SetText("Fetching mod info")
			pBar.SetMarqueeMode(true)
		})

		exePath, _ := os.Executable()
		exeDir := filepath.Dir(exePath)

		app := NewApp()
		app.root = filepath.Join(
			exeDir,
			matchedGame.Loader,
			"XXMIMM",
		)
		app.spoofName = matchedGame.Loader
		app.initStorage()

		gbURL := fmt.Sprintf(
			"https://gamebanana.com/mods/%s",
			modID,
		)

		res := app.FetchQuickModInfo(
			gbURL,
			matchedGame.Loader,
		)

		if strings.HasPrefix(res, "[") || res == "" {
			showError("Fetching mod info", res)
			return
		}

		var qInfo QuickModInfo

		if err := json.Unmarshal([]byte(res), &qInfo); err != nil {
			showError("Fetching mod info", err.Error())
			return
		}

		if len(qInfo.Files) == 0 {
			showError(
				"Finding file",
				"No downloadable files found for this mod.",
			)
			return
		}

		var selectedFile *QuickModFile

		for i := range qInfo.Files {
			if qInfo.Files[i].ID == fileID {
				selectedFile = &qInfo.Files[i]
				break
			}
		}

		if selectedFile == nil {
			showError(
				"Finding file",
				fmt.Sprintf(
					"File ID %d was not found in this mod.",
					fileID,
				),
			)
			return
		}

		if selectedFile.DirectURL == "" {
			showError(
				"Finding file",
				fmt.Sprintf(
					"File ID %d has no download URL.",
					fileID,
				),
			)
			return
		}

		dlg.Synchronize(func() {
			statusLbl.SetText(
				fmt.Sprintf("Downloading %s", selectedFile.Name),
			)
			pBar.SetMarqueeMode(false)
			pBar.SetValue(0)
		})

		type dlResult struct {
			resStr string
		}

		dlCh := make(chan dlResult, 1)

		go func() {
			out := app.DownloadAndExtract(
				selectedFile.ID,
				selectedFile.DirectURL,
				selectedFile.Size,
				selectedFile.MD5,
				qInfo.ImageURL,
				qInfo.Name,
				qInfo.Description,
				gbURL,
			)

			dlCh <- dlResult{
				resStr: out,
			}
		}()

		downloadDone := false

		for !downloadDone {
			select {
			case res := <-dlCh:
				downloadDone = true

				if strings.HasPrefix(res.resStr, "[") {
					showError(
						"Downloading/Extracting",
						res.resStr,
					)
					return
				}

				var extRes QuickModExtractResult

				if err := json.Unmarshal(
					[]byte(res.resStr),
					&extRes,
				); err != nil {
					showError(
						"Downloading/Extracting",
						err.Error(),
					)
					return
				}

				dlg.Synchronize(func() {
					statusLbl.SetText("Adding mod...")
				})

				addRes := app.AddMod(
					extRes.Name,
					extRes.Description,
					extRes.ExtractPath,
					extRes.PreviewPath,
					extRes.SourceURL,
					qInfo.Character,
					qInfo.IsNSFW,
				)

				if addRes != "Success" {
					showError("Adding mod", addRes)
					return
				}

				if extRes.TempDownloadDir != "" ||
					extRes.ExtractPath != "" {
					app.CleanupTempDirs([]string{
						extRes.TempDownloadDir,
						extRes.ExtractPath,
					})
				}

				dlg.Synchronize(func() {
					statusLbl.SetText("Success")
					pBar.SetMarqueeMode(false)
					pBar.SetValue(100)

					walk.MsgBox(
						dlg,
						"Success",
						fmt.Sprintf(
							"Successfully imported %s.",
							selectedFile.Name,
						),
						walk.MsgBoxIconInformation,
					)

					dlg.Close(0)
				})

			case <-time.After(100 * time.Millisecond):
				status := app.QMIStatus()

				dlg.Synchronize(func() {
					if status >= 0 && status <= 100 {
						dlgStatus := fmt.Sprintf(
							"Downloading: %d%%",
							status,
						)

						statusLbl.SetText(dlgStatus)
						pBar.SetMarqueeMode(false)
						pBar.SetValue(int(status))

					} else if status == 999 {
						statusLbl.SetText("Extracting...")
						pBar.SetMarqueeMode(true)
					}
				})
			}
		}
	}()

	declarative.Dialog{
		AssignTo: &dlg,
		Title:    "Elzzie's XXMI Mod Importer",
		MinSize: declarative.Size{
			Width:  380,
			Height: 120,
		},
		Size: declarative.Size{
			Width:  380,
			Height: 120,
		},
		Layout: declarative.VBox{},
		Children: []declarative.Widget{
			declarative.Label{
				AssignTo: &statusLbl,
				Text:     "Initializing...",
			},
			declarative.ProgressBar{
				AssignTo: &pBar,
			},
		},
	}.Run(nil)
}

func handlePackageImport(path string) {
	if strings.TrimSpace(path) == "" {
		walk.MsgBox(nil, "Error", "Missing package path.", walk.MsgBoxIconError)
		return
	}

	probe := NewApp()
	manifest, err := probe.readPackageManifest(path)
	if err != nil {
		walk.MsgBox(
			nil,
			"Error",
			fmt.Sprintf("Could not read package: %v", err),
			walk.MsgBoxIconError,
		)
		return
	}

	if len(manifest.Mods) == 0 {
		walk.MsgBox(nil, "Error", "This package does not contain any mods.", walk.MsgBoxIconError)
		return
	}

	loader := strings.TrimSpace(manifest.Loader)
	if loader == "" {
		walk.MsgBox(nil, "Error", "This package does not specify a game.", walk.MsgBoxIconError)
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		walk.MsgBox(nil, "Error", err.Error(), walk.MsgBoxIconError)
		return
	}

	loaderDir := filepath.Join(filepath.Dir(exePath), loader)
	if info, err := os.Stat(loaderDir); err != nil || !info.IsDir() {
		walk.MsgBox(
			nil,
			"Error",
			fmt.Sprintf("Could not find the %s loader folder next to xxmimm.exe.", loader),
			walk.MsgBoxIconError,
		)
		return
	}

	if absPath, absErr := filepath.Abs(path); absErr == nil {
		path = absPath
	}

	if err := os.Chdir(loaderDir); err != nil {
		walk.MsgBox(nil, "Error", err.Error(), walk.MsgBoxIconError)
		return
	}

	kindText := "full collection"
	if manifest.Kind == packageKindMod {
		kindText = "single mod"
	}

	mode := ""
	if manifest.Kind == packageKindMod {
		if walk.MsgBox(
			nil,
			"Import package",
			fmt.Sprintf(
				"Package: %s\nGame: %s\nContents: %d mod(s), %s\n\nYes: merge with the current collection\nCancel: do not import",
				filepath.Base(path),
				gameNameForLoader(loader),
				len(manifest.Mods),
				kindText,
			),
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion,
		) != walk.DlgCmdYes {
			return
		}
		mode = "merge"
	} else {
		answer := walk.MsgBox(
			nil,
			"Import package",
			fmt.Sprintf(
				"Package: %s\nGame: %s\nContents: %d mod(s), %s\n\nYes: merge with the current collection\nNo: replace the current collection\nCancel: do not import",
				filepath.Base(path),
				gameNameForLoader(loader),
				len(manifest.Mods),
				kindText,
			),
			walk.MsgBoxYesNoCancel|walk.MsgBoxIconQuestion,
		)

		switch answer {
		case walk.DlgCmdYes:
			mode = "merge"
		case walk.DlgCmdNo:
			mode = "replace"
			if walk.MsgBox(
				nil,
				"Replace collection",
				fmt.Sprintf(
					"This will delete the current %s collection.\n\nContinue?",
					gameNameForLoader(loader),
				),
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning,
			) != walk.DlgCmdYes {
				return
			}
			if walk.MsgBox(
				nil,
				"Replace collection",
				"Are you absolutely sure?\n\nThis cannot be undone.",
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning,
			) != walk.DlgCmdYes {
				return
			}
		default:
			return
		}
	}

	app := NewApp()
	app.root = filepath.Join(loaderDir, "XXMIMM")
	app.spoofName = loader
	app.initStorage()

	result := app.ImportPackage(path, mode)
	if result != "Success" {
		walk.MsgBox(nil, "Import failed", result, walk.MsgBoxIconError)
		return
	}

	walk.MsgBox(
		nil,
		"Import complete",
		fmt.Sprintf(
			"Imported %d mod(s).\n\nAll imported mods are disabled. Open the mod manager, enable the ones you want, then click Apply Changes.",
			len(manifest.Mods),
		),
		walk.MsgBoxIconInformation,
	)
}

func showLauncherMenu() {
	var dlg *walk.Dialog
	var rows []declarative.Widget
	gameCount := 0

	for _, g := range knownGames {
		iniPath := filepath.Join(g.Loader, "d3dx_user.ini")
		if _, err := os.Stat(iniPath); err == nil {
			game := g
			gameCount++
			rows = append(rows, declarative.Composite{
				Layout: declarative.HBox{MarginsZero: true},
				Children: []declarative.Widget{
					declarative.Label{
						Text: game.Name,
					},
					declarative.HSpacer{},
					declarative.PushButton{
						Text: "Run",
						OnClicked: func() {
							runGame(game.Loader)
							dlg.Close(0)
						},
					},
					declarative.PushButton{
						Text: "Create a shortcut",
						OnClicked: func() {
							createShortcut(game.Name, game.Loader)
						},
					},
				},
			})
		}
	}

	if gameCount == 0 {
		rows = append(rows, declarative.Label{
			Text: "No game folders containing d3dx_user.ini were found.",
		})
		gameCount = 1
	}

	rows = append(rows, declarative.VSpacer{})

	calculatedHeight := (gameCount * 38) + 40

	declarative.Dialog{
		AssignTo: &dlg,
		Title:    "Elzzie's XXMI Mod Manager",
		MinSize:  declarative.Size{Width: 420, Height: calculatedHeight},
		Size:     declarative.Size{Width: 420, Height: calculatedHeight},
		Layout:   declarative.VBox{},
		Children: rows,
	}.Run(nil)
}

func runGame(folder string) {
	exePath, err := os.Executable()
	if err != nil {
		walk.MsgBox(
			nil,
			"Error",
			"Failed to get executable path: "+err.Error(),
			walk.MsgBoxIconError,
		)
		return
	}

	absFolder, err := filepath.Abs(folder)
	if err != nil {
		absFolder = folder
	}

	cmd := exec.Command(exePath, "--game", folder)
	cmd.Dir = absFolder

	if err := cmd.Start(); err != nil {
		walk.MsgBox(
			nil,
			"Error",
			"Failed to start process: "+err.Error(),
			walk.MsgBoxIconError,
		)
	}
}

func createShortcut(gameName, folder string) {
	exePath, err := os.Executable()
	if err != nil {
		walk.MsgBox(
			nil,
			"Error",
			"Failed to get executable path: "+err.Error(),
			walk.MsgBoxIconError,
		)
		return
	}

	publicDir := os.Getenv("PUBLIC")
	if publicDir == "" {
		publicDir = `C:\Users\Public`
	}
	desktopPath := filepath.Join(publicDir, "Desktop")

	absFolder, err := filepath.Abs(folder)
	if err != nil {
		absFolder = folder
	}

	cleanName := strings.ReplaceAll(gameName, ":", " ")
	shortcutPath := filepath.Join(desktopPath, cleanName+" Mod Manager.lnk")

	err = createLnk(shortcutPath, exePath, "--game "+folder, absFolder)
	if err != nil {
		walk.MsgBox(
			nil,
			"Error",
			"Failed to create shortcut: "+err.Error(),
			walk.MsgBoxIconError,
		)
		return
	}

	walk.MsgBox(
		nil,
		"Success",
		fmt.Sprintf("Shortcut for %s created at %s!", gameName, desktopPath),
		walk.MsgBoxIconInformation,
	)
}

var (
	modole32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitialize     = modole32.NewProc("CoInitialize")
	procCoUninitialize   = modole32.NewProc("CoUninitialize")
	procCoCreateInstance = modole32.NewProc("CoCreateInstance")

	clsidShellLink  = syscall.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW  = syscall.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFile = syscall.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

type iShellLinkWVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	GetPath             uintptr
	GetIDList           uintptr
	SetIDList           uintptr
	GetDescription      uintptr
	SetDescription      uintptr
	GetWorkingDirectory uintptr
	SetWorkingDirectory uintptr
	GetArguments        uintptr
	SetArguments        uintptr
	GetHotkey           uintptr
	SetHotkey           uintptr
	GetShowCmd          uintptr
	SetShowCmd          uintptr
	GetIconLocation     uintptr
	SetIconLocation     uintptr
	SetRelativePath     uintptr
	Resolve             uintptr
	SetPath             uintptr
}

type iShellLinkW struct {
	vtbl *iShellLinkWVtbl
}

type iPersistFileVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetClassID     uintptr
	IsDirty        uintptr
	Load           uintptr
	Save           uintptr
	SaveCompleted  uintptr
	GetCurFile     uintptr
}

type iPersistFile struct {
	vtbl *iPersistFileVtbl
}

func createLnk(shortcutPath, targetPath, args, dir string) error {
	procCoInitialize.Call(0)
	defer procCoUninitialize.Call()

	var sl *iShellLinkW
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		1,
		uintptr(unsafe.Pointer(&iidIShellLinkW)),
		uintptr(unsafe.Pointer(&sl)),
	)
	if int32(hr) < 0 {
		return fmt.Errorf("CoCreateInstance failed: 0x%x", hr)
	}
	defer syscall.Syscall(sl.vtbl.Release, 1, uintptr(unsafe.Pointer(sl)), 0, 0)

	targetPtr, _ := syscall.UTF16PtrFromString(targetPath)
	syscall.Syscall(sl.vtbl.SetPath, 2, uintptr(unsafe.Pointer(sl)), uintptr(unsafe.Pointer(targetPtr)), 0)

	if args != "" {
		argsPtr, _ := syscall.UTF16PtrFromString(args)
		syscall.Syscall(sl.vtbl.SetArguments, 2, uintptr(unsafe.Pointer(sl)), uintptr(unsafe.Pointer(argsPtr)), 0)
	}

	if dir != "" {
		dirPtr, _ := syscall.UTF16PtrFromString(dir)
		syscall.Syscall(sl.vtbl.SetWorkingDirectory, 2, uintptr(unsafe.Pointer(sl)), uintptr(unsafe.Pointer(dirPtr)), 0)
	}

	var pf *iPersistFile
	hr, _, _ = syscall.Syscall(sl.vtbl.QueryInterface, 3, uintptr(unsafe.Pointer(sl)), uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pf)))
	if int32(hr) < 0 {
		return fmt.Errorf("QueryInterface IPersistFile failed: 0x%x", hr)
	}
	defer syscall.Syscall(pf.vtbl.Release, 1, uintptr(unsafe.Pointer(pf)), 0, 0)

	pathPtr, _ := syscall.UTF16PtrFromString(shortcutPath)
	hr, _, _ = syscall.Syscall(pf.vtbl.Save, 3, uintptr(unsafe.Pointer(pf)), uintptr(unsafe.Pointer(pathPtr)), 1)
	if int32(hr) < 0 {
		return fmt.Errorf("IPersistFile.Save failed: 0x%x", hr)
	}

	return nil
}

func initApp() {
	app := NewApp()

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		if args[i] == "--game" && i+1 < len(args) {
			app.spoofName = args[i+1]
			break
		}
	}

	err := wails.Run(&options.App{
		Title:  "XXMI Mod Manager",
		Width:  1600,
		Height: 900,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		OnStartup: app.startup,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Dark,
		},
		Logger:   nil,
		LogLevel: logger.ERROR,
	})

	if err != nil {
		log.Fatal("Error:", err)
	}
}
