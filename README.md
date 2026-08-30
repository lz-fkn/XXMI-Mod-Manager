# XXMI Manager

*rather simple mod manager for XXMI mods (ZZZ, GI, HSR, HI3, WuWa, EF)*
![XXMI Mod Manager screenshot](https://github.com/lz-fkn/XXMI-Mod-Manager/raw/main/XXMI_Mod_Manager.jpg)

---

made it when i realised that i need some easy way to toggle the mods on and off on the fly, so here it is. it works by creating a symlink to the mod, simple as that.
(yes i am aware that other solutions already exist, i've realised that only after publishing the v1.0.0... pick your poison either way)

---

### build

```
git clone https://github.com/lz-fkn/XXMI-Mod-Manager.git
cd XXMI-Mod-Manager
go install github.com/wailsapp/wails/v2/cmd/wails@latest
go mod tidy
wails build
```

---

### install

simply put xxmimm.exe in the root folder of your xxmi launcher, for example, in
`C:\Users\User\AppData\Roaming\XXMI Launcher`, then run it once so it registers the url schema.

if you don't want to (or can't) build yourself, [download the binary here](https://github.com/lz-fkn/XXMI-Mod-Manager/releases/latest) (releases tab might be glitchy and showing older version above newer ones).

then, for comfort, i recommend you to install [this helper script for gamebanana](https://raw.githubusercontent.com/lz-fkn/XXMI-Mod-Manager/refs/heads/main/gb_quick_import_button.user.js) (you'll need [tampermonkey](https://www.tampermonkey.net/) for that, or whatever equivalent you prefer to use)

---

### todo

- [ ] sort mods by characters (also warn user if more than one mod for a single character is being enabled)
- [ ] profiles
- [ ] import/export of mods or whole profiles/modpacks
- [X] download mods from gamebanana
- [X] autodetect of the game
- [X] mod sorting by game
- [X] "play with/without mods" buttons

---

#### used stuff:

* [Golang](https://go.dev/) (go1.25.5 windows/amd64)
* [Wails](https://wails.io/) (v2.11.0)
* [Marked.js](https://github.com/markedjs/marked) (v17.0.1)
* [7-Zip](https://www.7-zip.org/) (v25.01 (x64), embedded into internal/extractor.go)

---

Elzzie. 2026, MIT License. Background images are property of their respective copyright holders (HoYoverse, Kuro Games, Gryphline). egg music: "Kitsune² - Rainbow Tylenol", HALLEY LABS.
