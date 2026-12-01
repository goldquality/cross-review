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
  $("lang").value = v.Language || "en";
  $("lang").disabled = v.LanguageSet;
  text("version", v.Version);
  renderGive(v);
}

// Передача баллов: подсказки «Кому» — команда, сколько можно — всё сверх GiveKeep. Введённое
// человеком не трогаем: окно перерисовывается при каждом изменении состояния.
function renderGive(v) {
  fill($("give-names"), (v.GiveTo || []).map((n) => el("option", null, n)));
  const can = v.GiveMax > 0;
  text("give-note", can ? `доступно ${v.GiveMax} · ${v.GiveKeep} остаются тебе` : `только баллы сверх ${v.GiveKeep}`);
  for (const id of ["give-to", "give-amount", "give-submit"]) $(id).disabled = !can;
  $("give-amount").max = String(Math.max(1, v.GiveMax));
  if (!can) hideGiveConfirm();
}

let giveAsk = null; // передача, которая ждёт подтверждения

function hideGiveConfirm() {
  giveAsk = null;
  $("give-confirm").hidden = true;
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

let requests = [];
let closeAsk = 0; // номер запроса, о закрытии которого спрашиваем

async function loadRequests() {
  const list = $("requests");
  if (!view || !view.Configured) {
    fill(list, [message("muted", "Появятся, когда клиент подключится к брокеру")]);
    return;
  }
  if (!list.children.length) fill(list, [message("muted", "Загружаю…")]);
  try {
    requests = (await call("Requests")) || [];
    renderRequests();
  } catch (err) {
    fill(list, [message("err", errorText(err))]);
  }
}

// renderRequests — «Мои запросы». У идущего — «закрыть»: запрос может ждать замену, которую некому
// взять, а пока он идёт, MR заново не попросить.
function renderRequests() {
  const list = $("requests");
  if (!requests.length) {
    fill(list, [message("muted", "Запросов не было")]);
    return;
  }
  const items = [];
  for (const r of requests) {
    const li = el("li", "request");
    const left = el("div", "stack");
    left.append(el("span", "mono strong", r.Short), el("span", "small muted", r.Jobs));
    const top = el("span", "chips");
    if (r.Open) {
      const b = el("button", "tag", "закрыть");
      b.title = "Отменить ожидание ревьюера и попросить заново";
      b.onclick = () => { closeAsk = r.ID; renderRequests(); };
      top.append(b);
    }
    top.append(el("span", "chip" + (r.Open ? " open" : ""), r.Status));
    const right = el("div", "stack end");
    right.append(top, el("span", "tiny muted num", r.When));
    li.append(left, right);
    items.push(li);
    if (r.Open && r.ID === closeAsk) items.push(closeConfirm(r));
  }
  fill(list, items);
}

// Закрытие не отменить, а новый запрос стоит балл, поэтому сначала вопрос.
function closeConfirm(r) {
  const li = el("li", "confirm row");
  const yes = el("button", "primary", "Закрыть");
  const no = el("button", null, "Отмена");
  no.onclick = () => { closeAsk = 0; renderRequests(); };
  yes.onclick = async () => {
    closeAsk = 0;
    const out = $("request-result");
    out.className = "small muted";
    out.textContent = "Закрываю…";
    try {
      out.textContent = await call("CloseRequest", r.ID);
    } catch (err) {
      out.className = "small err";
      out.textContent = errorText(err);
    }
    loadRequests();
    refresh();
  };
  const buttons = el("span", "buttons");
  buttons.append(yes, no);
  li.append(el("span", "small", `Закрыть запрос по ${r.Short}? Ожидание ревьюера отменится, начатые ревью доработают. Балл не вернётся.`), buttons);
  return li;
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
// Передачу не отменить, поэтому сначала вопрос с именем и числом.
$("give").addEventListener("submit", (e) => {
  e.preventDefault();
  const to = $("give-to").value.trim();
  const n = Number($("give-amount").value);
  const out = $("give-result");
  out.className = "small err";
  if (!to) {
    out.textContent = "Впиши, кому передать";
    return;
  }
  if (!Number.isInteger(n) || n < 1) {
    out.textContent = "Сколько баллов: целое число от 1";
    return;
  }
  if (view && n > view.GiveMax) {
    out.textContent = "Сейчас доступно " + view.GiveMax;
    return;
  }
  out.textContent = "";
  giveAsk = { to, n };
  text("give-question", `Передать ${n} ${points(n)} участнику ${to}?`);
  $("give-confirm").hidden = false;
  $("give-yes").focus();
});
$("give-to").addEventListener("input", hideGiveConfirm);
$("give-amount").addEventListener("input", hideGiveConfirm);
$("give-no").onclick = hideGiveConfirm;
$("give-yes").onclick = async () => {
  const ask = giveAsk;
  hideGiveConfirm();
  if (!ask) return;
  const out = $("give-result");
  out.className = "small muted";
  out.textContent = "Передаю…";
  try {
    out.textContent = await call("Give", ask.to, ask.n);
    $("give-to").value = "";
    $("give-amount").value = "1";
  } catch (err) {
    out.className = "small err";
    out.textContent = errorText(err);
  }
  refresh();
};
$("unpause").onclick = () => act(() => call("Pause", 0));
$("stop").onclick = () => act(() => call("StopCurrent"));
$("log").onclick = () => call("OpenLog");
$("last-log").onclick = () => call("OpenLog");
$("settings").onclick = () => act(() => call("OpenSettings"));
$("settings-err-open").onclick = () => act(() => call("OpenSettings"));
$("update-open").onclick = () => call("OpenReleases");
$("requests-reload").onclick = loadRequests;
$("autostart").onchange = (e) => act(() => call("SetAutostart", e.target.checked));
$("lang").onchange = (e) => act(() => call("SetLanguage", e.target.value === "ru")).then(() => location.reload());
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
