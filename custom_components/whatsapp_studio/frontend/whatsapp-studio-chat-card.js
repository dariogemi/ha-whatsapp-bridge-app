/* WhatsApp Bridge Studio — Full-Screen WhatsApp Web Dashboard Card (v2.13.0) */
(() => {
  const CARD_VERSION = "2.13.0";

  const AVATAR_PALETTE = [
    "#00a884",
    "#0088cc",
    "#7c5dfa",
    "#e67e22",
    "#e84393",
    "#16a085",
    "#3498db",
    "#9b59b6",
  ];

  const QUICK_REACTIONS = ["👍", "❤️", "😂", "😮", "😢", "🙏"];
  const EMOJI_PICKER = [
    "👍", "❤️", "😂", "🔥", "🎉", "👏", "😮", "😢",
    "🙏", "✅", "⚠️", "🚨", "🏠", "📷", "🔔", "💡",
    "🔋", "🌡️", "🚗", "📍", "📊", "🤖", "😎", "👋",
  ];

  const WALLPAPER_SVG = encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="120" viewBox="0 0 120 120">
      <g fill="none" stroke="currentColor" stroke-opacity="0.06" stroke-width="1.2">
        <circle cx="24" cy="24" r="10"/>
        <path d="M84 14 l10 18 h-20 z"/>
        <rect x="74" y="74" width="18" height="18" rx="4"/>
        <path d="M18 86 c6-10 18-10 24 0"/>
        <circle cx="60" cy="54" r="5"/>
      </g>
    </svg>`
  );

  function escapeHtml(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function hashColor(seed) {
    const s = String(seed || "wa");
    let h = 0;
    for (let i = 0; i < s.length; i++) {
      h = (h * 31 + s.charCodeAt(i)) | 0;
    }
    return AVATAR_PALETTE[Math.abs(h) % AVATAR_PALETTE.length];
  }

  function initialsFor(name, fallback) {
    const raw = String(name || fallback || "?").trim();
    const parts = raw.replace(/@.*/, "").split(/\s+/).filter(Boolean);
    if (parts.length >= 2) {
      return (parts[0][0] + parts[1][0]).toUpperCase();
    }
    return raw.replace(/@.*/, "").slice(0, 2).toUpperCase() || "?";
  }

  function needsMp3Fallback() {
    try {
      const a = document.createElement("audio");
      return !a || a.canPlayType('audio/ogg; codecs="opus"') !== "probably";
    } catch (_) {
      return false;
    }
  }

  function dataUrlToObjectUrl(dataUrl) {
    if (!dataUrl || typeof dataUrl !== "string" || !dataUrl.startsWith("data:")) {
      return dataUrl || "";
    }
    try {
      const idx = dataUrl.indexOf(",");
      if (idx < 0) return dataUrl;
      const head = dataUrl.slice(5, idx);
      const b64 = dataUrl.slice(idx + 1);
      const mime = head.split(";")[0] || "application/octet-stream";
      const bin = atob(b64);
      const len = bin.length;
      const bytes = new Uint8Array(len);
      for (let i = 0; i < len; i++) {
        bytes[i] = bin.charCodeAt(i);
      }
      return URL.createObjectURL(new Blob([bytes], { type: mime }));
    } catch (_) {
      return dataUrl;
    }
  }

  function formatRecordTimer(ms) {
    const total = Math.max(0, Math.floor(ms / 1000));
    const m = Math.floor(total / 60);
    const s = total % 60;
    return `${m}:${String(s).padStart(2, "0")}`;
  }

  function formatShortTime(tsSec) {
    if (!tsSec) return "";
    const d = new Date(tsSec * 1000);
    return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  }

  function formatChatListTime(tsSec) {
    if (!tsSec) return "";
    const d = new Date(tsSec * 1000);
    const now = new Date();
    const sameDay =
      d.getFullYear() === now.getFullYear() &&
      d.getMonth() === now.getMonth() &&
      d.getDate() === now.getDate();
    if (sameDay) return formatShortTime(tsSec);
    const yest = new Date(now);
    yest.setDate(now.getDate() - 1);
    if (
      d.getFullYear() === yest.getFullYear() &&
      d.getMonth() === yest.getMonth() &&
      d.getDate() === yest.getDate()
    ) {
      return "Yesterday";
    }
    const opts =
      d.getFullYear() === now.getFullYear()
        ? { day: "2-digit", month: "2-digit" }
        : { day: "2-digit", month: "2-digit", year: "2-digit" };
    return d.toLocaleDateString([], opts);
  }

  function formatDateBadge(tsSec) {
    if (!tsSec) return "";
    const d = new Date(tsSec * 1000);
    const now = new Date();
    if (d.toDateString() === now.toDateString()) return "Today";
    const yest = new Date(now);
    yest.setDate(now.getDate() - 1);
    if (d.toDateString() === yest.toDateString()) return "Yesterday";
    return d.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short", year: "numeric" });
  }

  function displayChatTitle(chat) {
    if (chat?.name && String(chat.name).trim()) return String(chat.name).trim();
    const jid = String(chat?.chat_jid || "");
    return jid.split("@")[0] || "Chat";
  }

  async function copyTextSafe(text) {
    const val = String(text || "");
    if (!val) return false;
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(val);
        return true;
      }
    } catch (_) {}
    try {
      const ta = document.createElement("textarea");
      ta.value = val;
      ta.setAttribute("readonly", "");
      ta.style.cssText = "position:fixed;left:-9999px;top:0;opacity:0;";
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      const ok = document.execCommand("copy");
      document.body.removeChild(ta);
      return Boolean(ok);
    } catch (_) {
      return false;
    }
  }

  function buildHaYamlSnippet(chat) {
    const jid = String(chat?.chat_jid || "");
    const isGrp = Boolean(chat?.is_group || chat?.is_channel || jid.endsWith("@g.us") || jid.endsWith("@newsletter"));
    const targetKey = isGrp ? "group_id" : "recipient";
    return `action: whatsapp_studio.send_message\ndata:\n  ${targetKey}: "${jid}"\n  message: "Hello from Home Assistant!"`;
  }

  function isInLovelaceEditMode(el) {
    try {
      if (window.location.search.includes("edit=1")) return true;
      const rootHost = el.getRootNode?.()?.host;
      if (rootHost && /PREVIEW|EDIT/i.test(rootHost.tagName || "")) return true;
      const ha = document.querySelector("home-assistant");
      const main = ha?.shadowRoot?.querySelector("home-assistant-main");
      const resolver = main?.shadowRoot?.querySelector("partial-panel-resolver");
      const lovelace = resolver?.querySelector("ha-panel-lovelace");
      const huiRoot = lovelace?.shadowRoot?.querySelector("hui-root");
      if (huiRoot && (huiRoot.hasAttribute("edit-mode") || huiRoot._editMode || huiRoot.lovelace?.editMode)) {
        return true;
      }
    } catch (_) {}
    return false;
  }

  function measureHABounds() {
    let top = 56;
    let left = 0;
    try {
      const cssHeader = parseFloat(
        getComputedStyle(document.documentElement).getPropertyValue("--header-height")
      );
      if (Number.isFinite(cssHeader) && cssHeader >= 36 && cssHeader <= 120) {
        top = cssHeader;
      }

      const ha = document.querySelector("home-assistant");
      const main = ha?.shadowRoot?.querySelector("home-assistant-main");
      if (!main?.shadowRoot) return { top, left };

      // Measure docked left sidebar (ha-drawer -> aside / ha-sidebar)
      const drawer = main.shadowRoot.querySelector("ha-drawer");
      if (drawer) {
        const isNarrow = drawer.hasAttribute("narrow") || drawer.type === "modal";
        if (!isNarrow) {
          const sidebar =
            drawer.querySelector("ha-sidebar") ||
            drawer.shadowRoot?.querySelector("aside, .mdc-drawer");
          if (sidebar) {
            const sRect = sidebar.getBoundingClientRect();
            if (sRect.width > 10 && sRect.right > 10) {
              left = Math.round(sRect.right);
            }
          }
        }
      }

      // Measure active top header inside hui-root
      const resolver = main.shadowRoot.querySelector("partial-panel-resolver");
      const lovelace = resolver?.querySelector("ha-panel-lovelace");
      const huiRoot = lovelace?.shadowRoot?.querySelector("hui-root");
      const header = huiRoot?.shadowRoot?.querySelector(".header, app-header");
      if (header) {
        const hRect = header.getBoundingClientRect();
        if (hRect.height > 24 && hRect.bottom > 24 && hRect.bottom < 160) {
          top = Math.round(hRect.bottom);
        }
      }
    } catch (_) {}
    return { top, left };
  }

  class WhatsAppStudioChatCard extends HTMLElement {
    constructor() {
      super();
      this.attachShadow({ mode: "open" });
      this._config = {
        layout_mode: "fullscreen",
        theme: "whatsapp_dark",
        config_entry_id: "",
        default_chat: "",
        height: "660px",
      };
      this._hass = null;
      this._instances = [];
      this._selectedEntryId = "";
      this._chats = [];
      this._contacts = [];
      this._lists = [];
      this._archivedCount = 0;
      this._showArchived = false;
      this._showInfoModal = false;
      this._syncingChats = false;
      this._statusMsg = "";
      this._statusTimer = null;
      this._selectedChatJid = "";
      this._messages = [];
      this._search = "";
      this._filter = "all"; // all | unread | direct | groups | list:<id>
      this._replyTo = null; // { message_id, sender, body }
      this._pendingFile = null; // { filename, dataUrl, mime }
      this._mediaCache = new Map(); // message_id -> { data_url, mimetype, object_url }
      this._mediaLoading = new Set();
      this._transcribing = new Set();
      this._transcriptCache = new Map();
      this._blobUrls = [];
      this._avatarCache = new Map(); // chat_jid -> "pending" | "none" | url
      this._avatarQueue = [];
      this._avatarActive = 0;
      this._selectMode = false;
      this._selectedJids = new Set();
      this._visibleChatJids = [];
      this._bulkBusy = false;
      this._showEmoji = false;
      this._showNewChat = false;
      this._showPollModal = false;
      this._lightboxSrc = "";
      this._recording = false;
      this._recorder = null;
      this._recordChunks = [];
      this._recordStart = 0;
      this._recordTimer = null;
      this._mobilePane = "list"; // list | chat
      this._loadingChats = false;
      this._loadingMsgs = false;
      this._sending = false;
      this._errorMsg = "";
      this._unsubs = [];
      this._observers = [];
      this._boundResize = null;
      this._renderedOnce = false;
      this._bounds = { top: 56, left: 0 };
      this._isEditing = false;
    }

    static getConfigElement() {
      return document.createElement("whatsapp-studio-chat-card-editor");
    }

    static getStubConfig() {
      return {
        layout_mode: "fullscreen",
        theme: "whatsapp_dark",
        config_entry_id: "",
        default_chat: "",
      };
    }

    setConfig(config) {
      const cfg = config && typeof config === "object" ? config : {};
      this._config = {
        ...cfg,
        layout_mode: cfg.layout_mode || "fullscreen",
        theme: cfg.theme || "whatsapp_dark",
        config_entry_id: cfg.config_entry_id || "",
        default_chat: cfg.default_chat || "",
        height: cfg.height || "660px",
      };
      if (this._config.config_entry_id) {
        this._selectedEntryId = this._config.config_entry_id;
      }
      if (this._config.default_chat && !this._selectedChatJid) {
        this._selectedChatJid = this._config.default_chat;
        this._mobilePane = "chat";
      }
      if (this._renderedOnce) {
        this._syncViewportBounds();
        this._applyTheme();
      }
    }

    getGridOptions() {
      return {
        columns: "full",
        rows: 10,
        min_columns: 6,
        min_rows: 6,
      };
    }

    getCardSize() {
      return this._config.layout_mode === "fullscreen" ? 12 : 8;
    }

    set hass(hass) {
      const firstAttach = !this._hass;
      this._hass = hass;
      if (!this._renderedOnce) {
        this._renderSkeleton();
        this._renderedOnce = true;
      }
      this._applyTheme();
      this._syncViewportBounds();
      if (firstAttach && hass) {
        this._subscribeEvents();
        this._loadInstancesAndChats();
      }
    }

    connectedCallback() {
      if (!this._renderedOnce && this._hass) {
        this._renderSkeleton();
        this._renderedOnce = true;
      }
      this._attachLayoutObservers();
      this._syncViewportBounds();
      if (this._hass && this._unsubs.length === 0) {
        this._subscribeEvents();
        this._loadInstancesAndChats();
      }
    }

    disconnectedCallback() {
      this._cleanupObservers();
      this._unsubscribeEvents();
      if (this._recordTimer) {
        clearInterval(this._recordTimer);
        this._recordTimer = null;
      }
      if (Array.isArray(this._blobUrls)) {
        for (const u of this._blobUrls) {
          try {
            URL.revokeObjectURL(u);
          } catch (_) {}
        }
        this._blobUrls = [];
      }
    }

    _attachLayoutObservers() {
      this._cleanupObservers();
      this._boundResize = () => {
        this._syncViewportBounds();
        if (this._boundsTimer) clearTimeout(this._boundsTimer);
        this._boundsTimer = setTimeout(() => this._syncViewportBounds(), 180);
      };
      window.addEventListener("resize", this._boundResize);
      window.addEventListener("popstate", this._boundResize);
      window.addEventListener("location-changed", this._boundResize);

      try {
        const ha = document.querySelector("home-assistant");
        const main = ha?.shadowRoot?.querySelector("home-assistant-main");
        const drawer = main?.shadowRoot?.querySelector("ha-drawer");
        if (main && typeof ResizeObserver !== "undefined") {
          const ro = new ResizeObserver(this._boundResize);
          ro.observe(main);
          const sidebar =
            drawer?.querySelector("ha-sidebar") ||
            drawer?.shadowRoot?.querySelector("aside, .mdc-drawer");
          if (sidebar) ro.observe(sidebar);
          this._observers.push({ disconnect: () => ro.disconnect() });
        }
        if (drawer && typeof MutationObserver !== "undefined") {
          const mo = new MutationObserver(this._boundResize);
          mo.observe(drawer, {
            attributes: true,
            attributeFilter: ["expanded", "narrow", "open", "type"],
          });
          this._observers.push({ disconnect: () => mo.disconnect() });
        }
      } catch (_) {}
      setTimeout(() => this._syncViewportBounds(), 180);
    }

    _cleanupObservers() {
      if (this._boundsTimer) {
        clearTimeout(this._boundsTimer);
        this._boundsTimer = null;
      }
      if (this._boundResize) {
        window.removeEventListener("resize", this._boundResize);
        window.removeEventListener("popstate", this._boundResize);
        window.removeEventListener("location-changed", this._boundResize);
        this._boundResize = null;
      }
      for (const obs of this._observers) {
        try {
          obs.disconnect();
        } catch (_) {}
      }
      this._observers = [];
    }

    _syncViewportBounds() {
      const shell = this.shadowRoot?.querySelector(".wa-shell");
      if (!shell) return;
      const editing = isInLovelaceEditMode(this);
      this._isEditing = editing;
      const wantFullscreen = this._config.layout_mode === "fullscreen" && !editing;

      const editBanner = this.shadowRoot.querySelector(".edit-banner");
      if (editBanner) {
        editBanner.style.display =
          this._config.layout_mode === "fullscreen" && editing ? "flex" : "none";
      }

      if (wantFullscreen) {
        const bounds = measureHABounds();
        this._bounds = bounds;
        shell.classList.add("is-fullscreen");
        shell.style.top = `${bounds.top}px`;
        shell.style.left = `${bounds.left}px`;
        shell.style.height = "";
      } else {
        shell.classList.remove("is-fullscreen");
        shell.style.top = "";
        shell.style.left = "";
        shell.style.height = editing ? "70vh" : this._config.height || "660px";
      }
    }

    _resolveThemeMode() {
      if (this._config.theme === "whatsapp_light") return "light";
      if (this._config.theme === "auto") {
        return this._hass?.themes?.darkMode ? "dark" : "light";
      }
      return "dark";
    }

    _applyTheme() {
      const shell = this.shadowRoot?.querySelector(".wa-shell");
      if (!shell) return;
      shell.setAttribute("data-theme", this._resolveThemeMode());
    }

    async _subscribeEvents() {
      if (!this._hass?.connection?.subscribeEvents || this._unsubs.length > 0) return;
      const events = [
        "whatsapp_studio_message_received",
        "whatsapp_studio_message_sent",
        "whatsapp_studio_reaction_received",
        "whatsapp_studio_chats_synced",
      ];
      for (const evName of events) {
        try {
          const unsub = await this._hass.connection.subscribeEvents(
            (ev) => this._handleHAEvent(evName, ev?.data || {}),
            evName
          );
          this._unsubs.push(unsub);
        } catch (_) {}
      }
    }

    _unsubscribeEvents() {
      for (const unsub of this._unsubs) {
        try {
          unsub();
        } catch (_) {}
      }
      this._unsubs = [];
    }

    _handleHAEvent(evName, data) {
      if (this._selectedEntryId && data.config_entry_id && data.config_entry_id !== this._selectedEntryId) {
        return;
      }
      const chatJid = data.chat_jid || data.from || "";
      if (evName === "whatsapp_studio_chats_synced") {
        this._loadChats(true);
        return;
      }
      if (evName === "whatsapp_studio_reaction_received") {
        if (chatJid && chatJid === this._selectedChatJid) {
          this._loadMessages(this._selectedChatJid, true);
        }
        return;
      }

      if (chatJid && chatJid === this._selectedChatJid) {
        this._loadMessages(this._selectedChatJid, true);
        if (evName === "whatsapp_studio_message_received" && !data.from_me) {
          this._markRead(this._selectedChatJid);
        }
      }
      this._loadChats(true);
    }

    async _callWS(msg) {
      if (!this._hass) throw new Error("Home Assistant connection not ready");
      return await this._hass.callWS(msg);
    }

    async _loadInstancesAndChats() {
      this._loadingChats = true;
      this._errorMsg = "";
      this._renderHeaderControls();
      try {
        const res = await this._callWS({ type: "whatsapp_studio/instances" });
        this._instances = res?.instances || [];
        if (!this._selectedEntryId && this._instances.length > 0) {
          this._selectedEntryId = this._instances[0].entry_id;
        }
        await this._loadChats(false);
        if (this._selectedChatJid) {
          await this._loadMessages(this._selectedChatJid, false);
        }
      } catch (err) {
        this._errorMsg = err?.message || String(err);
      } finally {
        this._loadingChats = false;
        this._renderAllDynamic();
      }
    }

    async _loadChats(silent = false) {
      if (!this._selectedEntryId && this._instances.length === 0) return;
      if (!silent) {
        this._loadingChats = true;
        this._renderChatList();
      }
      try {
        const payload = { type: "whatsapp_studio/chats", limit: 500 };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        const res = await this._callWS(payload);
        this._chats = res?.chats || [];
        this._contacts = res?.contacts || [];
        this._lists = res?.lists || [];
        this._archivedCount = Number(res?.archived_count || 0);
        this._errorMsg = "";
      } catch (err) {
        this._errorMsg = err?.message || String(err);
      } finally {
        this._loadingChats = false;
        this._renderFilters();
        this._renderChatList();
        this._renderHeaderControls();
      }
    }

    _showToast(msg, ms = 3500) {
      this._statusMsg = msg || "";
      if (this._statusTimer) {
        clearTimeout(this._statusTimer);
        this._statusTimer = null;
      }
      this._renderHeaderControls();
      if (msg && ms > 0) {
        this._statusTimer = setTimeout(() => {
          this._statusMsg = "";
          this._statusTimer = null;
          this._renderHeaderControls();
        }, ms);
      }
    }

    async _refreshChats() {
      await this._loadInstancesAndChats();
      if (!this._errorMsg) {
        this._showToast(
          `Refreshed · ${this._chats.length} chats · ${this._lists.length} lists · ${this._archivedCount} archived`
        );
      }
    }

    async _syncChats() {
      if (this._syncingChats) return;
      this._syncingChats = true;
      this._renderHeaderControls();
      try {
        const payload = { type: "whatsapp_studio/sync_chats", full_sync: true };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        const syncRes = await this._callWS(payload);
        await this._loadChats(true);
        const cCnt = syncRes?.chats_count ?? this._chats.length;
        const lCnt = syncRes?.lists_count ?? this._lists.length;
        const aCnt = syncRes?.archived_count ?? this._archivedCount;
        this._showToast(`Synced ${cCnt} chats · ${lCnt} lists · ${aCnt} archived`);
      } catch (err) {
        this._errorMsg = err?.message || String(err);
      } finally {
        this._syncingChats = false;
        this._renderHeaderControls();
      }
    }

    async _toggleArchiveChat(chatJid, archived) {
      if (!chatJid) return;
      try {
        const payload = { type: "whatsapp_studio/archive_chat", chat_jid: chatJid, archived: Boolean(archived) };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        await this._callWS(payload);
        await this._loadChats(true);
        this._renderChatHeader();
      } catch (err) {
        this._errorMsg = err?.message || String(err);
        this._renderHeaderControls();
      }
    }

    async _toggleAiExcluded(chatJid, excluded) {
      if (!chatJid) return;
      try {
        const payload = {
          type: "whatsapp_studio/ai_exclude_chat",
          chat_jid: chatJid,
          excluded: Boolean(excluded),
        };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        await this._callWS(payload);
        const found = this._chats.find((c) => c.chat_jid === chatJid);
        if (found) found.ai_excluded = Boolean(excluded);
        this._showToast(excluded ? "Chat excluded from AI Inbox & Assist" : "Chat allowed in AI Inbox & Assist");
        this._renderChatList();
        this._renderChatHeader();
        if (this._showInfoModal) this._renderModal();
      } catch (err) {
        this._errorMsg = err?.message || String(err);
        this._renderHeaderControls();
      }
    }

    async _copyChatId(jid) {
      const ok = await copyTextSafe(jid);
      this._showToast(ok ? `Copied ID: ${jid}` : `ID: ${jid}`);
    }

    async _copyChatYaml(chat) {
      const yaml = buildHaYamlSnippet(chat);
      const ok = await copyTextSafe(yaml);
      this._showToast(ok ? "Copied Home Assistant YAML snippet" : "Copy failed — select manually");
    }

    async _togglePinChat(chatJid, pinned) {
      if (!chatJid) return;
      try {
        const payload = { type: "whatsapp_studio/pin_chat", chat_jid: chatJid, pinned: Boolean(pinned) };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        await this._callWS(payload);
        await this._loadChats(true);
        this._renderChatHeader();
      } catch (err) {
        this._errorMsg = err?.message || String(err);
        this._renderHeaderControls();
      }
    }

    async _runBulkAction(action) {
      if (this._bulkBusy || this._selectedJids.size === 0) return;
      const jids = Array.from(this._selectedJids);
      if (action === "delete") {
        const ok = window.confirm(`¿Eliminar ${jids.length} chat(s) seleccionado(s) de la vista local y WhatsApp?`);
        if (!ok) return;
      }
      this._bulkBusy = true;
      this._renderBulkBar();
      try {
        const payload = {
          type: "whatsapp_studio/bulk_chats",
          chat_jids: jids,
          action,
        };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        const res = await this._callWS(payload);
        if (action === "delete" && this._selectedJids.has(this._selectedChatJid)) {
          this._selectedChatJid = "";
          this._messages = [];
          this._renderChatHeader();
          this._renderMessages(true);
        }
        this._selectedJids.clear();
        this._selectMode = false;
        await this._loadChats(true);
        const cnt = res?.updated ?? jids.length;
        const labels = {
          archive: `Archived ${cnt} chat(s)`,
          unarchive: `Unarchived ${cnt} chat(s)`,
          mark_read: `Marked ${cnt} chat(s) read`,
          mark_unread: `Marked ${cnt} chat(s) unread`,
          delete: `Deleted ${cnt} chat(s)`,
        };
        this._showToast(labels[action] || `Updated ${cnt} chat(s)`);
      } catch (err) {
        this._errorMsg = err?.message || String(err);
        this._renderHeaderControls();
      } finally {
        this._bulkBusy = false;
        this._renderBulkBar();
      }
    }

    async _selectChat(chatJid) {
      if (this._selectMode) {
        if (this._selectedJids.has(chatJid)) {
          this._selectedJids.delete(chatJid);
        } else {
          this._selectedJids.add(chatJid);
        }
        this._renderBulkBar();
        this._renderChatList();
        return;
      }
      this._selectedChatJid = chatJid;
      this._mobilePane = "chat";
      this._replyTo = null;
      this._renderLayoutState();
      this._renderChatList();
      await this._loadMessages(chatJid, false);
      await this._markRead(chatJid);
    }

    async _markRead(chatJid) {
      if (!chatJid) return;
      const chat = this._chats.find((c) => c.chat_jid === chatJid);
      if (chat && chat.unread_count > 0) {
        chat.unread_count = 0;
        this._renderChatList();
      }
      try {
        const payload = { type: "whatsapp_studio/mark_read", chat_jid: chatJid };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        await this._callWS(payload);
      } catch (_) {}
    }

    async _loadMessages(chatJid, keepScrollIfUp = false) {
      if (!chatJid) return;
      if (!keepScrollIfUp) {
        this._loadingMsgs = true;
        this._renderMessages();
      }
      try {
        const payload = {
          type: "whatsapp_studio/messages",
          chat_jid: chatJid,
          limit: 80,
        };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        const res = await this._callWS(payload);
        this._messages = res?.messages || [];
      } catch (err) {
        this._errorMsg = err?.message || String(err);
      } finally {
        this._loadingMsgs = false;
        this._renderChatHeader();
        this._renderMessages(!keepScrollIfUp);
      }
    }

    async _transcribeAudio(messageId) {
      if (!messageId || this._transcribing.has(messageId)) return;
      this._transcribing.add(messageId);
      this._renderMessages(false);
      try {
        const payload = {
          type: "whatsapp_studio/transcribe_audio",
          message_id: messageId,
        };
        if (this._entryId) payload.entry_id = this._entryId;
        const res = await this._callWS(payload);
        const text = String(res?.text || "").trim();
        if (res?.ok && text) {
          this._transcriptCache.set(messageId, text);
          const msgObj = (this._messages || []).find((x) => x.message_id === messageId);
          if (msgObj) msgObj.transcript = text;
        } else {
          const fallback = res?.unintelligible
            ? "[audio sin voz reconocible]"
            : `⚠️ ${res?.error || "No se pudo transcribir"}`;
          this._transcriptCache.set(messageId, fallback);
        }
      } catch (err) {
        this._toast(`Error transcribiendo audio: ${err?.message || err}`, true);
      } finally {
        this._transcribing.delete(messageId);
        this._renderMessages(false);
      }
    }

    async _ensureMediaLoaded(messageId, isAudio = false) {
      if (!messageId || this._mediaCache.has(messageId) || this._mediaLoading.has(messageId)) {
        return;
      }
      this._mediaLoading.add(messageId);
      this._renderMessages(false);
      try {
        const payload = { type: "whatsapp_studio/media", message_id: messageId };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        if (isAudio) payload.format = "mp3";
        const res = await this._callWS(payload);
        if (res?.data_url) {
          const objUrl = dataUrlToObjectUrl(res.data_url);
          if (objUrl && objUrl.startsWith("blob:")) {
            this._blobUrls.push(objUrl);
          }
          this._mediaCache.set(messageId, { ...res, object_url: objUrl || res.data_url });
        } else {
          this._mediaCache.set(messageId, { unavailable: true });
        }
      } catch (_) {
        this._mediaCache.set(messageId, { unavailable: true });
      } finally {
        this._mediaLoading.delete(messageId);
        this._renderMessages(false);
      }
    }

    _requestAvatar(jid) {
      if (!jid || this._avatarCache.has(jid)) return;
      if (this._avatarQueue.includes(jid)) return;
      this._avatarCache.set(jid, "pending");
      this._avatarQueue.push(jid);
      this._pumpAvatarQueue();
    }

    _pumpAvatarQueue() {
      while (this._avatarActive < 4 && this._avatarQueue.length > 0) {
        const jid = this._avatarQueue.shift();
        this._avatarActive++;
        (async () => {
          try {
            const payload = { type: "whatsapp_studio/avatar", chat_jid: jid };
            if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
            const res = await this._callWS(payload);
            if (res?.data_url) {
              const objUrl = dataUrlToObjectUrl(res.data_url);
              if (objUrl && objUrl.startsWith("blob:")) this._blobUrls.push(objUrl);
              const finalUrl = objUrl || res.data_url;
              this._avatarCache.set(jid, finalUrl);
              this._applyAvatarDom(jid, finalUrl);
            } else {
              this._avatarCache.set(jid, "none");
            }
          } catch (_) {
            this._avatarCache.set(jid, "none");
          } finally {
            this._avatarActive--;
            this._pumpAvatarQueue();
          }
        })();
      }
    }

    _applyAvatarDom(jid, url) {
      if (!this.shadowRoot || !url || url === "none" || url === "pending") return;
      this.shadowRoot.querySelectorAll(".avatar[data-avatar-jid]").forEach((el) => {
        if (el.getAttribute("data-avatar-jid") === jid) {
          el.innerHTML = `<img class="avatar-img" src="${url}" alt="" />`;
        }
      });
    }

    async _sendMessage() {
      if (this._sending || !this._selectedChatJid) return;
      const input = this.shadowRoot.querySelector("#composerInput");
      const text = (input?.value || "").trim();
      if (!text && !this._pendingFile) return;

      this._sending = true;
      this._renderComposerExtras();
      try {
        const payload = {
          type: "whatsapp_studio/send",
          recipient: this._selectedChatJid,
          message: text,
        };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        if (this._replyTo?.message_id) payload.reply_to = this._replyTo.message_id;
        if (this._pendingFile) {
          payload.media_base64 = this._pendingFile.dataUrl;
          payload.filename = this._pendingFile.filename;
        }
        await this._callWS(payload);
        if (input) {
          input.value = "";
          input.style.height = "auto";
        }
        this._replyTo = null;
        this._pendingFile = null;
        this._showEmoji = false;
        await this._loadMessages(this._selectedChatJid, false);
        await this._loadChats(true);
      } catch (err) {
        this._errorMsg = err?.message || String(err);
        this._renderHeaderControls();
      } finally {
        this._sending = false;
        this._renderComposerExtras();
      }
    }

    async _sendReaction(messageId, emoji) {
      if (!this._selectedChatJid || !messageId) return;
      try {
        const payload = {
          type: "whatsapp_studio/react",
          recipient: this._selectedChatJid,
          message_id: messageId,
          emoji,
        };
        if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
        await this._callWS(payload);
        await this._loadMessages(this._selectedChatJid, true);
      } catch (_) {}
    }

    async _toggleRecording() {
      if (this._recording) {
        this._stopRecording("send");
        return;
      }
      if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
        this._errorMsg = "Microphone requires HTTPS (e.g. Nabu Casa or HTTPS URL) and a supported browser.";
        this._renderHeaderControls();
        return;
      }
      try {
        const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
        const mimePref = ["audio/ogg;codecs=opus", "audio/webm;codecs=opus", "audio/webm", "audio/mp4"].find((m) =>
          MediaRecorder.isTypeSupported(m)
        );
        const rec = mimePref ? new MediaRecorder(stream, { mimeType: mimePref }) : new MediaRecorder(stream);
        this._recordChunks = [];
        this._recorder = rec;
        this._recording = true;
        this._recordMode = "preview";
        this._recordStart = Date.now();
        rec.ondataavailable = (ev) => {
          if (ev.data && ev.data.size > 0) this._recordChunks.push(ev.data);
        };
        rec.onstop = async () => {
          stream.getTracks().forEach((t) => t.stop());
          const mode = this._recordMode;
          if (!mode || mode === "cancel" || this._recordChunks.length === 0) return;
          const actualMime = rec.mimeType || mimePref || "audio/webm";
          const blob = new Blob(this._recordChunks, { type: actualMime });
          const reader = new FileReader();
          reader.onload = async () => {
            const ext = actualMime.includes("ogg") ? "ogg" : (actualMime.includes("mp4") ? "m4a" : "webm");
            this._pendingFile = {
              filename: `voice_${Date.now()}.${ext}`,
              dataUrl: String(reader.result || ""),
              mime: actualMime,
              isVoice: true,
            };
            if (mode === "send") {
              await this._sendMessage();
            } else {
              this._renderComposerExtras();
            }
          };
          reader.readAsDataURL(blob);
        };
        rec.start();
        this._recordTimer = setInterval(() => this._renderComposerExtras(), 500);
        this._renderComposerExtras();
      } catch (err) {
        this._errorMsg = `Microphone error: ${err?.message || err}`;
        this._renderHeaderControls();
      }
    }

    _stopRecording(mode) {
      this._recordMode = mode === true ? "send" : (mode || "cancel");
      this._recording = false;
      if (this._recordTimer) {
        clearInterval(this._recordTimer);
        this._recordTimer = null;
      }
      try {
        if (this._recorder && this._recorder.state !== "inactive") {
          this._recorder.stop();
        }
      } catch (_) {}
      this._renderComposerExtras();
    }

    _renderSkeleton() {
      this.shadowRoot.innerHTML = `
        <style>
          :host { display: block; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; }
          * { box-sizing: border-box; }
          .wa-shell {
            --wa-bg: #111b21;
            --wa-panel: #202c33;
            --wa-hover: #2a3942;
            --wa-active: #2a3942;
            --wa-chat-bg: #0b141a;
            --wa-in: #202c33;
            --wa-out: #005c4b;
            --wa-border: #222e35;
            --wa-text: #e9edef;
            --wa-muted: #8696a0;
            --wa-accent: #00a884;
            --wa-accent-fg: #0b141a;
            --wa-input: #2a3942;
            --wa-badge: #00a884;
            --wa-quote: rgba(0, 0, 0, 0.22);
            --wa-shadow: 0 1px 2px rgba(0, 0, 0, 0.28);

            display: flex;
            flex-direction: column;
            width: 100%;
            height: 660px;
            background: var(--wa-bg);
            color: var(--wa-text);
            overflow: hidden;
            border-radius: 12px;
            border: 1px solid var(--wa-border);
          }
          .wa-shell[data-theme="light"] {
            --wa-bg: #ffffff;
            --wa-panel: #f0f2f5;
            --wa-hover: #f5f6f6;
            --wa-active: #ebebeb;
            --wa-chat-bg: #efeae2;
            --wa-in: #ffffff;
            --wa-out: #d9fdd3;
            --wa-border: #d1d7db;
            --wa-text: #111b21;
            --wa-muted: #667781;
            --wa-accent: #008069;
            --wa-accent-fg: #ffffff;
            --wa-input: #ffffff;
            --wa-badge: #25d366;
            --wa-quote: rgba(0, 0, 0, 0.06);
            --wa-shadow: 0 1px 1px rgba(11, 20, 26, 0.12);
          }
          .wa-shell.is-fullscreen {
            position: fixed;
            right: 0;
            bottom: 0;
            width: auto;
            height: auto !important;
            z-index: 3;
            border-radius: 0;
            border: none;
          }
          .edit-banner {
            display: none;
            align-items: center;
            justify-content: space-between;
            padding: 6px 12px;
            background: #005c4b;
            color: #e9edef;
            font-size: 12px;
            font-weight: 600;
          }
          .wa-main {
            flex: 1;
            min-height: 0;
            display: grid;
            grid-template-columns: 340px 1fr;
            position: relative;
          }
          .wa-sidebar {
            display: flex;
            flex-direction: column;
            min-height: 0;
            background: var(--wa-bg);
            border-right: 1px solid var(--wa-border);
          }
          .wa-hdr {
            height: 58px;
            padding: 8px 14px;
            background: var(--wa-panel);
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 8px;
            border-bottom: 1px solid var(--wa-border);
            flex-shrink: 0;
          }
          .hdr-left { display: flex; align-items: center; gap: 10px; min-width: 0; }
          .hdr-title { font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
          .hdr-sub { font-size: 11px; color: var(--wa-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
          .hdr-actions { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
          .icon-btn {
            border: none; background: transparent; color: var(--wa-muted);
            width: 34px; height: 34px; border-radius: 50%; cursor: pointer;
            display: inline-flex; align-items: center; justify-content: center; font-size: 16px;
          }
          .icon-btn:hover { background: var(--wa-hover); color: var(--wa-text); }
          .acct-select {
            background: var(--wa-input); color: var(--wa-text); border: 1px solid var(--wa-border);
            border-radius: 8px; padding: 4px 8px; font-size: 12px; max-width: 140px;
          }
          .status-dot { width: 9px; height: 9px; border-radius: 50%; background: #64748b; flex-shrink: 0; }
          .status-dot.on { background: #25d366; box-shadow: 0 0 6px #25d366; }

          .search-wrap { padding: 8px 12px; border-bottom: 1px solid var(--wa-border); flex-shrink: 0; }
          .search-box {
            width: 100%; padding: 8px 12px; border-radius: 8px; border: none; outline: none;
            background: var(--wa-panel); color: var(--wa-text); font-size: 13px;
          }
          .filter-bar {
            display: flex; align-items: center; gap: 4px; margin-top: 8px;
          }
          .filter-nav {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-muted);
            width: 24px; height: 24px; border-radius: 50%; cursor: pointer; flex-shrink: 0;
            display: inline-flex; align-items: center; justify-content: center; font-size: 14px; line-height: 1;
          }
          .filter-nav:hover { background: var(--wa-hover); color: var(--wa-text); }
          .filter-row {
            display: flex; flex-wrap: nowrap; gap: 6px; overflow-x: auto; flex: 1; min-width: 0;
            scroll-behavior: smooth; scrollbar-width: thin; padding-bottom: 2px;
          }
          .filter-row::-webkit-scrollbar { height: 4px; }
          .filter-row::-webkit-scrollbar-thumb { background: rgba(134, 150, 160, 0.35); border-radius: 999px; }
          .bulk-bar {
            display: flex; align-items: center; flex-wrap: wrap; gap: 6px;
            padding: 7px 10px; background: rgba(0, 168, 132, 0.14);
            border-bottom: 1px solid rgba(0, 168, 132, 0.28); font-size: 12px;
          }
          .bulk-btn {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-text);
            border-radius: 8px; padding: 4px 8px; font-size: 11px; font-weight: 600; cursor: pointer;
          }
          .bulk-btn:hover:not(:disabled) { background: var(--wa-hover); border-color: var(--wa-accent); }
          .bulk-btn.danger { color: #fca5a5; border-color: rgba(239, 68, 68, 0.45); }
          .bulk-btn:disabled { opacity: 0.45; cursor: default; }
          .chat-chk { width: 16px; height: 16px; accent-color: var(--wa-accent); flex-shrink: 0; cursor: pointer; }
          .chip {
            padding: 4px 10px; border-radius: 999px; border: none; cursor: pointer;
            background: var(--wa-panel); color: var(--wa-muted); font-size: 12px; font-weight: 500;
            white-space: nowrap; flex-shrink: 0;
          }
          .chip.active { background: rgba(0, 168, 132, 0.22); color: var(--wa-accent); }
          .archive-banner {
            display: flex; align-items: center; justify-content: space-between; gap: 10px;
            padding: 11px 16px; cursor: pointer; border-bottom: 1px solid var(--wa-border);
            background: rgba(0, 168, 132, 0.06); color: var(--wa-text); font-size: 14px; font-weight: 500;
          }
          .archive-banner:hover { background: var(--wa-hover); }
          .archive-count { color: var(--wa-accent); font-size: 12px; font-weight: 700; }
          .chat-flags { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; flex-shrink: 0; }

          .chat-list { flex: 1; overflow-y: auto; }
          .chat-row {
            display: flex; align-items: center; gap: 12px; padding: 11px 14px;
            cursor: pointer; border-bottom: 1px solid rgba(134, 150, 160, 0.08);
          }
          .chat-row:hover { background: var(--wa-hover); }
          .chat-row.active { background: var(--wa-active); }
          .avatar {
            width: 44px; height: 44px; border-radius: 50%; flex-shrink: 0;
            display: flex; align-items: center; justify-content: center;
            color: #fff; font-weight: 700; font-size: 15px; overflow: hidden; position: relative;
          }
          .avatar-img { width: 100%; height: 100%; object-fit: cover; border-radius: 50%; display: block; }
          .avatar.sm { width: 38px; height: 38px; font-size: 13px; }
          .chat-meta { flex: 1; min-width: 0; }
          .chat-top { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; }
          .chat-name { font-size: 15px; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
          .chat-time { font-size: 11px; color: var(--wa-muted); flex-shrink: 0; }
          .chat-time.unread { color: var(--wa-accent); font-weight: 600; }
          .chat-bot { display: flex; justify-content: space-between; align-items: center; gap: 6px; margin-top: 3px; }
          .chat-prev { font-size: 13px; color: var(--wa-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
          .unread-pill {
            min-width: 20px; height: 20px; padding: 0 6px; border-radius: 999px;
            background: var(--wa-badge); color: var(--wa-accent-fg);
            font-size: 11px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center;
          }

          .wa-pane {
            display: flex; flex-direction: column; min-height: 0; min-width: 0;
            background-color: var(--wa-chat-bg);
            background-image: url("data:image/svg+xml,${WALLPAPER_SVG}");
            position: relative;
          }
          .msg-scroll { flex: 1; overflow-y: auto; padding: 16px 6%; display: flex; flex-direction: column; gap: 4px; }
          .date-sep {
            align-self: center; margin: 10px 0 6px; padding: 5px 12px; border-radius: 8px;
            background: var(--wa-panel); color: var(--wa-muted); font-size: 12px; box-shadow: var(--wa-shadow);
          }
          .msg-row { display: flex; flex-direction: column; max-width: 72%; position: relative; margin-bottom: 4px; }
          .msg-row.in { align-self: flex-start; }
          .msg-row.out { align-self: flex-end; }
          .bubble {
            padding: 7px 10px 6px; border-radius: 8px; box-shadow: var(--wa-shadow);
            position: relative; word-wrap: break-word; font-size: 14px; line-height: 1.38;
          }
          .msg-row.in .bubble { background: var(--wa-in); border-top-left-radius: 0; }
          .msg-row.out .bubble { background: var(--wa-out); border-top-right-radius: 0; }
          .sender-tag { font-size: 12px; font-weight: 600; margin-bottom: 2px; }
          .quote-box {
            border-left: 3px solid var(--wa-accent); background: var(--wa-quote);
            padding: 4px 8px; border-radius: 5px; margin-bottom: 5px; font-size: 12px; color: var(--wa-muted);
          }
          .msg-body { white-space: pre-wrap; }
          .msg-foot {
            display: flex; align-items: center; justify-content: flex-end; gap: 4px;
            font-size: 11px; color: var(--wa-muted); margin-top: 3px;
          }
          .checks { color: #53bdeb; font-weight: 700; }
          .react-row { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 3px; }
          .react-pill {
            padding: 1px 6px; border-radius: 999px; background: var(--wa-panel);
            border: 1px solid var(--wa-border); font-size: 12px; box-shadow: var(--wa-shadow);
          }
          .hover-tools {
            display: none; position: absolute; top: -12px; right: 6px;
            background: var(--wa-panel); border: 1px solid var(--wa-border); border-radius: 999px;
            padding: 2px 6px; gap: 3px; box-shadow: var(--wa-shadow); z-index: 4;
          }
          .msg-row.in .hover-tools { right: auto; left: 6px; }
          .msg-row:hover .hover-tools { display: inline-flex; align-items: center; }
          .ht-btn {
            border: none; background: transparent; cursor: pointer; font-size: 13px;
            padding: 2px 4px; border-radius: 6px; color: var(--wa-text);
          }
          .ht-btn:hover { background: var(--wa-hover); }

          .media-img { max-width: 280px; max-height: 280px; border-radius: 6px; cursor: pointer; display: block; margin-bottom: 4px; }
          .media-audio { width: 230px; max-width: 100%; height: 36px; margin-bottom: 4px; }
          .audio-wrap { display: inline-flex; align-items: center; gap: 6px; max-width: 100%; margin-bottom: 4px; }
          .speed-btn {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-text);
            border-radius: 999px; padding: 2px 7px; font-size: 11px; font-weight: 700; cursor: pointer; flex-shrink: 0;
          }
          .speed-btn:hover { background: var(--wa-hover); border-color: var(--wa-accent); }
          .transcribe-btn {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-text);
            border-radius: 999px; padding: 2px 8px; font-size: 11px; font-weight: 600; cursor: pointer;
            display: inline-flex; align-items: center; gap: 4px; margin-top: 2px;
          }
          .transcribe-btn:hover { background: var(--wa-hover); border-color: var(--wa-accent); color: var(--wa-accent); }
          .transcribe-btn:disabled { opacity: 0.6; cursor: wait; }
          .transcript-box {
            margin-top: 4px; padding: 5px 8px; border-radius: 6px;
            background: var(--wa-quote); font-size: 12px; line-height: 1.35;
            color: var(--wa-text); white-space: pre-wrap; word-break: break-word;
          }
          .retry-media-btn {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-accent);
            border-radius: 6px; padding: 2px 8px; font-size: 11px; font-weight: 600; cursor: pointer; margin-left: 6px;
          }
          .rec-actions { display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }
          .rec-btn {
            border: 1px solid var(--wa-border); background: var(--wa-panel); color: var(--wa-text);
            border-radius: 8px; padding: 3px 9px; font-size: 12px; font-weight: 600; cursor: pointer;
          }
          .rec-btn.send { background: var(--wa-accent); color: var(--wa-accent-fg); border-color: var(--wa-accent); }
          .media-doc {
            display: inline-flex; align-items: center; gap: 8px; padding: 8px 10px;
            background: var(--wa-quote); border-radius: 6px; color: var(--wa-text); text-decoration: none; font-size: 13px; margin-bottom: 4px;
          }

          .composer-wrap { background: var(--wa-panel); border-top: 1px solid var(--wa-border); flex-shrink: 0; position: relative; }
          .reply-banner {
            display: flex; align-items: center; justify-content: space-between;
            padding: 7px 14px; background: var(--wa-bg); border-left: 4px solid var(--wa-accent); font-size: 12px;
          }
          .composer {
            display: flex; align-items: flex-end; gap: 8px; padding: 10px 14px;
          }
          .composer textarea {
            flex: 1; resize: none; border: none; outline: none; border-radius: 10px;
            padding: 10px 12px; background: var(--wa-input); color: var(--wa-text);
            font-family: inherit; font-size: 14px; max-height: 120px; line-height: 1.35;
          }
          .send-btn {
            width: 40px; height: 40px; border-radius: 50%; border: none; cursor: pointer;
            background: var(--wa-accent); color: var(--wa-accent-fg); font-size: 17px;
            display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0;
          }
          .send-btn.rec { background: #ef4444; color: #fff; animation: pulse 1.2s infinite; }
          @keyframes pulse { 0%,100% { transform: scale(1); } 50% { transform: scale(1.07); } }

          .emoji-pop {
            position: absolute; bottom: 64px; left: 14px; background: var(--wa-panel);
            border: 1px solid var(--wa-border); border-radius: 12px; padding: 8px;
            display: grid; grid-template-columns: repeat(8, 1fr); gap: 4px; box-shadow: 0 8px 24px rgba(0,0,0,.35); z-index: 10;
          }
          .emoji-pop button { border: none; background: transparent; font-size: 20px; cursor: pointer; padding: 4px; border-radius: 6px; }
          .emoji-pop button:hover { background: var(--wa-hover); }

          .empty-state {
            flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center;
            text-align: center; padding: 28px; color: var(--wa-muted); gap: 10px;
          }
          .error-strip { padding: 6px 12px; background: rgba(239, 68, 68, 0.16); color: #fca5a5; font-size: 12px; }
          .status-strip { padding: 6px 12px; background: rgba(0, 168, 132, 0.16); color: #6ee7b7; font-size: 12px; border-bottom: 1px solid rgba(0, 168, 132, 0.25); }
          .chat-sec-hdr {
            padding: 8px 14px 4px; font-size: 11px; font-weight: 700; letter-spacing: 0.04em;
            text-transform: uppercase; color: var(--wa-accent); background: rgba(0, 168, 132, 0.06);
            border-top: 1px solid var(--wa-border); border-bottom: 1px solid var(--wa-border);
          }
          .modal-bg {
            position: absolute; inset: 0; background: rgba(0,0,0,.6); z-index: 20;
            display: flex; align-items: center; justify-content: center; padding: 16px;
          }
          .modal-card {
            width: 100%; max-width: 400px; background: var(--wa-panel); border: 1px solid var(--wa-border);
            border-radius: 12px; padding: 16px; display: flex; flex-direction: column; gap: 10px;
          }
          .modal-card input, .modal-card textarea {
            width: 100%; padding: 9px 10px; border-radius: 8px; border: 1px solid var(--wa-border);
            background: var(--wa-input); color: var(--wa-text); font-size: 13px;
          }
          .btn-row { display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px; }
          .btn { padding: 7px 14px; border-radius: 8px; border: none; cursor: pointer; font-weight: 600; font-size: 13px; }
          .btn.primary { background: var(--wa-accent); color: var(--wa-accent-fg); }
          .btn.ghost { background: transparent; color: var(--wa-muted); border: 1px solid var(--wa-border); }

          .back-btn { display: none; }
          @media (max-width: 768px) {
            .wa-main { grid-template-columns: 1fr; }
            .wa-main.pane-list .wa-pane { display: none; }
            .wa-main.pane-chat .wa-sidebar { display: none; }
            .back-btn { display: inline-flex; }
            .msg-row { max-width: 88%; }
          }
        </style>

        <div class="wa-shell" data-theme="dark">
          <div class="edit-banner">
            <span>Dashboard Edit Mode — Full-screen fills below header &amp; right of sidebar when saved.</span>
          </div>
          <div class="wa-main pane-list">
            <aside class="wa-sidebar">
              <div class="wa-hdr" id="sidebarHdr"></div>
              <div id="errorStrip" class="error-strip" style="display:none"></div>
              <div id="statusStrip" class="status-strip" style="display:none"></div>
              <div id="bulkBar" class="bulk-bar" style="display:none"></div>
              <div class="search-wrap">
                <input id="searchInput" class="search-box" type="text" placeholder="Search or start new chat..." />
                <div class="filter-bar">
                  <button class="filter-nav" id="btnFilterLeft" type="button" title="Scroll left">‹</button>
                  <div class="filter-row" id="filterRow"></div>
                  <button class="filter-nav" id="btnFilterRight" type="button" title="Scroll right">›</button>
                </div>
              </div>
              <div class="chat-list" id="chatList"></div>
            </aside>
            <section class="wa-pane">
              <div class="wa-hdr" id="chatHdr"></div>
              <div class="msg-scroll" id="msgScroll"></div>
              <div class="composer-wrap" id="composerWrap">
                <div id="composerExtras"></div>
                <div id="emojiPop" class="emoji-pop" style="display:none"></div>
                <div class="composer" id="composerBar" style="display:none">
                  <button class="icon-btn" id="btnEmoji" title="Emoji">😊</button>
                  <button class="icon-btn" id="btnAttach" title="Attach file / photo">📎</button>
                  <input id="fileInput" type="file" style="display:none" />
                  <textarea id="composerInput" rows="1" placeholder="Type a message"></textarea>
                  <button class="send-btn" id="btnMic" title="Record voice note">🎤</button>
                  <button class="send-btn" id="btnSend" title="Send">➤</button>
                </div>
              </div>
            </section>
            <div id="modalHost"></div>
          </div>
        </div>
      `;

      const sr = this.shadowRoot;
      sr.querySelector("#searchInput").addEventListener("input", (e) => {
        this._search = e.target.value || "";
        this._renderChatList();
      });
      const filterRowEl = sr.querySelector("#filterRow");
      sr.querySelector("#btnFilterLeft")?.addEventListener("click", () => {
        if (filterRowEl) filterRowEl.scrollLeft -= 180;
      });
      sr.querySelector("#btnFilterRight")?.addEventListener("click", () => {
        if (filterRowEl) filterRowEl.scrollLeft += 180;
      });
      filterRowEl?.addEventListener(
        "wheel",
        (e) => {
          if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
            filterRowEl.scrollLeft += e.deltaY;
            e.preventDefault();
          }
        },
        { passive: false }
      );
      sr.querySelector("#btnEmoji").addEventListener("click", () => {
        this._showEmoji = !this._showEmoji;
        this._renderEmojiPop();
      });
      sr.querySelector("#btnAttach").addEventListener("click", () => {
        sr.querySelector("#fileInput").click();
      });
      sr.querySelector("#fileInput").addEventListener("change", (e) => {
        const f = e.target.files?.[0];
        if (!f) return;
        if (f.size > 15 * 1024 * 1024) {
          this._errorMsg = "Max attachment size is 15 MB.";
          this._renderHeaderControls();
          return;
        }
        const reader = new FileReader();
        reader.onload = () => {
          this._pendingFile = { filename: f.name, dataUrl: String(reader.result || ""), mime: f.type };
          this._renderComposerExtras();
        };
        reader.readAsDataURL(f);
        e.target.value = "";
      });
      const ta = sr.querySelector("#composerInput");
      ta.addEventListener("input", () => {
        ta.style.height = "auto";
        ta.style.height = Math.min(ta.scrollHeight, 120) + "px";
      });
      ta.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          this._sendMessage();
        }
      });
      sr.querySelector("#btnSend").addEventListener("click", () => this._sendMessage());
      sr.querySelector("#btnMic").addEventListener("click", () => this._toggleRecording());

      this._renderEmojiPop();
    }

    _renderAllDynamic() {
      this._renderLayoutState();
      this._renderHeaderControls();
      this._renderFilters();
      this._renderChatList();
      this._renderChatHeader();
      this._renderMessages(true);
      this._renderComposerExtras();
      this._renderModal();
    }

    _renderLayoutState() {
      const main = this.shadowRoot?.querySelector(".wa-main");
      if (!main) return;
      main.classList.toggle("pane-chat", this._mobilePane === "chat");
      main.classList.toggle("pane-list", this._mobilePane !== "chat");
    }

    _renderHeaderControls() {
      const hdr = this.shadowRoot?.querySelector("#sidebarHdr");
      const errEl = this.shadowRoot?.querySelector("#errorStrip");
      if (errEl) {
        if (this._errorMsg) {
          errEl.textContent = this._errorMsg;
          errEl.style.display = "block";
        } else {
          errEl.style.display = "none";
        }
      }
      const statusEl = this.shadowRoot?.querySelector("#statusStrip");
      if (statusEl) {
        if (this._statusMsg) {
          statusEl.textContent = this._statusMsg;
          statusEl.style.display = "block";
        } else {
          statusEl.style.display = "none";
        }
      }
      if (!hdr) return;
      const cur = this._instances.find((i) => i.entry_id === this._selectedEntryId) || this._instances[0];
      const online = Boolean(cur?.connected);
      const acctOptions = this._instances
        .map(
          (i) =>
            `<option value="${escapeHtml(i.entry_id)}" ${i.entry_id === this._selectedEntryId ? "selected" : ""}>${escapeHtml(i.title)} (${escapeHtml(i.account_id)})</option>`
        )
        .join("");

      hdr.innerHTML = `
        <div class="hdr-left">
          <span class="status-dot ${online ? "on" : ""}" title="${online ? "Connected" : "Disconnected"}"></span>
          ${
            this._instances.length > 1
              ? `<select id="acctSel" class="acct-select">${acctOptions}</select>`
              : `<div><div class="hdr-title">${escapeHtml(cur?.title || "WhatsApp Studio")}</div><div class="hdr-sub">${online ? escapeHtml((cur?.jid || "").split(":")[0] || "Online") : escapeHtml(cur?.state || "Connecting...")}</div></div>`
          }
        </div>
        <div class="hdr-actions">
          <button class="icon-btn" id="btnSelectChats" title="Select multiple chats" style="${this._selectMode ? "color:var(--wa-accent);background:var(--wa-hover);" : ""}">☑️</button>
          <button class="icon-btn" id="btnNewChat" title="New chat by phone">➕</button>
          <button class="icon-btn" id="btnSyncChats" title="Sync WhatsApp chats, lists &amp; contacts" ${this._syncingChats ? "disabled" : ""}>${this._syncingChats ? "⏳" : "🔄"}</button>
          <button class="icon-btn" id="btnRefreshChats" title="Refresh">↻</button>
          <button class="icon-btn" id="btnTheme" title="Toggle Dark/Light">${this._resolveThemeMode() === "dark" ? "☀️" : "🌙"}</button>
          <button class="icon-btn" id="btnFullscreen" title="Toggle Full-Screen">⛶</button>
        </div>
      `;
      this._renderBulkBar();
      hdr.querySelector("#acctSel")?.addEventListener("change", (e) => {
        this._selectedEntryId = e.target.value;
        this._selectedChatJid = "";
        this._showArchived = false;
        this._selectMode = false;
        this._selectedJids.clear();
        this._messages = [];
        this._avatarCache.clear();
        this._avatarQueue = [];
        this._loadChats(false);
        this._renderChatHeader();
        this._renderMessages(true);
      });
      hdr.querySelector("#btnSelectChats")?.addEventListener("click", () => {
        this._selectMode = !this._selectMode;
        if (!this._selectMode) this._selectedJids.clear();
        this._renderHeaderControls();
        this._renderChatList();
      });
      hdr.querySelector("#btnNewChat").addEventListener("click", () => {
        this._showNewChat = true;
        this._renderModal();
      });
      hdr.querySelector("#btnSyncChats").addEventListener("click", () => this._syncChats());
      hdr.querySelector("#btnRefreshChats").addEventListener("click", () => this._refreshChats());
      hdr.querySelector("#btnTheme").addEventListener("click", () => {
        this._config.theme = this._resolveThemeMode() === "dark" ? "whatsapp_light" : "whatsapp_dark";
        this._applyTheme();
        this._renderHeaderControls();
      });
      hdr.querySelector("#btnFullscreen").addEventListener("click", () => {
        this._config.layout_mode = this._config.layout_mode === "fullscreen" ? "embedded" : "fullscreen";
        this._syncViewportBounds();
      });
    }

    _renderFilters() {
      const row = this.shadowRoot?.querySelector("#filterRow");
      if (!row) return;
      const defs = [
        ["all", "All"],
        ["unread", "Unread"],
        ["direct", "Chats"],
        ["groups", "Groups"],
      ];
      for (const l of this._lists || []) {
        const rawName = String(l.name || "").trim();
        const name = rawName || (l.list_type === "FAVORITES" ? "Favoritos" : "");
        if (!name) continue;
        const icon = l.list_type === "FAVORITES" ? "⭐ " : "";
        const countStr = Number(l.count || 0) > 0 ? ` (${l.count})` : "";
        const label = `${icon}${name}${countStr}`;
        defs.push([`list:${l.list_id}`, label]);
      }
      if (!defs.some(([k]) => k === this._filter)) {
        this._filter = "all";
      }
      row.innerHTML = defs
        .map(
          ([k, lbl]) =>
            `<button class="chip ${this._filter === k ? "active" : ""}" data-filter="${escapeHtml(k)}">${escapeHtml(lbl)}</button>`
        )
        .join("");
      row.querySelectorAll(".chip").forEach((b) =>
        b.addEventListener("click", () => {
          this._filter = b.getAttribute("data-filter") || "all";
          this._showArchived = false;
          this._renderFilters();
          this._renderChatList();
        })
      );
    }

    _renderBulkBar() {
      const bar = this.shadowRoot?.querySelector("#bulkBar");
      if (!bar) return;
      if (!this._selectMode) {
        bar.style.display = "none";
        bar.innerHTML = "";
        return;
      }
      bar.style.display = "flex";
      const count = this._selectedJids.size;
      const vis = this._visibleChatJids || [];
      const allSelected = vis.length > 0 && vis.every((j) => this._selectedJids.has(j));
      const dis = this._bulkBusy || count === 0 ? "disabled" : "";
      const archBtn = this._showArchived
        ? `<button class="bulk-btn" id="btnBulkUnarchive" type="button" ${dis}>📤 Unarchive</button>`
        : `<button class="bulk-btn" id="btnBulkArchive" type="button" ${dis}>📥 Archive</button>`;
      bar.innerHTML = `
        <button class="bulk-btn" id="btnBulkToggleAll" type="button" ${this._bulkBusy ? "disabled" : ""}>${allSelected ? "☐ None" : "☑ All"}</button>
        <span style="font-weight:700;color:var(--wa-accent);margin-right:auto;">${count} sel.</span>
        ${archBtn}
        <button class="bulk-btn" id="btnBulkRead" type="button" ${dis}>✅ Read</button>
        <button class="bulk-btn" id="btnBulkUnread" type="button" ${dis}>🔵 Unread</button>
        <button class="bulk-btn danger" id="btnBulkDelete" type="button" ${dis}>🗑️ Delete</button>
        <button class="bulk-btn" id="btnBulkClose" type="button">✕</button>
      `;
      bar.querySelector("#btnBulkToggleAll")?.addEventListener("click", () => {
        if (allSelected) {
          vis.forEach((j) => this._selectedJids.delete(j));
        } else {
          vis.forEach((j) => this._selectedJids.add(j));
        }
        this._renderBulkBar();
        this._renderChatList();
      });
      bar.querySelector("#btnBulkArchive")?.addEventListener("click", () => this._runBulkAction("archive"));
      bar.querySelector("#btnBulkUnarchive")?.addEventListener("click", () => this._runBulkAction("unarchive"));
      bar.querySelector("#btnBulkRead")?.addEventListener("click", () => this._runBulkAction("mark_read"));
      bar.querySelector("#btnBulkUnread")?.addEventListener("click", () => this._runBulkAction("mark_unread"));
      bar.querySelector("#btnBulkDelete")?.addEventListener("click", () => this._runBulkAction("delete"));
      bar.querySelector("#btnBulkClose")?.addEventListener("click", () => {
        this._selectMode = false;
        this._selectedJids.clear();
        this._renderHeaderControls();
        this._renderChatList();
      });
    }

    _renderChatList() {
      const el = this.shadowRoot?.querySelector("#chatList");
      if (!el) return;
      if (this._loadingChats && this._chats.length === 0) {
        el.innerHTML = `<div class="empty-state">Loading chats...</div>`;
        return;
      }
      const q = this._search.trim().toLowerCase();
      const archivedTotal = this._chats.filter((c) => Boolean(c.archived)).length || this._archivedCount;
      const items = this._chats.filter((c) => {
        if (this._showArchived) {
          if (!c.archived) return false;
        } else {
          if (c.archived && !q && !this._filter.startsWith("list:")) return false;
          if (this._filter === "unread" && !(c.unread_count > 0 || c.marked_unread)) return false;
          if (this._filter === "direct" && (c.is_group || c.is_channel)) return false;
          if (this._filter === "groups" && !c.is_group && !c.is_channel) return false;
          if (this._filter.startsWith("list:")) {
            const lid = this._filter.slice(5);
            if (!Array.isArray(c.list_ids) || !c.list_ids.includes(lid)) return false;
          }
        }
        if (!q) return true;
        return (
          displayChatTitle(c).toLowerCase().includes(q) ||
          String(c.chat_jid || "").toLowerCase().includes(q) ||
          String(c.last_message || "").toLowerCase().includes(q)
        );
      });
      items.sort((a, b) => {
        if (!this._showArchived) {
          const pinDiff = (b.pinned ? 1 : 0) - (a.pinned ? 1 : 0);
          if (pinDiff !== 0) return pinDiff;
        }
        const tsDiff = Number(b.last_ts || 0) - Number(a.last_ts || 0);
        if (tsDiff !== 0) return tsDiff;
        return displayChatTitle(a).localeCompare(displayChatTitle(b));
      });

      const bannerHtml = this._showArchived
        ? `<div class="archive-banner" id="btnToggleArchiveView"><span>← Back to Chats (Archived)</span><span class="archive-count">${archivedTotal}</span></div>`
        : (!q && archivedTotal > 0
            ? `<div class="archive-banner" id="btnToggleArchiveView"><span>📥 Archived</span><span class="archive-count">${archivedTotal}</span></div>`
            : "");

      let contactMatches = [];
      if (q && !this._showArchived && Array.isArray(this._contacts)) {
        const seenJids = new Set(items.map((c) => c.chat_jid));
        contactMatches = this._contacts
          .filter((c) => {
            if (!c || !c.chat_jid || seenJids.has(c.chat_jid)) return false;
            return (
              displayChatTitle(c).toLowerCase().includes(q) ||
              String(c.chat_jid || "").toLowerCase().includes(q) ||
              String(c.last_message || "").toLowerCase().includes(q)
            );
          })
          .slice(0, 40);
      }

      if (items.length === 0 && contactMatches.length === 0) {
        el.innerHTML = `${bannerHtml}<div class="empty-state">${this._showArchived ? "No archived chats." : "No matching chats.<br/>Click <b>🔄</b> to sync WhatsApp contacts &amp; lists, or <b>➕</b> to message a number."}</div>`;
        el.querySelector("#btnToggleArchiveView")?.addEventListener("click", () => {
          this._showArchived = !this._showArchived;
          this._renderChatList();
        });
        return;
      }

      this._visibleChatJids = items.map((c) => c.chat_jid).filter(Boolean);
      if (this._selectMode) this._renderBulkBar();

      const nowSec = Math.floor(Date.now() / 1000);
      const renderRow = (c, allowSelect = true) => {
        const title = displayChatTitle(c);
        const bg = hashColor(c.chat_jid);
        const active = c.chat_jid === this._selectedChatJid ? "active" : "";
        const unread = c.unread_count > 0 || Boolean(c.marked_unread);
        const ticks = c.last_from_me ? `<span class="checks">✓✓ </span>` : "";
        const isMuted = Number(c.mute_end_time || 0) < 0 || Number(c.mute_end_time || 0) > nowSec;
        const flags = `${c.archived && !this._showArchived ? "📥" : ""}${c.pinned ? "📌" : ""}${isMuted ? "🔇" : ""}${c.ai_excluded ? "🚫🤖" : ""}`;
        const fallbackPreview = c.is_channel ? "WhatsApp channel" : (c.is_group ? "Group chat" : "Contact · tap to message");
        const avCached = this._avatarCache.get(c.chat_jid);
        const avInner =
          avCached && avCached !== "pending" && avCached !== "none"
            ? `<img class="avatar-img" src="${avCached}" alt="" />`
            : escapeHtml(initialsFor(title, c.chat_jid));
        const chkHtml =
          this._selectMode && allowSelect
            ? `<input type="checkbox" class="chat-chk" ${this._selectedJids.has(c.chat_jid) ? "checked" : ""} aria-label="Select chat" />`
            : "";
        return `
          <div class="chat-row ${active}" data-jid="${escapeHtml(c.chat_jid)}">
            ${chkHtml}
            <div class="avatar" data-avatar-jid="${escapeHtml(c.chat_jid)}" style="background:${bg}">${avInner}</div>
            <div class="chat-meta">
              <div class="chat-top">
                <div class="chat-name">${escapeHtml(title)}</div>
                <div class="chat-time ${unread ? "unread" : ""}">${escapeHtml(formatChatListTime(c.last_ts))}</div>
              </div>
              <div class="chat-bot">
                <div class="chat-prev">${ticks}${escapeHtml(c.last_message || fallbackPreview)}</div>
                <div class="chat-flags">
                  ${flags ? `<span>${flags}</span>` : ""}
                  ${c.unread_count > 0 ? `<span class="unread-pill">${c.unread_count}</span>` : (c.marked_unread ? `<span class="unread-pill">•</span>` : "")}
                </div>
              </div>
            </div>
          </div>
        `;
      };
      const rowsHtml = items.map((c) => renderRow(c, true)).join("");
      const contactsHtml = contactMatches.length > 0
        ? `<div class="chat-sec-hdr">Contacts &amp; Groups</div>` + contactMatches.map((c) => renderRow(c, false)).join("")
        : "";

      el.innerHTML = bannerHtml + rowsHtml + contactsHtml;
      el.querySelector("#btnToggleArchiveView")?.addEventListener("click", () => {
        this._showArchived = !this._showArchived;
        this._renderChatList();
      });

      el.querySelectorAll(".chat-row").forEach((row) =>
        row.addEventListener("click", () => this._selectChat(row.getAttribute("data-jid")))
      );
      for (const c of items.slice(0, 40)) {
        this._requestAvatar(c.chat_jid);
      }
      for (const c of contactMatches.slice(0, 20)) {
        this._requestAvatar(c.chat_jid);
      }
    }

    _renderChatHeader() {
      const hdr = this.shadowRoot?.querySelector("#chatHdr");
      const bar = this.shadowRoot?.querySelector("#composerBar");
      if (!hdr || !bar) return;
      if (!this._selectedChatJid) {
        hdr.innerHTML = `<div class="hdr-left"><div class="hdr-title">WhatsApp Bridge Studio</div></div>`;
        bar.style.display = "none";
        return;
      }
      bar.style.display = "flex";
      const chat =
        this._chats.find((c) => c.chat_jid === this._selectedChatJid) ||
        this._contacts.find((c) => c.chat_jid === this._selectedChatJid) || {
          chat_jid: this._selectedChatJid,
        };
      const title = displayChatTitle(chat);
      const bg = hashColor(this._selectedChatJid);
      const avCached = this._avatarCache.get(this._selectedChatJid);
      const avInner =
        avCached && avCached !== "pending" && avCached !== "none"
          ? `<img class="avatar-img" src="${avCached}" alt="" />`
          : escapeHtml(initialsFor(title, this._selectedChatJid));
      this._requestAvatar(this._selectedChatJid);

      hdr.innerHTML = `
        <div class="hdr-left">
          <button class="icon-btn back-btn" id="btnBack" title="Back">←</button>
          <div class="avatar sm" data-avatar-jid="${escapeHtml(this._selectedChatJid)}" style="background:${bg}">${avInner}</div>
          <div style="min-width:0">
            <div class="hdr-title">${escapeHtml(title)}</div>
            <div class="hdr-sub" id="hdrCopyJid" title="Click to copy Chat ID" style="cursor:pointer;">${escapeHtml(this._selectedChatJid)}</div>
          </div>
        </div>
        <div class="hdr-actions">
          <button class="icon-btn" id="btnCopyJid" title="Copy Chat ID">📋</button>
          <button class="icon-btn" id="btnChatInfo" title="Chat Info &amp; YAML Snippet">ℹ️</button>
          <button class="icon-btn" id="btnAiExclude" title="${chat.ai_excluded ? "Allow in AI Inbox & Assist" : "Exclude from AI Inbox & Assist"}" style="${chat.ai_excluded ? "color:#fca5a5;" : ""}">${chat.ai_excluded ? "🚫🤖" : "🤖"}</button>
          <button class="icon-btn" id="btnPinChat" title="${chat.pinned ? "Unpin chat" : "Pin chat"}">${chat.pinned ? "📍" : "📌"}</button>
          <button class="icon-btn" id="btnArchiveChat" title="${chat.archived ? "Unarchive chat" : "Archive chat"}">${chat.archived ? "📤" : "📥"}</button>
          <button class="icon-btn" id="btnSendPoll" title="Send Poll">📊</button>
          <button class="icon-btn" id="btnRefreshMsgs" title="Refresh messages">↻</button>
        </div>
      `;
      hdr.querySelector("#btnBack")?.addEventListener("click", () => {
        this._mobilePane = "list";
        this._renderLayoutState();
      });
      hdr.querySelector("#hdrCopyJid")?.addEventListener("click", () => this._copyChatId(this._selectedChatJid));
      hdr.querySelector("#btnCopyJid")?.addEventListener("click", () => this._copyChatId(this._selectedChatJid));
      hdr.querySelector("#btnChatInfo")?.addEventListener("click", () => {
        this._showInfoModal = true;
        this._renderModal();
      });
      hdr.querySelector("#btnAiExclude")?.addEventListener("click", () =>
        this._toggleAiExcluded(this._selectedChatJid, !chat.ai_excluded)
      );
      hdr.querySelector("#btnPinChat").addEventListener("click", () =>
        this._togglePinChat(this._selectedChatJid, !chat.pinned)
      );
      hdr.querySelector("#btnArchiveChat").addEventListener("click", () =>
        this._toggleArchiveChat(this._selectedChatJid, !chat.archived)
      );
      hdr.querySelector("#btnSendPoll").addEventListener("click", () => {
        this._showPollModal = true;
        this._renderModal();
      });
      hdr.querySelector("#btnRefreshMsgs").addEventListener("click", () =>
        this._loadMessages(this._selectedChatJid, false)
      );
    }

    _renderMessages(scrollBottom = true) {
      const box = this.shadowRoot?.querySelector("#msgScroll");
      if (!box) return;
      if (!this._selectedChatJid) {
        box.innerHTML = `
          <div class="empty-state">
            <div style="font-size:38px">💬</div>
            <div style="font-size:20px;color:var(--wa-text);font-weight:500">WhatsApp Web for Home Assistant</div>
            <div style="max-width:420px;font-size:13px">Select a chat on the left or click ➕ to start a conversation. Incoming messages, photos, voice notes, and reactions update live over Home Assistant WebSocket.</div>
          </div>
        `;
        return;
      }
      if (this._loadingMsgs && this._messages.length === 0) {
        box.innerHTML = `<div class="empty-state">Loading messages...</div>`;
        return;
      }
      if (this._messages.length === 0) {
        box.innerHTML = `<div class="empty-state">No stored messages for this chat yet.<br/>Send a message below to start!</div>`;
        return;
      }

      const byId = new Map(this._messages.map((m) => [m.message_id, m]));
      let lastDate = "";
      const html = [];

      for (const m of this._messages) {
        const dBadge = formatDateBadge(m.timestamp);
        if (dBadge && dBadge !== lastDate) {
          lastDate = dBadge;
          html.push(`<div class="date-sep">${escapeHtml(dBadge)}</div>`);
        }

        const side = m.from_me ? "out" : "in";
        const senderLabel =
          !m.from_me && m.sender_name
            ? `<div class="sender-tag" style="color:${hashColor(m.sender || m.sender_name)}">${escapeHtml(m.sender_name)}</div>`
            : "";

        let quoteHtml = "";
        if (m.reply_to_id) {
          const ref = byId.get(m.reply_to_id);
          quoteHtml = `<div class="quote-box">${escapeHtml(ref ? ref.body || `[${ref.msg_type}]` : `Reply to ${m.reply_to_id}`)}</div>`;
        }

        let mediaHtml = "";
        if (m.has_media) {
          const mimeHint = (m.media_mimetype || "").toLowerCase();
          const isAudio = m.msg_type === "audio" || m.msg_type === "ptt" || mimeHint.startsWith("audio/");
          if (m.media_available === false) {
            const label = isAudio
              ? "🎙️ Audio anterior (sin caché)"
              : mimeHint.startsWith("image/") || m.msg_type === "image"
                ? "🖼️ Imagen anterior (sin caché)"
                : mimeHint.startsWith("video/") || m.msg_type === "video"
                  ? "🎬 Video anterior (sin caché)"
                  : `📎 ${escapeHtml(m.media_filename || m.msg_type || "Archivo")} (sin caché)`;
            mediaHtml = `<div class="quote-box">${label}</div>`;
          } else {
            const cached = this._mediaCache.get(m.message_id);
            if (!cached) {
              this._ensureMediaLoaded(m.message_id, isAudio);
            }
            if (cached?.data_url) {
              const srcUrl = cached.object_url || cached.data_url;
              const mime = (cached.mimetype || mimeHint).toLowerCase();
              if (mime.startsWith("image/")) {
                mediaHtml = `<img class="media-img" src="${srcUrl}" data-zoom="${srcUrl}" alt="photo" />`;
              } else if (mime.startsWith("audio/") || isAudio) {
                const trText = String(m.transcript || this._transcriptCache.get(m.message_id) || "").trim();
                const isTrLoading = this._transcribing.has(m.message_id);
                const trHtml = trText
                  ? `<div class="transcript-box">📝 ${escapeHtml(trText)}</div>`
                  : `<button type="button" class="transcribe-btn" data-transcribe-id="${escapeHtml(m.message_id)}" ${isTrLoading ? "disabled" : ""}>${isTrLoading ? "⏳ Transcribiendo..." : "📝 Transcribir"}</button>`;
                mediaHtml = `
                  <div class="audio-wrap">
                    <audio class="media-audio" controls preload="metadata" src="${srcUrl}"></audio>
                    <button type="button" class="speed-btn" data-speed-btn title="Playback speed">1x</button>
                  </div>
                  ${trHtml}
                `;
              } else if (mime.startsWith("video/")) {
                mediaHtml = `<video class="media-img" controls preload="metadata" src="${srcUrl}"></video>`;
              } else {
                mediaHtml = `<a class="media-doc" href="${srcUrl}" download="${escapeHtml(m.media_filename || "file")}">📄 ${escapeHtml(m.media_filename || "Download file")}</a>`;
              }
            } else if (this._mediaLoading.has(m.message_id)) {
              mediaHtml = `<div class="quote-box">⏳ Loading ${isAudio ? "audio" : "media"}...</div>`;
            } else if (cached?.unavailable) {
              mediaHtml = `<div class="quote-box">📎 ${escapeHtml(m.media_filename || m.msg_type || "media")} <button type="button" class="retry-media-btn" data-retry-media="${escapeHtml(m.message_id)}" data-is-audio="${isAudio ? "1" : "0"}">↻ Retry</button></div>`;
            } else {
              mediaHtml = `<div class="quote-box">📎 ${escapeHtml(m.media_filename || m.msg_type || "media")}</div>`;
            }
          }
        }

        const reactEntries = Object.values(m.reactions || {});
        const reactHtml = reactEntries.length
          ? `<div class="react-row">${reactEntries.map((em) => `<span class="react-pill">${escapeHtml(em)}</span>`).join("")}</div>`
          : "";

        const quickReacts = QUICK_REACTIONS.map(
          (em) => `<button class="ht-btn" data-react-id="${escapeHtml(m.message_id)}" data-emoji="${em}">${em}</button>`
        ).join("");

        html.push(`
          <div class="msg-row ${side}">
            <div class="hover-tools">
              ${quickReacts}
              <button class="ht-btn" data-reply-id="${escapeHtml(m.message_id)}" title="Reply">↩</button>
            </div>
            <div class="bubble">
              ${senderLabel}
              ${quoteHtml}
              ${mediaHtml}
              ${m.body ? `<div class="msg-body">${escapeHtml(m.body)}</div>` : ""}
              <div class="msg-foot">
                <span>${escapeHtml(formatShortTime(m.timestamp))}</span>
                ${m.from_me ? `<span class="checks">✓✓</span>` : ""}
              </div>
            </div>
            ${reactHtml}
          </div>
        `);
      }

      box.innerHTML = html.join("");

      box.querySelectorAll("[data-react-id]").forEach((btn) =>
        btn.addEventListener("click", () =>
          this._sendReaction(btn.getAttribute("data-react-id"), btn.getAttribute("data-emoji"))
        )
      );
      box.querySelectorAll("[data-reply-id]").forEach((btn) =>
        btn.addEventListener("click", () => {
          const ref = byId.get(btn.getAttribute("data-reply-id"));
          if (ref) {
            this._replyTo = ref;
            this._renderComposerExtras();
            this.shadowRoot.querySelector("#composerInput")?.focus();
          }
        })
      );
      box.querySelectorAll("[data-zoom]").forEach((img) =>
        img.addEventListener("click", () => {
          this._lightboxSrc = img.getAttribute("data-zoom") || "";
          this._renderModal();
        })
      );
      box.querySelectorAll("audio.media-audio").forEach((aud) =>
        aud.addEventListener("play", () => {
          aud.muted = false;
          if (aud.volume === 0) aud.volume = 1;
        })
      );
      box.querySelectorAll("[data-speed-btn]").forEach((btn) =>
        btn.addEventListener("click", () => {
          const aud = btn.previousElementSibling;
          if (!aud) return;
          const next = aud.playbackRate === 1 ? 1.5 : (aud.playbackRate === 1.5 ? 2 : 1);
          aud.playbackRate = next;
          btn.textContent = `${next}x`;
        })
      );
      box.querySelectorAll("[data-retry-media]").forEach((btn) =>
        btn.addEventListener("click", () => {
          const mid = btn.getAttribute("data-retry-media");
          const isAudio = btn.getAttribute("data-is-audio") === "1";
          if (mid) {
            this._mediaCache.delete(mid);
            this._ensureMediaLoaded(mid, isAudio);
          }
        })
      );
      box.querySelectorAll("[data-transcribe-id]").forEach((btn) =>
        btn.addEventListener("click", () => {
          const mid = btn.getAttribute("data-transcribe-id");
          if (mid) this._transcribeAudio(mid);
        })
      );

      if (scrollBottom) {
        box.scrollTop = box.scrollHeight;
      }
    }

    _renderComposerExtras() {
      const el = this.shadowRoot?.querySelector("#composerExtras");
      const btnMic = this.shadowRoot?.querySelector("#btnMic");
      const btnSend = this.shadowRoot?.querySelector("#btnSend");
      if (btnMic) {
        btnMic.classList.toggle("rec", this._recording);
        btnMic.textContent = this._recording ? "⏹" : "🎤";
        btnMic.title = this._recording ? "Stop & send voice note" : "Record voice note";
      }
      if (btnSend) {
        btnSend.disabled = this._sending;
        btnSend.style.opacity = this._sending ? "0.5" : "1";
      }
      if (!el) return;

      const parts = [];
      if (this._recording) {
        const elapsed = formatRecordTimer(Date.now() - this._recordStart);
        parts.push(`
          <div class="reply-banner">
            <span>🔴 Recording voice note... <b>${elapsed}</b></span>
            <span class="rec-actions">
              <button class="rec-btn" id="btnPreviewRec" type="button" title="Stop and listen before sending">⏹ Preview</button>
              <button class="rec-btn send" id="btnSendRec" type="button" title="Stop and send now">➤ Send</button>
              <button class="icon-btn" id="btnCancelRec" type="button" title="Discard">✕</button>
            </span>
          </div>
        `);
      }
      if (this._replyTo) {
        parts.push(`
          <div class="reply-banner">
            <span>Replying to <b>${escapeHtml(this._replyTo.sender_name || this._replyTo.sender || "message")}</b>: ${escapeHtml((this._replyTo.body || "[media]").slice(0, 70))}</span>
            <button class="icon-btn" id="btnClearReply">✕</button>
          </div>
        `);
      }
      if (this._pendingFile) {
        const isAud = this._pendingFile.isVoice || String(this._pendingFile.mime || "").startsWith("audio/");
        const previewPlayer = isAud && this._pendingFile.dataUrl
          ? `<audio class="media-audio" controls src="${this._pendingFile.dataUrl}" style="height:28px;max-width:210px;margin:0 0 0 8px;"></audio>`
          : "";
        parts.push(`
          <div class="reply-banner">
            <span style="display:inline-flex;align-items:center;flex-wrap:wrap;gap:6px;">
              <span>${isAud ? "🎤" : "📎"} Ready: <b>${escapeHtml(this._pendingFile.filename)}</b></span>
              ${previewPlayer}
            </span>
            <button class="icon-btn" id="btnClearFile">✕</button>
          </div>
        `);
      }
      el.innerHTML = parts.join("");
      el.querySelector("#btnPreviewRec")?.addEventListener("click", () => this._stopRecording("preview"));
      el.querySelector("#btnSendRec")?.addEventListener("click", () => this._stopRecording("send"));
      el.querySelector("#btnCancelRec")?.addEventListener("click", () => this._stopRecording("cancel"));
      el.querySelector("#btnClearReply")?.addEventListener("click", () => {
        this._replyTo = null;
        this._renderComposerExtras();
      });
      el.querySelector("#btnClearFile")?.addEventListener("click", () => {
        this._pendingFile = null;
        this._renderComposerExtras();
      });
    }

    _renderEmojiPop() {
      const pop = this.shadowRoot?.querySelector("#emojiPop");
      if (!pop) return;
      if (!this._showEmoji) {
        pop.style.display = "none";
        return;
      }
      pop.style.display = "grid";
      pop.innerHTML = EMOJI_PICKER.map((e) => `<button type="button">${e}</button>`).join("");
      pop.querySelectorAll("button").forEach((b) =>
        b.addEventListener("click", () => {
          const ta = this.shadowRoot.querySelector("#composerInput");
          if (ta) {
            ta.value += b.textContent;
            ta.focus();
          }
        })
      );
    }

    _renderModal() {
      const host = this.shadowRoot?.querySelector("#modalHost");
      if (!host) return;
      if (this._lightboxSrc) {
        host.innerHTML = `
          <div class="modal-bg" id="lbBg">
            <img src="${this._lightboxSrc}" style="max-width:92%;max-height:90%;border-radius:10px" />
          </div>
        `;
        host.querySelector("#lbBg").addEventListener("click", () => {
          this._lightboxSrc = "";
          this._renderModal();
        });
        return;
      }
      if (this._showInfoModal && this._selectedChatJid) {
        const chat =
          this._chats.find((c) => c.chat_jid === this._selectedChatJid) ||
          this._contacts.find((c) => c.chat_jid === this._selectedChatJid) || {
            chat_jid: this._selectedChatJid,
          };
        const title = displayChatTitle(chat);
        const typeLabel = chat.is_channel ? "Channel" : (chat.is_group ? "Group" : "Direct Chat");
        const yaml = buildHaYamlSnippet(chat);
        host.innerHTML = `
          <div class="modal-bg" id="infoBg">
            <div class="modal-card" style="max-width:460px">
              <div style="display:flex;justify-content:space-between;align-items:center">
                <div style="font-weight:700;font-size:15px">${escapeHtml(title)}</div>
                <span style="font-size:11px;color:var(--wa-muted)">${typeLabel}</span>
              </div>
              <div style="font-size:12px;color:var(--wa-muted)">Chat JID / ID</div>
              <div style="display:flex;gap:8px;align-items:center">
                <code style="flex:1;padding:7px 9px;background:var(--wa-input);border:1px solid var(--wa-border);border-radius:8px;font-size:12px;word-break:break-all">${escapeHtml(this._selectedChatJid)}</code>
                <button class="btn primary" id="infoCopyId" type="button">📋 Copy ID</button>
              </div>
              <div style="font-size:12px;color:var(--wa-muted);margin-top:4px">Home Assistant YAML Snippet</div>
              <pre style="margin:0;padding:10px;background:#0b141a;border:1px solid var(--wa-border);border-radius:8px;font-size:11px;overflow-x:auto;color:#e9edef">${escapeHtml(yaml)}</pre>
              <div class="btn-row" style="justify-content:space-between;flex-wrap:wrap">
                <button class="btn ghost" id="infoAiToggle" type="button">${chat.ai_excluded ? "✅ Allow in AI" : "🚫 Exclude from AI"}</button>
                <div style="display:flex;gap:8px">
                  <button class="btn primary" id="infoCopyYaml" type="button">📄 Copy YAML</button>
                  <button class="btn ghost" id="infoClose" type="button">Close</button>
                </div>
              </div>
            </div>
          </div>
        `;
        host.querySelector("#infoBg").addEventListener("click", (ev) => {
          if (ev.target.id === "infoBg") {
            this._showInfoModal = false;
            this._renderModal();
          }
        });
        host.querySelector("#infoCopyId").addEventListener("click", () => this._copyChatId(this._selectedChatJid));
        host.querySelector("#infoCopyYaml").addEventListener("click", () => this._copyChatYaml(chat));
        host.querySelector("#infoAiToggle").addEventListener("click", () =>
          this._toggleAiExcluded(this._selectedChatJid, !chat.ai_excluded)
        );
        host.querySelector("#infoClose").addEventListener("click", () => {
          this._showInfoModal = false;
          this._renderModal();
        });
        return;
      }
      if (this._showNewChat) {
        host.innerHTML = `
          <div class="modal-bg">
            <div class="modal-card">
              <div style="font-weight:600">Start New Chat</div>
              <input id="newChatInput" type="text" placeholder="Phone number or JID (e.g. 15550199999)" />
              <div class="btn-row">
                <button class="btn ghost" id="ncCancel">Cancel</button>
                <button class="btn primary" id="ncOpen">Open Chat</button>
              </div>
            </div>
          </div>
        `;
        host.querySelector("#ncCancel").addEventListener("click", () => {
          this._showNewChat = false;
          this._renderModal();
        });
        host.querySelector("#ncOpen").addEventListener("click", () => {
          const raw = (host.querySelector("#newChatInput").value || "").trim();
          if (!raw) return;
          const jid = raw.includes("@") ? raw : `${raw.replace(/[^\d]/g, "")}@s.whatsapp.net`;
          if (!this._chats.some((c) => c.chat_jid === jid)) {
            this._chats.unshift({ chat_jid: jid, name: raw, last_ts: Math.floor(Date.now() / 1000) });
          }
          this._showNewChat = false;
          this._renderModal();
          this._selectChat(jid);
        });
        return;
      }
      if (this._showPollModal) {
        host.innerHTML = `
          <div class="modal-bg">
            <div class="modal-card">
              <div style="font-weight:600">Send Interactive Poll</div>
              <input id="pollQ" type="text" placeholder="Question" />
              <textarea id="pollOpts" rows="4" placeholder="Options (one per line, 2-12)"></textarea>
              <label style="font-size:12px;display:flex;gap:6px;align-items:center">
                <input id="pollMulti" type="checkbox" style="width:auto" /> Allow multiple answers
              </label>
              <div class="btn-row">
                <button class="btn ghost" id="pmCancel">Cancel</button>
                <button class="btn primary" id="pmSend">Send Poll</button>
              </div>
            </div>
          </div>
        `;
        host.querySelector("#pmCancel").addEventListener("click", () => {
          this._showPollModal = false;
          this._renderModal();
        });
        host.querySelector("#pmSend").addEventListener("click", async () => {
          const q = (host.querySelector("#pollQ").value || "").trim();
          const opts = (host.querySelector("#pollOpts").value || "")
            .split(/\r?\n/)
            .map((s) => s.trim())
            .filter(Boolean);
          const multi = host.querySelector("#pollMulti").checked;
          if (!q || opts.length < 2) return;
          const payload = {
            type: "whatsapp_studio/poll",
            recipient: this._selectedChatJid,
            question: q,
            options: opts,
            allow_multiple_answers: multi,
          };
          if (this._selectedEntryId) payload.entry_id = this._selectedEntryId;
          try {
            await this._callWS(payload);
            this._showPollModal = false;
            this._renderModal();
            await this._loadMessages(this._selectedChatJid, false);
          } catch (err) {
            this._errorMsg = err?.message || String(err);
            this._renderHeaderControls();
          }
        });
        return;
      }
      host.innerHTML = "";
    }
  }

  class WhatsAppStudioChatCardEditor extends HTMLElement {
    setConfig(config) {
      this._config = {
        layout_mode: config?.layout_mode || "fullscreen",
        theme: config?.theme || "whatsapp_dark",
        config_entry_id: config?.config_entry_id || "",
        default_chat: config?.default_chat || "",
        height: config?.height || "660px",
      };
      this._render();
    }

    set hass(hass) {
      this._hass = hass;
    }

    _emit() {
      this.dispatchEvent(
        new CustomEvent("config-changed", {
          detail: { config: this._config },
          bubbles: true,
          composed: true,
        })
      );
    }

    _render() {
      if (!this._config) return;
      this.innerHTML = `
        <div style="display:grid;gap:12px;padding:8px 0;font-family:inherit">
          <label style="display:grid;gap:4px;font-size:13px">
            <span>Layout Mode</span>
            <select id="edLayout" style="padding:8px;border-radius:6px">
              <option value="fullscreen" ${this._config.layout_mode === "fullscreen" ? "selected" : ""}>Full-Screen (below HA header, right of sidebar)</option>
              <option value="embedded" ${this._config.layout_mode === "embedded" ? "selected" : ""}>Embedded Card</option>
            </select>
          </label>
          <label style="display:grid;gap:4px;font-size:13px">
            <span>Theme</span>
            <select id="edTheme" style="padding:8px;border-radius:6px">
              <option value="whatsapp_dark" ${this._config.theme === "whatsapp_dark" ? "selected" : ""}>WhatsApp Dark</option>
              <option value="whatsapp_light" ${this._config.theme === "whatsapp_light" ? "selected" : ""}>WhatsApp Light</option>
              <option value="auto" ${this._config.theme === "auto" ? "selected" : ""}>Follow Home Assistant Theme</option>
            </select>
          </label>
          <label style="display:grid;gap:4px;font-size:13px">
            <span>Default Chat JID (optional)</span>
            <input id="edChat" type="text" value="${escapeHtml(this._config.default_chat)}" placeholder="e.g. 15550199999@s.whatsapp.net" style="padding:8px;border-radius:6px" />
          </label>
          <label style="display:grid;gap:4px;font-size:13px">
            <span>Embedded Height (when layout_mode is embedded)</span>
            <input id="edHeight" type="text" value="${escapeHtml(this._config.height)}" placeholder="660px" style="padding:8px;border-radius:6px" />
          </label>
        </div>
      `;
      this.querySelector("#edLayout").addEventListener("change", (e) => {
        this._config = { ...this._config, layout_mode: e.target.value };
        this._emit();
      });
      this.querySelector("#edTheme").addEventListener("change", (e) => {
        this._config = { ...this._config, theme: e.target.value };
        this._emit();
      });
      this.querySelector("#edChat").addEventListener("input", (e) => {
        this._config = { ...this._config, default_chat: e.target.value };
        this._emit();
      });
      this.querySelector("#edHeight").addEventListener("input", (e) => {
        this._config = { ...this._config, height: e.target.value };
        this._emit();
      });
    }
  }

  if (!customElements.get("whatsapp-studio-chat-card")) {
    customElements.define("whatsapp-studio-chat-card", WhatsAppStudioChatCard);
  }
  if (!customElements.get("whatsapp-studio-chat-card-editor")) {
    customElements.define("whatsapp-studio-chat-card-editor", WhatsAppStudioChatCardEditor);
  }

  window.customCards = window.customCards || [];
  if (!window.customCards.some((c) => c.type === "whatsapp-studio-chat-card")) {
    window.customCards.push({
      type: "whatsapp-studio-chat-card",
      name: "WhatsApp Bridge Studio — Web Chat",
      description: `Full-screen WhatsApp Web experience inside Home Assistant (v${CARD_VERSION})`,
      preview: false,
    });
  }
})();
