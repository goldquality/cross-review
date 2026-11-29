import { Call, Events } from "/wails/runtime.js";
import { el, fill, text, errorText } from "/dom.js";

// Матовое окно: система размывает то, что под ним, а фон страницы — полупрозрачный.
if (new URLSearchParams(location.search).has("glass")) document.documentElement.classList.add("glass");

const call = (method, ...args) => Call.ByName("main.UI." + method, ...args);
const $ = (id) => document.getElementById(id);
let view = null;

function minutes(startedMs) {
  return Math.max(0, Math.floor((Date.now() - startedMs) / 60000));
}

// points — «балл», «балла», «баллов».
function points(n) {
  const d = n % 10, h = n % 100;
  if (d === 1 && h !== 11) return "балл";
  if (d >= 2 && d <= 4 && (h < 12 || h > 14)) return "балла";
  return "баллов";
}

function dot(kind) {
  return el("span", "dot small-dot " + kind);
}

function render(v) {
  view = v;
  text("name", v.Name);
  $("dot").className = "dot " + v.Kind;
  text("balance", v.Balance);
  text("balance-word", points(v.Balance));

  $("update").hidden = !v.Update;
  text("update-text", v.Update ? "Вышла версия " + v.Update : "");
  $("settings-err").hidden = !v.SettingsErr;
  text("settings-err-text", v.SettingsErr ? "Ошибка в настройках: " + v.SettingsErr : "");

  $("state-word").className = "word " + v.StateKind;
  text("state-word", v.StateWord);
  text("state-rest", v.StateRest);

  $("current").hidden = !v.Current;
  if (v.Current) text("current-text", `просит ${v.Current.Requester} · идёт ${minutes(v.Current.Started)} мин`);
  $("paused").hidden = !v.PausedUntil;
  $("pause").hidden = !!v.PausedUntil || !!v.Current;
  const chips = (v.PauseHours || []).map((h) => {
    const b = el("button", "tag mono", h + "ч");
    b.onclick = () => act(() => call("Pause", h));
    return b;
  });
  fill($("pause"), [el("span", "tiny muted", "пауза"), ...chips]);
  $("last-log").hidden = !v.LastLog || !!v.Current;

  const team = v.Team || [];
  $("team-box").hidden = !team.length;
  text("team-note", "онлайн " + v.TeamOnline + " · по баллам");
  fill($("team"), team.map((m) => {
    const li = el("li", "teammate" + (m.Kind === "offline" ? " away" : ""));
    const name = m.Name + (m.Me ? " (ты)" : "");
    const nameEl = el("span", m.Me ? "name me" : "name", name);
    nameEl.title = name;
    li.append(dot(m.Kind), nameEl, el("span", "small muted", m.State), el("span", "num", m.Balance));
    return li;
  }));

  const projects = v.Projects || [];
  fill($("projects"), projects.length ? projects.map((p) => {
    const li = el("li", "member");
    li.append(dot(p.Ignored ? "offline" : "online"), el("span", "mono grow" + (p.Ignored ? " muted" : ""), p.Repo));
    if (p.Ignored) li.append(el("span", "small err", "брокер не разрешает"));
    return li;
  }) : [el("li", "small muted", "Проектов нет: впиши их в файл настроек")]);
  $("autostart").checked = v.Autostart;
  text("version", v.Version);
}

async function refresh() {
  try {
    render(await call("View"));
  } catch (err) {
    showError(err);
  }
}

function showError(err) {
  const p = $("action-err");
  p.textContent = err ? errorText(err) : "";
  p.hidden = !err;
}

function message(cls, s) {
  return el("li", "small " + cls, s);
}

async function loadRequests() {
  const list = $("requests");
  if (!view || !view.Configured) {
    fill(list, [message("muted", "Появятся, когда клиент подключится к брокеру")]);
    return;
  }
  if (!list.children.length) fill(list, [message("muted", "Загружаю…")]);
  try {
    const reqs = await call("Requests");
    if (!reqs || !reqs.length) {
      fill(list, [message("muted", "Запросов не было")]);
      return;
    }
    fill(list, reqs.map((r) => {
      const li = el("li", "request");
      const left = el("div", "stack");
      left.append(el("span", "mono strong", r.Short), el("span", "small muted", r.Jobs));
      const right = el("div", "stack end");
      right.append(el("span", "chip" + (r.Open ? " open" : ""), r.Status), el("span", "tiny muted num", r.When));
      li.append(left, right);
      return li;
    }));
  } catch (err) {
    fill(list, [message("err", errorText(err))]);
  }
}

// act — действие кнопки: ошибку показать под строкой состояния, окно обновить.
async function act(fn) {
  try {
    await fn();
    showError(null);
  } catch (err) {
    showError(err);
  }
  refresh();
}

$("request").addEventListener("submit", async (e) => {
  e.preventDefault();
  const out = $("request-result");
  out.className = "small muted";
  out.textContent = "Отправляю…";
  try {
    out.textContent = await call("Request", $("link").value);
    $("link").value = "";
    loadRequests();
  } catch (err) {
    out.className = "small err";
    out.textContent = errorText(err);
  }
  refresh();
});
$("unpause").onclick = () => act(() => call("Pause", 0));
$("stop").onclick = () => act(() => call("StopCurrent"));
$("log").onclick = () => call("OpenLastLog");
$("last-log").onclick = () => call("OpenLastLog");
$("settings").onclick = () => act(() => call("OpenSettings"));
$("settings-err-open").onclick = () => act(() => call("OpenSettings"));
$("update-open").onclick = () => call("OpenReleases");
$("requests-reload").onclick = loadRequests;
$("autostart").onchange = (e) => act(() => call("SetAutostart", e.target.checked));
$("quit").onclick = () => call("Quit");

// Окно открыли: свежие данные, мои запросы и ссылка из буфера в пустом поле.
async function opened() {
  await refresh();
  loadRequests();
  if (!$("link").value) {
    const link = await call("ClipboardMR").catch(() => "");
    if (link) $("link").value = link;
  }
}

Events.On("state", refresh);
window.addEventListener("focus", opened);
setInterval(() => { if (view && view.Current) render(view); }, 30000); // минуты текущего ревью
opened();
