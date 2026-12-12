"use strict";

const el = id => document.getElementById(id);
const apiPrefix = "/api/v1/operator";
const notice = value => { el("notice").textContent = value; };
const statuses = { safe: "Aman", sos: "SOS", unconfirmed: "Belum terkonfirmasi" };
const feedNames = { volcanoes: "Gunung api", earthquakes: "Gempa bumi", "ground-movements": "Gerakan tanah" };
let activeFilter = new URLSearchParams();
let mapData;
let nextCursor;
let detailID;
let cartoKey = "";
let revision = 0;
let renderRevision = 0;
let detailRevision = 0;
let broadcastRevision = 0;
let batchRevision = 0;
let previewState;
let batchID;
let batchTimer;

async function api(path, options = {}) {
  const response = await fetch(apiPrefix + path, options);
  const body = await response.json();
  if (!response.ok) {
    if (response.status === 401) showLogin();
    throw Object.assign(new Error(body.payload?.error?.message || "Permintaan gagal (" + response.status + ")"), { status: response.status });
  }
  return body.payload;
}

function showLogin() {
  resetBroadcastPreview();
  resetBatchResult();
  el("broadcast-preview").reset();
  revision++;
  renderRevision++;
  detailRevision++;
  mapData = nextCursor = detailID = undefined;
  for (const id of ["kpi", "families", "detail", "sources", "district"]) el(id).replaceChildren();
  const canvas = el("map");
  canvas.getContext("2d").clearRect(0, 0, canvas.width, canvas.height);
  el("login").hidden = false;
  el("dashboard").hidden = true;
  el("logout").hidden = true;
}

function text(tag, content) {
  const node = document.createElement(tag);
  node.textContent = content;
  return node;
}

async function start() {
  const { regions } = await api("/regions");
  const districts = regions.filter(region => region.level === "district");
  el("district").replaceChildren(new Option("Semua kecamatan", ""));
  for (const district of districts) el("district").append(new Option(district.name, district.id));
  el("login").hidden = true;
  el("dashboard").hidden = false;
  el("logout").hidden = false;
  activeFilter = new URLSearchParams();
  await refresh();
}

function query(params) {
  const copy = new URLSearchParams(activeFilter);
  for (const [key, value] of Object.entries(params || {})) copy.set(key, value);
  return "?" + copy;
}

function renderFamilies(page, append = false) {
  const list = el("families");
  if (!append) list.replaceChildren();
  for (const family of page.families) {
    const row = text("li", "");
    const button = text("button", family.name);
    button.onclick = () => showDetail(family.id).catch(error => notice(error.message));
    row.append(button, " · " + statuses[family.safety_status] + " · " + family.visible_members + " anggota terlihat");
    list.append(row);
  }
  if (!list.children.length) list.append(text("li", "Tidak ada keluarga dalam filter."));
  nextCursor = page.next_cursor;
  el("next").hidden = !nextCursor;
}

async function refresh() {
  const request = ++revision;
  const previousDetail = detailID;
  detailRevision++;
  el("detail").replaceChildren();
  const [dashboard, map, families] = await Promise.all([
    api("/dashboard" + query()),
    api("/map" + query({ zoom: el("zoom").value })),
    api("/families" + query())
  ]);
  if (request !== revision) return;
  const labels = { users: "Pengguna unik", families: "Keluarga", safe: "Aman", sos: "SOS", unconfirmed: "Belum terkonfirmasi", gps_stale: "GPS basi" };
  el("kpi").replaceChildren(...Object.entries(labels).map(([key, label]) => {
    const card = text("div", "");
    card.append(text("strong", dashboard.kpi[key]), label);
    return card;
  }));
  el("sources").replaceChildren(...map.hazard_feeds.map(feed => {
    const status = feed.data_mode === "simulation" ? "Simulasi" : feed.stale ? "Data basi" : feed.status === "available" ? "Tersedia" : "Tidak tersedia";
    const reports = feed.items?.filter(item => item.lat == null).map(item => item.title) || [];
    return text("li", [feedNames[feed.feed], status, ...reports].join(" · "));
  }));
  mapData = map;
  drawMap();
  renderFamilies(families);
  notice("Diperbarui " + new Date(dashboard.as_of).toLocaleTimeString("id-ID"));
  if (previousDetail) await showDetail(previousDetail);
}

async function showDetail(id) {
  const current = ++detailRevision;
  detailID = id;
  const container = el("detail");
  container.replaceChildren(text("p", "Memuat detail…"));
  try {
    const detail = await api("/families/" + encodeURIComponent(id) + query());
    if (current !== detailRevision) return;
    const list = text("ul", "");
    for (const member of detail.members) {
      const freshness = member.location_freshness === "stale" ? "GPS basi" : "GPS terkini";
      list.append(text("li", [member.display_name, statuses[member.safety_status], freshness].join(" · ")));
    }
    container.replaceChildren(text("h3", detail.name), text("p", detail.coverage_complete ? "Cakupan lengkap" : "Cakupan sebagian"), list);
  } catch (error) {
    if (current !== detailRevision) return;
    detailID = undefined;
    container.replaceChildren(text("p", error.message));
  }
}

function project(lng, lat, zoom) {
  const span = 256 * 2 ** zoom;
  const radians = Math.max(-85, Math.min(85, lat)) * Math.PI / 180;
  return [(lng + 180) / 360 * span, (1 - Math.asinh(Math.tan(radians)) / Math.PI) / 2 * span];
}

function drawMap() {
  if (!mapData) return;
  const version = ++renderRevision;
  const canvas = el("map");
  const ctx = canvas.getContext("2d");
  const zoom = Number(el("zoom").value);
  const regions = mapData.regions.filter(region => region.boundary?.type === "MultiPolygon");
  const coordinates = regions.flatMap(region => region.boundary.coordinates.flat(2));
  const extents = coordinates.reduce(([west, south, east, north], [lng, lat]) =>
    [Math.min(west, lng), Math.min(south, lat), Math.max(east, lng), Math.max(north, lat)],
    [Infinity, Infinity, -Infinity, -Infinity]);
  const [west, south, east, north] = coordinates.length ? extents : [112.88, -8.16, 112.98, -8.08];
  const [centerX, centerY] = project((west + east) / 2, (south + north) / 2, zoom);
  const left = centerX - canvas.width / 2;
  const top = centerY - canvas.height / 2;
  const tileImages = [];
  el("tile-status").textContent = cartoKey ? "Memuat tile…" : "Masukkan API key CARTO untuk memuat basemap.";

  function pixel([lng, lat]) {
    const [x, y] = project(lng, lat, zoom);
    return [x - left, y - top];
  }

  function point(coordinate, color, radius) {
    ctx.beginPath();
    ctx.arc(...pixel(coordinate), radius, 0, 2 * Math.PI);
    ctx.fillStyle = color;
    ctx.fill();
    ctx.lineWidth = 2;
    ctx.strokeStyle = "#fff";
    ctx.stroke();
  }

  function paint() {
    if (version !== renderRevision) return;
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    for (const tile of tileImages) {
      if (tile.image.naturalWidth) ctx.drawImage(tile.image, tile.x * 256 - left, tile.y * 256 - top, 256, 256);
    }
    for (const region of regions) {
      ctx.beginPath();
      for (const polygon of region.boundary.coordinates) {
        for (const ring of polygon) {
          ctx.moveTo(...pixel(ring[0]));
          for (const coordinate of ring.slice(1)) ctx.lineTo(...pixel(coordinate));
          ctx.closePath();
        }
      }
      ctx.fillStyle = "#51866d24";
      ctx.fill("evenodd");
      ctx.strokeStyle = "#357557";
      ctx.lineWidth = 2;
      ctx.stroke();
      if (zoom < 12) {
        const ring = region.boundary.coordinates[0]?.[0] || [];
        if (!ring.length) continue;
        const centroid = ring.reduce(([x, y], [lng, lat]) => [x + lng / ring.length, y + lat / ring.length], [0, 0]);
        ctx.font = "bold 14px system-ui";
        ctx.fillStyle = "#142b25";
        ctx.fillText(mapData.visible_by_district[region.id] || 0, ...pixel(centroid));
      }
    }
    for (const feed of mapData.hazard_feeds) {
      for (const item of feed.items || []) {
        if (item.lat != null && item.lng != null) point([item.lng, item.lat], "#d37722", 8);
      }
    }
    const colors = { safe: "#238353", sos: "#d33542", unconfirmed: "#63747b" };
    for (const feature of mapData.members.features) {
      point(feature.geometry.coordinates, colors[feature.properties.safety_status], 6);
    }
  }

  if (cartoKey) {
    for (let x = Math.floor(left / 256); x <= Math.floor((left + canvas.width) / 256); x++) {
      for (let y = Math.floor(top / 256); y <= Math.floor((top + canvas.height) / 256); y++) {
        if (x < 0 || y < 0 || x >= 2 ** zoom || y >= 2 ** zoom) continue;
        const image = new Image();
        // CARTO checks the Referer host for website-restricted keys.
        image.referrerPolicy = "origin";
        const tile = { image, x, y, done: false, failed: false };
        tileImages.push(tile);
        const complete = failed => {
          if (version !== renderRevision) return;
          tile.done = true;
          tile.failed = failed;
          if (tileImages.every(tile => tile.done)) {
            const failedCount = tileImages.filter(tile => tile.failed).length;
            let status = "Basemap CARTO aktif.";
            if (failedCount === tileImages.length) {
              status = "Semua tile CARTO gagal dimuat. Periksa koneksi, API key Basemaps, dan izin untuk host ini.";
            } else if (failedCount > 0) {
              status = `${failedCount} dari ${tileImages.length} tile CARTO gagal dimuat.`;
            }
            el("tile-status").textContent = status;
          }
          paint();
        };
        image.onload = () => complete(false);
        image.onerror = () => complete(true);
        image.src = "https://a.basemaps.cartocdn.com/light_all/" + zoom + "/" + x + "/" + y + ".png?key=" + encodeURIComponent(cartoKey);
      }
    }
  }
  paint();
}

el("login").onsubmit = async event => {
  event.preventDefault();
  try {
    await api("/auth/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(Object.fromEntries(new FormData(event.currentTarget))) });
    el("login").reset();
    await start();
  } catch (error) { notice(error.message); }
};
el("logout").onclick = async () => {
  try { await api("/auth/logout", { method: "POST" }); showLogin(); notice("Sesi berakhir."); }
  catch (error) { notice(error.message); }
};
el("filters").onsubmit = event => {
  event.preventDefault();
  activeFilter = new URLSearchParams([...new FormData(event.currentTarget)].filter(([, value]) => value !== ""));
  resetBroadcastPreview();
  detailID = undefined;
  mapData = nextCursor = undefined;
  renderRevision++;
  const canvas = el("map");
  canvas.getContext("2d").clearRect(0, 0, canvas.width, canvas.height);
  for (const id of ["kpi", "families", "detail", "sources"]) el(id).replaceChildren();
  el("next").hidden = true;
  notice("Memuat filter…");
  refresh().catch(error => notice(error.message));
};
el("zoom").onchange = el("refresh").onclick = () => refresh().catch(error => notice(error.message));
el("tiles").onsubmit = event => {
  event.preventDefault();
  cartoKey = new FormData(event.currentTarget).get("key").trim();
  event.currentTarget.reset();
  drawMap();
};
el("next").onclick = async () => {
  const pageRevision = revision;
  const cursor = nextCursor;
  el("next").disabled = true;
  try {
    const page = await api("/families" + query({ cursor }));
    if (pageRevision === revision) renderFamilies(page, true);
  } catch (error) { notice(error.message); }
  finally { el("next").disabled = false; }
};
start().catch(error => {
  if (el("login").hidden) showLogin();
  notice(error.message);
});


const broadcastStatusLabels = {
  queued: "Dalam antrean", completed: "Selesai", partial: "Selesai sebagian",
  simulated: "Terkirim simulasi", failed: "Gagal", unknown: "Hasil tidak diketahui", cancelled: "Dibatalkan"
};

function resetBroadcastPreview() {
  broadcastRevision++;
  previewState = undefined;
  el("broadcast-preview-button").disabled = false;
  el("broadcast-confirm").disabled = true;
  el("broadcast-review").hidden = true;
  el("broadcast-status").textContent = "";
}

function resetBatchResult() {
  batchRevision++;
  clearTimeout(batchTimer);
  batchID = undefined;
  el("broadcast-result").hidden = true;
  el("broadcast-refresh").hidden = true;
  el("broadcast-batch-status").textContent = "";
  el("broadcast-recipients").replaceChildren();
}

function postJSON(path, body, headers = {}) {
  return api(path, {
    method: "POST", headers: { "Content-Type": "application/json", ...headers }, body: JSON.stringify(body)
  });
}

function broadcastFilter() {
  const filter = {};
  for (const [key, value] of activeFilter) {
    if (["center_lat", "center_lng", "radius_m"].includes(key)) {
      const number = Number(value);
      if (!Number.isFinite(number)) throw new Error("Koordinat dan radius harus berupa angka.");
      filter[key] = number;
    } else {
      filter[key] = value;
    }
  }
  return filter;
}

function renderPreview(preview) {
  const labels = {
    stale_gps: "GPS basi", no_sms_consent: "Tanpa izin SMS",
    missing_phone: "Tanpa nomor", invalid_phone: "Nomor tidak valid", duplicate_phone: "Nomor duplikat"
  };
  el("broadcast-review-summary").textContent = preview.candidates + " pengguna dalam filter, " +
    preview.fresh_users + " dengan GPS terkini, " + preview.eligible_users + " memenuhi syarat, " +
    preview.unique_numbers + " nomor unik. " + preview.segments_per_sms + " segmen per SMS (" + preview.encoding + ").";
  el("broadcast-review-message").textContent = preview.message;
  el("broadcast-review-numbers").textContent = preview.masked_numbers.join(", ");
  el("broadcast-exclusions").replaceChildren(...Object.entries(preview.exclusions)
    .filter(([, count]) => count > 0).map(([reason, count]) => text("li", labels[reason] + " · " + count)));
  el("broadcast-review").hidden = false;
  el("broadcast-confirm").disabled = preview.unique_numbers === 0;
  el("broadcast-status").textContent = preview.unique_numbers === 0
    ? "Tidak ada nomor yang memenuhi syarat."
    : "Preview berlaku sampai " + new Date(preview.expires_at).toLocaleTimeString("id-ID") + ".";
}

async function pollBroadcast(id, current, remaining = 90) {
  el("broadcast-refresh").hidden = true;
  try {
    const batch = await api("/broadcasts/" + encodeURIComponent(id));
    if (current !== batchRevision) return;
    el("broadcast-batch-status").textContent = broadcastStatusLabels[batch.status] + " · Simulasi";
    el("broadcast-recipients").replaceChildren(...batch.recipients.map(recipient =>
      text("li", recipient.masked_phone + " · " + broadcastStatusLabels[recipient.status])));
    if (batch.status === "queued") {
      if (remaining > 0) batchTimer = setTimeout(() => pollBroadcast(id, current, remaining - 1), 2000);
      else el("broadcast-refresh").hidden = false;
    }
  } catch (error) {
    if (current !== batchRevision) return;
    el("broadcast-batch-status").textContent = error.message;
    el("broadcast-refresh").hidden = false;
  }
}

el("broadcast-preview").oninput = resetBroadcastPreview;
el("broadcast-preview").onsubmit = async event => {
  event.preventDefault();
  resetBroadcastPreview();
  const current = broadcastRevision;
  const data = Object.fromEntries(new FormData(event.currentTarget));
  el("broadcast-preview-button").disabled = true;
  try {
    const preview = await postJSON("/broadcasts/preview", { ...data, filter: broadcastFilter() });
    if (current !== broadcastRevision) return;
    previewState = { id: preview.preview_id, key: crypto.randomUUID() };
    renderPreview(preview);
  } catch (error) {
    if (current === broadcastRevision) el("broadcast-status").textContent = error.message;
  } finally {
    if (current === broadcastRevision) el("broadcast-preview-button").disabled = false;
  }
};

el("broadcast-confirm").onclick = async () => {
  if (!previewState) return;
  const current = broadcastRevision;
  const { id, key } = previewState;
  el("broadcast-confirm").disabled = true;
  try {
    const batch = await postJSON("/broadcasts", { preview_id: id }, { "Idempotency-Key": key });
    if (el("dashboard").hidden) return;
    if (current === broadcastRevision) resetBroadcastPreview();
    resetBatchResult();
    batchID = batch.batch_id;
    el("broadcast-result").hidden = false;
    el("broadcast-batch-status").textContent = "Batch diterima untuk simulasi.";
    await pollBroadcast(batchID, batchRevision);
  } catch (error) {
    if (current !== broadcastRevision) return;
    if (error.status === 409) resetBroadcastPreview();
    else el("broadcast-confirm").disabled = false;
    el("broadcast-status").textContent = error.message;
  }
};

el("broadcast-refresh").onclick = () => {
  if (!batchID) return;
  clearTimeout(batchTimer);
  pollBroadcast(batchID, ++batchRevision);
};
