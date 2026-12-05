let appModeFolder = "";
let currentImg = "";
let loadedModsCache = [];
let modsById = new Map();
let currentEditImgStr = "";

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

const validFolders = ["ZZMI", "GIMI", "SRMI", "WWMI", "HIMI", "EFMI"];

const howToMarkdown = `
*\\*italic\\**<br>
**\\*\\*bold\\*\\***<br>
***\\*\\*\\*bold-italic\\*\\*\\****<br>
line ----

----

# # BIGGER
## ## Big
### ### average
#### #### small
##### ##### tiny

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
    ? `assets/images/${appModeFolder}/bg${currentBgIndex}.jpg`
    : `assets/images/bg${currentBgIndex}.jpg`;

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
    countEl.innerText = `Mods: ${totalMods}, Enabled: ${enabledMods}.`;
  }
}

async function loadMods() {
  try {
    const mods = await window.go.main.App.GetMods() || [];
    loadedModsCache = mods;
    modsById = new Map(mods.map((m) => [m.uuid, m]));
    previewCache.clear();
    renderList();
  } catch (err) {
    showToast("Failed to load mods: " + err.toString(), 1);
  }
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function renderList() {
  const container = document.getElementById("mod-container");
  if (!container) return;

  const token = ++renderToken;
  container.replaceChildren();

  const searchInput = document.getElementById("search-input");
  const sortSelect = document.getElementById("sort-select");

  const query = searchInput ? searchInput.value.toLowerCase().trim() : "";
  const sortType = sortSelect ? sortSelect.value : "date";

  let displayMods;

  if (query) {
    const wordBoundaryRegex = new RegExp(`\\b${escapeRegExp(query)}\\b`);
    const tiers = new Map();

    displayMods = loadedModsCache.filter((m) => {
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

    displayMods.sort((a, b) => {
      const tierDiff = tiers.get(a.uuid) - tiers.get(b.uuid);
      if (tierDiff !== 0) return tierDiff;
      return a.name.localeCompare(b.name);
    });
  } else {
    displayMods = loadedModsCache.slice();
    if (sortType === "alpha") {
      displayMods.sort((a, b) => a.name.localeCompare(b.name));
    }
  }

  currentDisplayMods = displayMods;
  renderedCount = 0; 

  updateCounts();

  if (displayMods.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty-state";
    empty.textContent = loadedModsCache.length > 0
      ? "No mods match your search."
      : "No mods yet. Import one to get started.";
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

  const desc = document.createElement("div");
  desc.className = "mod-desc";
  desc.textContent = (mod.description || "")
    .replace(/!\[.*?\]\(.*?\)/g, "[Image]")
    .replace(/<img[^>]*>/gi, "[Image]");
  details.appendChild(desc);
  card.appendChild(details);

  const actions = document.createElement("div");
  actions.className = "mod-actions";

  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "mod-chk";
  checkbox.dataset.id = mod.uuid;
  checkbox.checked = !!mod.installed;
  checkbox.title = "Enable this mod";
  checkbox.setAttribute("aria-label", `Enable ${mod.name}`);
  actions.appendChild(checkbox);

  actions.appendChild(makeIconButton("info", "ℹ", "View description"));
  actions.appendChild(makeIconButton("edit", "✎", "Edit mod"));

  const deleteButton = makeIconButton("delete", "×", "Delete mod");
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
    sentinel.textContent =
      `Loading more… (${renderedCount}/${currentDisplayMods.length})`;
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

  const slice = currentDisplayMods.slice(renderedCount, renderedCount + PAGE_SIZE);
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
    } else if (action === "delete") {
      await del(uuid);
    }
  });

  container.addEventListener("change", (event) => {
    const checkbox = event.target.closest(".mod-chk");
    if (!checkbox) return;

    const uuid = checkbox.dataset.id;
    const mod = modsById.get(uuid);
    if (mod) mod.installed = checkbox.checked;

    const card = checkbox.closest(".mod-card");
    if (card) card.classList.toggle("enabled", checkbox.checked);

    updateCounts();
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
    modalUuid.innerText = `ID: ${mod.uuid}`;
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
    modalDate.innerHTML =
      `Date: <img src="assets/images/loading.gif" class="modal-loading-gif" alt="loading..." />`;
  }
  if (modalSize) {
    modalSize.innerHTML =
      `Size: <img src="assets/images/loading.gif" class="modal-loading-gif" alt="loading..." />`;
  }

  let descriptionContent = mod.description || "";
  if (mod.source_url) {
    const match = mod.source_url.match(/^https?:\/\/gamebanana\.com\/mods\/(\d+)/i);
    if (match) {
      const modId = match[1];
      descriptionContent += `\n\n---\n\n[![](https://gamebanana.com/mods/embeddables/${modId}?type=large)](https://gamebanana.com/mods/${modId})`;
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
    if (modalDate) modalDate.innerText = "Date: Error loading";
    if (modalSize) modalSize.innerText = "Size: Error loading";
    return;
  }

  if (modalDate) {
    modalDate.innerText = `Date: ${res0.last_edited}`;
  }

  if (modalSize) {
    const formattedSize = res0.folder_size > 1024 * 1024
      ? `${(res0.folder_size / (1024 * 1024)).toFixed(2)} MB`
      : `${(res0.folder_size / 1024).toFixed(2)} KB`;

    modalSize.innerText = `Size: ${formattedSize}`;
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
  );
  if (res === "Success") {
    showToast("Mod imported successfully.", 0);
    showTab("list");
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
    showToast(
      "Error: No loader detected. (make sure you've placed the exe file correctly)",
      1,
    );
    return;
  }

  let res = "";
  if (withMods) {
    res = await window.go.main.App.StartGameWithMods(appModeFolder);
  } else {
    res = await window.go.main.App.StartGameWithoutMods(appModeFolder);
  }

  if (res == "Success") {
    showToast(res, 0);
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

  if (!name || !uuid) {
    showToast("Name is required.", 1);
    return;
  }

  const res = await window.go.main.App.UpdateMod(
    uuid,
    name,
    desc,
    currentEditImgStr,
    url,
  );

  if (res === "Success") {
    showToast("Mod updated successfully.", 0);
    showTab("list");
  } else {
    showToast(res, 1);
  }
}

async function save() {
  const state = {};
  for (const mod of loadedModsCache) {
    state[mod.uuid] = !!mod.installed;
  }

  await window.go.main.App.SaveChanges(state);
  showToast("Symlinks updated.", 0);
  loadMods();
}

async function del(id) {
  if (confirm("Delete mod files permanently?")) {
    const res = await window.go.main.App.DeleteMod(id);
    if (res === "Success") {
      showToast("Mod deleted successfully.", 0);
    } else {
      showToast(res, 1);
    }
    loadMods();
  }
}

async function openImgModal(uuid) {
  const src = await getPreview(uuid);
  if (!src) return;

  document.getElementById("img-modal-content").src = src;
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

  const parentName = await window.go.main.App.GetParentFolderName();
  let titleText = "XXMI MOD MANAGER";
  if (validFolders.includes(parentName)) {
    appModeFolder = parentName;
    titleText = `${appModeFolder} MOD MANAGER`;
    if (window.runtime) {
      window.runtime.WindowSetTitle(titleText);
    }
  }
  const titleEl = document.getElementById("app-title");
  if (titleEl) {
    titleEl.innerHTML = titleText.replace(
      "MOD",
      'M<span id="the" style="cursor: inherit;">O</span>D',
    );
    const trigger = document.getElementById("the");
    if (trigger) {
      trigger.addEventListener("click", the);
    }
  }

  loadMods();

  const l1 = document.getElementById("bg-layer-1");
  if (l1) {
    const startImg = appModeFolder
      ? `assets/images/${appModeFolder}/bg1.jpg`
      : "assets/images/bg1.jpg";

    l1.style.backgroundImage = `url('${startImg}')`;
    l1.classList.add("active");
  }

  bgIntervalId = setInterval(rotateBackground, changeBgInterval);
  qmiIntervalId = setInterval(updateQuickModStatus, 500);
};

async function updateQuickModStatus() {
  const btn = document.getElementById("btn-quick");
  if (!btn || document.hidden) return;

  try {
    const status = await window.go.main.App.QMIStatus();

    if (status === -999) {
      btn.innerText = "Quick Mod Import";
      btn.disabled = false;
      btn.style.pointerEvents = "auto";
      btn.classList.remove("qmi-blinking", "qmi-downloading");
      btn.style.setProperty("--progress", "0%");
    } else {
      btn.disabled = true;
      btn.style.pointerEvents = "none";

      if (status === -1) {
        btn.innerText = "QMI (Fetching)";
        btn.classList.add("qmi-blinking");
        btn.classList.remove("qmi-downloading");
        btn.style.setProperty("--progress", "0%");
      } else if (status === 999) {
        btn.innerText = "QMI (Extracting)";
        btn.classList.add("qmi-blinking");
        btn.classList.remove("qmi-downloading");
        btn.style.setProperty("--progress", "0%");
      } else if (status >= 0 && status <= 100) {
        btn.innerText = `QMI (${status}%)`;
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

  const url = prompt("Enter GameBanana mod URL:");
  if (!url || !url.trim()) return;

  quickModSourceURL = url.trim();
  showToast("Fetching mod info...", 0);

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
      showToast("No downloadable files found for this mod.", 1);
      return;
    }

    if (quickModTempData.files.length === 1) {
      await processQuickModSelection(quickModTempData.files[0]);
    } else {
      showQuickModSelector(quickModTempData.files);
    }
  } catch (err) {
    showToast("Failed to fetch mod info: " + err.toString(), 1);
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
  title.textContent = "Select File to Download";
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
      : "No description";
    item.appendChild(desc);

    const meta = document.createElement("div");
    meta.className = "quickmod-file-meta";
    meta.textContent =
      `ID: ${file.id} · ${(file.size / (1024 * 1024)).toFixed(2)} MB`;
    item.appendChild(meta);

    item.addEventListener("click", () => selectQuickModFile(file.id));
    list.appendChild(item);
  }

  box.appendChild(list);

  const cancel = document.createElement("button");
  cancel.className = "btn-sec";
  cancel.textContent = "Cancel";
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
    showToast("File not found in selection.", 1);
    return;
  }
  await processQuickModSelection(file);
}

async function processQuickModSelection(file) {
  showToast(
    "File is now being downloaded and extracted. Please wait for a bit...",
    0,
  );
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

  currentImg = data.preview_path || "";

  showTab("add");
  showToast("Mod ready! Review details and click ADD TO COLLECTION.", 0);
  showToast(
    "(The Preview Image path is supposed to be empty, don't worry about it)",
    0,
  );
}
