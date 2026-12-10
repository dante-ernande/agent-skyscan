// Painel do SkyScan Agent: só conversa com o próprio agente (127.0.0.1), pelos comandos locais.
// Tudo que vem do agente entra como texto (textContent), nunca como HTML.
"use strict";
const HEAD = { "X-SkyScan-Local": "1", "X-SkyScan-From": "painel" };
const ALIVE_MS = 150000;
const $ = (id) => document.getElementById(id);
let codeEnd = 0;

async function api(path, method = "GET", body) {
  const r = await fetch(path, {
    method, headers: body ? { ...HEAD, "Content-Type": "application/json" } : HEAD,
    body: body ? JSON.stringify(body) : undefined, cache: "no-store",
  });
  if (!r.ok) throw new Error(path + " " + r.status);
  return r.status === 204 ? null : r.json();
}

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") e.className = v; else if (k === "text") e.textContent = v; else e.setAttribute(k, v);
  }
  for (const c of children) if (c != null) e.append(c);
  return e;
}

const OS = { windows: "Windows", darwin: "macOS", linux: "Linux" };
const fmtDate = (s) => new Date(s).toLocaleDateString("pt-BR");
function ago(ms) {
  if (ms == null) return "—";
  const s = Math.round(ms / 1000);
  if (s < 60) return `há ${s} s`;
  const m = Math.round(s / 60);
  return m < 60 ? `há ${m} min` : `há ${Math.round(m / 60)} h`;
}
const sinceDate = (s) => (!s || s.startsWith("0001") ? null : Date.now() - new Date(s).getTime());
const ipKey = (ip) => ip.split(".").reduce((a, n) => a * 256 + Number(n), 0);

async function loadStatus() {
  let st;
  try { st = await api("/v1/local/status"); $("down").hidden = true; }
  catch { $("down").hidden = false; return; }
  const i = st.info;
  $("meta").textContent = `v${i.version} · ${OS[i.os] || i.os} · porta ${i.port}`;
  $("pcname").textContent = i.name;
  document.title = `SkyScan Agent · ${i.name}`;
  $("nPhones").textContent = st.clients.length;
  $("data").textContent = st.dataDir ? `Pareamentos em ${st.dataDir}` : "";

  const phones = $("phones");
  phones.replaceChildren();
  if (!st.clients.length) phones.append(el("p", { class: "muted", text: "Nenhum celular pareado ainda." }));
  for (const c of st.clients) {
    const last = sinceDate(c.lastSeen);
    const btn = el("button", { class: "ghost", text: "Desparear" });
    btn.onclick = async () => {
      if (!confirm(`Desparear ${c.name}? O celular vai precisar de um código novo para usar este PC.`)) return;
      await api("/v1/local/unpair", "POST", { id: c.id }); loadStatus();
    };
    phones.append(el("div", { class: "phone" },
      el("div", {}, el("b", { text: c.name }),
        el("span", { text: `pareado em ${fmtDate(c.paired)} · ${last == null ? "ainda não consultou" : "última consulta " + ago(last)}` })),
      btn));
  }

  if (st.code) { codeEnd = st.codeEnd; showCode(st.code); } else if (codeEnd && Date.now() > codeEnd) hideCode();
  const log = $("log");
  const atBottom = log.scrollTop + log.clientHeight >= log.scrollHeight - 4;
  log.textContent = (st.log || []).join("\n") || "Sem mensagens ainda.";
  if (atBottom) log.scrollTop = log.scrollHeight;
}

function showCode(code) {
  $("code").textContent = `${code.slice(0, 3)} ${code.slice(3)}`;
  $("codeBox").hidden = false;
  $("newCode").textContent = "Gerar outro código";
  tick();
}
function hideCode() {
  codeEnd = 0; $("codeBox").hidden = true; $("newCode").textContent = "Mostrar código de pareamento";
}
function tick() {
  if (!codeEnd) return;
  const left = codeEnd - Date.now();
  if (left <= 0) { $("codeLeft").textContent = "Código vencido."; return; }
  const m = Math.floor(left / 60000), s = Math.floor((left % 60000) / 1000);
  $("codeLeft").textContent = `Vale por mais ${m}:${String(s).padStart(2, "0")} e serve para um celular.`;
}

async function newCode() {
  const c = await api("/v1/local/code", "POST");
  codeEnd = Date.now() + c.minutes * 60000;
  showCode(c.code);
  loadStatus();
}

async function loadDevices(sweep = false) {
  const btn = $("sweep");
  if (sweep) { btn.disabled = true; btn.textContent = "Varrendo…"; }
  let n;
  try { n = await api("/v1/local/neighbors" + (sweep ? "?sweep=1" : "")); }
  catch { return; }
  finally { btn.disabled = false; btn.textContent = "Varrer a rede agora"; }

  const rows = $("devices");
  rows.replaceChildren();
  const selfIps = new Set(n.self.map((s) => s.ip));
  const list = [
    ...n.self.map((s) => ({ ip: s.ip, mac: s.mac, iface: s.iface, self: true, seenMs: 0 })),
    ...n.devices.filter((d) => !selfIps.has(d.ip)),
  ].sort((a, b) => ipKey(a.ip) - ipKey(b.ip));
  let alive = 0;
  for (const d of list) {
    const on = d.seenMs != null && d.seenMs <= ALIVE_MS;
    if (on && !d.self) alive++;
    const ipCell = el("td", { class: "mono", text: d.ip });
    if (d.self) ipCell.append(el("span", { class: "tag", text: "este PC" }));
    rows.append(el("tr", d.self ? { class: "self" } : {},
      el("td", {}, el("span", { class: "dot" + (on ? " on" : ""), title: on ? "na rede agora" : "sem resposta recente" })),
      ipCell,
      el("td", { class: "mono", text: d.mac }),
      el("td", { class: "vendor", text: d.self ? d.iface : (d.vendor || "—") }),
      el("td", { text: d.self ? "—" : ago(d.seenMs) })));
  }
  if (!list.length) rows.append(el("tr", {}, el("td", { colspan: "5", class: "muted", text: "A tabela ARP está vazia. Tente varrer a rede." })));
  $("nAlive").textContent = alive;
  $("nMacs").textContent = n.devices.length;

  const ifs = $("ifaces");
  ifs.replaceChildren();
  if (!n.self.length) ifs.append(el("p", { class: "muted", text: "Nenhuma rede local encontrada (o PC está no Wi-Fi ou no cabo?)." }));
  for (const s of n.self) {
    ifs.append(el("div", { class: "iface" },
      el("b", { text: s.iface }), el("span", { class: "mono", text: `${s.ip}/${s.prefix}` }), el("span", { class: "mono", text: s.mac })));
  }
}

document.addEventListener("DOMContentLoaded", () => {
  $("newCode").onclick = newCode;
  $("sweep").onclick = () => loadDevices(true);
  $("quit").onclick = async () => {
    if (!confirm("Encerrar o agente? Os celulares param de receber os MACs até ele iniciar de novo (no próximo login, se estiver instalado).")) return;
    await api("/v1/local/quit", "POST").catch(() => {});
    $("down").hidden = false;
  };
  loadStatus();
  loadDevices(location.hash === "#varrer");
  if (location.hash === "#parear") newCode();
  setInterval(loadStatus, 4000);
  setInterval(() => loadDevices(false), 20000);
  setInterval(tick, 1000);
});
