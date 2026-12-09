const XXMI_LANGUAGE_KEY = "xxmimm.language";

function getAvailableLanguages() {
  const locales = window.XXMI_LOCALES || {};
  return Object.keys(locales).sort((a, b) => {
    const nameA = locales[a].nativeName || locales[a].name || a;
    const nameB = locales[b].nativeName || locales[b].name || b;
    return nameA.localeCompare(nameB);
  });
}

function getCurrentLanguage() {
  const available = getAvailableLanguages();
  let lang = "";
  try {
    lang = localStorage.getItem(XXMI_LANGUAGE_KEY) || "";
  } catch (e) {}

  if (available.includes(lang)) return lang;
  return available.includes("en") ? "en" : available[0] || "en";
}

function setCurrentLanguage(lang) {
  const available = getAvailableLanguages();
  if (!available.includes(lang)) lang = getCurrentLanguage();
  try {
    localStorage.setItem(XXMI_LANGUAGE_KEY, lang);
  } catch (e) {}
  document.documentElement.setAttribute("lang", lang);
  return lang;
}

function translateString(lang, key) {
  const locales = window.XXMI_LOCALES || {};
  const primary = locales[lang] && locales[lang].strings;
  const fallback = locales.en && locales.en.strings;
  if (primary && Object.prototype.hasOwnProperty.call(primary, key)) {
    return primary[key];
  }
  if (fallback && Object.prototype.hasOwnProperty.call(fallback, key)) {
    return fallback[key];
  }
  return key;
}

function t(key, params) {
  let value = translateString(getCurrentLanguage(), key);
  if (params) {
    value = value.replace(/\{(\w+)\}/g, (match, name) => {
      return Object.prototype.hasOwnProperty.call(params, name)
        ? String(params[name])
        : match;
    });
  }
  return value;
}

function applyTranslations(root) {
  const scope = root || document;

  scope.querySelectorAll("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });

  scope.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    el.placeholder = t(el.dataset.i18nPlaceholder);
  });

  scope.querySelectorAll("[data-i18n-title]").forEach((el) => {
    el.title = t(el.dataset.i18nTitle);
  });
}
