// ==UserScript==
// @name         GameBanana XXMIMM Import
// @namespace    xxmimm
// @version      1.0.0
// @description  Adds an XXMIMM Import button to every file on supported GameBanana mods.
// @author       lz fkn-lzrd
// @match        https://gamebanana.com/mods/*
// @match        https://www.gamebanana.com/mods/*
// @grant        none
// @run-at       document-idle
// @homepageURL  https://github.com/lz-fkn/XXMI-Mod-Manager
// @downloadURL  https://raw.githubusercontent.com/lz-fkn/XXMI-Mod-Manager/refs/heads/main/gb_quick_import_button.user.js
// @updateURL    https://raw.githubusercontent.com/lz-fkn/XXMI-Mod-Manager/refs/heads/main/gb_quick_import_button.user.js
// ==/UserScript==

(function () {
  "use strict";

  const BUTTON_CLASS = "xxmimm-gb-import";
  const STYLE_ID = "xxmimm-gb-import-style";

  const SUPPORTED_GAMES = {
    19567: {
      loader: "ZZMI",
      name: "Zenless Zone Zero",
    },
    8552: {
      loader: "GIMI",
      name: "Genshin Impact",
    },
    10349: {
      loader: "HIMI",
      name: "Honkai Impact 3rd",
    },
    18366: {
      loader: "SRMI",
      name: "Honkai Star Rail",
    },
    20357: {
      loader: "WWMI",
      name: "Wuthering Waves",
    },
    21842: {
      loader: "EFMI",
      name: "Arknights: Endfield",
    },
  };

  function getModId() {
    const match = window.location.pathname.match(
      /^\/mods\/(\d+)/,
    );

    return match ? match[1] : null;
  }

  function getGameId() {
    const meta = document.querySelector(
      'meta[property="gb:gameid"]',
    );

    if (!meta) {
      return null;
    }

    const gameId = meta.getAttribute("content");

    if (!gameId || !/^\d+$/.test(gameId)) {
      return null;
    }

    return gameId;
  }

  function isSupportedGame(gameId) {
    return Object.prototype.hasOwnProperty.call(
      SUPPORTED_GAMES,
      gameId,
    );
  }

  function addStyles() {
    if (document.getElementById(STYLE_ID)) {
      return;
    }

    const style = document.createElement("style");

    style.id = STYLE_ID;

    style.textContent = `
            @keyframes xxmimm-gb-rainbow {
                0% {
                    background-position: 0% 50%;
                }

                50% {
                    background-position: 100% 50%;
                }

                100% {
                    background-position: 200% 50%;
                }
            }

            .${BUTTON_CLASS} {
                margin-left: 6px !important;

                border: 2px solid transparent !important;

                background:
                    linear-gradient(
                        var(--xxmimm-button-bg, #1c272e),
                        var(--xxmimm-button-bg, #1c272e)
                    ) padding-box,

                    linear-gradient(
                        90deg,
                        #ff004c,
                        #ff8a00,
                        #ffe600,
                        #00e676,
                        #00b0ff,
                        #7c4dff,
                        #ff00c8,
                        #ff004c
                    ) border-box !important;

                background-size:
                    100% 100%,
                    300% 100% !important;

                background-position:
                    0 0,
                    0% 50% !important;

                background-repeat: no-repeat !important;

                animation:
                    xxmimm-gb-rainbow 4s linear infinite !important;

                text-decoration: none !important;
                cursor: pointer !important;
            }

            .${BUTTON_CLASS}:hover {
                filter: brightness(1.15);
            }

            .${BUTTON_CLASS}:active {
                filter: brightness(0.95);
            }

            .${BUTTON_CLASS} > * {
                pointer-events: none;
            }
        `;

    document.head.appendChild(style);
  }

  function createImportButton(gameId, modId, fileId, downloadButton) {
    const button = document.createElement("a");

    button.href = `xxmimm://gb_import_mod/${gameId}/${modId}/${fileId}`;

    button.title = "Import this file into XXMIMM";

    button.setAttribute(
      "aria-label",
      "XXMIMM Import",
    );

    button.className = `${downloadButton.className} ${BUTTON_CLASS}`;

    const icon = downloadButton.querySelector(
      "spriteicon, i, svg, img",
    );

    if (icon) {
      button.appendChild(
        icon.cloneNode(true),
      );
    }

    const label = document.createElement("span");

    label.textContent = "XXMIMM Import";

    button.appendChild(label);

    return button;
  }

  function processFile(fileElement, gameId, modId) {
    const elementId = fileElement.id;

    if (!elementId) {
      return;
    }

    const match = elementId.match(
      /^FileInfo_(\d+)$/,
    );

    if (!match) {
      return;
    }

    const fileId = match[1];

    if (
      fileElement.querySelector(
        `.${BUTTON_CLASS}`,
      )
    ) {
      return;
    }

    const downloadOptions = fileElement.querySelector(
      ".DownloadOptions",
    );

    if (!downloadOptions) {
      return;
    }

    const downloadButton = downloadOptions.querySelector(
      'a.DownloadLink[href*="/dl/"]',
    );

    if (!downloadButton) {
      return;
    }

    const fileInfoButton = downloadOptions.querySelector(
      "a.FileInfoLink",
    );

    const importButton = createImportButton(
      gameId,
      modId,
      fileId,
      downloadButton,
    );

    if (fileInfoButton) {
      fileInfoButton.insertAdjacentElement(
        "afterend",
        importButton,
      );
    } else {
      downloadButton.insertAdjacentElement(
        "afterend",
        importButton,
      );
    }
  }

  function processFiles() {
    const gameId = getGameId();
    const modId = getModId();

    if (!gameId || !modId) {
      return;
    }

    if (!isSupportedGame(gameId)) {
      return;
    }

    const filesModule = document.querySelector("#FilesModule");

    if (!filesModule) {
      return;
    }

    const files = filesModule.querySelectorAll(
      'li.File[id^="FileInfo_"]',
    );

    for (const file of files) {
      processFile(
        file,
        gameId,
        modId,
      );
    }
  }

  function init() {
    const gameId = getGameId();

    if (!gameId || !isSupportedGame(gameId)) {
      return;
    }

    addStyles();

    processFiles();

    const observer = new MutationObserver(() => {
      processFiles();
    });

    observer.observe(document.body, {
      childList: true,
      subtree: true,
    });

    setTimeout(() => {
      observer.disconnect();
    }, 30000);
  }

  if (document.readyState === "loading") {
    document.addEventListener(
      "DOMContentLoaded",
      init,
      { once: true },
    );
  } else {
    init();
  }
})();
