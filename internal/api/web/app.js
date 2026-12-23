(() => {
  "use strict";

  const PROD_URL = "https://france-politique.alcapitan.me";
  const DEFAULT_BASE = (() => {
    const saved = localStorage.getItem("fp_api_base");
    if (saved !== null) return saved;
    if (location.protocol === "file:") return PROD_URL;
    return ""; // même origine
  })();

  const state = {
    apiBase: DEFAULT_BASE,
    legislature: localStorage.getItem("fp_leg") || "17",
    route: "accueil",
    groupesCache: new Map(), // legislature -> array
    franceGeoCache: null,
    circoGeoCache: new Map(), // `${dept}-${circo}` -> object
    deputes: { q: "", departement: "", groupe_uid: "", actif: "true", cursor: null, items: [], loading: false, showRanking: false, rankMetrique: "participation" },
    votes: { q: "", sort_code: "", cursor: null, items: [], loading: false },
    lois: { q: "", cursor: null, items: [], loading: false },
    groupes: { selectedUid: null },
    debats: { tab: "questions", q: "", type: "", sort_code: "", acteur_uid: "", items: [], cursor: null, loading: false },
    apiTester: { selectedId: "list-deputes", view: "pretty", lastRes: null },
  };

  // --- Utilities ---
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  function esc(val) {
    if (val === null || val === undefined) return "";
    return String(val)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function safeColor(c) {
    if (!c) return "#64748b";
    return /^#[0-9a-fA-F]{3,8}$/.test(c) ? c : "#64748b";
  }

  function fmtDate(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return String(iso);
    return d.toLocaleDateString("fr-FR", { day: "numeric", month: "short", year: "numeric" });
  }

  function fmtPct(v) {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return "—";
    return `${Number(v).toFixed(1).replace(".", ",")} %`;
  }

  function fmtNum(v) {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return "—";
    return Number(v).toLocaleString("fr-FR", { maximumFractionDigits: 1 });
  }

  function deputeInitials(prenom, nom) {
    const a = (prenom || "").trim().charAt(0);
    const b = (nom || "").trim().charAt(0);
    return (a + b).toUpperCase() || "?";
  }

  function deputeAvatar(photoUrl, prenom, nom, size = "md") {
    const initials = esc(deputeInitials(prenom, nom));
    const cls = `depute-avatar depute-avatar-${size}`;
    if (!photoUrl) {
      return `<span class="${cls} is-fallback" aria-hidden="true"><span class="depute-avatar-initials">${initials}</span></span>`;
    }
    const alt = esc(`Photo de ${(prenom || "").trim()} ${(nom || "").trim()}`.trim());
    return `<span class="${cls}"><img class="depute-avatar-img" src="${esc(photoUrl)}" alt="${alt}" loading="lazy" decoding="async" referrerpolicy="no-referrer" /><span class="depute-avatar-initials" aria-hidden="true">${initials}</span></span>`;
  }

  document.addEventListener("error", (e) => {
    const img = e.target;
    if (img && img.tagName === "IMG" && img.classList.contains("depute-avatar-img")) {
      const wrap = img.closest(".depute-avatar");
      if (wrap) wrap.classList.add("is-fallback");
    }
  }, true);

  function toast(msg) {
    const el = $("#toast");
    el.textContent = msg;
    el.classList.remove("hidden");
    clearTimeout(toast._t);
    toast._t = setTimeout(() => el.classList.add("hidden"), 2200);
  }

  function buildUrl(path, params = {}) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) {
      if (v !== undefined && v !== null && v !== "") qs.set(k, String(v));
    }
    const query = qs.toString();
    return `${state.apiBase}${path}${query ? "?" + query : ""}`;
  }

  async function apiGet(path, params = {}) {
    const url = buildUrl(path, params);
    const t0 = performance.now();
    const res = await fetch(url, { headers: { Accept: "application/json" } });
    const ms = Math.round(performance.now() - t0);
    const text = await res.text();
    let json = null;
    try { json = text ? JSON.parse(text) : null; } catch { /* raw text */ }
    if (!res.ok) {
      const detail = (json && (json.detail || json.title)) || `${res.status} ${res.statusText}`;
      const err = new Error(detail);
      err.status = res.status;
      err.url = url;
      throw err;
    }
    return {
      data: json,
      status: res.status,
      ms,
      url,
      cache: res.headers.get("X-Cache") || "",
      etag: res.headers.get("ETag") || "",
      raw: text,
    };
  }

  async function loadGroupes(leg = state.legislature) {
    const key = String(leg || "17");
    if (state.groupesCache.has(key)) return state.groupesCache.get(key);
    try {
      const params = { legislature: key === "0" ? "17" : key };
      const { data } = await apiGet("/v0/groupes", params);
      const list = (data && data.data) || [];
      state.groupesCache.set(key, list);
      return list;
    } catch {
      return [];
    }
  }

  function positionLabel(pos) {
    switch ((pos || "").toLowerCase()) {
      case "pour": return { label: "Pour", cls: "badge-pour" };
      case "contre": return { label: "Contre", cls: "badge-contre" };
      case "abstention": return { label: "Abstention", cls: "badge-abst" };
      case "nonvotant":
      case "non_votant": return { label: "Non-votant", cls: "badge-nv" };
      default: return { label: pos || "—", cls: "badge-neutral" };
    }
  }

  function sortBadge(sortCode) {
    const s = (sortCode || "").toLowerCase();
    if (s.includes("adopt")) return `<span class="badge badge-adopte">Adopté</span>`;
    if (s.includes("rejet")) return `<span class="badge badge-rejete">Rejeté</span>`;
    if (s.includes("tomb")) return `<span class="badge badge-abst">${esc(sortCode)}</span>`;
    if (s.includes("retir")) return `<span class="badge badge-neutral">${esc(sortCode)}</span>`;
    return sortCode ? `<span class="badge badge-neutral">${esc(sortCode)}</span>` : "";
  }

  function renderVoteBar(pour = 0, contre = 0, abst = 0, nv = 0, large = false) {
    const total = Math.max(1, pour + contre + abst + nv);
    const pW = ((pour / total) * 100).toFixed(2);
    const cW = ((contre / total) * 100).toFixed(2);
    const aW = ((abst / total) * 100).toFixed(2);
    const nW = ((nv / total) * 100).toFixed(2);
    return `
      <div class="vote-bar ${large ? "vote-bar-lg" : ""}" role="img" aria-label="Pour ${pour}, contre ${contre}, abstentions ${abst}">
        ${pour > 0 ? `<div class="vb-pour" style="width:${pW}%" title="Pour : ${pour}"></div>` : ""}
        ${contre > 0 ? `<div class="vb-contre" style="width:${cW}%" title="Contre : ${contre}"></div>` : ""}
        ${abst > 0 ? `<div class="vb-abst" style="width:${aW}%" title="Abstentions : ${abst}"></div>` : ""}
        ${nv > 0 ? `<div class="vb-nv" style="width:${nW}%" title="Non-votants : ${nv}"></div>` : ""}
      </div>
      <div class="vote-legend">
        <span><strong style="color:var(--pour)">${pour}</strong> pour</span>
        <span><strong style="color:var(--contre)">${contre}</strong> contre</span>
        <span><strong style="color:var(--abst)">${abst}</strong> abst.</span>
        ${nv > 0 ? `<span><strong>${nv}</strong> non-vot.</span>` : ""}
      </div>
    `;
  }

  function navetteMeta(codeActe) {
    const c = (codeActe || "").toUpperCase();
    if (c.startsWith("PROM")) return { stage: "Promulgation", cls: "tl-prom", badge: "badge-adopte" };
    if (c.startsWith("CC")) return { stage: "Conseil constitutionnel", cls: "tl-cc", badge: "badge-neutral" };
    if (c.startsWith("CMP")) return { stage: "Commission mixte paritaire", cls: "tl-cmp", badge: "badge-abst" };
    if (c.startsWith("ANLDEF")) return { stage: "Lecture définitive (Assemblée)", cls: "", badge: "badge-blue" };
    if (c.startsWith("ANNLEC")) return { stage: "Nouvelle lecture (Assemblée)", cls: "", badge: "badge-blue" };
    if (c.startsWith("SNNLEC")) return { stage: "Nouvelle lecture (Sénat)", cls: "tl-senat", badge: "badge-neutral" };
    if (c.startsWith("ANLUNI")) return { stage: "Lecture unique (Assemblée)", cls: "", badge: "badge-blue" };
    if (c.startsWith("AN2")) return { stage: "2e lecture (Assemblée)", cls: "", badge: "badge-blue" };
    if (c.startsWith("SN2")) return { stage: "2e lecture (Sénat)", cls: "tl-senat", badge: "badge-neutral" };
    if (c.startsWith("AN1")) return { stage: "1re lecture (Assemblée)", cls: "", badge: "badge-blue" };
    if (c.startsWith("SN1")) return { stage: "1re lecture (Sénat)", cls: "tl-senat", badge: "badge-neutral" };
    return { stage: codeActe || "Étape", cls: "", badge: "badge-neutral" };
  }

  function highlightJson(obj) {
    const str = typeof obj === "string" ? obj : JSON.stringify(obj, null, 2);
    return esc(str).replace(
      /(&quot;(?:\\u[a-fA-F0-9]{4}|\\[^u]|[^\\&])*&quot;(\s*:)?|\b(true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+\-]?\d+)?)/g,
      (match) => {
        if (/^&quot;/.test(match)) {
          return /:$/.test(match) ? `<span class="j-key">${match}</span>` : `<span class="j-str">${match}</span>`;
        }
        if (/true|false/.test(match)) return `<span class="j-bool">${match}</span>`;
        if (/null/.test(match)) return `<span class="j-null">${match}</span>`;
        return `<span class="j-num">${match}</span>`;
      }
    );
  }

  // --- Environment & Health ---
  function updateEnvUI() {
    const label = $("#env-label");
    if (!state.apiBase) label.textContent = "Auto";
    else if (state.apiBase === PROD_URL) label.textContent = "Prod";
    else if (state.apiBase.includes("localhost")) label.textContent = "Local";
    else label.textContent = "Custom";

    $$(".env-opt").forEach((btn) => {
      const target = btn.dataset.env === "same" ? "" : btn.dataset.env;
      btn.classList.toggle("active", target === state.apiBase);
    });
  }

  async function checkHealth() {
    const dot = $("#api-status-dot");
    const meta = $("#env-meta");
    dot.className = "status-dot";
    try {
      const { ms } = await apiGet("/healthz");
      dot.className = "status-dot ok";
      meta.textContent = `Connecté (${state.apiBase || location.origin}) · ${ms} ms`;
    } catch (err) {
      dot.className = "status-dot err";
      meta.textContent = `Injoignable (${state.apiBase || location.origin}) : ${err.message}`;
    }
  }

  // --- Drawer ---
  function openDrawer(kicker, title, html) {
    $("#drawer-kicker").textContent = kicker || "";
    $("#drawer-title").textContent = title || "";
    $("#drawer-body").innerHTML = html;
    $("#drawer-backdrop").classList.remove("hidden");
    $("#drawer").classList.remove("hidden");
    document.body.style.overflow = "hidden";
  }

  function closeDrawer() {
    $("#drawer-backdrop").classList.add("hidden");
    $("#drawer").classList.add("hidden");
    document.body.style.overflow = "";
  }

  async function loadFranceGeo() {
    if (state.franceGeoCache) return state.franceGeoCache;
    const { data } = await apiGet("/v0/geo/france");
    state.franceGeoCache = data;
    return data;
  }

  async function loadCircoGeo(dept, circo) {
    const key = `${dept}-${circo}`;
    if (state.circoGeoCache.has(key)) return state.circoGeoCache.get(key);
    const { data } = await apiGet(`/v0/geo/circonscriptions/${encodeURIComponent(dept)}/${encodeURIComponent(circo)}`);
    state.circoGeoCache.set(key, data);
    return data;
  }

  function renderFranceMapSvg(franceGeo, activeDeptCode) {
    if (!franceGeo || !Array.isArray(franceGeo.depts)) return "";
    const target = String(activeDeptCode || "").toUpperCase();
    const insets = franceGeo.depts
      .filter((d) => Array.isArray(d.inset) && d.inset.length === 4)
      .map((d) => `<rect class="geo-inset-rect" x="${d.inset[0]}" y="${d.inset[1]}" width="${d.inset[2]}" height="${d.inset[3]}" />`)
      .join("");
    const paths = franceGeo.depts
      .map((d) => {
        const active = d.code.toUpperCase() === target;
        return `<path class="geo-dept-path${active ? " is-active" : ""}" d="${d.d}"><title>${esc(d.nom)} (${esc(d.code)})</title></path>`;
      })
      .join("");
    return `<svg class="geo-svg" viewBox="${esc(franceGeo.viewBox || "0 0 600 612")}" role="img" aria-label="Carte de France mettant en évidence le département ${esc(target)}">${insets}${paths}</svg>`;
  }

  function renderDeptCircoSvg(circoGeo, activeCircoNum) {
    if (!circoGeo || !Array.isArray(circoGeo.circonscriptions) || !circoGeo.circonscriptions.length) return "";
    const target = String(parseInt(activeCircoNum, 10) || activeCircoNum);
    const paths = circoGeo.circonscriptions
      .map((c) => {
        const active = String(c.numero) === target;
        return `<path class="geo-circo-path${active ? " is-active" : ""}" d="${c.d}"><title>${esc(c.nom || `${c.numero}e circonscription`)}</title></path>`;
      })
      .join("");
    const labels = circoGeo.circonscriptions
      .map((c) => {
        const active = String(c.numero) === target;
        return `<text class="geo-circo-label${active ? " is-active" : ""}" x="${c.cx}" y="${c.cy}">${esc(c.numero)}</text>`;
      })
      .join("");
    return `<svg class="geo-svg" viewBox="${esc(circoGeo.viewBox || "0 0 420 340")}" role="img" aria-label="Carte des circonscriptions du département ${esc(circoGeo.departement_nom || circoGeo.departement_code)}">${paths}${labels}</svg>`;
  }

  async function loadDeputeGeoCard(deptCode, circoNum, deptLabel, highlightColor) {
    const card = $("#depute-geo-card");
    if (!card) return;
    try {
      const [franceGeo, circoGeo] = await Promise.all([
        loadFranceGeo().catch(() => null),
        loadCircoGeo(deptCode, circoNum).catch(() => null),
      ]);
      // Guard if drawer closed or switched to another deputy while loading
      if (!document.body.contains(card)) return;

      const resolvedDeptCode = (circoGeo && circoGeo.departement_code) || deptCode;
      const resolvedDeptNom = (circoGeo && circoGeo.departement_nom) || deptLabel || deptCode;
      const communes = (circoGeo && Array.isArray(circoGeo.communes)) ? circoGeo.communes : [];
      const showFilter = communes.length > 15;
      const initialLimit = 60;

      const mapsHtml = `
        <div class="geo-maps-grid">
          <div class="geo-map-box">
            <div class="geo-map-caption">
              <span>France</span>
              <span style="display:inline-flex;align-items:center;gap:5px;color:var(--ink)">
                <span style="width:9px;height:9px;border-radius:2px;background:${highlightColor};display:inline-block"></span>
                ${esc(resolvedDeptNom)} (${esc(resolvedDeptCode)})
              </span>
            </div>
            ${franceGeo ? renderFranceMapSvg(franceGeo, resolvedDeptCode) : `<div class="depute-meta">Carte indisponible.</div>`}
          </div>
          <div class="geo-map-box">
            <div class="geo-map-caption">
              <span>${esc(resolvedDeptNom)}</span>
              <span style="color:var(--ink)">${esc(circoNum)}e circo.</span>
            </div>
            ${circoGeo && circoGeo.circonscriptions && circoGeo.circonscriptions.length
              ? renderDeptCircoSvg(circoGeo, circoNum)
              : `<div class="depute-meta">Contour détaillé indisponible pour ce territoire.</div>`}
          </div>
        </div>
      `;

      const communesHtml = communes.length ? `
        <div class="geo-communes-section">
          <div class="geo-communes-head">
            <span class="geo-communes-title">Villes de la circonscription (${communes.length})</span>
            ${showFilter ? `<input type="search" class="geo-communes-filter" id="geo-communes-filter" placeholder="Filtrer une ville…" aria-label="Filtrer les villes de la circonscription" />` : ""}
          </div>
          <div class="geo-communes-list" id="geo-communes-list">
            ${communes.slice(0, initialLimit).map((name) => `<span class="geo-commune-chip">${esc(name)}</span>`).join("")}
          </div>
          ${communes.length > initialLimit ? `<div style="margin-top:8px"><button type="button" class="chip" id="geo-communes-more">Afficher les ${communes.length} communes</button></div>` : ""}
        </div>
      ` : "";

      card.innerHTML = `
        <h3>Territoire : ${esc(resolvedDeptNom)} (${esc(circoNum)}e circonscription)</h3>
        ${mapsHtml}
        ${communesHtml}
      `;

      const listEl = $("#geo-communes-list", card);
      const moreBtn = $("#geo-communes-more", card);
      const filterInput = $("#geo-communes-filter", card);
      let expanded = communes.length <= initialLimit;

      const drawCommunes = (query = "") => {
        if (!listEl) return;
        const qNorm = query.trim().toLocaleLowerCase("fr");
        const filtered = qNorm ? communes.filter((n) => n.toLocaleLowerCase("fr").includes(qNorm)) : communes;
        const visible = (!qNorm && !expanded) ? filtered.slice(0, initialLimit) : filtered;
        listEl.innerHTML = visible.length
          ? visible.map((name) => `<span class="geo-commune-chip">${esc(name)}</span>`).join("")
          : `<span class="depute-meta">Aucune commune ne correspond à « ${esc(query)} ».</span>`;
        if (moreBtn) moreBtn.style.display = (!qNorm && !expanded && filtered.length > initialLimit) ? "" : "none";
      };

      if (moreBtn) {
        moreBtn.addEventListener("click", () => {
          expanded = true;
          drawCommunes(filterInput ? filterInput.value : "");
        });
      }
      if (filterInput) {
        filterInput.addEventListener("input", () => drawCommunes(filterInput.value));
      }
    } catch {
      if (!document.body.contains(card)) return;
      card.innerHTML = `<h3>Territoire : ${esc(deptLabel || deptCode)} (${esc(circoNum)}e circonscription)</h3><div class="depute-meta">Données cartographiques indisponibles.</div>`;
    }
  }

  async function openDeputeDrawer(uid) {
    openDrawer("Fiche député", "Chargement…", `<div class="loading-block">Chargement du profil et des statistiques…</div>`);
    const leg = state.legislature === "0" ? "17" : state.legislature;
    try {
      const [detailRes, statsRes, votesRes, collabRes, groupes] = await Promise.all([
        apiGet(`/v0/acteurs/${encodeURIComponent(uid)}`),
        apiGet(`/v0/deputes/${encodeURIComponent(uid)}/stats`, { legislature: leg }).catch(() => null),
        apiGet(`/v0/deputes/${encodeURIComponent(uid)}/votes`, { legislature: leg, limit: 15 }).catch(() => null),
        apiGet(`/v0/deputes/${encodeURIComponent(uid)}/collaborateurs`).catch(() => null),
        loadGroupes(leg),
      ]);

      const act = detailRes.data.acteur || {};
      const adresses = detailRes.data.adresses || [];
      const mandats = detailRes.data.mandats || [];
      const stats = statsRes && statsRes.data ? statsRes.data : null;
      const votes = (votesRes && votesRes.data && votesRes.data.data) || [];
      const collabs = (collabRes && collabRes.data && collabRes.data.data) || [];

      const fullName = `${act.civilite ? act.civilite + " " : ""}${act.prenom || ""} ${act.nom || ""}`.trim();
      const depMandat = mandats.find((m) => m.type_organe === "ASSEMBLEE");
      const gpMandat = mandats.find((m) => m.type_organe === "GP" && !m.date_fin) || mandats.find((m) => m.type_organe === "GP");
      const gpInfo = gpMandat ? groupes.find((g) => g.uid === gpMandat.organe_uid) : null;
      const highlightColor = gpInfo && gpInfo.couleur_associee ? safeColor(gpInfo.couleur_associee) : "#1d4ed8";
      const links = adresses.filter((a) => {
        if (!a.val_elec) return false;
        const code = String(a.type_code || "");
        const libLow = (a.type_libelle || "").toLocaleLowerCase("fr");
        if (code === "11" || libLow.includes("téléphone") || libLow.includes("telephone")) return false;
        return true;
      });
      const postalAdresses = (() => {
        const raw = adresses.filter((a) => a.adresse_text && a.adresse_text.trim());
        const byPriority = (codes) => {
          const seen = new Set();
          const out = [];
          for (const a of raw) {
            if (!codes.includes(String(a.type_code || ""))) continue;
            const text = a.adresse_text.trim().replace(/\s+/g, " ");
            const key = text.toLocaleLowerCase("fr");
            if (seen.has(key)) continue;
            seen.add(key);
            out.push({ ...a, adresse_text: text });
          }
          return out;
        };
        const circo = byPriority(["2"]);
        if (circo.length) return circo;
        const paris = byPriority(["1"]);
        if (paris.length) return paris;
        return byPriority(["0"]);
      })();
      const hasTerritoire = depMandat && depMandat.num_departement && depMandat.num_circo;

      const commTypeLabel = (t) => {
        switch (t) {
          case "COMPER": return "Permanente";
          case "CNPS": return "Spéciale";
          case "CNPE": return "Enquête";
          case "COMNL": return "Commission";
          default: return t || "Commission";
        }
      };
      const MIN_COMM_DURATION_MS = 30 * 24 * 60 * 60 * 1000;
      const commRoleRank = (role) => {
        const r = (role || "").toLocaleLowerCase("fr").trim();
        if (!r || r === "membre") return 0;
        if (r.includes("vice-président") || r.includes("vice-president")) return 3;
        if (r.includes("président") || r.includes("president")) return 4;
        if (r.includes("rapporteur")) return 3;
        if (r.includes("secrétaire") || r.includes("secretaire")) return 2;
        return 1;
      };
      const commDatesOverlap = (a, b) => {
        const aStart = a.date_debut ? new Date(a.date_debut).getTime() : -Infinity;
        const aEnd = a.date_fin ? new Date(a.date_fin).getTime() : Infinity;
        const bStart = b.date_debut ? new Date(b.date_debut).getTime() : -Infinity;
        const bEnd = b.date_fin ? new Date(b.date_fin).getTime() : Infinity;
        if (Number.isNaN(aStart) || Number.isNaN(aEnd) || Number.isNaN(bStart) || Number.isNaN(bEnd)) {
          return false;
        }
        return aStart <= bEnd && bStart <= aEnd;
      };
      const commMandatsFiltered = mandats.filter((m) => {
        if (m.type_organe !== "COMPER" && m.type_organe !== "CNPS" && m.type_organe !== "CNPE" && m.type_organe !== "COMNL") {
          return false;
        }
        if (m.date_debut && m.date_fin) {
          const start = new Date(m.date_debut).getTime();
          const end = new Date(m.date_fin).getTime();
          if (!Number.isNaN(start) && !Number.isNaN(end) && end - start < MIN_COMM_DURATION_MS) {
            return false;
          }
        }
        return true;
      });
      const commMandats = commMandatsFiltered.filter((m) => {
        const myRank = commRoleRank(m.lib_qualite);
        return !commMandatsFiltered.some((other) =>
          other !== m &&
          other.organe_uid === m.organe_uid &&
          commDatesOverlap(m, other) &&
          commRoleRank(other.lib_qualite) > myRank
        );
      });
      const commActuelles = commMandats.filter((m) => !m.date_fin);
      const commHistorique = commMandats.filter((m) => !!m.date_fin);
      const commRoleBadgeClass = (role) => {
        const r = (role || "").toLocaleLowerCase("fr");
        if (r.includes("président") || r.includes("president") || r.includes("rapporteur")) return "badge-adopte";
        if (r.includes("secrétaire") || r.includes("secretaire")) return "badge-abst";
        return "badge-neutral";
      };
      const renderCommItem = (m) => {
        const label = m.organe_libelle || m.organe_abrev || m.organe_uid;
        const dates = m.date_fin
          ? `${m.date_debut ? `Du ${fmtDate(m.date_debut)} ` : ""}au ${fmtDate(m.date_fin)}`
          : (m.date_debut ? `Depuis le ${fmtDate(m.date_debut)}` : "");
        return `
          <div class="comm-item">
            <div class="comm-title">${esc(label)}</div>
            <div class="meta-row">
              <span class="badge ${m.type_organe === "COMPER" ? "badge-blue" : "badge-neutral"}">${esc(commTypeLabel(m.type_organe))}</span>
              ${m.lib_qualite ? `<span class="badge ${commRoleBadgeClass(m.lib_qualite)}">${esc(m.lib_qualite)}</span>` : ""}
              ${dates ? `<span>${esc(dates)}</span>` : ""}
            </div>
          </div>
        `;
      };

      const contactIcons = {
        mail: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg>`,
        phone: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1 1 .4 1.9.7 2.8a2 2 0 0 1-.5 2.1L8.1 9.9a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.4c.9.3 1.8.6 2.8.7a2 2 0 0 1 1.7 2Z"/></svg>`,
        fax: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9V3h12v6"/><rect x="3" y="9" width="18" height="8" rx="2"/><path d="M6 14h12v7H6z"/></svg>`,
        web: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18"/><path d="M12 3a14 14 0 0 0 0 18"/></svg>`,
        x: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4l16 16"/><path d="M20 4 4 20"/></svg>`,
        facebook: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M14 9h3V5h-3a4 4 0 0 0-4 4v3H7v4h3v5h4v-5h3l1-4h-4V9a1 1 0 0 1 1-1Z"/></svg>`,
        instagram: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="5"/><circle cx="12" cy="12" r="4"/><circle cx="17.5" cy="6.5" r="0.8" fill="currentColor" stroke="none"/></svg>`,
        linkedin: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 11v5"/><path d="M8 8v.01"/><path d="M12 16v-5"/><path d="M12 13a2 2 0 0 1 4 0v3"/></svg>`,
        address: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M20 10c0 5-8 12-8 12S4 15 4 10a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/></svg>`,
      };

      const formatPostalAddress = (a) => {
        const text = (a.adresse_text || "").trim();
        const code = String(a.type_code || "");
        const label = code === "2"
          ? "Adresse (permanence en circonscription)"
          : (code === "1" ? "Adresse (Paris / Île-de-France)" : "Adresse officielle");
        const href = `https://www.openstreetmap.org/search?query=${encodeURIComponent(text)}`;
        return `
          <div class="contact-item">
            <span class="contact-icon" aria-hidden="true">${contactIcons.address}</span>
            <div class="contact-body">
              <span class="contact-label">${esc(label)}</span>
              <a class="contact-value contact-value-wrap" href="${esc(href)}" target="_blank" rel="noopener">${esc(text)}</a>
            </div>
          </div>
        `;
      };

      const formatContactItem = (a) => {
        const raw = (a.val_elec || "").trim();
        const code = String(a.type_code || "");
        const lib = (a.type_libelle || "").trim();
        const libLow = lib.toLocaleLowerCase("fr");
        const isHttp = /^https?:\/\//i.test(raw);
        let label = lib || code || "Contact";
        let icon = contactIcons.web;
        let href = null;
        let display = raw;
        let external = true;

        if (code === "15" || libLow === "mèl" || libLow === "mel" || libLow === "mail" || raw.includes("@") && !raw.startsWith("@") && !raw.includes("/")) {
          label = "Mail";
          icon = contactIcons.mail;
          href = `mailto:${raw}`;
          external = false;
        } else if (code === "11" || libLow.includes("téléphone") || libLow.includes("telephone")) {
          label = "Téléphone";
          icon = contactIcons.phone;
          const tel = raw.replace(/[^\d+]/g, "");
          href = tel ? `tel:${tel}` : null;
          external = false;
        } else if (code === "12" || libLow.includes("télécopie") || libLow.includes("fax")) {
          label = "Fax";
          icon = contactIcons.fax;
          href = null;
          external = false;
        } else if (code === "24" || libLow.includes("twitter")) {
          label = "X (Twitter)";
          icon = contactIcons.x;
          if (isHttp) {
            href = raw;
          } else {
            const handle = raw.replace(/^[@/]+/, "").replace(/\s+/g, "");
            if (handle) {
              href = `https://x.com/${encodeURIComponent(handle)}`;
              display = `@${handle}`;
            }
          }
        } else if (code === "25" || libLow.includes("facebook")) {
          label = "Facebook";
          icon = contactIcons.facebook;
          if (isHttp) {
            href = raw;
          } else {
            const path = raw.replace(/^\/+/, "");
            if (path) {
              href = `https://www.facebook.com/${path.split("/").map(encodeURIComponent).join("/")}`;
              display = path;
            }
          }
        } else if (code === "29" || libLow.includes("instagram")) {
          label = "Instagram";
          icon = contactIcons.instagram;
          if (isHttp) {
            href = raw;
          } else {
            const handle = raw.replace(/^[@/]+/, "").replace(/\s+/g, "");
            if (handle) {
              href = `https://www.instagram.com/${encodeURIComponent(handle)}`;
              display = `@${handle}`;
            }
          }
        } else if (code === "30" || libLow.includes("linkedin")) {
          label = "LinkedIn";
          icon = contactIcons.linkedin;
          if (isHttp) {
            href = raw;
          } else {
            const path = raw.replace(/^\/+/, "").replace(/^in\/@?/i, "in/");
            if (path) {
              href = `https://www.linkedin.com/${path}`;
              display = path;
            }
          }
        } else if (code === "22" || libLow.includes("site internet")) {
          label = "Site web";
          icon = contactIcons.web;
          href = isHttp ? raw : (/\./.test(raw) && !/\s/.test(raw) ? `https://${raw}` : null);
          display = raw.replace(/^https?:\/\/(www\.)?/i, "").replace(/\/$/, "");
        } else if (code === "23" || libLow.includes("sénateur")) {
          label = "Fiche Sénat";
          icon = contactIcons.web;
          href = isHttp ? raw : (/\./.test(raw) && !/\s/.test(raw) ? `https://${raw}` : null);
        } else if (isHttp) {
          href = raw;
        }

        const valueHtml = href
          ? `<a class="contact-value" href="${esc(href)}"${external ? ` target="_blank" rel="noopener"` : ""}>${esc(display)}</a>`
          : `<span class="contact-value">${esc(display)}</span>`;
        return `
          <div class="contact-item">
            <span class="contact-icon" aria-hidden="true">${icon}</span>
            <div class="contact-body">
              <span class="contact-label">${esc(label)}</span>
              ${valueHtml}
            </div>
          </div>
        `;
      };

      const contactDedupeKey = (a) => {
        const raw = (a.val_elec || "").trim();
        const code = String(a.type_code || "");
        const libLow = (a.type_libelle || "").toLocaleLowerCase("fr");
        if (code === "15" || libLow === "mèl" || libLow === "mel" || libLow === "mail" || (raw.includes("@") && !raw.startsWith("@") && !raw.includes("/"))) {
          return `mail:${raw.toLocaleLowerCase("fr")}`;
        }
        if (code === "11" || libLow.includes("téléphone") || libLow.includes("telephone")) {
          const digits = raw.replace(/[^\d+]/g, "").replace(/^(\+33|0033)/, "0");
          return `tel:${digits || raw.toLocaleLowerCase("fr")}`;
        }
        if (code === "12" || libLow.includes("télécopie") || libLow.includes("fax")) {
          const digits = raw.replace(/[^\d+]/g, "").replace(/^(\+33|0033)/, "0");
          return `fax:${digits || raw.toLocaleLowerCase("fr")}`;
        }
        if (code === "24" || libLow.includes("twitter")) {
          const h = raw.toLocaleLowerCase("fr")
            .replace(/^https?:\/\/(www\.)?(twitter|x)\.com\//, "")
            .replace(/^[@/]+/, "")
            .replace(/\/+$/, "")
            .replace(/\s+/g, "");
          return `x:${h}`;
        }
        if (code === "25" || libLow.includes("facebook")) {
          const p = raw.toLocaleLowerCase("fr")
            .replace(/^https?:\/\/(www\.|m\.)?facebook\.com\//, "")
            .replace(/^\/+/, "")
            .replace(/\/+$/, "");
          return `fb:${p}`;
        }
        if (code === "29" || libLow.includes("instagram")) {
          const h = raw.toLocaleLowerCase("fr")
            .replace(/^https?:\/\/(www\.)?instagram\.com\//, "")
            .replace(/^[@/]+/, "")
            .replace(/\/+$/, "")
            .replace(/\s+/g, "");
          return `ig:${h}`;
        }
        if (code === "30" || libLow.includes("linkedin")) {
          const p = raw.toLocaleLowerCase("fr")
            .replace(/^https?:\/\/([a-z]{2}\.)?(www\.)?linkedin\.com\//, "")
            .replace(/^\/+/, "")
            .replace(/^in\/@?/, "in/")
            .replace(/\/+$/, "");
          return `li:${p}`;
        }
        if (code === "22" || code === "23" || /^https?:\/\//i.test(raw)) {
          const u = raw.toLocaleLowerCase("fr")
            .replace(/^https?:\/\/(www\.)?/, "")
            .replace(/\/+$/, "");
          return `web:${u}`;
        }
        return `${code}:${raw.toLocaleLowerCase("fr")}`;
      };
      const uniqueLinks = (() => {
        const byKey = new Map();
        for (const a of links) {
          const k = contactDedupeKey(a);
          if (!byKey.has(k)) {
            byKey.set(k, a);
            continue;
          }
          // Prefer formatted phone numbers (with spaces/dots) over raw digits
          if (k.startsWith("tel:") || k.startsWith("fax:")) {
            const cur = (byKey.get(k).val_elec || "").trim();
            const nxt = (a.val_elec || "").trim();
            if (/^\d+$/.test(cur) && !/^\d+$/.test(nxt)) {
              byKey.set(k, a);
            }
          }
        }
        return Array.from(byKey.values());
      })();

      const html = `
        <div class="card" style="margin-bottom:14px">
          <div class="depute-drawer-hero">
            ${deputeAvatar(act.photo_url, act.prenom, act.nom, "lg")}
            <div class="depute-drawer-hero-info">
              <div class="depute-drawer-name">${esc(fullName)}</div>
              <div class="depute-meta">
                ${depMandat && depMandat.departement ? `<div><strong>Circonscription :</strong> ${esc(depMandat.departement)}${depMandat.num_circo ? ` (${esc(depMandat.num_circo)}e circo.)` : ""}</div>` : ""}
                ${gpMandat ? `<div><strong>Groupe :</strong> <span class="group-dot" style="background:${highlightColor};margin-right:5px;vertical-align:middle"></span>${esc(gpMandat.organe_libelle || gpMandat.organe_abrev || "Groupe")}</div>` : ""}
                ${act.profession ? `<div><strong>Profession :</strong> ${esc(act.profession)}</div>` : ""}
                ${act.date_naissance ? `<div><strong>Naissance :</strong> ${fmtDate(act.date_naissance)}${act.ville_naissance ? ` à ${esc(act.ville_naissance)}` : ""}</div>` : ""}
              </div>
              <div class="meta-row" style="margin-top:8px">
                ${depMandat && !depMandat.date_fin ? `<span class="badge badge-adopte">En fonction</span>` : ""}
              </div>
            </div>
          </div>
          <div style="margin-top:10px;display:flex;flex-wrap:wrap;gap:6px">
            ${act.uri_hatvp
              ? `<a class="chip" href="${esc(act.uri_hatvp)}" target="_blank" rel="noopener">Déclaration HATVP ↗</a>`
              : `<span class="chip" style="cursor:default;color:var(--ink-muted)">Déclaration HATVP non publiée</span>`}
            <button type="button" class="chip" data-open-api="get-acteur" data-api-uid="${esc(act.uid)}">Voir en JSON</button>
          </div>
        </div>

        ${hasTerritoire ? `
          <div class="card" id="depute-geo-card" style="margin-bottom:14px;--geo-color:${highlightColor}">
            <h3>Territoire : ${esc(depMandat.departement || depMandat.num_departement)} (${esc(depMandat.num_circo)}e circonscription)</h3>
            <div class="loading-block" style="padding:18px">Chargement des cartes et des communes…</div>
          </div>
        ` : ""}

        ${stats ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Activité sur la ${leg}e législature</h3>
            <div class="meter-row">
              <span>Présence aux votes</span>
              <div class="meter-track" style="--marker-color:${highlightColor}">
                <div class="meter-fill" style="width:${Math.min(100, stats.taux_participation || 0)}%"></div>
                ${typeof stats.moyenne_assemblee_participation === "number" ? `<span class="meter-marker meter-marker-assemblee" style="left:${Math.min(100, Math.max(0, stats.moyenne_assemblee_participation))}%" title="Moyenne Assemblée : ${fmtPct(stats.moyenne_assemblee_participation)}"></span>` : ""}
                ${typeof stats.moyenne_groupe_participation === "number" ? `<span class="meter-marker meter-marker-groupe" style="left:${Math.min(100, Math.max(0, stats.moyenne_groupe_participation))}%" title="Moyenne ${esc(stats.groupe_abrev || "groupe")} : ${fmtPct(stats.moyenne_groupe_participation)}"></span>` : ""}
              </div>
              <span class="meter-val">${fmtPct(stats.taux_participation)}</span>
            </div>
            ${(typeof stats.moyenne_assemblee_participation === "number" || typeof stats.moyenne_groupe_participation === "number") ? `
              <div class="meter-compare-legend">
                ${typeof stats.moyenne_groupe_participation === "number" ? `<span class="meter-compare-item"><span class="meter-compare-swatch" style="background:${highlightColor}"></span>Moy. ${esc(stats.groupe_abrev || "groupe")} : <strong>${fmtPct(stats.moyenne_groupe_participation)}</strong></span>` : ""}
                ${typeof stats.moyenne_assemblee_participation === "number" ? `<span class="meter-compare-item"><span class="meter-compare-swatch" style="background:#334155"></span>Moy. Assemblée : <strong>${fmtPct(stats.moyenne_assemblee_participation)}</strong></span>` : ""}
              </div>
            ` : ""}
            <div class="meter-row">
              <span>Loyauté au groupe</span>
              <div class="meter-track"><div class="meter-fill" style="width:${Math.min(100, stats.taux_loyaute || 0)}%;background:#0f766e"></div></div>
              <span class="meter-val">${fmtPct(stats.taux_loyaute)}</span>
            </div>
            <div class="grid-3" style="margin-top:14px">
              <div style="background:var(--bg);padding:10px;border-radius:9px">
                <div class="kpi-value" style="font-size:1.3rem">${stats.nb_amendements || 0}</div>
                <div class="kpi-label">Amendements (${stats.nb_amendements_adoptes || 0} adoptés)</div>
                ${(typeof stats.moyenne_groupe_amendements === "number" || typeof stats.moyenne_assemblee_amendements === "number") ? `
                  <div class="kpi-compare">
                    ${typeof stats.moyenne_groupe_amendements === "number" ? `<span>Moy. ${esc(stats.groupe_abrev || "groupe")} : <strong>${fmtNum(stats.moyenne_groupe_amendements)}</strong></span>` : ""}
                    ${typeof stats.moyenne_assemblee_amendements === "number" ? `<span>Moy. Assemblée : <strong>${fmtNum(stats.moyenne_assemblee_amendements)}</strong></span>` : ""}
                  </div>
                ` : ""}
              </div>
              <div style="background:var(--bg);padding:10px;border-radius:9px">
                <div class="kpi-value" style="font-size:1.3rem">${(stats.nb_qg || 0) + (stats.nb_qe || 0) + (stats.nb_qosd || 0)}</div>
                <div class="kpi-label">Questions (${stats.nb_qg || 0} orales, ${stats.nb_qe || 0} écrites)</div>
                ${(typeof stats.moyenne_groupe_questions === "number" || typeof stats.moyenne_assemblee_questions === "number") ? `
                  <div class="kpi-compare">
                    ${typeof stats.moyenne_groupe_questions === "number" ? `<span>Moy. ${esc(stats.groupe_abrev || "groupe")} : <strong>${fmtNum(stats.moyenne_groupe_questions)}</strong></span>` : ""}
                    ${typeof stats.moyenne_assemblee_questions === "number" ? `<span>Moy. Assemblée : <strong>${fmtNum(stats.moyenne_assemblee_questions)}</strong></span>` : ""}
                  </div>
                ` : ""}
              </div>
              <div style="background:var(--bg);padding:10px;border-radius:9px">
                <div class="kpi-value" style="font-size:1.3rem">${stats.nb_interventions || 0}</div>
                <div class="kpi-label">Prises de parole</div>
                ${(typeof stats.moyenne_groupe_interventions === "number" || typeof stats.moyenne_assemblee_interventions === "number") ? `
                  <div class="kpi-compare">
                    ${typeof stats.moyenne_groupe_interventions === "number" ? `<span>Moy. ${esc(stats.groupe_abrev || "groupe")} : <strong>${fmtNum(stats.moyenne_groupe_interventions)}</strong></span>` : ""}
                    ${typeof stats.moyenne_assemblee_interventions === "number" ? `<span>Moy. Assemblée : <strong>${fmtNum(stats.moyenne_assemblee_interventions)}</strong></span>` : ""}
                  </div>
                ` : ""}
              </div>
            </div>
          </div>
        ` : ""}

        <div class="card" style="margin-bottom:14px">
          <h3>Derniers votes publics</h3>
          ${votes.length ? `
            <div class="list-stack">
              ${votes.map((v) => {
                const pos = positionLabel(v.position);
                const rebel = v.groupe_position_maj && v.position && v.position !== v.groupe_position_maj && v.position !== "nonVotant";
                return `
                  <div style="padding:9px 0;border-bottom:1px solid var(--surface-alt);cursor:pointer" data-open-scrutin="${esc(v.scrutin_uid)}">
                    <div class="meta-row">
                      <span class="badge ${pos.cls}">${pos.label}</span>
                      ${rebel ? `<span class="badge badge-abst" title="Position majoritaire du groupe : ${esc(v.groupe_position_maj)}">Vote différent du groupe</span>` : ""}
                      <span>${fmtDate(v.date_scrutin)}</span>
                      <span>Scrutin n°${v.numero}</span>
                    </div>
                    <div style="font-size:0.88rem;margin-top:4px">${esc(v.titre)}</div>
                  </div>
                `;
              }).join("")}
            </div>
          ` : `<div class="depute-meta">Aucun vote enregistré sur cette législature.</div>`}
        </div>

        ${commMandats.length ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Commissions${commActuelles.length ? ` (${commActuelles.length} en cours)` : ""}</h3>
            ${commActuelles.length
              ? `<div>${commActuelles.map(renderCommItem).join("")}</div>`
              : `<div class="depute-meta" style="margin-bottom:6px">Aucune commission actuellement en cours.</div>`}
            ${commHistorique.length ? `
              <details class="comm-history-toggle" ${commActuelles.length ? "" : "open"}>
                <summary>Historique (${commHistorique.length} mandat${commHistorique.length > 1 ? "s" : ""} terminé${commHistorique.length > 1 ? "s" : ""})</summary>
                <div style="margin-top:4px">${commHistorique.map(renderCommItem).join("")}</div>
              </details>
            ` : ""}
          </div>
        ` : ""}

        ${collabs.length ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Collaborateurs parlementaires (${collabs.length})</h3>
            <div style="display:flex;flex-wrap:wrap;gap:6px">
              ${collabs.slice(0, 30).map((c) => `<span class="chip" style="cursor:default">${esc(c.prenom)} ${esc(c.nom)}</span>`).join("")}
            </div>
          </div>
        ` : ""}

        ${(uniqueLinks.length || postalAdresses.length) ? `
          <div class="card">
            <h3>Contacts publics</h3>
            <div class="contact-list">
              ${postalAdresses.slice(0, 3).map(formatPostalAddress).join("")}
              ${uniqueLinks.slice(0, 12).map(formatContactItem).join("")}
            </div>
          </div>
        ` : ""}
      `;

      openDrawer("", "Fiche député", html);
      if (hasTerritoire) {
        loadDeputeGeoCard(depMandat.num_departement, depMandat.num_circo, depMandat.departement, highlightColor);
      }
    } catch (err) {
      openDrawer("Fiche député", "Erreur", `<div class="error-block">Impossible de charger cette fiche : ${esc(err.message)}</div>`);
    }
  }

  async function openScrutinDrawer(uid) {
    openDrawer("Scrutin public", "Chargement…", `<div class="loading-block">Chargement du scrutin et des votes par groupe…</div>`);
    try {
      const [detailRes, votesRes] = await Promise.all([
        apiGet(`/v0/scrutins/${encodeURIComponent(uid)}`),
        apiGet(`/v0/scrutins/${encodeURIComponent(uid)}/votes`).catch(() => null),
      ]);
      const s = detailRes.data.scrutin || {};
      const dossiers = detailRes.data.dossiers || [];
      const votes = (votesRes && votesRes.data && votesRes.data.data) || [];

      // Group breakdown
      const byGroup = new Map();
      for (const v of votes) {
        const key = v.groupe_abrev || v.groupe_uid || "Non-inscrits";
        if (!byGroup.has(key)) byGroup.set(key, { name: key, uid: v.groupe_uid, pour: 0, contre: 0, abst: 0, nv: 0 });
        const g = byGroup.get(key);
        if (v.position === "pour") g.pour++;
        else if (v.position === "contre") g.contre++;
        else if (v.position === "abstention") g.abst++;
        else g.nv++;
      }
      const groupRows = Array.from(byGroup.values()).sort((a, b) => (b.pour + b.contre + b.abst) - (a.pour + a.contre + a.abst));

      const html = `
        <div class="card" style="margin-bottom:14px">
          <div class="meta-row" style="margin-bottom:8px">
            ${sortBadge(s.sort_code)}
            <span class="code-inline">${esc(s.uid)}</span>
            <span>${fmtDate(s.date_scrutin)}</span>
            <span>Scrutin n°${s.numero}</span>
          </div>
          ${s.objet ? `<p style="margin:0 0 10px;font-size:0.94rem">${esc(s.objet)}</p>` : ""}
          ${s.demandeur ? `<div class="depute-meta" style="margin-bottom:10px"><strong>Demandé par :</strong> ${esc(s.demandeur)}</div>` : ""}
          ${renderVoteBar(s.pour, s.contre, s.abstentions, s.non_votants, true)}
          <div class="meta-row" style="margin-top:10px">
            <span>Votants : <strong>${s.nombre_votants || 0}</strong></span>
            <span>Exprimés : <strong>${s.suffrages_exprimes || 0}</strong></span>
            ${s.nbr_suffrages_requis ? `<span>Majorité requise : <strong>${s.nbr_suffrages_requis}</strong></span>` : ""}
            <button type="button" class="chip" data-open-api="get-scrutin" data-api-uid="${esc(s.uid)}">Voir en JSON</button>
          </div>
        </div>

        ${dossiers.length ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Loi associée</h3>
            ${dossiers.map((d) => `
              <div style="cursor:pointer;padding:6px 0" data-open-dossier="${esc(d.uid)}">
                <div style="font-weight:600;color:var(--accent)">${esc(d.titre)}</div>
                <div class="depute-meta">${esc(d.procedure_libelle || "")} · <span class="code-inline">${esc(d.uid)}</span></div>
              </div>
            `).join("")}
          </div>
        ` : ""}

        ${groupRows.length ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Comment chaque groupe a voté</h3>
            <div class="list-stack" style="gap:10px">
              ${groupRows.map((g) => `
                <div>
                  <div style="display:flex;justify-content:space-between;font-size:0.86rem;font-weight:700;margin-bottom:3px">
                    <span>${esc(g.name)}</span>
                    <span style="font-weight:500;color:var(--ink-muted)">${g.pour} P · ${g.contre} C · ${g.abst} A</span>
                  </div>
                  <div class="vote-bar">
                    ${(() => {
                      const t = Math.max(1, g.pour + g.contre + g.abst + g.nv);
                      return `${g.pour ? `<div class="vb-pour" style="width:${(g.pour/t*100).toFixed(1)}%"></div>` : ""}${g.contre ? `<div class="vb-contre" style="width:${(g.contre/t*100).toFixed(1)}%"></div>` : ""}${g.abst ? `<div class="vb-abst" style="width:${(g.abst/t*100).toFixed(1)}%"></div>` : ""}${g.nv ? `<div class="vb-nv" style="width:${(g.nv/t*100).toFixed(1)}%"></div>` : ""}`;
                    })()}
                  </div>
                </div>
              `).join("")}
            </div>
          </div>
        ` : ""}

        ${votes.length ? `
          <div class="card">
            <h3>Détail nominatif (${votes.length} députés)</h3>
            <div class="table-wrap" style="max-height:360px;overflow:auto">
              <table>
                <thead><tr><th>Député</th><th>Groupe</th><th>Vote</th></tr></thead>
                <tbody>
                  ${votes.slice(0, 200).map((v) => {
                    const p = positionLabel(v.position);
                    return `
                      <tr style="cursor:pointer" data-open-depute="${esc(v.acteur_uid)}">
                        <td><strong>${esc(v.prenom)} ${esc(v.nom)}</strong></td>
                        <td>${esc(v.groupe_abrev || "—")}</td>
                        <td><span class="badge ${p.cls}">${p.label}</span></td>
                      </tr>
                    `;
                  }).join("")}
                </tbody>
              </table>
            </div>
            ${votes.length > 200 ? `<div class="depute-meta" style="margin-top:8px">Affichage limité aux 200 premiers noms. Utilisez le <a href="#api" data-open-api="list-scrutin-votes" data-api-uid="${esc(s.uid)}">testeur d'API</a> pour filtrer par groupe ou position.</div>` : ""}
          </div>
        ` : ""}
      `;
      openDrawer("Scrutin public", s.titre || s.uid, html);
    } catch (err) {
      openDrawer("Scrutin public", "Erreur", `<div class="error-block">Impossible de charger ce scrutin : ${esc(err.message)}</div>`);
    }
  }

  async function openDossierDrawer(uid) {
    openDrawer("Parcours d'une loi", "Chargement…", `<div class="loading-block">Chargement de la navette parlementaire…</div>`);
    try {
      const { data } = await apiGet(`/v0/dossiers/${encodeURIComponent(uid)}`);
      const d = data.dossier || {};
      const actes = data.actes || [];
      const docs = data.documents || [];
      const scrutins = data.scrutins || [];

      const html = `
        <div class="card" style="margin-bottom:14px">
          <div class="meta-row" style="margin-bottom:8px">
            <span class="code-inline">${esc(d.uid)}</span>
            ${d.type_dossier ? `<span class="badge badge-blue">${esc(d.type_dossier)}</span>` : ""}
            ${d.procedure_libelle ? `<span>${esc(d.procedure_libelle)}</span>` : ""}
          </div>
          <div style="display:flex;flex-wrap:wrap;gap:6px;margin-top:8px">
            ${d.senat_chemin ? `<a class="chip" href="${esc(d.senat_chemin)}" target="_blank" rel="noopener">Voir sur le Sénat ↗</a>` : ""}
            <button type="button" class="chip" data-open-api="get-dossier" data-api-uid="${esc(d.uid)}">Voir en JSON</button>
          </div>
        </div>

        <div class="card" style="margin-bottom:14px">
          <h3>Navette parlementaire (${actes.length} étapes)</h3>
          <p class="depute-meta" style="margin-top:0">Chronologie des allers-retours entre l'Assemblée nationale et le Sénat.</p>
          ${actes.length ? `
            <div class="timeline">
              ${actes.slice(0, 60).map((a) => {
                const m = navetteMeta(a.code_acte);
                return `
                  <div class="tl-item ${m.cls}">
                    <div class="meta-row">
                      <span class="badge ${m.badge}">${esc(m.stage)}</span>
                      ${a.date_acte ? `<span>${fmtDate(a.date_acte)}</span>` : ""}
                    </div>
                    <div class="tl-title">${esc(a.libelle_canonique || a.libelle_court || a.code_acte)}</div>
                    ${a.code_acte ? `<div class="tl-sub">Code : ${esc(a.code_acte)}</div>` : ""}
                  </div>
                `;
              }).join("")}
            </div>
          ` : `<div class="depute-meta">Aucune étape enregistrée pour ce dossier.</div>`}
        </div>

        ${scrutins.length ? `
          <div class="card" style="margin-bottom:14px">
            <h3>Votes publics liés (${scrutins.length})</h3>
            <div class="list-stack">
              ${scrutins.map((s) => `
                <div style="padding:8px 0;border-bottom:1px solid var(--surface-alt);cursor:pointer" data-open-scrutin="${esc(s.uid)}">
                  <div class="meta-row">${sortBadge(s.sort_code)} <span>${fmtDate(s.date_scrutin)}</span> <span>Scrutin n°${s.numero}</span></div>
                  <div style="font-size:0.88rem;font-weight:600;margin:4px 0">${esc(s.titre)}</div>
                  ${renderVoteBar(s.pour, s.contre, s.abstentions, 0)}
                </div>
              `).join("")}
            </div>
          </div>
        ` : ""}

        ${docs.length ? `
          <div class="card">
            <h3>Textes, rapports et avis (${docs.length})</h3>
            <div class="list-stack">
              ${docs.slice(0, 30).map((doc) => `
                <div style="padding:7px 0;border-bottom:1px solid var(--surface-alt)">
                  <div style="font-weight:600;font-size:0.88rem">${esc(doc.titre_principal || doc.titre_court || doc.uid)}</div>
                  <div class="meta-row" style="margin-top:3px">
                    <span>${esc(doc.classification_libelle || doc.type_document || "")}</span>
                    ${doc.date_depot ? `<span>${fmtDate(doc.date_depot)}</span>` : ""}
                    <a href="https://www.assemblee-nationale.fr/dyn/opendata/${encodeURIComponent(doc.uid)}.html" target="_blank" rel="noopener">Lire le texte ↗</a>
                  </div>
                </div>
              `).join("")}
            </div>
          </div>
        ` : ""}
      `;
      openDrawer("Parcours d'une loi", d.titre || d.uid, html);
    } catch (err) {
      openDrawer("Parcours d'une loi", "Erreur", `<div class="error-block">Impossible de charger cette loi : ${esc(err.message)}</div>`);
    }
  }

  // --- Views ---
  async function renderAccueil(app) {
    app.innerHTML = `
      <section class="hero">
        <h1>Comprendre l'Assemblée nationale, sans jargon</h1>
        <p>Explorez les députés, leurs votes, le parcours des lois et les proximités entre groupes politiques — ou testez directement l'API REST officielle.</p>
        <form class="hero-search" id="hero-search-form">
          <select id="hero-search-type" aria-label="Type de recherche">
            <option value="deputes">Un député</option>
            <option value="votes">Un vote</option>
            <option value="lois">Une loi</option>
          </select>
          <input type="search" id="hero-search-q" placeholder="Ex : Arnault, Mayotte, fin de vie…" />
          <button type="submit" class="btn btn-primary btn-lg">Rechercher</button>
        </form>
        <div class="hero-examples">
          <span>Exemples :</span>
          <button type="button" class="chip" data-quick="deputes:Arnault">Député « Arnault »</button>
          <button type="button" class="chip" data-quick="votes:retraite">Votes « retraite »</button>
          <button type="button" class="chip" data-quick="lois:fin de vie">Loi « fin de vie »</button>
          <a href="#api" class="chip">⚡ Ouvrir le testeur d'API</a>
        </div>
      </section>

      <div class="grid-4" id="home-kpis">
        <div class="card card-clickable" onclick="location.hash='#deputes'">
          <div class="kpi-value" id="kpi-groupes">—</div>
          <div class="kpi-label">Groupes politiques</div>
        </div>
        <div class="card card-clickable" onclick="location.hash='#votes'">
          <div class="kpi-value" id="kpi-scrutin">—</div>
          <div class="kpi-label">Dernier scrutin public</div>
        </div>
        <div class="card card-clickable" onclick="location.hash='#lois'">
          <div class="kpi-value">14e–17e</div>
          <div class="kpi-label">Législatures couvertes</div>
        </div>
        <div class="card card-clickable" onclick="location.hash='#api'">
          <div class="kpi-value">15+</div>
          <div class="kpi-label">Endpoints REST /v0</div>
        </div>
      </div>

      <div class="grid-2" style="margin-top:20px">
        <div class="card">
          <div style="display:flex;justify-content:space-between;align-items:baseline;margin-bottom:10px">
            <h2 style="margin:0">Derniers votes publics</h2>
            <a href="#votes">Tout voir →</a>
          </div>
          <div id="home-votes"><div class="loading-block">Chargement…</div></div>
        </div>

        <div class="card">
          <div style="display:flex;justify-content:space-between;align-items:baseline;margin-bottom:10px">
            <h2 style="margin:0">Top présence aux votes</h2>
            <a href="#deputes">Explorer →</a>
          </div>
          <div id="home-ranking"><div class="loading-block">Chargement…</div></div>
        </div>
      </div>

      <div class="section-title">
        <h2>Groupes politiques</h2>
        <a href="#groupes">Voir qui vote avec qui →</a>
      </div>
      <div class="card" id="home-groups"><div class="loading-block">Chargement…</div></div>
    `;

    $("#hero-search-form").addEventListener("submit", (e) => {
      e.preventDefault();
      const type = $("#hero-search-type").value;
      const q = $("#hero-search-q").value.trim();
      state[type].q = q;
      state[type].cursor = null;
      location.hash = `#${type}`;
    });

    $$("[data-quick]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const [type, q] = btn.dataset.quick.split(":");
        state[type].q = q;
        state[type].cursor = null;
        location.hash = `#${type}`;
      });
    });

    const leg = state.legislature === "0" ? "17" : state.legislature;
    const [gRes, vRes, rRes] = await Promise.allSettled([
      loadGroupes(leg),
      apiGet("/v0/scrutins", { legislature: leg, limit: 4 }),
      apiGet("/v0/stats/classements", { legislature: leg, metrique: "participation", limit: 6 }),
    ]);

    if (gRes.status === "fulfilled") {
      const gs = gRes.value;
      $("#kpi-groupes").textContent = gs.length || "—";
      $("#home-groups").innerHTML = gs.length
        ? `<div style="display:flex;flex-wrap:wrap;gap:8px">${gs.map((g) => `
            <button type="button" class="group-badge" style="cursor:pointer;padding:7px 12px" data-goto-groupe="${esc(g.uid)}">
              <span class="group-dot" style="background:${safeColor(g.couleur_associee)}"></span>
              <strong>${esc(g.libelle_abrev || g.libelle)}</strong>
              <span style="font-weight:400;color:var(--ink-muted)">${esc(g.libelle)}</span>
            </button>
          `).join("")}</div>`
        : `<div class="depute-meta">Aucun groupe retourné pour cette législature.</div>`;
    } else {
      $("#home-groups").innerHTML = `<div class="error-block">API injoignable. Vérifiez le serveur en haut à droite.</div>`;
    }

    if (vRes.status === "fulfilled") {
      const list = (vRes.value.data && vRes.value.data.data) || [];
      if (list[0]) $("#kpi-scrutin").textContent = `n°${list[0].numero}`;
      $("#home-votes").innerHTML = list.length
        ? list.map((s) => `
            <div style="padding:10px 0;border-bottom:1px solid var(--surface-alt);cursor:pointer" data-open-scrutin="${esc(s.uid)}">
              <div class="meta-row">${sortBadge(s.sort_code)} <span>${fmtDate(s.date_scrutin)}</span></div>
              <div style="font-weight:600;font-size:0.9rem;margin:5px 0">${esc(s.titre)}</div>
              ${renderVoteBar(s.pour, s.contre, s.abstentions, s.non_votants)}
            </div>
          `).join("")
        : `<div class="depute-meta">Aucun scrutin trouvé.</div>`;
    } else {
      $("#home-votes").innerHTML = `<div class="error-block">${esc(vRes.reason.message)}</div>`;
    }

    if (rRes.status === "fulfilled") {
      const list = (rRes.value.data && rRes.value.data.data) || [];
      $("#home-ranking").innerHTML = list.length
        ? list.map((r) => `
            <div class="meter-row" style="cursor:pointer" data-open-depute="${esc(r.acteur_uid)}">
              <span style="font-size:0.86rem;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">
                <strong>${esc(r.prenom)} ${esc(r.nom)}</strong>
                ${r.groupe_abrev ? `<span style="color:var(--ink-muted)"> (${esc(r.groupe_abrev)})</span>` : ""}
              </span>
              <div class="meter-track"><div class="meter-fill" style="width:${Math.min(100, r.taux_participation || 0)}%"></div></div>
              <span class="meter-val">${fmtPct(r.taux_participation)}</span>
            </div>
          `).join("")
        : `<div class="depute-meta">Aucune statistique disponible.</div>`;
    } else {
      $("#home-ranking").innerHTML = `<div class="error-block">${esc(rRes.reason.message)}</div>`;
    }
  }

  async function renderDeputes(app) {
    const groupes = await loadGroupes();
    const d = state.deputes;
    app.innerHTML = `
      <div class="page-header">
        <h1>Députés</h1>
        <p>Trouvez un député par son nom, son département ou son groupe politique. Cliquez sur sa carte pour voir sa présence, ses votes et ses collaborateurs.</p>
      </div>

      <form class="filters" id="dep-filters">
        <div class="field" style="flex:2 1 220px">
          <label for="dep-q">Nom ou prénom</label>
          <input id="dep-q" type="search" value="${esc(d.q)}" placeholder="Ex : Arnault, Marie…" />
        </div>
        <div class="field" style="max-width:130px">
          <label for="dep-dept">Département</label>
          <input id="dep-dept" type="text" value="${esc(d.departement)}" placeholder="75, 84, 2A…" />
        </div>
        <div class="field">
          <label for="dep-groupe">Groupe politique</label>
          <select id="dep-groupe">
            <option value="">Tous les groupes</option>
            ${groupes.map((g) => `<option value="${esc(g.uid)}" ${d.groupe_uid === g.uid ? "selected" : ""}>${esc(g.libelle_abrev || g.libelle)} — ${esc(g.libelle)}</option>`).join("")}
          </select>
        </div>
        <div class="field field-check">
          <input id="dep-actif" type="checkbox" ${d.actif === "true" ? "checked" : ""} />
          <label for="dep-actif">En fonction</label>
        </div>
        <button type="submit" class="btn btn-primary">Filtrer</button>
        <button type="button" class="btn" id="dep-toggle-rank">${d.showRanking ? "Vue liste" : "Classements"}</button>
      </form>

      <div id="dep-results"><div class="loading-block">Chargement…</div></div>
    `;

    $("#dep-filters").addEventListener("submit", (e) => {
      e.preventDefault();
      d.showRanking = false;
      d.q = $("#dep-q").value.trim();
      d.departement = $("#dep-dept").value.trim();
      d.groupe_uid = $("#dep-groupe").value;
      d.actif = $("#dep-actif").checked ? "true" : "";
      d.cursor = null;
      d.items = [];
      fetchAndDrawDeputes(false);
    });

    $("#dep-toggle-rank").addEventListener("click", () => {
      d.showRanking = !d.showRanking;
      $("#dep-toggle-rank").textContent = d.showRanking ? "Vue liste" : "Classements";
      if (d.showRanking) fetchAndDrawRanking();
      else fetchAndDrawDeputes(false);
    });

    if (d.showRanking) fetchAndDrawRanking();
    else fetchAndDrawDeputes(false);
  }

  async function fetchAndDrawRanking() {
    const box = $("#dep-results");
    const d = state.deputes;
    const leg = state.legislature === "0" ? "17" : state.legislature;
    box.innerHTML = `<div class="loading-block">Chargement du classement…</div>`;
    try {
      const { data } = await apiGet("/v0/stats/classements", {
        legislature: leg,
        metrique: d.rankMetrique,
        groupe_uid: d.groupe_uid,
        limit: 50,
      });
      const rows = (data && data.data) || [];
      box.innerHTML = `
        <div class="tabs">
          <button type="button" class="tab ${d.rankMetrique === "participation" ? "active" : ""}" data-metrique="participation">Présence aux votes</button>
          <button type="button" class="tab ${d.rankMetrique === "loyaute" ? "active" : ""}" data-metrique="loyaute">Loyauté au groupe (min. 10 votes)</button>
        </div>
        <div class="card">
          ${rows.length ? rows.map((r, i) => {
            const val = d.rankMetrique === "loyaute" ? r.taux_loyaute : r.taux_participation;
            return `
              <div class="meter-row" style="grid-template-columns:36px minmax(170px,270px) 1fr 72px;cursor:pointer" data-open-depute="${esc(r.acteur_uid)}">
                <span style="color:var(--ink-soft);font-weight:700">#${i + 1}</span>
                <span class="depute-person-cell">${deputeAvatar(r.photo_url, r.prenom, r.nom, "sm")}<span><strong>${esc(r.prenom)} ${esc(r.nom)}</strong> <span style="color:var(--ink-muted);font-size:0.8rem">${esc(r.groupe_abrev || "")}</span></span></span>
                <div class="meter-track"><div class="meter-fill" style="width:${Math.min(100, val || 0)}%;${d.rankMetrique === "loyaute" ? "background:#0f766e" : ""}"></div></div>
                <span class="meter-val">${fmtPct(val)}</span>
              </div>
            `;
          }).join("") : `<div class="empty-block">Aucun résultat.</div>`}
        </div>
      `;
      $$("[data-metrique]", box).forEach((b) => b.addEventListener("click", () => {
        d.rankMetrique = b.dataset.metrique;
        fetchAndDrawRanking();
      }));
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  async function fetchAndDrawDeputes(append) {
    const box = $("#dep-results");
    const d = state.deputes;
    if (!append) box.innerHTML = `<div class="loading-block">Recherche des députés…</div>`;
    try {
      const { data } = await apiGet("/v0/deputes", {
        legislature: state.legislature,
        q: d.q,
        departement: d.departement,
        groupe_uid: d.groupe_uid,
        actif: d.actif,
        cursor: append ? d.cursor : "",
        limit: 24,
      });
      const batch = (data && data.data) || [];
      d.items = append ? d.items.concat(batch) : batch;
      d.cursor = (data && data.next_cursor) || null;

      if (!d.items.length) {
        box.innerHTML = `<div class="empty-block">Aucun député trouvé avec ces filtres. Essayez de décocher « En fonction » ou d'élargir la recherche.</div>`;
        return;
      }

      box.innerHTML = `
        <div class="grid-3">
          ${d.items.map((p) => `
            <article class="card card-clickable" data-open-depute="${esc(p.uid)}">
              <div class="depute-card-top">
                <div class="depute-identity">
                  ${deputeAvatar(p.photo_url, p.prenom, p.nom, "md")}
                  <div class="depute-name">${esc(p.prenom)} ${esc(p.nom)}</div>
                </div>
                ${p.groupe_abrev ? `<span class="group-badge"><span class="group-dot" style="background:${safeColor(p.groupe_couleur)}"></span>${esc(p.groupe_abrev)}</span>` : ""}
              </div>
              <div class="depute-meta">
                ${p.departement ? `<div>${esc(p.departement)}${p.num_circo ? ` · ${esc(p.num_circo)}e circo.` : ""}</div>` : ""}
                ${p.profession ? `<div>${esc(p.profession)}</div>` : ""}
              </div>
              <div class="meta-row" style="margin-top:10px">
                <span class="code-inline">${esc(p.uid)}</span>
                ${!p.date_fin ? `<span class="badge badge-adopte">Actif</span>` : `<span class="badge badge-neutral">Ancien mandat</span>`}
              </div>
            </article>
          `).join("")}
        </div>
        ${d.cursor ? `<div class="pagination-bar"><button type="button" class="btn" id="dep-more">Charger plus de députés</button></div>` : ""}
      `;
      const more = $("#dep-more");
      if (more) more.addEventListener("click", () => fetchAndDrawDeputes(true));
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  async function renderVotes(app) {
    const v = state.votes;
    app.innerHTML = `
      <div class="page-header">
        <h1>Votes publics (scrutins)</h1>
        <p>Un scrutin public est un vote officiel où la position de chaque député est enregistrée. Cliquez sur un vote pour voir comment chaque groupe politique a voté.</p>
      </div>
      <form class="filters" id="vote-filters">
        <div class="field" style="flex:2 1 260px">
          <label for="vote-q">Sujet / mot-clé</label>
          <input id="vote-q" type="search" value="${esc(v.q)}" placeholder='Ex : Mayotte, "fin de vie", budget…' />
        </div>
        <div class="field" style="max-width:190px">
          <label for="vote-sort">Résultat</label>
          <select id="vote-sort">
            <option value="">Tous</option>
            <option value="adopté" ${v.sort_code === "adopté" ? "selected" : ""}>Adopté</option>
            <option value="rejeté" ${v.sort_code === "rejeté" ? "selected" : ""}>Rejeté</option>
          </select>
        </div>
        <button type="submit" class="btn btn-primary">Rechercher</button>
      </form>
      <div id="vote-results"><div class="loading-block">Chargement…</div></div>
    `;
    $("#vote-filters").addEventListener("submit", (e) => {
      e.preventDefault();
      v.q = $("#vote-q").value.trim();
      v.sort_code = $("#vote-sort").value;
      v.cursor = null;
      v.items = [];
      fetchAndDrawVotes(false);
    });
    fetchAndDrawVotes(false);
  }

  async function fetchAndDrawVotes(append) {
    const box = $("#vote-results");
    const v = state.votes;
    if (!append) box.innerHTML = `<div class="loading-block">Chargement des votes…</div>`;
    try {
      const { data } = await apiGet("/v0/scrutins", {
        legislature: state.legislature,
        q: v.q,
        sort_code: v.sort_code,
        cursor_numero: append ? v.cursor : "",
        limit: 20,
      });
      const batch = (data && data.data) || [];
      v.items = append ? v.items.concat(batch) : batch;
      v.cursor = (data && data.next_cursor_numero) || null;
      if (!v.items.length) {
        box.innerHTML = `<div class="empty-block">Aucun vote trouvé pour cette recherche.</div>`;
        return;
      }
      box.innerHTML = `
        <div class="list-stack">
          ${v.items.map((s) => `
            <article class="card card-clickable" data-open-scrutin="${esc(s.uid)}">
              <div class="meta-row">
                ${sortBadge(s.sort_code)}
                <span>${fmtDate(s.date_scrutin)}</span>
                <span>Scrutin n°${s.numero}</span>
                ${s.demandeur ? `<span>· ${esc(s.demandeur)}</span>` : ""}
              </div>
              <div class="scrutin-title">${esc(s.titre)}</div>
              ${renderVoteBar(s.pour, s.contre, s.abstentions, s.non_votants)}
            </article>
          `).join("")}
        </div>
        ${v.cursor ? `<div class="pagination-bar"><button type="button" class="btn" id="vote-more">Voir des votes plus anciens</button></div>` : ""}
      `;
      const more = $("#vote-more");
      if (more) more.addEventListener("click", () => fetchAndDrawVotes(true));
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  async function renderLois(app) {
    const l = state.lois;
    app.innerHTML = `
      <div class="page-header">
        <h1>Lois &amp; navette parlementaire</h1>
        <p>Recherchez un projet de loi (proposé par le Gouvernement) ou une proposition de loi (parlementaires) pour suivre chaque étape entre l'Assemblée nationale et le Sénat.</p>
      </div>
      <form class="filters" id="loi-filters">
        <div class="field" style="flex:2 1 280px">
          <label for="loi-q">Titre ou mot-clé</label>
          <input id="loi-q" type="search" value="${esc(l.q)}" placeholder="Ex : fin de vie, logement, budget…" />
        </div>
        <button type="submit" class="btn btn-primary">Rechercher</button>
      </form>
      <div id="loi-results"><div class="loading-block">Chargement…</div></div>
    `;
    $("#loi-filters").addEventListener("submit", (e) => {
      e.preventDefault();
      l.q = $("#loi-q").value.trim();
      l.cursor = null;
      l.items = [];
      fetchAndDrawLois(false);
    });
    fetchAndDrawLois(false);
  }

  async function fetchAndDrawLois(append) {
    const box = $("#loi-results");
    const l = state.lois;
    if (!append) box.innerHTML = `<div class="loading-block">Chargement des lois…</div>`;
    try {
      const { data } = await apiGet("/v0/dossiers", {
        legislature: state.legislature,
        q: l.q,
        cursor: append ? l.cursor : "",
        limit: 20,
      });
      const batch = (data && data.data) || [];
      l.items = append ? l.items.concat(batch) : batch;
      l.cursor = (data && data.next_cursor) || null;
      if (!l.items.length) {
        box.innerHTML = `<div class="empty-block">Aucune loi trouvée.</div>`;
        return;
      }
      box.innerHTML = `
        <div class="list-stack">
          ${l.items.map((d) => `
            <article class="card card-clickable" data-open-dossier="${esc(d.uid)}">
              <div class="meta-row">
                <span class="code-inline">${esc(d.uid)}</span>
                ${d.type_dossier ? `<span class="badge badge-blue">${esc(d.type_dossier)}</span>` : ""}
                ${d.procedure_libelle ? `<span>${esc(d.procedure_libelle)}</span>` : ""}
              </div>
              <div class="scrutin-title" style="margin-bottom:0">${esc(d.titre)}</div>
            </article>
          `).join("")}
        </div>
        ${l.cursor ? `<div class="pagination-bar"><button type="button" class="btn" id="loi-more">Charger plus de lois</button></div>` : ""}
      `;
      const more = $("#loi-more");
      if (more) more.addEventListener("click", () => fetchAndDrawLois(true));
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  async function renderGroupes(app) {
    app.innerHTML = `
      <div class="page-header">
        <h1>Groupes politiques : qui vote avec qui ?</h1>
        <p>Sélectionnez un groupe politique pour voir son pourcentage d'accord de vote avec chacun des autres groupes de l'Assemblée nationale.</p>
      </div>
      <div id="grp-picker" class="card" style="margin-bottom:18px"><div class="loading-block">Chargement des groupes…</div></div>
      <div id="grp-detail"></div>
    `;
    const leg = state.legislature === "0" ? "17" : state.legislature;
    const groupes = await loadGroupes(leg);
    if (!groupes.length) {
      $("#grp-picker").innerHTML = `<div class="empty-block">Aucun groupe disponible pour la ${leg}e législature.</div>`;
      return;
    }
    if (!state.groupes.selectedUid || !groupes.some((g) => g.uid === state.groupes.selectedUid)) {
      state.groupes.selectedUid = groupes[0].uid;
    }
    const drawPicker = () => {
      $("#grp-picker").innerHTML = `<div style="display:flex;flex-wrap:wrap;gap:8px">
        ${groupes.map((g) => `
          <button type="button" class="chip ${g.uid === state.groupes.selectedUid ? "active" : ""}" style="padding:8px 13px;${g.uid === state.groupes.selectedUid ? "background:var(--accent-bg);border-color:var(--accent);color:var(--accent);font-weight:700" : ""}" data-select-groupe="${esc(g.uid)}">
            <span class="group-dot" style="background:${safeColor(g.couleur_associee)}"></span>
            ${esc(g.libelle_abrev || g.libelle)}
          </button>
        `).join("")}
      </div>`;
      $$("[data-select-groupe]").forEach((btn) => btn.addEventListener("click", () => {
        state.groupes.selectedUid = btn.dataset.selectGroupe;
        drawPicker();
        loadGroupDetail(state.groupes.selectedUid, leg);
      }));
    };
    drawPicker();
    loadGroupDetail(state.groupes.selectedUid, leg);
  }

  async function loadGroupDetail(uid, leg) {
    const box = $("#grp-detail");
    box.innerHTML = `<div class="loading-block">Calcul des proximités de vote…</div>`;
    try {
      const [proxRes, orgRes] = await Promise.all([
        apiGet(`/v0/groupes/${encodeURIComponent(uid)}/proximite`, { legislature: leg }),
        apiGet(`/v0/organes/${encodeURIComponent(uid)}`),
      ]);
      const prox = (proxRes.data && proxRes.data.data) || [];
      const org = (orgRes.data && orgRes.data.organe) || {};
      const membres = (orgRes.data && orgRes.data.membres) || [];
      const actifs = membres.filter((m) => !m.date_fin);

      box.innerHTML = `
        <div class="grid-2">
          <div class="card">
            <h2>Proximité de vote avec les autres groupes</h2>
            <p class="depute-meta" style="margin-top:0">${esc(org.libelle)} (${esc(org.libelle_abrev || "")}) — pourcentage de scrutins où la majorité de chaque groupe a voté pareil.</p>
            ${prox.length ? prox.map((p) => `
              <div class="meter-row" style="cursor:pointer" data-jump-groupe="${esc(p.groupe_uid)}">
                <span style="display:flex;align-items:center;gap:6px;font-size:0.86rem;font-weight:600">
                  <span class="group-dot" style="background:${safeColor(p.couleur_associee)}"></span>
                  ${esc(p.libelle_abrev || p.libelle)}
                </span>
                <div class="meter-track"><div class="meter-fill" style="width:${Math.min(100, p.taux_accord || 0)}%;background:${safeColor(p.couleur_associee)}"></div></div>
                <span class="meter-val" title="${p.scrutins_accord} / ${p.scrutins_communs} votes communs">${fmtPct(p.taux_accord)}</span>
              </div>
            `).join("") : `<div class="depute-meta">Pas encore de données de proximité pour ce groupe.</div>`}
          </div>
          <div class="card">
            <h2>Membres (${actifs.length} actifs)</h2>
            <div class="table-wrap" style="max-height:420px;overflow:auto">
              <table>
                <thead><tr><th>Nom</th><th>Fonction</th></tr></thead>
                <tbody>
                  ${(actifs.length ? actifs : membres).slice(0, 120).map((m) => `
                    <tr style="cursor:pointer" data-open-depute="${esc(m.uid)}">
                      <td><div class="depute-person-cell">${deputeAvatar(m.photo_url, m.prenom, m.nom, "sm")}<strong>${esc(m.prenom)} ${esc(m.nom)}</strong></div></td>
                      <td style="color:var(--ink-muted)">${esc(m.lib_qualite || "Membre")}</td>
                    </tr>
                  `).join("")}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      `;
      $$("[data-jump-groupe]", box).forEach((el) => el.addEventListener("click", () => {
        if (!el.dataset.jumpGroupe) return;
        state.groupes.selectedUid = el.dataset.jumpGroupe;
        renderGroupes($("#app"));
      }));
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  async function renderDebats(app) {
    const db = state.debats;
    app.innerHTML = `
      <div class="page-header">
        <h1>Questions, amendements &amp; débats</h1>
        <p>Explorez les questions posées au Gouvernement, les modifications proposées aux lois (amendements) et ce qui a été dit au micro dans l'hémicycle.</p>
      </div>
      <div class="tabs">
        <button type="button" class="tab ${db.tab === "questions" ? "active" : ""}" data-dtab="questions">Questions au Gouvernement</button>
        <button type="button" class="tab ${db.tab === "amendements" ? "active" : ""}" data-dtab="amendements">Amendements</button>
        <button type="button" class="tab ${db.tab === "interventions" ? "active" : ""}" data-dtab="interventions">Ce qui a été dit</button>
      </div>
      <form class="filters" id="deb-filters">
        <div class="field" style="flex:2 1 240px">
          <label for="deb-q">Mots-clés</label>
          <input id="deb-q" type="search" value="${esc(db.q)}" placeholder="${db.tab === "questions" ? "Ex : hôpital, transports…" : db.tab === "amendements" ? "Ex : logement, pouvoir d'achat…" : "Ex : retraites, climat…"}" />
        </div>
        ${db.tab === "questions" ? `
          <div class="field" style="max-width:180px">
            <label for="deb-type">Format</label>
            <select id="deb-type">
              <option value="">Tous</option>
              <option value="QG" ${db.type === "QG" ? "selected" : ""}>Orales (QG)</option>
              <option value="QE" ${db.type === "QE" ? "selected" : ""}>Écrites (QE)</option>
              <option value="QOSD" ${db.type === "QOSD" ? "selected" : ""}>Sans débat (QOSD)</option>
            </select>
          </div>
        ` : db.tab === "amendements" ? `
          <div class="field" style="max-width:180px">
            <label for="deb-sort">Résultat</label>
            <select id="deb-sort">
              <option value="">Tous</option>
              <option value="Adopté" ${db.sort_code === "Adopté" ? "selected" : ""}>Adopté</option>
              <option value="Rejeté" ${db.sort_code === "Rejeté" ? "selected" : ""}>Rejeté</option>
              <option value="Tombé" ${db.sort_code === "Tombé" ? "selected" : ""}>Tombé</option>
              <option value="Retiré" ${db.sort_code === "Retiré" ? "selected" : ""}>Retiré</option>
            </select>
          </div>
        ` : `
          <div class="field" style="max-width:180px">
            <label for="deb-acteur">Code député (optionnel)</label>
            <input id="deb-acteur" type="text" value="${esc(db.acteur_uid)}" placeholder="PA…" />
          </div>
        `}
        <button type="submit" class="btn btn-primary">Rechercher</button>
      </form>
      <div id="deb-results"><div class="loading-block">Chargement…</div></div>
    `;
    $$("[data-dtab]").forEach((b) => b.addEventListener("click", () => {
      db.tab = b.dataset.dtab;
      db.q = "";
      renderDebats(app);
    }));
    $("#deb-filters").addEventListener("submit", (e) => {
      e.preventDefault();
      db.q = $("#deb-q").value.trim();
      if ($("#deb-type")) db.type = $("#deb-type").value;
      if ($("#deb-sort")) db.sort_code = $("#deb-sort").value;
      if ($("#deb-acteur")) db.acteur_uid = $("#deb-acteur").value.trim();
      fetchDebats();
    });
    fetchDebats();
  }

  async function fetchDebats() {
    const box = $("#deb-results");
    const db = state.debats;
    box.innerHTML = `<div class="loading-block">Chargement…</div>`;
    try {
      if (db.tab === "questions") {
        const { data } = await apiGet("/v0/questions", { legislature: state.legislature, type: db.type, q: db.q, limit: 20 });
        const list = (data && data.data) || [];
        box.innerHTML = list.length ? `<div class="list-stack">${list.map((q) => `
          <details class="qa-card">
            <summary>
              <div class="meta-row" style="margin-bottom:5px">
                <span class="badge badge-blue">${esc(q.type_question)}</span>
                ${q.ministere_libelle ? `<span>${esc(q.ministere_libelle)}</span>` : ""}
                ${q.date_depot ? `<span>· ${fmtDate(q.date_depot)}</span>` : ""}
                ${q.texte_reponse ? `<span class="badge badge-adopte">Répondu</span>` : `<span class="badge badge-neutral">En attente</span>`}
              </div>
              <div>${esc(q.titre || q.rubrique || q.uid)}</div>
            </summary>
            <div class="qa-body">
              ${q.texte_question ? `<div><div class="qa-label">Question du député</div><div class="quote-text">${esc(q.texte_question)}</div></div>` : ""}
              ${q.texte_reponse ? `<div><div class="qa-label">Réponse du ministère</div><div class="quote-text">${esc(q.texte_reponse)}</div></div>` : ""}
            </div>
          </details>
        `).join("")}</div>` : `<div class="empty-block">Aucune question trouvée.</div>`;
      } else if (db.tab === "amendements") {
        const { data } = await apiGet("/v0/amendements", { legislature: state.legislature, sort_code: db.sort_code, q: db.q, limit: 20 });
        const list = (data && data.data) || [];
        box.innerHTML = list.length ? `<div class="list-stack">${list.map((a) => `
          <article class="card">
            <div class="meta-row">
              ${sortBadge(a.sort_code || a.sort_libelle)}
              ${a.numero ? `<strong>n° ${esc(a.numero)}</strong>` : ""}
              ${a.article_designation ? `<span>· ${esc(a.article_designation)}</span>` : ""}
              ${a.date_depot ? `<span>· ${fmtDate(a.date_depot)}</span>` : ""}
            </div>
            ${a.expose_sommaire ? `<div class="quote-text">${esc(a.expose_sommaire)}</div>` : `<div class="depute-meta" style="margin-top:6px">Pas de résumé disponible.</div>`}
          </article>
        `).join("")}</div>` : `<div class="empty-block">Aucun amendement trouvé.</div>`;
      } else {
        const { data } = await apiGet("/v0/debats/interventions", { acteur_uid: db.acteur_uid, q: db.q, limit: 20 });
        const list = (data && data.data) || [];
        box.innerHTML = list.length ? `<div class="list-stack">${list.map((it) => `
          <article class="card">
            <div class="meta-row">
              ${it.role_debat ? `<span class="badge badge-blue">${esc(it.role_debat)}</span>` : ""}
              ${it.acteur_uid ? `<button type="button" class="chip" data-open-depute="${esc(it.acteur_uid)}">${esc(it.acteur_uid)}</button>` : ""}
              <span class="code-inline">${esc(it.compte_rendu_uid)}</span>
              ${it.point_odj ? `<span>· ${esc(it.point_odj)}</span>` : ""}
            </div>
            <div class="quote-text">${esc(it.texte)}</div>
          </article>
        `).join("")}</div>` : `<div class="empty-block">Aucune prise de parole trouvée.</div>`;
      }
    } catch (err) {
      box.innerHTML = `<div class="error-block">${esc(err.message)}</div>`;
    }
  }

  // --- Interactive API Tester ---
  const API_CATALOG = [
    {
      group: "Acteurs & Députés",
      endpoints: [
        { id: "list-deputes", path: "/v0/deputes", label: "Chercher des députés", desc: "Retourne la liste des députés et leur code uid (PA...).", params: [
          { name: "legislature", in: "query", default: "17", desc: "17 = actuelle, 0 = toutes" },
          { name: "q", in: "query", default: "Arnault", desc: "Nom ou prénom" },
          { name: "departement", in: "query", default: "", desc: "Ex : 75, 84, 2A" },
          { name: "groupe_uid", in: "query", default: "", desc: "Code PO... d'un groupe" },
          { name: "actif", in: "query", options: ["", "true", "false"], desc: "En poste actuellement ?" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "get-acteur", path: "/v0/acteurs/{uid}", label: "Fiche d'un député / acteur", desc: "Identité, contacts publics et historique des mandats.", params: [
          { name: "uid", in: "path", default: "PA842105", desc: "Code PA... du député" },
        ]},
        { id: "get-depute-stats", path: "/v0/deputes/{uid}/stats", label: "Statistiques d'un député", desc: "Participation, loyauté, décompte des votes et activité.", params: [
          { name: "uid", in: "path", default: "PA842105", desc: "Code PA... du député" },
          { name: "legislature", in: "query", default: "17", desc: "Période" },
        ]},
        { id: "list-depute-votes", path: "/v0/deputes/{uid}/votes", label: "Votes d'un député", desc: "Historique des votes avec comparaison à son groupe.", params: [
          { name: "uid", in: "path", default: "PA842105", desc: "Code PA... du député" },
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "position", in: "query", options: ["", "pour", "contre", "abstention", "nonVotant"], desc: "Filtrer par vote" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "list-depute-collaborateurs", path: "/v0/deputes/{uid}/collaborateurs", label: "Collaborateurs", desc: "Équipe parlementaire déclarée d'un député.", params: [
          { name: "uid", in: "path", default: "PA842105", desc: "Code PA... du député" },
        ]},
      ],
    },
    {
      group: "Organes & Groupes",
      endpoints: [
        { id: "list-groupes", path: "/v0/groupes", label: "Groupes politiques", desc: "Liste des groupes avec sigle, code PO... et couleur.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "actif", in: "query", options: ["", "true", "false"], desc: "Actifs uniquement ?" },
        ]},
        { id: "list-groupe-proximite", path: "/v0/groupes/{uid}/proximite", label: "Proximité entre groupes", desc: "Pourcentage d'accord de vote avec les autres groupes.", params: [
          { name: "uid", in: "path", default: "PO845413", desc: "Code PO... du groupe" },
          { name: "legislature", in: "query", default: "17", desc: "Période" },
        ]},
        { id: "list-organes", path: "/v0/organes", label: "Commissions & instances", desc: "GP, COMPER, CNPS, CNPE, GOUVERNEMENT, MINISTERE…", params: [
          { name: "code_type", in: "query", default: "COMPER", desc: "Type d'organe" },
          { name: "legislature", in: "query", default: "17", desc: "Période (0 = toutes)" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "get-organe", path: "/v0/organes/{uid}", label: "Fiche d'un organe", desc: "Détail et liste des membres d'un groupe ou commission.", params: [
          { name: "uid", in: "path", default: "PO845413", desc: "Code PO..." },
        ]},
      ],
    },
    {
      group: "Scrutins & Votes",
      endpoints: [
        { id: "list-scrutins", path: "/v0/scrutins", label: "Lister les scrutins", desc: "Votes publics, du plus récent au plus ancien.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "q", in: "query", default: "", desc: "Mots-clés" },
          { name: "sort_code", in: "query", options: ["", "adopté", "rejeté"], desc: "Résultat" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "get-scrutin", path: "/v0/scrutins/{uid}", label: "Détail d'un scrutin", desc: "Décompte complet et lois rattachées.", params: [
          { name: "uid", in: "path", default: "VTANR5L17V2657", desc: "Code VT..." },
        ]},
        { id: "list-scrutin-votes", path: "/v0/scrutins/{uid}/votes", label: "Qui a voté quoi", desc: "Vote nominatif de chaque député.", params: [
          { name: "uid", in: "path", default: "VTANR5L17V2657", desc: "Code VT..." },
          { name: "groupe_uid", in: "query", default: "", desc: "Filtrer par groupe PO..." },
          { name: "position", in: "query", options: ["", "pour", "contre", "abstention", "nonVotant"], desc: "Filtrer par position" },
        ]},
      ],
    },
    {
      group: "Lois, Stats & Exhaustivité",
      endpoints: [
        { id: "list-dossiers", path: "/v0/dossiers", label: "Chercher des lois", desc: "Projets et propositions de loi.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "q", in: "query", default: "fin de vie", desc: "Mots-clés" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "get-dossier", path: "/v0/dossiers/{uid}", label: "Navette d'une loi", desc: "Étapes chronologiques, textes et scrutins liés.", params: [
          { name: "uid", in: "path", default: "DLR5L17N51670", desc: "Code DLR..." },
        ]},
        { id: "list-classements", path: "/v0/stats/classements", label: "Classements députés", desc: "Top participation ou loyauté.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "metrique", in: "query", options: ["participation", "loyaute"], desc: "Critère" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "list-amendements", path: "/v0/amendements", label: "Amendements", desc: "Modifications proposées aux textes de loi.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "q", in: "query", default: "logement", desc: "Mots-clés" },
          { name: "sort_code", in: "query", default: "", desc: "Adopté, Rejeté, Tombé…" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "list-questions", path: "/v0/questions", label: "Questions", desc: "Questions orales (QG) et écrites (QE) au Gouvernement.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "type", in: "query", options: ["", "QG", "QE", "QOSD"], desc: "Format" },
          { name: "q", in: "query", default: "", desc: "Mots-clés" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "list-reunions", path: "/v0/reunions", label: "Agenda / réunions", desc: "Séances publiques et réunions de commissions.", params: [
          { name: "legislature", in: "query", default: "17", desc: "Période" },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "list-interventions", path: "/v0/debats/interventions", label: "Débats en hémicycle", desc: "Retranscriptions Syceron mot pour mot.", params: [
          { name: "q", in: "query", default: "retraites", desc: "Mots-clés" },
          { name: "acteur_uid", in: "query", default: "", desc: "Code PA..." },
          { name: "limit", in: "query", default: "10", desc: "1 à 200" },
        ]},
        { id: "healthz", path: "/healthz", label: "Santé de l'API", desc: "Vérifie la connexion PostgreSQL.", params: [] },
      ],
    },
  ];

  function findEndpoint(id) {
    for (const g of API_CATALOG) {
      const ep = g.endpoints.find((e) => e.id === id);
      if (ep) return ep;
    }
    return API_CATALOG[0].endpoints[0];
  }

  function renderApiTester(app) {
    const ep = findEndpoint(state.apiTester.selectedId);
    const paramOverrides = state.apiTester.overrides || {};
    state.apiTester.overrides = null;

    app.innerHTML = `
      <div class="page-header">
        <h1>Testeur d'API interactif</h1>
        <p>Testez tous les endpoints REST directement depuis votre navigateur. Choisissez une route à gauche, ajustez les paramètres et cliquez sur « Envoyer ». <a href="/docs" target="_blank" rel="noopener">Voir aussi la doc OpenAPI 3.1 ↗</a></p>
      </div>
      <div class="api-layout">
        <aside class="api-sidebar">
          ${API_CATALOG.map((g) => `
            <div class="api-group-title">${esc(g.group)}</div>
            ${g.endpoints.map((e) => `
              <button type="button" class="api-ep-btn ${e.id === ep.id ? "active" : ""}" data-select-ep="${esc(e.id)}">
                <span style="display:flex;align-items:center;gap:6px">
                  <span class="badge-method">GET</span>
                  <span class="api-ep-path">${esc(e.path)}</span>
                </span>
                <span class="api-ep-label">${esc(e.label)}</span>
              </button>
            `).join("")}
          `).join("")}
        </aside>

        <section class="card">
          <div style="display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;margin-bottom:8px">
            <h2 style="margin:0"><span class="badge-method" style="margin-right:8px;vertical-align:middle">GET</span>${esc(ep.label)}</h2>
            <span class="code-inline">${esc(ep.path)}</span>
          </div>
          <p class="depute-meta" style="margin:0 0 14px">${esc(ep.desc)}</p>

          <form id="api-form">
            ${ep.params.length ? `
              <div class="grid-2" style="gap:10px;margin-bottom:14px">
                ${ep.params.map((p) => {
                  const val = paramOverrides[p.name] !== undefined ? paramOverrides[p.name] : (p.default || "");
                  return `
                    <div class="field">
                      <label for="ap-${esc(p.name)}">${esc(p.name)} <span style="font-weight:400;color:var(--ink-soft)">(${p.in}) — ${esc(p.desc)}</span></label>
                      ${p.options
                        ? `<select id="ap-${esc(p.name)}" data-pname="${esc(p.name)}" data-pin="${p.in}">${p.options.map((o) => `<option value="${esc(o)}" ${val === o ? "selected" : ""}>${o === "" ? "(vide)" : esc(o)}</option>`).join("")}</select>`
                        : `<input id="ap-${esc(p.name)}" type="text" data-pname="${esc(p.name)}" data-pin="${p.in}" value="${esc(val)}" placeholder="${esc(p.desc)}" />`
                      }
                    </div>
                  `;
                }).join("")}
              </div>
            ` : ""}

            <div class="url-bar">
              <span class="badge-method">GET</span>
              <code id="api-preview-url"></code>
              <button type="button" class="btn btn-sm" id="api-copy-curl">Copier curl</button>
            </div>

            <div style="display:flex;gap:10px;align-items:center;margin-bottom:16px">
              <button type="submit" class="btn btn-primary" id="api-send-btn">Envoyer la requête</button>
              <span id="api-res-meta" class="meta-row"></span>
            </div>
          </form>

          <div id="api-output"></div>
        </section>
      </div>
    `;

    const computeUrl = () => {
      let p = ep.path;
      const q = {};
      $$("[data-pname]", $("#api-form")).forEach((el) => {
        const name = el.dataset.pname;
        const val = el.value.trim();
        if (el.dataset.pin === "path") p = p.replace(`{${name}}`, encodeURIComponent(val || " "));
        else if (val !== "") q[name] = val;
      });
      return { path: p, params: q, full: buildUrl(p, q) };
    };

    const updatePreview = () => {
      const u = computeUrl();
      $("#api-preview-url").textContent = u.full.startsWith("http") ? u.full : location.origin + u.full;
    };
    updatePreview();

    $("#api-form").addEventListener("input", updatePreview);
    $("#api-form").addEventListener("change", updatePreview);

    $("#api-copy-curl").addEventListener("click", () => {
      const url = $("#api-preview-url").textContent;
      navigator.clipboard?.writeText(`curl -s "${url}" | jq`).then(() => toast("Commande curl copiée !"));
    });

    const renderResponse = (res) => {
      const out = $("#api-output");
      const meta = $("#api-res-meta");
      if (!res) { out.innerHTML = ""; return; }
      if (res.error) {
        meta.innerHTML = `<span class="badge badge-rejete">Erreur ${res.status || ""}</span>`;
        out.innerHTML = `<div class="error-block">${esc(res.error)}</div>`;
        return;
      }
      meta.innerHTML = `
        <span class="badge badge-adopte">${res.status} OK</span>
        <span>${res.ms} ms</span>
        ${res.cache ? `<span class="badge badge-neutral">Cache: ${esc(res.cache)}</span>` : ""}
        <button type="button" class="btn btn-sm" id="api-copy-json" style="margin-left:auto">Copier JSON</button>
      `;

      const arr = res.data && Array.isArray(res.data.data) ? res.data.data : null;
      const showTable = arr && arr.length && state.apiTester.view === "pretty";
      const cols = showTable ? Object.keys(arr[0]).slice(0, 6) : [];

      out.innerHTML = `
        ${arr ? `
          <div class="tabs" style="margin-bottom:10px">
            <button type="button" class="tab ${state.apiTester.view === "pretty" ? "active" : ""}" data-aview="pretty">Vue lisible (${arr.length} lignes)</button>
            <button type="button" class="tab ${state.apiTester.view === "json" ? "active" : ""}" data-aview="json">JSON brut</button>
          </div>
        ` : ""}
        ${showTable ? `
          <div class="table-wrap" style="border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--surface)">
            <table>
              <thead><tr>${cols.map((c) => `<th>${esc(c)}</th>`).join("")}</tr></thead>
              <tbody>
                ${arr.slice(0, 50).map((row) => `<tr>${cols.map((c) => {
                  const v = row[c];
                  return `<td>${esc(v === null || v === undefined ? "—" : (typeof v === "object" ? JSON.stringify(v) : String(v).slice(0, 90)))}</td>`;
                }).join("")}</tr>`).join("")}
              </tbody>
            </table>
          </div>
        ` : `<pre class="json-pre">${highlightJson(res.data)}</pre>`}
      `;
      $("#api-copy-json")?.addEventListener("click", () => {
        navigator.clipboard?.writeText(JSON.stringify(res.data, null, 2)).then(() => toast("JSON copié !"));
      });
      $$("[data-aview]", out).forEach((b) => b.addEventListener("click", () => {
        state.apiTester.view = b.dataset.aview;
        renderResponse(res);
      }));
    };

    const execute = async () => {
      const btn = $("#api-send-btn");
      btn.disabled = true;
      btn.textContent = "Envoi…";
      $("#api-output").innerHTML = `<div class="loading-block">Appel en cours…</div>`;
      try {
        const u = computeUrl();
        const res = await apiGet(u.path, u.params);
        state.apiTester.lastRes = res;
        renderResponse(res);
      } catch (err) {
        state.apiTester.lastRes = { error: err.message, status: err.status };
        renderResponse(state.apiTester.lastRes);
      } finally {
        btn.disabled = false;
        btn.textContent = "Envoyer la requête";
      }
    };

    $("#api-form").addEventListener("submit", (e) => {
      e.preventDefault();
      execute();
    });

    $$("[data-select-ep]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.apiTester.selectedId = btn.dataset.selectEp;
        state.apiTester.lastRes = null;
        renderApiTester(app);
      });
    });

    if (paramOverrides && Object.keys(paramOverrides).length) execute();
  }

  // --- Router ---
  const ROUTES = {
    accueil: renderAccueil,
    deputes: renderDeputes,
    votes: renderVotes,
    lois: renderLois,
    groupes: renderGroupes,
    debats: renderDebats,
    api: renderApiTester,
  };

  function getRoute() {
    const h = (location.hash || "#accueil").replace(/^#/, "").trim();
    return ROUTES[h] ? h : "accueil";
  }

  function renderCurrentRoute() {
    state.route = getRoute();
    $$(".main-nav a").forEach((a) => a.classList.toggle("active", a.dataset.route === state.route));
    const app = $("#app");
    ROUTES[state.route](app);
  }

  // --- Global delegated events ---
  document.addEventListener("click", (e) => {
    const dep = e.target.closest("[data-open-depute]");
    if (dep) { openDeputeDrawer(dep.dataset.openDepute); return; }

    const scr = e.target.closest("[data-open-scrutin]");
    if (scr) { openScrutinDrawer(scr.dataset.openScrutin); return; }

    const dos = e.target.closest("[data-open-dossier]");
    if (dos) { openDossierDrawer(dos.dataset.openDossier); return; }

    const grp = e.target.closest("[data-goto-groupe]");
    if (grp) {
      state.groupes.selectedUid = grp.dataset.gotoGroupe;
      location.hash = "#groupes";
      return;
    }

    const openApi = e.target.closest("[data-open-api]");
    if (openApi) {
      closeDrawer();
      state.apiTester.selectedId = openApi.dataset.openApi;
      state.apiTester.overrides = openApi.dataset.apiUid ? { uid: openApi.dataset.apiUid } : {};
      if (location.hash === "#api") renderCurrentRoute();
      else location.hash = "#api";
    }
  });

  // --- Boot ---
  function init() {
    $("#legislature-select").value = state.legislature;
    $("#legislature-select").addEventListener("change", (e) => {
      state.legislature = e.target.value;
      localStorage.setItem("fp_leg", state.legislature);
      state.deputes.cursor = null;
      state.votes.cursor = null;
      state.lois.cursor = null;
      renderCurrentRoute();
    });

    const pop = $("#env-popover");
    $("#env-btn").addEventListener("click", (e) => {
      e.stopPropagation();
      pop.classList.toggle("hidden");
    });
    document.addEventListener("click", (e) => {
      if (!pop.contains(e.target) && e.target !== $("#env-btn")) pop.classList.add("hidden");
    });
    $$(".env-opt").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.apiBase = btn.dataset.env === "same" ? "" : btn.dataset.env;
        localStorage.setItem("fp_api_base", state.apiBase);
        state.groupesCache.clear();
        updateEnvUI();
        checkHealth();
        pop.classList.add("hidden");
        renderCurrentRoute();
      });
    });
    $("#env-custom-apply").addEventListener("click", () => {
      const val = $("#env-custom-input").value.trim().replace(/\/+$/, "");
      if (!val) return;
      state.apiBase = val;
      localStorage.setItem("fp_api_base", state.apiBase);
      state.groupesCache.clear();
      updateEnvUI();
      checkHealth();
      pop.classList.add("hidden");
      renderCurrentRoute();
    });

    $("#drawer-close").addEventListener("click", closeDrawer);
    $("#drawer-backdrop").addEventListener("click", closeDrawer);
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeDrawer();
    });

    window.addEventListener("hashchange", renderCurrentRoute);

    updateEnvUI();
    checkHealth();
    renderCurrentRoute();
  }

  init();
})();
