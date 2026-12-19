# Elzzie's XXMI Mod Manager
*rather simple mod manager for XXMI mods (ZZZ, GI, HSR, HI3, WuWa, EF)*

![GitHub Release](https://img.shields.io/github/v/release/lz-fkn/XXMI-Mod-Manager)
![GitHub License](https://img.shields.io/github/license/lz-fkn/XXMI-Mod-Manager)
![GitHub Downloads (all assets, latest release)](https://img.shields.io/github/downloads/lz-fkn/XXMI-Mod-Manager/latest/total)

![XXMI Mod Manager screenshot](https://github.com/lz-fkn/XXMI-Mod-Manager/raw/main/XXMI_Mod_Manager.jpg)

---
made it when i realised that i need some easy way to toggle the mods on and off on the fly, so here it is. it works by creating a symlink to the mod, simple as that.<br>
(yes i am aware that other solutions already exist, i've realised that only after making mine, so.. pick your poison yourself)

---
### build
make sure you have golang of version atleast 1.24.0 installed, as well as git.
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
if you don't want to (or can't) build yourself, [download the binary here](https://github.com/lz-fkn/XXMI-Mod-Manager/releases/latest), there might be false positives, as i can't afford paying for the signing, sorry.

if it wasn't obvious yet, this manager is windows/amd64 only, and requires msedge webview2. if you don't have it, manager would kindly ask you if you want to install webview2.

---

### todo
- [ ] profiles
- [x] sort mods by characters (also warn user if more than one mod for a single character is being enabled) (v1.7.1)
- [x] import/export of mods or whole profiles/modpacks (partial, only whole modpack rn. v1.7.1)
- [x] download mods from gamebanana (v1.4.0)
- [x] "play with/without mods" buttons (v1.2.0)
- [x] autodetect of the game (v1.1.0)
- [x] mod sorting by game (v1.1.0)

---
#### credits (legalese stuff):
* [XXMI Launcher](https://github.com/SpectrumQT/XXMI-Launcher)
* [Golang](https://go.dev/)
* [Wails v2](https://wails.io/)
* [Marked.js v17.0.1](https://github.com/markedjs/marked) (/frontend/marked.umd.min.js)
* [7-Zip v25.01 (x64)](https://www.7-zip.org/) (/internal/7z.exe, /internal/7z.dll)
* [Tektur](https://fonts.google.com/specimen/Tektur) (/frontend/assets/fonts/Tektur-Medium.ttf)
* [Bad Script](https://fonts.google.com/specimen/Bad+Script) (/frontend/assets/fonts/BadScript-Regular.ttf)
* [Sansation](https://fonts.google.com/specimen/Sansation) (/frontend/assets/fonts/Sansation-Regular.ttf)
* [HoYoverse](https://www.hoyoverse.com/), [Kuro Games](https://www.kurogames.com/), [Gryphline](https://www.gryphline.com/) - background images (63 total images, /frontend/assets/images/bg\*.webp, EFMI/\*, GIMI/\*, HIMI/\*, SRMI/\*, WWMI/\*, ZZMI/\*)
* [KangG](https://www.pixiv.net/en/users/113724083) - pixiv illust 128189736 (/frontend/assets/images/bg9.webp, /frontend/assets/images/ZZMI/bg6.webp)
* [HALLEY LABS](https://lapfox.bandcamp.com/) - "Kitsune² - Rainbow Tylenol" (/frontend/assets/audio/rainbow_tylenol.m4a)

license files for stuff that's included in this repo can be found at [/LICENSES](/LICENSES), lmk if there are any issues.

---
Alex "Elzzie" Zotov (c) 2026. MIT License.
 