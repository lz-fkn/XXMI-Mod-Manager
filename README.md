# Elzzie's XXMI Mod Manager
*rather simple mod manager for XXMI mods (ZZZ, GI, HSR, HI3, WuWa, EF), written in go, using wails*

![GitHub Release](https://img.shields.io/github/v/release/lz-fkn/XXMI-Mod-Manager)
![GitHub License](https://img.shields.io/github/license/lz-fkn/XXMI-Mod-Manager)
![GitHub Downloads (all assets, latest release)](https://img.shields.io/github/downloads/lz-fkn/XXMI-Mod-Manager/latest/total)

![XXMI Mod Manager screenshot](https://github.com/lz-fkn/XXMI-Mod-Manager/raw/main/XXMI_Mod_Manager.jpg)

---
made it when i realised that i need some easy way to toggle the mods on and off on the fly, so here it is. it works by creating a symlink to the mod, simple as that.<br>
(yes i am aware that other solutions already exist, i've realised that only after making mine, so... pick your poison yourself)

---
### features
* enable and disable mods on the go, without wasting disk space for copying the mods over (it uses symlinking instead).
* download mods directly from gamebanana without opening the browser OR even an archiver, as it includes 7-zip to extract virtually anything gamebanana allows.
* quickly edit the look of your manager with quickcss.
* no electron! but still chromium... yeah...
* zero (manager's own) telemetry, i literally don't care about it nor i have the money for the server to store it.
* open source and MIT licensed! yeah, that's right, do whatever the hell you want with it.
* *relatively* easy install.
* more to come!

---
### manual build
make sure you have golang of version atleast 1.24.0 installed, as well as git. yup, nodejs is not required.
```
git clone https://github.com/lz-fkn/XXMI-Mod-Manager.git
cd XXMI-Mod-Manager
go install github.com/wailsapp/wails/v2/cmd/wails@latest
go mod tidy
wails build
```

(in future there will be a build script that should make it easier)

---
### install
simply put xxmimm.exe in the root folder of your xxmi launcher install, usually it's at<br>
`%APPDATA%\XXMI Launcher`<br>
but you can always check where it is by doing:
1. click three dots near "Start" button
2. click "Open Mods Folder"
3. go two folders up until you see stuff like "XXMI Launcher Config.json", "Resources", "Locale" and such

that's the root of xxmi launcher.<br>
if you don't want to (or can't) build yourself, [download the binary here](https://github.com/lz-fkn/XXMI-Mod-Manager/releases/latest). there might be false positives, as many antiviruses don't really love brand new, unknown golang executables, and i can't afford the signing, while selfsigning is even more shady, sorry.

if it wasn't obvious yet, this manager is windows/amd64 only, and requires msedge webview2. if you don't have it, manager would kindly ask if you want to install webview2.

---

### todo
- [ ] r e p l a c e&nbsp;&nbsp;t h e&nbsp;&nbsp;x x m i&nbsp;&nbsp;l a u n c h e r
- [ ] profiles
- [x] sort mods by characters (also warn user if more than one mod for a single character is being enabled) (v1.7.1)
- [x] import/export of mods or whole profiles/modpacks (partial, without profiles. v1.7.1)
- [x] download mods from gamebanana (v1.4.0)
- [x] "play with/without mods" buttons (v1.2.0)
- [x] autodetect of the game (v1.1.0)
- [x] mod sorting by game (v1.1.0)

---
#### credits (legalese stuff):
* [XXMI Launcher](https://github.com/SpectrumQT/XXMI-Launcher)
* [Golang](https://go.dev/)
* [Wails v2](https://wails.io/)
* [Walk](https://github.com/lxn/walk)
* [Marked.js v17.0.1](https://github.com/markedjs/marked) (/frontend/marked.umd.min.js)
* [DOMPurify v3.5.2](https://github.com/cure53/dompurify) (/frontend/purify.min.js)
* [7-Zip v25.01 (x64)](https://www.7-zip.org/) (/internal/7z.exe, /internal/7z.dll)
* [Tektur](https://fonts.google.com/specimen/Tektur) (/frontend/assets/fonts/Tektur-Medium.ttf)
* [Roboto](https://fonts.google.com/specimen/Roboto) (/frontend/assets/fonts/Roboto-Regular.ttf)
* [Bad Script](https://fonts.google.com/specimen/Bad+Script) (/frontend/assets/fonts/BadScript-Regular.ttf)
* [Sansation](https://fonts.google.com/specimen/Sansation) (/frontend/assets/fonts/Sansation-Regular.ttf)
* [PxPlus IBM VGA 8x16](https://int10h.org/oldschool-pc-fonts/fontlist/font?ibm_vga_8x16) (/frontend/assets/fonts/PxPlus_IBM_VGA_8x16.ttf)
* [HoYoverse](https://www.hoyoverse.com/), [Kuro Games](https://www.kurogames.com/), [Gryphline](https://www.gryphline.com/) - background images (63 total images, /frontend/assets/images/\*bg\*.webp)
* [KangG](https://www.pixiv.net/en/users/113724083) - [pixiv illust 128189736](https://www.pixiv.net/en/artworks/128189736) (/frontend/assets/images/bg9.webp, /frontend/assets/images/ZZMI/bg6.webp)
* [HALLEY LABS](https://lapfox.bandcamp.com/) - "Kitsune² - Rainbow Tylenol" (/frontend/assets/audio/rainbow_tylenol.m4a)

license files for stuff that's included in this repo can be found at [/LICENSES](/LICENSES), lmk if there are any issues.

---
Alex "Elzzie" Zotov (c) 2026. MIT License.
 