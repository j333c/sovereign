/* Sovereign Product Website — Client-Side Interactivity
   Zero external requests, zero telemetry, zero cookies. */
(function () {
  "use strict";

  const STORAGE_LANG_KEY = "sovereign_site_lang";
  const REPO_URL = "https://github.com/j333c/sovereign";

  const GUIDE_URLS = {
    en: REPO_URL + "/blob/main/docs/guides/en/GUIDES.md",
    de: REPO_URL + "/blob/main/docs/guides/de/ANLEITUNGEN.md",
    es: REPO_URL + "/blob/main/docs/guides/es/GUIAS.md",
    fr: REPO_URL + "/blob/main/docs/guides/fr/GUIDES.md",
  };

  function getInitialLang() {
    try {
      const saved = localStorage.getItem(STORAGE_LANG_KEY);
      if (saved && window.SOVEREIGN_I18N && window.SOVEREIGN_I18N[saved]) {
        return saved;
      }
    } catch (_) {}
    const nav = (navigator.language || "en").slice(0, 2).toLowerCase();
    if (window.SOVEREIGN_I18N && window.SOVEREIGN_I18N[nav]) {
      return nav;
    }
    return "en";
  }

  let currentLang = getInitialLang();

  function t(key) {
    const dict = (window.SOVEREIGN_I18N && window.SOVEREIGN_I18N[currentLang]) || window.SOVEREIGN_I18N.en;
    return dict[key] !== undefined ? dict[key] : (window.SOVEREIGN_I18N.en[key] || key);
  }

  function applyLanguage(lang) {
    if (!window.SOVEREIGN_I18N || !window.SOVEREIGN_I18N[lang]) return;
    currentLang = lang;
    document.documentElement.lang = lang;
    try {
      localStorage.setItem(STORAGE_LANG_KEY, lang);
    } catch (_) {}

    document.querySelectorAll("[data-i18n]").forEach((el) => {
      const key = el.getAttribute("data-i18n");
      if (key) el.textContent = t(key);
    });

    document.querySelectorAll("[data-guide-link]").forEach((el) => {
      const hash = el.getAttribute("data-guide-link") || "";
      el.setAttribute("href", GUIDE_URLS[lang] + hash);
    });

    const select = document.getElementById("lang-select");
    if (select && select.value !== lang) {
      select.value = lang;
    }

    updateCloudSavings();
    updateHardwareCalculator();
  }

  // Mobile Menu Drawer
  function initMobileMenu() {
    const btn = document.getElementById("mobile-menu-btn");
    const drawer = document.getElementById("mobile-drawer");
    if (!btn || !drawer) return;

    btn.addEventListener("click", () => {
      const open = drawer.classList.toggle("is-open");
      btn.setAttribute("aria-expanded", String(open));
    });

    drawer.querySelectorAll("a").forEach((link) => {
      link.addEventListener("click", () => {
        drawer.classList.remove("is-open");
        btn.setAttribute("aria-expanded", "false");
      });
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && drawer.classList.contains("is-open")) {
        drawer.classList.remove("is-open");
        btn.setAttribute("aria-expanded", "false");
        btn.focus();
      }
    });
  }

  // Copy Install Command Button
  function initCopyCommand() {
    document.querySelectorAll("[data-copy-text]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const text = btn.getAttribute("data-copy-text") || "";
        const origKey = btn.getAttribute("data-i18n") || "copyCmd";
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(text).catch(() => {});
        }
        btn.textContent = t("copiedCmd");
        setTimeout(() => {
          btn.textContent = t(origKey);
        }, 1800);
      });
    });
  }

  // Cloud Savings Interactive Panel (index.html)
  function updateCloudSavings() {
    const container = document.getElementById("cloud-cut-panel");
    if (!container) return;

    let monthly = 0;
    container.querySelectorAll("input[data-monthly]").forEach((cb) => {
      if (cb.checked) {
        monthly += Number(cb.getAttribute("data-monthly")) || 0;
      }
    });

    const currency = currentLang === "en" ? "$" : "€";
    const unit = currentLang === "de" ? "/Mon." : currentLang === "es" ? "/mes" : currentLang === "fr" ? "/mois" : "/mo";
    const fmt = (val) => {
      const formatted = val.toLocaleString(currentLang === "en" ? "en-US" : currentLang, {
        maximumFractionDigits: 0,
      });
      return currentLang === "en" ? `${currency}${formatted}` : `${formatted} ${currency}`;
    };

    container.querySelectorAll("[data-price]").forEach((el) => {
      const p = Number(el.getAttribute("data-price")) || 0;
      el.textContent = fmt(p) + unit;
    });

    const yearEl = document.getElementById("savings-yearly");
    const monthEl = document.getElementById("savings-monthly");
    const fiveEl = document.getElementById("savings-five-year");
    if (yearEl) yearEl.textContent = fmt(monthly * 12);
    if (monthEl) monthEl.textContent = fmt(monthly);
    if (fiveEl) fiveEl.textContent = fmt(monthly * 60);
  }

  function initCloudSavings() {
    const container = document.getElementById("cloud-cut-panel");
    if (!container) return;
    container.querySelectorAll("input[data-monthly]").forEach((cb) => {
      cb.addEventListener("change", updateCloudSavings);
    });
    updateCloudSavings();
  }

  // WAI-ARIA Feature Showcase Tabs (showcase.html)
  function initTabs() {
    const tablist = document.querySelector("[role='tablist']");
    if (!tablist) return;
    const tabs = Array.from(tablist.querySelectorAll("[role='tab']"));
    const panels = tabs.map((tab) => document.getElementById(tab.getAttribute("aria-controls")));

    function activate(index, focusTab) {
      tabs.forEach((tab, i) => {
        const selected = i === index;
        tab.setAttribute("aria-selected", String(selected));
        tab.setAttribute("tabindex", selected ? "0" : "-1");
        if (panels[i]) {
          panels[i].hidden = !selected;
        }
      });
      if (focusTab) tabs[index].focus();
    }

    tabs.forEach((tab, idx) => {
      tab.addEventListener("click", () => activate(idx, false));
      tab.addEventListener("keydown", (e) => {
        let next = -1;
        if (e.key === "ArrowRight") next = (idx + 1) % tabs.length;
        else if (e.key === "ArrowLeft") next = (idx - 1 + tabs.length) % tabs.length;
        else if (e.key === "Home") next = 0;
        else if (e.key === "End") next = tabs.length - 1;
        if (next >= 0) {
          e.preventDefault();
          activate(next, true);
        }
      });
    });

    // Honor URL hash (#video, #audio, #dms, #ai, #disc)
    const hash = window.location.hash.replace("#", "");
    const matchIdx = tabs.findIndex((tab) => tab.id === "tab-" + hash);
    if (matchIdx >= 0) activate(matchIdx, false);
  }

  // Hardware Tier Calculator (hardware.html)
  function calculateTier(state) {
    if (state.ai) return "ai";
    if (state.video || state.disc) return "media";
    return "light";
  }

  function updateHardwareCalculator() {
    const form = document.getElementById("hw-calculator");
    if (!form) return;

    const state = {
      dms: Boolean(document.getElementById("calc-dms")?.checked),
      audio: Boolean(document.getElementById("calc-audio")?.checked),
      video: Boolean(document.getElementById("calc-video")?.checked),
      disc: Boolean(document.getElementById("calc-disc")?.checked),
      ai: Boolean(document.getElementById("calc-ai")?.checked),
    };

    const hasActive = Object.values(state).some(Boolean);
    const tier = calculateTier(state);

    // Highlight matching tier card & hardware box card
    ["light", "media", "ai"].forEach((key) => {
      document.querySelectorAll(`[data-tier-card='${key}']`).forEach((card) => {
        card.classList.toggle("is-recommended", key === tier);
      });
    });

    const titleEl = document.getElementById("calc-tier-title");
    const descEl = document.getElementById("calc-tier-desc");
    const cpuEl = document.getElementById("calc-cpu");
    const ramEl = document.getElementById("calc-ram");
    const storageEl = document.getElementById("calc-storage");
    const powerEl = document.getElementById("calc-power");
    const baselineBadge = document.getElementById("calc-baseline-badge");

    if (baselineBadge) baselineBadge.hidden = hasActive;

    const map = {
      light: {
        title: "tierLightTitle",
        desc: "tierLightDesc",
        cpu: "tierLightCpu",
        ram: "tierLightRam",
        storage: "tierLightStorage",
        power: "tierLightPower",
      },
      media: {
        title: "tierMediaTitle",
        desc: "tierMediaDesc",
        cpu: "tierMediaCpu",
        ram: "tierMediaRam",
        storage: "tierMediaStorage",
        power: "tierMediaPower",
      },
      ai: {
        title: "tierAITitle",
        desc: "tierAIDesc",
        cpu: "tierAICpu",
        ram: "tierAIRam",
        storage: "tierAIStorage",
        power: "tierAIPower",
      },
    };

    const m = map[tier];
    if (titleEl) titleEl.textContent = t(m.title);
    if (descEl) descEl.textContent = hasActive ? t(m.desc) : t("baselineDesc");
    if (cpuEl) cpuEl.textContent = t(m.cpu);
    if (ramEl) ramEl.textContent = t(m.ram);
    if (storageEl) storageEl.textContent = t(m.storage);
    if (powerEl) powerEl.textContent = t(m.power);
  }

  function initHardwareCalculator() {
    const form = document.getElementById("hw-calculator");
    if (!form) return;
    form.querySelectorAll("input[type='checkbox']").forEach((cb) => {
      cb.addEventListener("change", updateHardwareCalculator);
    });
    updateHardwareCalculator();
  }

  // Turnkey Priority Reservation Modal
  function initReservationModal() {
    const backdrop = document.getElementById("preorder-modal");
    if (!backdrop) return;

    const dialog = backdrop.querySelector(".modal-dialog");
    const modelChip = document.getElementById("modal-model-name");
    const closeBtns = backdrop.querySelectorAll("[data-close-modal]");
    const form = document.getElementById("preorder-form");
    const emailInput = document.getElementById("preorder-email");
    const successBox = document.getElementById("preorder-success");
    const tokenValue = document.getElementById("preorder-token");
    const copyTokenBtn = document.getElementById("copy-token-btn");

    const modelLabels = {
      mini: "Sovereign Mini (Phase 1 · Q2 2027)",
      home: "Sovereign Home (Phase 2 · Q4 2027)",
      studio: "Sovereign Pro Studio (Phase 3 · 2028)",
    };

    let lastTrigger = null;
    let currentModel = "mini";

    function openModal(model, trigger) {
      currentModel = model || "mini";
      lastTrigger = trigger || null;
      if (modelChip) modelChip.textContent = modelLabels[currentModel] || modelLabels.mini;
      if (form) form.hidden = false;
      if (successBox) successBox.hidden = true;
      backdrop.hidden = false;
      document.body.style.overflow = "hidden";
      if (emailInput) emailInput.focus();
    }

    function closeModal() {
      backdrop.hidden = true;
      document.body.style.overflow = "";
      if (lastTrigger && typeof lastTrigger.focus === "function") {
        lastTrigger.focus();
      }
    }

    document.querySelectorAll("[data-open-preorder]").forEach((btn) => {
      btn.addEventListener("click", () => {
        openModal(btn.getAttribute("data-open-preorder"), btn);
      });
    });

    closeBtns.forEach((btn) => btn.addEventListener("click", closeModal));

    backdrop.addEventListener("click", (e) => {
      if (e.target === backdrop) closeModal();
    });

    document.addEventListener("keydown", (e) => {
      if (backdrop.hidden) return;
      if (e.key === "Escape") {
        e.preventDefault();
        closeModal();
        return;
      }
      if (e.key === "Tab" && dialog) {
        const focusable = Array.from(
          dialog.querySelectorAll("button:not([hidden]):not([disabled]), input:not([hidden]):not([disabled]), [href]")
        ).filter((el) => el.offsetParent !== null);
        if (!focusable.length) return;
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    });

    if (form) {
      form.addEventListener("submit", (e) => {
        e.preventDefault();
        const email = (emailInput && emailInput.value || "").trim();
        if (!email || !email.includes("@")) return;
        const rand = Math.random().toString(36).substring(2, 8).padEnd(6, "0").toUpperCase();
        const token = "SOV-HW-" + rand;
        try {
          localStorage.setItem("sovereign_hardware_token", token);
          localStorage.setItem("sovereign_hardware_model", currentModel);
        } catch (_) {}
        if (tokenValue) tokenValue.textContent = token;
        form.hidden = true;
        if (successBox) successBox.hidden = false;
      });
    }

    if (copyTokenBtn && tokenValue) {
      copyTokenBtn.addEventListener("click", () => {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(tokenValue.textContent || "").catch(() => {});
        }
        copyTokenBtn.textContent = t("copied");
        setTimeout(() => {
          copyTokenBtn.textContent = t("copyToken");
        }, 1800);
      });
    }
  }

  // Subtle Scroll Reveal
  function initReveal() {
    const items = document.querySelectorAll(".reveal");
    if (!items.length) return;
    if (!("IntersectionObserver" in window)) {
      items.forEach((el) => el.classList.add("is-visible"));
      return;
    }
    const obs = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            entry.target.classList.add("is-visible");
            obs.unobserve(entry.target);
          }
        });
      },
      { threshold: 0.12 }
    );
    items.forEach((el) => obs.observe(el));
  }

  document.addEventListener("DOMContentLoaded", () => {
    const langSelect = document.getElementById("lang-select");
    if (langSelect) {
      langSelect.value = currentLang;
      langSelect.addEventListener("change", (e) => applyLanguage(e.target.value));
    }

    initMobileMenu();
    initCopyCommand();
    initCloudSavings();
    initTabs();
    initHardwareCalculator();
    initReservationModal();
    initReveal();
    applyLanguage(currentLang);
  });
})();
