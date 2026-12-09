let appModeFolder = "";
let currentImg = "";
let loadedModsCache = [];
let modsById = new Map();
let currentEditImgStr = "";

let charactersCache = [];
let alwaysShowNsfw = false;
let pendingConflict = null;
const otherFXCharacter = "Other/FX";

let quickModTempData = null;
let quickModSourceURL = "";
let quickModTempDirs = [];

let currentBgIndex = 1;
const maxBgImages = 9;
const changeBgInterval = 30000;
const PAGE_SIZE = 60;
const previewCache = new Map();

let currentDisplayMods = [];
let renderedCount = 0;
let renderToken = 0;
let searchDebounce = null;
let imageObserver = null;
let bgIntervalId = null;
let qmiIntervalId = null;
let quickCssDebounce = null;
let modsLoaded = false;
let updateCheckBusy = false;
let updateInstallBusy = false;
let updateStatusInterval = null;
let currentUpdateInfo = null;
let lastUpdateStatus = null;

const SETTINGS_STORAGE = {
  theme: "xxmimm.theme",
  quickcss: "xxmimm.quickcss",
  alwaysShowNsfw: "xxmimm.alwaysShowNsfw",
};

const THEMES = [
  { id: "default", labelKey: "theme.default", colors: ["#4f8cff", "#121722"] },
  {
    id: "contrast",
    labelKey: "theme.contrast",
    colors: ["#00ff00", "#000000"],
  },
  {
    id: "material",
    labelKey: "theme.material",
    colors: ["#d0bcff", "#1e1e1e"],
  },
  { id: "win98", labelKey: "theme.win98", colors: ["#008080", "#c0c0c0"] },
  { id: "paper", labelKey: "theme.paper", colors: ["#f7f1df", "#2f6fb3"] },
  { id: "soma", labelKey: "theme.soma", colors: ["#7fd7d0", "#0b1a1d"] },
];

const validFolders = ["ZZMI", "GIMI", "SRMI", "WWMI", "HIMI", "EFMI"];

const howToMarkdown = `
*\\*italic\\**<br>
**\\*\\*bold\\*\\***<br>
***\\*\\*\\*bold-italic\\*\\*\\****<br>
~~\\~\\~strikethrough\\~\\~~~<br>
<u>&lt;u&gt;underline&lt;/u&gt;</u><br>
line ----

----

# # HEADER 1
## ## Header 2
### ### average sized header 3, some would say it's even above average
#### #### smol header 4
##### ##### fookn teeny header 5

\`\`\`
|         | column1 | column2 |
|---------|---------|---------|
|   row1  |  val11  |  val12  |
|   row2  |  val21  |  val22  |
\`\`\`
|         | column1 | column2 |
|---------|---------|---------|
|   row1  |  val11  |  val12  |
|   row2  |  val21  |  val22  |

!\\[embed image](https://example.com/image.jpg)<br>
![pfp](https://avatars.githubusercontent.com/u/65544388?v=4)

\\[hyperlink](https://example.com)<br>
[my github](https://github.com/lz-fkn)
`;

function rotateBackground() {
  const layer1 = document.getElementById("bg-layer-1");
  const layer2 = document.getElementById("bg-layer-2");
  if (!layer1 || !layer2) return;

  const activeLayer = layer1.classList.contains("active") ? layer1 : layer2;
  const nextLayer = activeLayer === layer1 ? layer2 : layer1;

  currentBgIndex = (currentBgIndex % maxBgImages) + 1;

  const nextImgUrl = appModeFolder
    ? `assets/images/${appModeFolder}/bg${currentBgIndex}.webp`
    : `assets/images/bg${currentBgIndex}.webp`;

  nextLayer.style.backgroundImage = `url('${nextImgUrl}')`;

  activeLayer.classList.remove("active");
  activeLayer.classList.add("fading");

  nextLayer.classList.remove("fading");
  nextLayer.classList.add("active");

  setTimeout(() => {
    activeLayer.classList.remove("fading");
  }, 3000);
}

function showTab(t) {
  document.querySelectorAll(".content").forEach((c) =>
    c.classList.remove("active")
  );
  document.querySelectorAll(".tab-btn").forEach((b) =>
    b.classList.remove("active")
  );
  document.getElementById("tab-" + t).classList.add("active");
  document.getElementById("btn-" + t).classList.add("active");
  if (t === "list") loadMods();
}

async function pickFolder() {
  const path = await window.go.main.App.SelectFolder();
  if (path) document.getElementById("in-path").value = path;
}

function loadImg() {
  const file = document.getElementById("in-img").files[0];
  if (!file) return;

  const reader = new FileReader();
  reader.onloadend = () => currentImg = reader.result;
  reader.readAsDataURL(file);
}

function loadEditImg() {
  const file = document.getElementById("edit-img").files[0];
  if (!file) return;

  const reader = new FileReader();
  reader.onloadend = () => {
    currentEditImgStr = reader.result;
    const prev = document.getElementById("edit-img-preview");
    prev.src = currentEditImgStr;
    prev.style.display = "block";
  };
  reader.readAsDataURL(file);
}

function updateCounts() {
  const totalMods = loadedModsCache.length;
  const enabledMods = loadedModsCache.filter((m) => m.installed).length;

  const countEl = document.getElementById("mods-count");
  if (countEl) {
    countEl.innerText = t("header.counts", {
      total: totalMods,
      enabled: enabledMods,
    });
  }
}

async function loadMods() {
  try {
    const mods = await window.go.main.App.GetMods() || [];
    loadedModsCache = mods;
    modsById = new Map(mods.map((m) => [m.uuid, m]));
    modsLoaded = true;
    previewCache.clear();
    renderList();
  } catch (err) {
    showToast(t("toast.loadModsFailed", { error: err.toString() }), 1);
  }
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function parseSearchQuery(raw) {
  const charTokens = [];
  const text = (raw || "")
    .replace(/(?:^|\s)char:("[^"]+"|\S+)/gi, (match, token) => {
      const cleaned = String(token).replace(/^"|"$/g, "").trim().toLowerCase();
      if (cleaned) charTokens.push(cleaned);
      return " ";
    })
    .trim()
    .toLowerCase();

  return { text, charTokens };
}

function renderList() {
  const container = document.getElementById("mod-container");
  if (!container) return;

  const token = ++renderToken;
  container.replaceChildren();

  const searchInput = document.getElementById("search-input");
  const sortSelect = document.getElementById("sort-select");
  const characterSelect = document.getElementById("character-select");

  const rawQuery = searchInput ? searchInput.value : "";
  const { text: query, charTokens } = parseSearchQuery(rawQuery);
  const sortType = sortSelect ? sortSelect.value : "date";
  const characterFilter = characterSelect ? characterSelect.value : "";

  let displayMods = loadedModsCache.filter((m) => {
    const character = (m.character || "").trim();
    const characterLower = character.toLowerCase();

    if (
      characterFilter === "__other__" &&
      characterLower !== otherFXCharacter.toLowerCase()
    ) {
      return false;
    }
    if (characterFilter === "__unassigned__" && character !== "") {
      return false;
    }
    if (
      characterFilter &&
      characterFilter !== "__other__" &&
      characterFilter !== "__unassigned__" &&
      characterLower !== characterFilter.toLowerCase()
    ) {
      return false;
    }

    for (const charToken of charTokens) {
      if (!characterLower.includes(charToken)) return false;
    }

    return true;
  });

  let tiers = null;

  if (query) {
    const wordBoundaryRegex = new RegExp(`\\b${escapeRegExp(query)}\\b`);
    tiers = new Map();

    displayMods = displayMods.filter((m) => {
      const nameLower = (m.name || "").toLowerCase();
      const descLower = (m.description || "").toLowerCase();
      const inName = nameLower.includes(query);
      const inDesc = descLower.includes(query);

      if (!inName && !inDesc) return false;

      let tier = 4;
      if (wordBoundaryRegex.test(nameLower)) tier = 1;
      else if (inName) tier = 2;
      else if (inDesc) tier = 3;

      tiers.set(m.uuid, tier);
      return true;
    });
  }

  if (sortType === "character") {
    displayMods.sort((a, b) => {
      const charA = (a.character || "").trim();
      const charB = (b.character || "").trim();
      const keyA = charA ? charA.toLowerCase() : "\uffff";
      const keyB = charB ? charB.toLowerCase() : "\uffff";
      if (keyA !== keyB) return keyA.localeCompare(keyB);
      return a.name.localeCompare(b.name);
    });
  } else if (sortType === "alpha") {
    displayMods.sort((a, b) => a.name.localeCompare(b.name));
  } else if (tiers) {
    displayMods.sort((a, b) => {
      const tierDiff = tiers.get(a.uuid) - tiers.get(b.uuid);
      if (tierDiff !== 0) return tierDiff;
      return a.name.localeCompare(b.name);
    });
  }

  currentDisplayMods = displayMods;
  renderedCount = 0;

  updateCounts();

  if (displayMods.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty-state";
    empty.textContent = loadedModsCache.length > 0
      ? t("list.noMatch")
      : t("list.noMods");
    container.appendChild(empty);
    updateSentinel();
    return;
  }

  updateSentinel();
  appendNextPage(token);
}

function makeIconButton(action, glyph, title) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "icon-btn";
  button.dataset.action = action;
  button.title = title;
  button.setAttribute("aria-label", title);
  button.textContent = glyph;
  return button;
}

function createModCard(mod) {
  const card = document.createElement("div");
  card.className = "mod-card";
  card.dataset.uuid = mod.uuid;
  if (mod.installed) card.classList.add("enabled");

  const img = document.createElement("img");
  img.className = "mod-img";
  img.dataset.uuid = mod.uuid;
  img.alt = mod.name || "Mod preview";
  img.loading = "lazy";
  img.src = "assets/images/no_preview.jpg";
  img.addEventListener("error", () => {
    img.src = "assets/images/no_preview.jpg";
  }, { once: true });
  img.addEventListener("click", () => openImgModal(mod.uuid));
  if (mod.is_nsfw && !alwaysShowNsfw) {
    img.classList.add("nsfw-blur");
  }
  card.appendChild(img);

  if (imageObserver) imageObserver.observe(img);

  const details = document.createElement("div");
  details.className = "mod-details";

  const nameEl = document.createElement("div");
  nameEl.className = "mod-name";

  if (mod.source_url) {
    const link = document.createElement("span");
    link.className = "mod-link";
    link.dataset.action = "source";
    link.textContent = mod.name;
    link.title = mod.source_url;
    nameEl.appendChild(link);

    const arrow = document.createElement("span");
    arrow.className = "mod-link-arrow";
    arrow.textContent = "↗";
    nameEl.appendChild(arrow);
  } else {
    nameEl.textContent = mod.name;
  }
  details.appendChild(nameEl);

  const metaRow = document.createElement("div");
  metaRow.className = "mod-meta-row";

  if (mod.character) {
    const characterBadge = document.createElement("span");
    characterBadge.className = "mod-character-badge";
    if (mod.character === otherFXCharacter) {
      characterBadge.classList.add("other");
    }
    characterBadge.textContent = mod.character;
    characterBadge.title = t("list.characterLabel", {
      character: mod.character,
    });
    metaRow.appendChild(characterBadge);
  }

  if (mod.is_nsfw) {
    const nsfwBadge = document.createElement("span");
    nsfwBadge.className = "nsfw-badge";
    nsfwBadge.textContent = t("list.nsfwBadge");
    metaRow.appendChild(nsfwBadge);
  }

  if (metaRow.children.length > 0) {
    details.appendChild(metaRow);
  }

  const desc = document.createElement("div");
  desc.className = "mod-desc";
  desc.textContent = (mod.description || "")
    .replace(/!\[.*?\]\(.*?\)/g, "[Image]")
    .replace(/<img[^>]*>/gi, "[Image]");
  if (mod.is_nsfw && !alwaysShowNsfw) {
    desc.classList.add("nsfw-blur");
  }
  details.appendChild(desc);
  card.appendChild(details);

  const actions = document.createElement("div");
  actions.className = "mod-actions";

  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "mod-chk";
  checkbox.dataset.id = mod.uuid;
  checkbox.checked = !!mod.installed;
  checkbox.title = t("list.enableMod");
  checkbox.setAttribute(
    "aria-label",
    t("list.enableNamed", { name: mod.name }),
  );
  actions.appendChild(checkbox);

  actions.appendChild(makeIconButton("info", "ℹ️", t("list.viewDescription")));
  actions.appendChild(makeIconButton("edit", "✏️", t("list.editMod")));
  actions.appendChild(makeIconButton("export", "📦", t("list.exportMod")));

  const deleteButton = makeIconButton("delete", "🗑️", t("list.deleteMod"));
  deleteButton.classList.add("danger");
  actions.appendChild(deleteButton);

  card.appendChild(actions);
  return card;
}

function updateSentinel() {
  const sentinel = document.getElementById("list-sentinel");
  if (!sentinel) return;

  const remaining = currentDisplayMods.length - renderedCount;
  if (remaining > 0) {
    sentinel.style.display = "flex";
    sentinel.textContent = t("list.loadingMore", {
      rendered: renderedCount,
      total: currentDisplayMods.length,
    });
  } else {
    sentinel.style.display = "none";
    sentinel.textContent = "";
  }
}

function appendNextPage(token = renderToken) {
  const container = document.getElementById("mod-container");
  if (!container || renderedCount >= currentDisplayMods.length) {
    updateSentinel();
    return;
  }

  const slice = currentDisplayMods.slice(
    renderedCount,
    renderedCount + PAGE_SIZE,
  );
  const fragment = document.createDocumentFragment();

  for (const mod of slice) {
    fragment.appendChild(createModCard(mod));
  }

  container.appendChild(fragment);
  renderedCount += slice.length;
  updateSentinel();

  requestAnimationFrame(() => {
    if (token !== renderToken) return;
    const sentinel = document.getElementById("list-sentinel");
    if (
      renderedCount < currentDisplayMods.length &&
      sentinel &&
      sentinel.getBoundingClientRect().top < window.innerHeight + 800
    ) {
      appendNextPage(token);
    }
  });
}

function onSearchInput() {
  clearTimeout(searchDebounce);
  searchDebounce = setTimeout(renderList, 120);
}

async function getPreview(uuid) {
  if (previewCache.has(uuid)) {
    return previewCache.get(uuid);
  }

  const mod = modsById.get(uuid);
  if (mod && mod.has_preview === false) {
    previewCache.set(uuid, "");
    return "";
  }

  try {
    const data = await window.go.main.App.GetModPreview(uuid);
    const src = data || "";
    previewCache.set(uuid, src);
    return src;
  } catch (err) {
    previewCache.set(uuid, "");
    return "";
  }
}

async function loadCardPreview(img) {
  const src = await getPreview(img.dataset.uuid);
  if (src) img.src = src;
}

function setupImageObserver() {
  if (!("IntersectionObserver" in window)) return;

  imageObserver = new IntersectionObserver((entries, observer) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      observer.unobserve(entry.target);
      loadCardPreview(entry.target);
    }
  }, { rootMargin: "700px 0px" });
}

function setupListObserver() {
  const sentinel = document.getElementById("list-sentinel");
  if (!sentinel || !("IntersectionObserver" in window)) return;

  const observer = new IntersectionObserver((entries) => {
    if (entries.some((entry) => entry.isIntersecting)) {
      appendNextPage();
    }
  }, { rootMargin: "900px 0px" });

  observer.observe(sentinel);
}

function setupListInteractions() {
  const container = document.getElementById("mod-container");
  if (!container) return;

  container.addEventListener("click", async (event) => {
    const actionEl = event.target.closest("[data-action]");
    if (!actionEl) return;

    const card = actionEl.closest(".mod-card");
    if (!card) return;

    const uuid = card.dataset.uuid;
    const action = actionEl.dataset.action;

    if (action === "source") {
      event.preventDefault();
      const mod = modsById.get(uuid);
      if (mod && mod.source_url) {
        window.go.main.App.OpenBrowser(mod.source_url);
      }
    } else if (action === "info") {
      await openModal(uuid);
    } else if (action === "edit") {
      await openEdit(uuid);
    } else if (action === "export") {
      await exportMod(uuid);
    } else if (action === "delete") {
      await del(uuid);
    }
  });

  container.addEventListener("change", (event) => {
    const checkbox = event.target.closest(".mod-chk");
    if (!checkbox) return;

    const uuid = checkbox.dataset.id;
    const mod = modsById.get(uuid);
    if (!mod) return;

    const enabled = checkbox.checked;
    mod.installed = enabled;

    const card = checkbox.closest(".mod-card");
    if (card) card.classList.toggle("enabled", enabled);

    updateCounts();

    if (!enabled) return;

    const conflict = findModConflict(mod);
    if (conflict) showConflictModal(mod, conflict);
  });
}

function showToast(message, isError = 0) {
  const container = document.getElementById("toast-container");
  if (!container) return;

  const toast = document.createElement("div");
  toast.className = "toast";

  if (isError) {
    toast.classList.add("error");
  }

  toast.innerText = message;
  container.appendChild(toast);

  const displayDuration = message.length >= 64 ? 10000 : 3000;

  setTimeout(() => {
    toast.classList.add("fade-out");
    setTimeout(() => toast.remove(), 300);
  }, displayDuration);
}

async function openModal(uuid) {
  const mod = modsById.get(uuid);
  if (!mod) return;

  const modalImg = document.getElementById("modal-img");
  const modalDesc = document.getElementById("modal-desc");
  const modalUuid = document.getElementById("modal-uuid");
  const modalDate = document.getElementById("modal-date");
  const modalSize = document.getElementById("modal-size");

  const blurNsfw = !!mod.is_nsfw && !alwaysShowNsfw;
  if (modalImg) modalImg.classList.toggle("nsfw-blur", blurNsfw);
  if (modalDesc) modalDesc.classList.toggle("nsfw-blur", blurNsfw);

  document.getElementById("modal-title").innerText = mod.name;

  if (modalImg) {
    const preview = await getPreview(mod.uuid);
    if (preview) {
      modalImg.src = preview;
      modalImg.style.display = "block";
    } else {
      modalImg.style.display = "none";
      modalImg.src = "";
    }
  }

  if (modalUuid) {
    modalUuid.innerText = `${t("modal.idLabel")}: ${mod.uuid}`;
    modalUuid.style.cursor = "pointer";
    modalUuid.style.textDecoration = "underline";
    modalUuid.onclick = async () => {
      const res = await window.go.main.App.OpenModFolder(mod.uuid);
      if (res !== "Success") {
        showToast(res, 1);
      }
    };
  }

  if (modalDate) {
    modalDate.innerHTML = `${
      t("modal.dateLabel")
    }: <img src="assets/images/loading.gif" class="modal-loading-gif" alt="${
      t("modal.loadingAlt")
    }" />`;
  }
  if (modalSize) {
    modalSize.innerHTML = `${
      t("modal.sizeLabel")
    }: <img src="assets/images/loading.gif" class="modal-loading-gif" alt="${
      t("modal.loadingAlt")
    }" />`;
  }

  let descriptionContent = mod.description || "";
  if (mod.source_url) {
    const match = mod.source_url.match(
      /^https?:\/\/gamebanana\.com\/mods\/(\d+)/i,
    );
    if (match) {
      const modId = match[1];
      descriptionContent +=
        `\n\n---\n\n[![](https://gamebanana.com/mods/embeddables/${modId}?type=large)](https://gamebanana.com/mods/${modId})`;
    }
  }

  modalDesc.innerHTML = marked.parse(descriptionContent);

  modalDesc.querySelectorAll("a").forEach((link) => {
    link.addEventListener("click", (e) => {
      e.preventDefault();
      const url = link.getAttribute("href");
      if (url) {
        window.go.main.App.OpenBrowser(url);
      }
    });
  });

  document.getElementById("desc-modal").classList.add("active");

  const res0 = await window.go.main.App.GetModDirInfo(mod.uuid);

  if (res0.status !== "Success") {
    showToast(res0.status, 1);
    if (modalDate) {
      modalDate.innerText = `${t("modal.dateLabel")}: ${
        t("modal.errorLoading")
      }`;
    }
    if (modalSize) {
      modalSize.innerText = `${t("modal.sizeLabel")}: ${
        t("modal.errorLoading")
      }`;
    }
    return;
  }

  if (modalDate) {
    modalDate.innerText = `${t("modal.dateLabel")}: ${res0.last_edited}`;
  }

  if (modalSize) {
    const formattedSize = res0.folder_size > 1024 * 1024
      ? `${(res0.folder_size / (1024 * 1024)).toFixed(2)} MB`
      : `${(res0.folder_size / 1024).toFixed(2)} KB`;

    modalSize.innerText = `${t("modal.sizeLabel")}: ${formattedSize}`;
  }
}

function closeModal(e) {
  if (e === "force" || e.target.id === "desc-modal") {
    document.getElementById("desc-modal").classList.remove("active");
  }
}

function openPreviewModal(textareaId) {
  const textarea = document.getElementById(textareaId);
  const content = textarea ? textarea.value : "";
  const previewContent = document.getElementById("preview-content");

  previewContent.innerHTML = marked.parse(content);

  previewContent.querySelectorAll("a").forEach((link) => {
    link.addEventListener("click", (e) => {
      e.preventDefault();
      const url = link.getAttribute("href");
      if (url) {
        window.go.main.App.OpenBrowser(url);
      }
    });
  });

  document.getElementById("preview-modal").classList.add("active");
}

function closePreviewModal(e) {
  if (e === "force" || e.target.id === "preview-modal") {
    document.getElementById("preview-modal").classList.remove("active");
  }
}

function openHowToModal() {
  const howtoContent = document.getElementById("howto-content");
  howtoContent.innerHTML = marked.parse(howToMarkdown);
  document.getElementById("howto-modal").classList.add("active");
}

function closeHowToModal(e) {
  if (e === "force" || e.target.id === "howto-modal") {
    document.getElementById("howto-modal").classList.remove("active");
  }
}

async function submit() {
  const nameEl = document.getElementById("in-name");
  const pathEl = document.getElementById("in-path");

  const name = nameEl.value.trim();
  const desc = document.getElementById("in-desc").value;
  const path = pathEl.value;
  const url = document.getElementById("in-url").value;
  const character = document.getElementById("in-character").value;
  const nsfw = document.getElementById("in-nsfw").checked;

  let hasError = false;

  const markError = (el) => {
    el.classList.add("field-error");
    setTimeout(() => el.classList.remove("field-error"), 1111);
    hasError = true;
  };

  if (!path) markError(pathEl);
  if (!name) markError(nameEl);

  if (hasError) return;

  const res = await window.go.main.App.AddMod(
    name,
    desc,
    path,
    currentImg,
    url,
    character,
    nsfw,
  );
  if (res === "Success") {
    showToast(t("toast.modImported"), 0);
    showTab("list");
    loadCharacters();
    if (quickModTempDirs.length > 0) {
      await window.go.main.App.CleanupTempDirs(quickModTempDirs);
      quickModTempDirs = [];
    }
  } else {
    showToast(res, 1);
  }
}

async function startGame(withMods) {
  if (!appModeFolder) {
    showToast(t("toast.noLoader"), 1);
    return;
  }

  let res = "";
  if (withMods) {
    res = await window.go.main.App.StartGameWithMods(appModeFolder);
  } else {
    res = await window.go.main.App.StartGameWithoutMods(appModeFolder);
  }

  if (res == "Success") {
    showToast(t("toast.gameStarted"), 0);
  } else {
    showToast(res, 1);
  }
}

async function openEdit(uuid) {
  const mod = modsById.get(uuid);
  if (!mod) return;

  currentEditImgStr = "";
  document.getElementById("edit-img").value = "";

  document.getElementById("edit-uuid").value = mod.uuid;
  document.getElementById("edit-name").value = mod.name;
  document.getElementById("edit-desc").value = mod.description;
  document.getElementById("edit-url").value = mod.source_url;
  document.getElementById("edit-character").value = mod.character || "";
  document.getElementById("edit-nsfw").checked = !!mod.is_nsfw;

  const prev = document.getElementById("edit-img-preview");
  const preview = await getPreview(mod.uuid);
  if (preview) {
    prev.src = preview;
    prev.style.display = "block";
  } else {
    prev.style.display = "none";
  }

  document.querySelectorAll(".content").forEach((c) =>
    c.classList.remove("active")
  );
  document.getElementById("tab-edit").classList.add("active");

  document.querySelectorAll(".tab-btn").forEach((b) =>
    b.classList.remove("active")
  );
}

async function submitEdit() {
  const uuid = document.getElementById("edit-uuid").value;
  const name = document.getElementById("edit-name").value.trim();
  const desc = document.getElementById("edit-desc").value;
  const url = document.getElementById("edit-url").value;
  const character = document.getElementById("edit-character").value;
  const nsfw = document.getElementById("edit-nsfw").checked;

  if (!name || !uuid) {
    showToast(t("toast.nameRequired"), 1);
    return;
  }

  const res = await window.go.main.App.UpdateMod(
    uuid,
    name,
    desc,
    currentEditImgStr,
    url,
    character,
    nsfw,
  );

  if (res === "Success") {
    showToast(t("toast.modUpdated"), 0);
    showTab("list");
    loadCharacters();
  } else {
    showToast(res, 1);
  }
}

async function save() {
  await performSave();
}

async function performSave() {
  const state = {};
  for (const mod of loadedModsCache) {
    state[mod.uuid] = !!mod.installed;
  }

  await window.go.main.App.SaveChanges(state);
  showToast(t("toast.symlinksUpdated"), 0);
  loadMods();
}

function findModConflict(mod) {
  const character = (mod.character || "").trim();
  if (
    !character ||
    character.toLowerCase() === otherFXCharacter.toLowerCase()
  ) {
    return null;
  }

  const key = character.toLowerCase();
  const mods = loadedModsCache.filter((other) => {
    if (other.uuid === mod.uuid || !other.installed) return false;
    return (other.character || "").trim().toLowerCase() === key;
  });

  if (mods.length === 0) return null;
  return { character, mods };
}

function setModEnabled(uuid, enabled) {
  const mod = modsById.get(uuid);
  if (mod) mod.installed = enabled;

  const card = document.querySelector(`.mod-card[data-uuid="${uuid}"]`);
  if (!card) return;

  card.classList.toggle("enabled", enabled);
  const checkbox = card.querySelector(".mod-chk");
  if (checkbox) checkbox.checked = enabled;
}

function showConflictModal(mod, conflict) {
  const list = document.getElementById("conflict-list");
  const hint = document.getElementById("conflict-hint");
  if (!list) return;

  pendingConflict = { uuid: mod.uuid, character: conflict.character };

  if (hint) {
    hint.textContent = t("conflict.enableHint", {
      name: mod.name,
      character: conflict.character,
    });
  }

  list.replaceChildren();

  const groupEl = document.createElement("div");
  groupEl.className = "conflict-group";

  const title = document.createElement("div");
  title.className = "conflict-character";
  title.textContent = conflict.character;
  groupEl.appendChild(title);

  for (const other of conflict.mods) {
    const item = document.createElement("div");
    item.className = "conflict-mod";
    item.textContent = other.name;
    groupEl.appendChild(item);
  }

  list.appendChild(groupEl);
  document.getElementById("conflict-modal").classList.add("active");
}

function hideConflictModal() {
  document.getElementById("conflict-modal").classList.remove("active");
}

function cancelConflict() {
  const pending = pendingConflict;
  pendingConflict = null;
  hideConflictModal();

  if (!pending) return;
  setModEnabled(pending.uuid, false);
  updateCounts();
}

function resolveConflict(action) {
  const pending = pendingConflict;
  pendingConflict = null;
  hideConflictModal();

  if (!pending || action !== "replace") return;

  const key = pending.character.toLowerCase();
  for (const other of loadedModsCache) {
    if (other.uuid === pending.uuid || !other.installed) continue;
    if ((other.character || "").trim().toLowerCase() !== key) continue;
    setModEnabled(other.uuid, false);
  }

  updateCounts();
}

function closeConflictModal(e) {
  if (e === "force") {
    pendingConflict = null;
    hideConflictModal();
    return;
  }
  if (e && e.target && e.target.id === "conflict-modal") {
    cancelConflict();
  }
}

async function del(id) {
  if (confirm(t("list.deleteConfirm"))) {
    const res = await window.go.main.App.DeleteMod(id);
    if (res === "Success") {
      showToast(t("toast.modDeleted"), 0);
    } else {
      showToast(res, 1);
    }
    loadMods();
  }
}

function populateCharacterControls() {
  const select = document.getElementById("character-select");
  const datalist = document.getElementById("character-list");
  const previous = select ? select.value : "";

  if (select) {
    select.replaceChildren();

    const allOption = document.createElement("option");
    allOption.value = "";
    allOption.textContent = t("list.characterAll");
    select.appendChild(allOption);

    for (const character of charactersCache) {
      const option = document.createElement("option");
      option.value = character.name;
      option.textContent = character.name;
      select.appendChild(option);
    }

    const otherOption = document.createElement("option");
    otherOption.value = "__other__";
    otherOption.textContent = t("list.characterOther");
    select.appendChild(otherOption);

    const unassignedOption = document.createElement("option");
    unassignedOption.value = "__unassigned__";
    unassignedOption.textContent = t("list.characterUnassigned");
    select.appendChild(unassignedOption);

    const hasPrevious = Array.from(select.options).some(
      (option) => option.value === previous,
    );
    select.value = hasPrevious ? previous : "";
  }

  if (datalist) {
    datalist.replaceChildren();

    for (const character of charactersCache) {
      const option = document.createElement("option");
      option.value = character.name;
      datalist.appendChild(option);
    }

    const otherOption = document.createElement("option");
    otherOption.value = otherFXCharacter;
    datalist.appendChild(otherOption);
  }
}

async function loadCharacters() {
  try {
    charactersCache = (await window.go.main.App.GetCharacters()) || [];
  } catch (e) {
    charactersCache = [];
  }
  populateCharacterControls();
}

async function refreshCharactersList() {
  try {
    const res = await window.go.main.App.RefreshCharacters();
    if (res !== "Success") {
      showToast(t("settings.refreshCharactersFailed"), 1);
      return;
    }
    await loadCharacters();
    renderList();
    showToast(t("settings.charactersRefreshed"), 0);
  } catch (e) {
    showToast(t("settings.refreshCharactersFailed"), 1);
  }
}

let charactersModalRows = [];

async function openCharactersModal() {
  let overrides = { added: [], renamed: {}, hidden: [] };

  try {
    overrides = (await window.go.main.App.GetCharacterOverrides()) || overrides;
  } catch (e) {}

  try {
    charactersCache = (await window.go.main.App.GetCharacters()) || [];
  } catch (e) {}

  const renamed = overrides.renamed || {};
  const inverse = {};
  for (const [from, to] of Object.entries(renamed)) {
    inverse[to.toLowerCase()] = from;
  }

  const rows = [];
  const visible = new Set();

  for (const character of charactersCache) {
    const key = character.name.toLowerCase();
    visible.add(key);
    rows.push({
      id: character.id || 0,
      icon_url: character.icon_url || "",
      name: character.name,
      original: inverse[key] || character.name,
      custom: !!character.custom,
      hidden: false,
    });
  }

  for (const name of overrides.hidden || []) {
    if (visible.has(name.toLowerCase())) continue;
    rows.push({
      id: 0,
      icon_url: "",
      name,
      original: name,
      custom: false,
      hidden: true,
    });
  }

  charactersModalRows = rows;
  renderCharactersModal();
  document.getElementById("characters-modal").classList.add("active");
}

function renderCharactersModal() {
  const list = document.getElementById("characters-list");
  if (!list) return;

  list.replaceChildren();

  if (charactersModalRows.length === 0) {
    const empty = document.createElement("div");
    empty.className = "characters-empty";
    empty.textContent = t("characters.empty");
    list.appendChild(empty);
    return;
  }

  for (const row of charactersModalRows) {
    const rowEl = document.createElement("div");
    rowEl.className = "character-row";
    if (row.hidden) rowEl.classList.add("hidden");
    if (row.custom) rowEl.classList.add("custom");

    const input = document.createElement("input");
    input.type = "text";
    input.className = "character-name-input";
    input.value = row.name;
    input.addEventListener("input", () => {
      row.name = input.value;
    });
    rowEl.appendChild(input);

    const actions = document.createElement("div");
    actions.className = "character-row-actions";

    if (row.custom) {
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "btn-sec btn-small";
      remove.textContent = t("characters.remove");
      remove.addEventListener("click", () => {
        charactersModalRows = charactersModalRows.filter((item) =>
          item !== row
        );
        renderCharactersModal();
      });
      actions.appendChild(remove);
    } else {
      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.className = "btn-sec btn-small";
      toggle.textContent = row.hidden
        ? t("characters.show")
        : t("characters.hide");
      toggle.addEventListener("click", () => {
        row.hidden = !row.hidden;
        renderCharactersModal();
      });
      actions.appendChild(toggle);
    }

    rowEl.appendChild(actions);
    list.appendChild(rowEl);
  }
}

function addCustomCharacter() {
  const input = document.getElementById("character-add-input");
  if (!input) return;

  const name = input.value.trim();
  if (!name) return;

  const exists = charactersModalRows.some(
    (row) => row.name.trim().toLowerCase() === name.toLowerCase(),
  );
  if (exists) {
    showToast(t("characters.duplicate"), 1);
    return;
  }

  charactersModalRows.push({
    id: 0,
    icon_url: "",
    name,
    original: name,
    custom: true,
    hidden: false,
  });
  input.value = "";
  renderCharactersModal();
}

async function saveCharactersFromModal() {
  const added = [];
  const renamed = {};
  const hidden = [];

  for (const row of charactersModalRows) {
    const name = (row.name || "").trim();
    if (!name) continue;

    if (row.custom) {
      if (!row.hidden) {
        added.push({
          id: 0,
          name,
          icon_url: row.icon_url || "",
          custom: true,
        });
        if (
          row.original &&
          name.toLowerCase() !== row.original.toLowerCase()
        ) {
          renamed[row.original] = name;
        }
      }
      continue;
    }

    if (row.hidden) {
      hidden.push(row.original || name);
      continue;
    }

    if (row.original && name.toLowerCase() !== row.original.toLowerCase()) {
      renamed[row.original] = name;
    }
  }

  let res;
  try {
    res = await window.go.main.App.SaveCharacterOverrides({
      added,
      renamed,
      hidden,
    });
  } catch (e) {
    res = e.toString();
  }

  if (res !== "Success") {
    showToast(res, 1);
    return;
  }

  await loadCharacters();
  renderList();
  closeCharactersModal("force");
  showToast(t("characters.saved"), 0);
}

function closeCharactersModal(e) {
  if (e === "force" || e.target.id === "characters-modal") {
    document.getElementById("characters-modal").classList.remove("active");
  }
}

async function openStatsModal() {
  let stats;
  try {
    stats = await window.go.main.App.GetStats();
  } catch (e) {
    showToast(t("stats.loadFailed"), 1);
    return;
  }

  renderStats(stats || {});
  document.getElementById("stats-modal").classList.add("active");
}

function renderStats(stats) {
  const tiles = document.getElementById("stats-tiles");
  const charactersEl = document.getElementById("stats-characters");
  const leadEl = document.getElementById("stats-lead");
  if (!tiles || !charactersEl || !leadEl) return;

  const total = stats.total_mods || 0;
  const enabled = stats.enabled_mods || 0;
  const disabled = stats.disabled_mods || 0;
  const nsfw = stats.nsfw_mods || 0;
  const characterStats = Array.isArray(stats.characters)
    ? stats.characters
    : [];
  const characterCount = characterStats.filter(
    (item) => (item.character || "").trim() !== "",
  ).length;

  let lead;
  if (total === 0) {
    lead = t("stats.empty");
  } else {
    lead = t("stats.lead", {
      total,
      characters: characterCount,
      enabled,
    });
    if (enabled === 0) {
      lead += " " + t("stats.allDisabled");
    } else if (nsfw > 0) {
      lead += " " + t("stats.nsfwCount", { nsfw });
    } else {
      lead += " " + t("stats.nsfwNone");
    }
  }
  leadEl.textContent = lead;

  const tileDefs = [
    { key: "total", value: total, label: t("stats.total") },
    { key: "enabled", value: enabled, label: t("stats.enabled") },
    { key: "disabled", value: disabled, label: t("stats.disabled") },
    { key: "nsfw", value: nsfw, label: t("stats.nsfw") },
    {
      key: "characters",
      value: characterCount,
      label: t("stats.characters"),
    },
  ];

  tiles.replaceChildren();
  for (const def of tileDefs) {
    const tile = document.createElement("div");
    tile.className = `stats-tile stats-tile-${def.key}`;

    const value = document.createElement("div");
    value.className = "stats-tile-value";
    value.textContent = String(def.value);

    const label = document.createElement("div");
    label.className = "stats-tile-label";
    label.textContent = def.label;

    tile.appendChild(value);
    tile.appendChild(label);
    tiles.appendChild(tile);
  }

  charactersEl.replaceChildren();
  if (characterStats.length === 0) {
    const empty = document.createElement("div");
    empty.className = "stats-empty";
    empty.textContent = t("stats.emptyChars");
    charactersEl.appendChild(empty);
    return;
  }

  const maxTotal = characterStats.reduce(
    (max, item) => Math.max(max, item.total || 0),
    1,
  );

  for (const item of characterStats) {
    const name = (item.character || "").trim();
    const row = document.createElement("div");
    row.className = "stats-character-row";

    const head = document.createElement("div");
    head.className = "stats-character-head";

    const nameEl = document.createElement("span");
    nameEl.className = "stats-character-name";
    nameEl.textContent = name || t("stats.unassigned");

    const countEl = document.createElement("span");
    countEl.className = "stats-character-count";
    countEl.textContent = String(item.total || 0);

    head.appendChild(nameEl);
    head.appendChild(countEl);

    const bar = document.createElement("div");
    bar.className = "stats-character-bar";

    const fill = document.createElement("div");
    fill.className = "stats-character-fill";
    const width = Math.max(4, Math.round(((item.total || 0) / maxTotal) * 100));
    fill.style.width = `${width}%`;
    bar.appendChild(fill);

    const meta = document.createElement("div");
    meta.className = "stats-character-meta";
    meta.textContent = t("stats.meta", {
      enabled: item.enabled || 0,
      nsfw: item.nsfw || 0,
    });

    row.appendChild(head);
    row.appendChild(bar);
    row.appendChild(meta);
    charactersEl.appendChild(row);
  }
}

function closeStatsModal(e) {
  if (e === "force" || e.target.id === "stats-modal") {
    document.getElementById("stats-modal").classList.remove("active");
  }
}

function loadAlwaysShowNsfw() {
  let stored = "false";
  try {
    stored = localStorage.getItem(SETTINGS_STORAGE.alwaysShowNsfw) || "false";
  } catch (e) {}

  alwaysShowNsfw = stored === "true";
  document.documentElement.classList.toggle("always-show-nsfw", alwaysShowNsfw);

  const checkbox = document.getElementById("always-show-nsfw");
  if (checkbox) checkbox.checked = alwaysShowNsfw;
}

function setAlwaysShowNsfw(value) {
  alwaysShowNsfw = !!value;
  try {
    localStorage.setItem(
      SETTINGS_STORAGE.alwaysShowNsfw,
      alwaysShowNsfw ? "true" : "false",
    );
  } catch (e) {}

  document.documentElement.classList.toggle("always-show-nsfw", alwaysShowNsfw);
  renderList();
}

let currentPackagePath = "";
let currentPackageInspect = null;

async function exportCollection() {
  let res;
  try {
    res = await window.go.main.App.ExportCollection();
  } catch (e) {
    res = e.toString();
  }

  if (res === "Success") {
    showToast(t("package.exportSuccess"), 0);
  } else if (res !== "Cancelled") {
    showToast(t("package.exportFailed", { error: res }), 1);
  }
}

async function exportMod(uuid) {
  let res;
  try {
    res = await window.go.main.App.ExportMod(uuid);
  } catch (e) {
    res = e.toString();
  }

  if (res === "Success") {
    showToast(t("package.exportSuccess"), 0);
  } else if (res !== "Cancelled") {
    showToast(t("package.exportFailed", { error: res }), 1);
  }
}

async function pickPackageAndImport() {
  const path = await window.go.main.App.SelectPackageFile();
  if (!path) return;
  await openPackageModal(path);
}

async function openPackageModal(path) {
  currentPackagePath = path;
  currentPackageInspect = null;

  const info = document.getElementById("package-info");
  const error = document.getElementById("package-error");
  const mergeBtn = document.getElementById("package-merge-btn");
  const replaceBtn = document.getElementById("package-replace-btn");

  if (info) info.replaceChildren();
  if (error) error.textContent = "";
  if (mergeBtn) mergeBtn.disabled = true;
  if (replaceBtn) replaceBtn.disabled = true;

  document.getElementById("package-modal").classList.add("active");

  let result;
  try {
    result = await window.go.main.App.InspectPackage(path);
  } catch (e) {
    result = { error: e.toString() };
  }
  currentPackageInspect = result;

  if (!result || result.error) {
    if (error) error.textContent = (result && result.error) || "?";
    return;
  }

  if (info) {
    const rows = [
      [t("package.infoFile"), String(path).split(/[\\/]/).pop()],
      [t("package.infoGame"), result.game_name || result.loader || "?"],
      [
        t("package.infoContents"),
        result.kind === "mod"
          ? t("package.infoSingleMod")
          : t("package.infoCollection"),
      ],
      [t("package.infoMods"), String(result.mod_count)],
      [t("package.infoVersion"), result.app_version || "?"],
    ];

    for (const [label, value] of rows) {
      const row = document.createElement("div");
      row.className = "package-info-row";

      const labelEl = document.createElement("span");
      labelEl.className = "package-info-label";
      labelEl.textContent = label;

      const valueEl = document.createElement("span");
      valueEl.className = "package-info-value";
      valueEl.textContent = value;

      row.appendChild(labelEl);
      row.appendChild(valueEl);
      info.appendChild(row);
    }
  }

  if (!result.loader_matches) {
    if (error) {
      error.textContent = t("package.loaderMismatch", {
        packageLoader: result.loader,
        currentLoader: result.current_loader,
      });
    }
    return;
  }

  if (mergeBtn) mergeBtn.disabled = false;
  if (replaceBtn && result.kind !== "mod") replaceBtn.disabled = false;
}

function closePackageModal(e) {
  if (e === "force" || e.target.id === "package-modal") {
    document.getElementById("package-modal").classList.remove("active");
  }
}

async function confirmPackageImport(mode) {
  if (!currentPackageInspect || !currentPackagePath) return;

  if (currentPackageInspect.kind === "mod") {
    mode = "merge";
  }

  if (mode === "replace") {
    if (!confirm(t("package.replaceConfirm1"))) return;
    if (!confirm(t("package.replaceConfirm2"))) return;
  }

  await doImportPackage(mode);
}

async function doImportPackage(mode) {
  const path = currentPackagePath;
  closePackageModal("force");
  showToast(t("package.importing"), 0);

  let res;
  try {
    res = await window.go.main.App.ImportPackage(path, mode);
  } catch (e) {
    res = e.toString();
  }

  if (res !== "Success") {
    showToast(t("package.importFailed", { error: res }), 1);
    return;
  }

  showToast(t("package.imported"), 0);
  showToast(t("package.importedReminder"), 0);
  await loadCharacters();
  showTab("list");
}

async function reassociatePackages() {
  try {
    const res = await window.go.main.App.ReassociatePackages();
    if (res !== "Success") {
      showToast(res, 1);
      return;
    }
    showToast(t("settings.reassociated"), 0);
  } catch (e) {
    showToast(t("settings.reassociateFailed"), 1);
  }
}

async function handleDroppedFiles(paths) {
  if (!Array.isArray(paths) || paths.length === 0) return;

  const packagePath = paths.find((path) => /\.mmp$/i.test(path));
  if (packagePath) {
    await openPackageModal(packagePath);
    return;
  }

  const folder = paths.find((path) => !/\.[a-z0-9]{1,8}$/i.test(path)) ||
    paths[0];
  if (folder) {
    showTab("add");
    document.getElementById("in-path").value = folder;
    showToast(t("package.dropFolder"), 0);
  }
}

function setupFileDrop() {
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("xxmi:file-drop", (paths) => {
      handleDroppedFiles(Array.isArray(paths) ? paths : []);
    });
  }
}

async function openImgModal(uuid) {
  const src = await getPreview(uuid);
  if (!src) return;

  const img = document.getElementById("img-modal-content");
  const mod = modsById.get(uuid);
  img.classList.toggle("nsfw-blur", !!(mod && mod.is_nsfw) && !alwaysShowNsfw);
  img.src = src;
  document.getElementById("img-modal").classList.add("active");
}

function closeImgModal(e) {
  if (e === "force" || e.target.id === "img-modal") {
    document.getElementById("img-modal").classList.remove("active");
  }
}

window.onload = async () => {
  setupImageObserver();
  setupListObserver();
  setupListInteractions();
  setupFileDrop();
  initSettings();

  const parentName = await window.go.main.App.GetParentFolderName();
  if (validFolders.includes(parentName)) {
    appModeFolder = parentName;
  }
  updateAppTitle();

  loadMods();
  loadCharacters();

  const l1 = document.getElementById("bg-layer-1");
  if (l1) {
    const startImg = appModeFolder
      ? `assets/images/${appModeFolder}/bg1.webp`
      : "assets/images/bg1.webp";

    l1.style.backgroundImage = `url('${startImg}')`;
    l1.classList.add("active");
  }

  bgIntervalId = setInterval(rotateBackground, changeBgInterval);
  qmiIntervalId = setInterval(updateQuickModStatus, 500);
  setTimeout(() => checkForUpdates(false), 2000);
};

function getLocalizedTitle() {
  return appModeFolder
    ? t("app.gameTitle", { game: appModeFolder })
    : t("app.title");
}

function updateAppTitle() {
  const titleText = getLocalizedTitle();

  if (window.runtime) {
    window.runtime.WindowSetTitle(titleText);
  }
  document.title = titleText;

  const titleEl = document.getElementById("app-title");
  if (!titleEl) return;

  const match = titleText.match(/Mod|Мод/);
  let html = titleText;
  let offset = 0;

  if (match) {
    offset = match.index + 1;
  } else {
    const letter = titleText.search(/[oо]/i);
    offset = letter >= 0 ? letter : 0;
  }

  if (offset >= 0 && offset < titleText.length) {
    html = titleText.slice(0, offset) +
      `<span id="the" style="cursor: inherit;">${titleText[offset]}</span>` +
      titleText.slice(offset + 1);
  }

  titleEl.innerHTML = html;
  const trigger = document.getElementById("the");
  if (trigger) {
    trigger.addEventListener("click", the);
  }
}

async function updateQuickModStatus() {
  const btn = document.getElementById("btn-quick");
  if (!btn || document.hidden) return;

  try {
    const status = await window.go.main.App.QMIStatus();

    if (status === -999) {
      btn.innerText = t("quick.idle");
      btn.disabled = false;
      btn.style.pointerEvents = "auto";
      btn.classList.remove("qmi-blinking", "qmi-downloading");
      btn.style.setProperty("--progress", "0%");
    } else {
      btn.disabled = true;
      btn.style.pointerEvents = "none";

      if (status === -1) {
        btn.innerText = t("quick.fetching");
        btn.classList.add("qmi-blinking");
        btn.classList.remove("qmi-downloading");
        btn.style.setProperty("--progress", "0%");
      } else if (status === 999) {
        btn.innerText = t("quick.extracting");
        btn.classList.add("qmi-blinking");
        btn.classList.remove("qmi-downloading");
        btn.style.setProperty("--progress", "0%");
      } else if (status >= 0 && status <= 100) {
        btn.innerText = t("quick.progress", { percent: status });
        btn.classList.remove("qmi-blinking");
        btn.classList.add("qmi-downloading");
        btn.style.setProperty("--progress", `${status}%`);
      }
    }
  } catch (e) {
    console.error("Failed to query runtime tracking metrics:", e);
  }
}

function the() {
  if (bgIntervalId) clearInterval(bgIntervalId);
  if (qmiIntervalId) clearInterval(qmiIntervalId);

  const audio = new Audio("assets/audio/rainbow_tylenol.m4a");
  audio.volume = 0.3;
  audio.loop = true;
  audio.play();
  if (window.runtime) {
    window.runtime.WindowFullscreen();
  }
  document.body.innerHTML = `
        <div style="
            position: fixed;
            top: 0;
            left: 0;
            width: 100vw;
            height: 100vh;
            background-color: #2e2e2e !important;
            display: flex;
            justify-content: center;
            align-items: center;
            z-index: 999999;
        ">
            <img src="assets/images/cat-spinning.gif" style="display: block;">
        </div>
    `;
  document.body.style.backgroundColor = "#2e2e2e";
  document.body.style.backgroundImage = "none";
  document.body.style.overflow = "hidden";
}

async function quickModImport() {
  const status = await window.go.main.App.QMIStatus();
  if (status !== -999) return;

  const url = prompt(t("quick.prompt"));
  if (!url || !url.trim()) return;

  quickModSourceURL = url.trim();
  showToast(t("toast.fetchingModInfo"), 0);

  try {
    const res = await window.go.main.App.FetchQuickModInfo(
      quickModSourceURL,
      appModeFolder,
    );

    if (res.startsWith("[")) {
      showToast(res, 1);
      return;
    }

    quickModTempData = JSON.parse(res);

    if (!quickModTempData.files || quickModTempData.files.length === 0) {
      showToast(t("toast.noFiles"), 1);
      return;
    }

    if (quickModTempData.files.length === 1) {
      await processQuickModSelection(quickModTempData.files[0]);
    } else {
      showQuickModSelector(quickModTempData.files);
    }
  } catch (err) {
    showToast(t("toast.fetchModFailed", { error: err.toString() }), 1);
  }
}

function showQuickModSelector(files) {
  closeQuickModModal();

  const modal = document.createElement("div");
  modal.id = "quickmod-modal";
  modal.className = "modal-overlay active";

  const box = document.createElement("div");
  box.className = "modal-box quickmod-box";

  const title = document.createElement("h3");
  title.textContent = t("quick.title");
  box.appendChild(title);

  const list = document.createElement("div");
  list.className = "quickmod-list";

  for (const file of files) {
    const item = document.createElement("div");
    item.className = "quickmod-file-item";

    const name = document.createElement("div");
    name.className = "quickmod-file-name";
    name.textContent = file.name;
    item.appendChild(name);

    const desc = document.createElement("div");
    desc.className = "quickmod-file-desc";
    desc.textContent = file.description
      ? file.description.substring(0, 100) +
        (file.description.length > 100 ? "..." : "")
      : t("quick.noDescription");
    item.appendChild(desc);

    const meta = document.createElement("div");
    meta.className = "quickmod-file-meta";
    meta.textContent = t("quick.fileMeta", {
      id: file.id,
      size: (file.size / (1024 * 1024)).toFixed(2),
    });
    item.appendChild(meta);

    item.addEventListener("click", () => selectQuickModFile(file.id));
    list.appendChild(item);
  }

  box.appendChild(list);

  const cancel = document.createElement("button");
  cancel.className = "btn-sec";
  cancel.textContent = t("quick.cancel");
  cancel.addEventListener("click", closeQuickModModal);
  box.appendChild(cancel);

  modal.appendChild(box);
  modal.addEventListener("click", (e) => {
    if (e.target === modal) closeQuickModModal();
  });

  document.body.appendChild(modal);
}

function closeQuickModModal() {
  const modal = document.getElementById("quickmod-modal");
  if (modal) modal.remove();
}

async function selectQuickModFile(fileID) {
  closeQuickModModal();
  const file = quickModTempData.files.find((f) => f.id === fileID);
  if (!file) {
    showToast(t("toast.fileNotFound"), 1);
    return;
  }
  await processQuickModSelection(file);
}

async function processQuickModSelection(file) {
  showToast(t("toast.downloading"), 0);
  const res = await window.go.main.App.DownloadAndExtract(
    file.id,
    file.direct_url,
    file.size,
    file.md5,
    quickModTempData.image_url,
    quickModTempData.name,
    quickModTempData.description,
    quickModSourceURL,
  );

  if (res.startsWith("[")) {
    showToast(res, 1);
    return;
  }

  const data = JSON.parse(res);

  quickModTempDirs = [data.temp_download_dir, data.extract_path].filter(
    Boolean,
  );

  document.getElementById("in-path").value = data.extract_path;
  document.getElementById("in-name").value = data.name || "";
  document.getElementById("in-desc").value = data.description || "";
  document.getElementById("in-url").value = data.source_url || "";
  document.getElementById("in-character").value =
    (quickModTempData && quickModTempData.character) || "";
  document.getElementById("in-nsfw").checked = !!(
    quickModTempData && quickModTempData.is_nsfw
  );

  currentImg = data.preview_path || "";

  showTab("add");
  showToast(t("toast.modReady"), 0);
  showToast(t("toast.previewNote"), 0);
}

function getStoredTheme() {
  let theme = "";
  try {
    theme = localStorage.getItem(SETTINGS_STORAGE.theme) || "";
  } catch (e) {}
  return THEMES.some((item) => item.id === theme) ? theme : "default";
}

function setTheme(id) {
  const theme = THEMES.some((item) => item.id === id) ? id : "default";
  document.documentElement.setAttribute("data-theme", theme);
  try {
    localStorage.setItem(SETTINGS_STORAGE.theme, theme);
  } catch (e) {}

  document.querySelectorAll(".theme-option").forEach((option) => {
    option.classList.toggle("active", option.dataset.themeId === theme);
  });
}

function initThemeOptions() {
  const container = document.getElementById("theme-options");
  if (!container) return;

  const activeTheme = getStoredTheme();
  container.replaceChildren();

  for (const theme of THEMES) {
    const option = document.createElement("button");
    option.type = "button";
    option.className = "theme-option";
    option.dataset.themeId = theme.id;
    if (theme.id === activeTheme) option.classList.add("active");

    const swatch = document.createElement("span");
    swatch.className = "theme-swatch";
    swatch.style.background = `linear-gradient(135deg, ${
      theme.colors[0]
    } 0 50%, ${theme.colors[1]} 50% 100%)`;
    option.appendChild(swatch);

    const label = document.createElement("span");
    label.className = "theme-label";
    label.textContent = t(theme.labelKey);
    option.appendChild(label);

    option.addEventListener("click", () => setTheme(theme.id));
    container.appendChild(option);
  }

  document.documentElement.setAttribute("data-theme", activeTheme);
}

function initLanguageSelect() {
  const select = document.getElementById("language-select");
  if (!select) return;

  const languages = getAvailableLanguages();
  const locales = window.XXMI_LOCALES || {};
  select.replaceChildren();

  for (const code of languages) {
    const option = document.createElement("option");
    option.value = code;
    option.textContent = locales[code].nativeName || locales[code].name || code;
    select.appendChild(option);
  }

  select.value = getCurrentLanguage();
}

function setLanguage(lang) {
  setCurrentLanguage(lang);
  applyTranslations();
  updateAppTitle();
  initThemeOptions();
  initLanguageSelect();
  populateCharacterControls();

  if (modsLoaded) {
    updateCounts();
    renderList();
  } else {
    const countEl = document.getElementById("mods-count");
    if (countEl) countEl.innerText = t("header.countsInitial");
  }

  updateQuickModStatus();
  refreshUpdateStatusText();

  if (
    currentUpdateInfo &&
    document.getElementById("update-modal").classList.contains("active")
  ) {
    showUpdateModal(currentUpdateInfo);
  }

  const checkButton = document.getElementById("btn-check-update");
  if (checkButton && !updateCheckBusy) {
    checkButton.textContent = t("settings.checkForUpdates");
  }
}

function applyQuickCSS(notify) {
  const input = document.getElementById("quickcss-input");
  if (!input) return;

  let styleEl = document.getElementById("quickcss-style");
  if (!styleEl) {
    styleEl = document.createElement("style");
    styleEl.id = "quickcss-style";
    document.head.appendChild(styleEl);
  }

  styleEl.textContent = input.value;

  try {
    localStorage.setItem(SETTINGS_STORAGE.quickcss, input.value);
  } catch (e) {}

  if (notify) {
    showToast(t("settings.quickcssSaved"), 0);
  }
}

function resetQuickCSS() {
  const input = document.getElementById("quickcss-input");
  if (!input) return;
  input.value = "";
  applyQuickCSS(false);
}

function initQuickCSS() {
  const input = document.getElementById("quickcss-input");
  if (!input) return;

  let stored = "";
  try {
    stored = localStorage.getItem(SETTINGS_STORAGE.quickcss) || "";
  } catch (e) {}

  input.value = stored;
  applyQuickCSS(false);

  input.addEventListener("input", () => {
    clearTimeout(quickCssDebounce);
    quickCssDebounce = setTimeout(() => applyQuickCSS(false), 250);
  });
}

function initSettings() {
  setCurrentLanguage(getCurrentLanguage());
  applyTranslations();
  initThemeOptions();
  initLanguageSelect();
  initQuickCSS();
  loadAlwaysShowNsfw();
  updateQuickModStatus();

  const versionEl = document.getElementById("current-version");
  if (versionEl) {
    window.go.main.App.GetAppVersion()
      .then((version) => {
        versionEl.textContent = version || "?";
      })
      .catch(() => {
        versionEl.textContent = "?";
      });
  }
}

function refreshUpdateStatusText() {
  const status = document.getElementById("update-status");
  if (!status) return;

  if (lastUpdateStatus) {
    status.textContent = t(lastUpdateStatus.key, lastUpdateStatus.params);
  } else {
    status.textContent = "";
  }
}

function manualCheckForUpdates() {
  checkForUpdates(true);
}

async function checkForUpdates(manual) {
  if (updateCheckBusy) return;
  updateCheckBusy = true;

  const button = document.getElementById("btn-check-update");
  if (button) {
    button.disabled = true;
    button.textContent = t("settings.checking");
  }

  lastUpdateStatus = { key: "settings.checking" };
  refreshUpdateStatusText();

  try {
    const raw = await window.go.main.App.CheckForUpdate();
    if (typeof raw !== "string" || raw.startsWith("[")) {
      throw new Error(raw || "empty update response");
    }

    const info = JSON.parse(raw);
    currentUpdateInfo = info;

    if (info.update_available) {
      lastUpdateStatus = {
        key: "settings.updateAvailable",
        params: { version: info.latest_version },
      };
      showUpdateModal(info);
    } else {
      lastUpdateStatus = { key: "settings.upToDate" };
      if (manual) {
        showToast(t("toast.upToDate"), 0);
      }
    }
  } catch (err) {
    console.error("Update check failed:", err);
    lastUpdateStatus = { key: "settings.fetchFailed" };
    showToast(t("toast.fetchUpdatesFailed"), 1);
  } finally {
    updateCheckBusy = false;
    refreshUpdateStatusText();

    if (button) {
      button.disabled = false;
      button.textContent = t("settings.checkForUpdates");
    }
  }
}

function showUpdateModal(info) {
  currentUpdateInfo = info;

  const currentEl = document.getElementById("update-current");
  const latestEl = document.getElementById("update-latest");
  const bodyEl = document.getElementById("update-body");
  const nameEl = document.getElementById("update-name");

  if (nameEl) {
    nameEl.textContent = info.name || "";
    nameEl.style.display = info.name ? "block" : "none";
  }

  if (currentEl) {
    currentEl.textContent = t("update.current", {
      current: info.current_version,
    });
  }
  if (latestEl) {
    latestEl.textContent = t("update.latest", {
      latest: info.latest_version,
    });
  }
  if (bodyEl) {
    try {
      bodyEl.innerHTML = info.body
        ? marked.parse(info.body)
        : `<p>${t("update.noNotes")}</p>`;
    } catch (e) {
      bodyEl.textContent = info.body || t("update.noNotes");
    }

    bodyEl.querySelectorAll("a").forEach((link) => {
      link.addEventListener("click", (event) => {
        event.preventDefault();
        const url = link.getAttribute("href");
        if (url) {
          window.go.main.App.OpenBrowser(url);
        }
      });
    });
  }

  document.getElementById("update-modal").classList.add("active");
}

function closeUpdateModal(e) {
  if (updateInstallBusy) return;
  if (e === "force" || e.target.id === "update-modal") {
    document.getElementById("update-modal").classList.remove("active");
  }
}

function stopUpdateStatusPolling() {
  if (updateStatusInterval) {
    clearInterval(updateStatusInterval);
    updateStatusInterval = null;
  }
}

function startUpdateStatusPolling() {
  stopUpdateStatusPolling();

  const installBtn = document.querySelector("#update-modal .btn-main");
  if (!installBtn) return;

  updateStatusInterval = setInterval(async () => {
    if (!updateInstallBusy) return;

    try {
      const status = await window.go.main.App.UpdateInstallStatus();
      if (!updateInstallBusy) return;

      if (status >= 0 && status <= 100) {
        installBtn.textContent = `${t("update.downloading")} ${status}%`;
      } else if (status === 999) {
        installBtn.textContent = t("update.preparing");
      }
    } catch (e) {}
  }, 250);
}

async function installUpdate() {
  if (updateInstallBusy) return;
  updateInstallBusy = true;

  const installBtn = document.querySelector("#update-modal .btn-main");
  const laterBtn = document.querySelector("#update-modal .btn-sec");

  if (installBtn) {
    installBtn.disabled = true;
    installBtn.textContent = t("update.downloading");
  }
  if (laterBtn) laterBtn.disabled = true;

  startUpdateStatusPolling();

  try {
    const download = await window.go.main.App.InstallUpdate();
    if (download !== "ok") {
      throw new Error(download || "update download failed");
    }

    stopUpdateStatusPolling();

    if (installBtn) {
      installBtn.textContent = t("update.restarting");
    }

    let restarting = true;
    try {
      const restart = await window.go.main.App.RestartAndApplyUpdate();
      if (restart !== "ok") {
        restarting = false;
        throw new Error(restart || "update restart failed");
      }
    } catch (restartErr) {
      if (restarting) {
        return;
      }
      throw restartErr;
    }
  } catch (err) {
    console.error("Update failed:", err);
    stopUpdateStatusPolling();
    updateInstallBusy = false;

    if (installBtn) {
      installBtn.disabled = false;
      installBtn.textContent = t("update.download");
    }
    if (laterBtn) laterBtn.disabled = false;

    showToast(t("update.failed"), 1);
  }
}
