import { Call, Events } from "/wails/runtime.js";
import { el, fill } from "/dom.js";

const call = (method, ...args) => Call.ByName("main.UI." + method, ...args);
const stack = document.getElementById("stack");

function card(t) {
  const c = el("div", "card");
  c.onmouseenter = () => call("ToastHover", t.ID, true);
  c.onmouseleave = () => call("ToastHover", t.ID, false);
  const row = el("div", "top");
  row.append(el("div", "icon"));
  const body = el("div", "text");
  const head = el("div", "head");
  head.append(el("span", "", "cross-review"), el("span", "", t.Meta || ""));
  body.append(head);
  if (t.Title) body.append(el("div", "title", t.Title));
  if (t.Body) body.append(el("div", "body", t.Body));
  row.append(body);
  c.append(row);
  const buttons = (t.Buttons || []).map((label, i) => {
    const b = el("button", i === t.Primary ? "primary" : "", label);
    b.onclick = (e) => { e.stopPropagation(); call("ToastAction", t.ID, i); };
    return b;
  });
  if (buttons.length) {
    const box = el("div", "actions");
    box.style.gridTemplateColumns = `repeat(${buttons.length}, minmax(0, 1fr))`;
    box.append(...buttons);
    c.append(box);
  } else {
    c.classList.add("clickable");
    c.onclick = () => call("ToastAction", t.ID, -1);
  }
  if (t.Total > 0) {
    // Полоска отсчёта: отрицательная задержка — сколько уже прошло, так она не начинается заново,
    // когда стопку перерисовывают.
    const bar = el("div", "bar");
    const fillBar = el("div");
    fillBar.style.animationDuration = t.Total + "ms";
    fillBar.style.animationDelay = -(t.Total - t.Left) + "ms";
    bar.append(fillBar);
    c.append(bar);
  }
  return c;
}

let last = 0;
function measure() {
  if (document.documentElement.clientWidth === 0) {
    // Скрытое окно GTK не имеет ширины, мерить нечего: пусть Go покажет панель, тогда перемеряем.
    if (stack.children.length && last !== -1) {
      last = -1;
      call("PanelResize", 0);
    }
    return;
  }
  const h = Math.ceil(stack.getBoundingClientRect().height);
  if (h !== last) {
    last = h;
    call("PanelResize", h);
  }
}

async function refresh() {
  const list = await call("Toasts");
  fill(stack, (list || []).map(card));
  last = 0; // показать панель заново, даже если высота та же
  measure();
}

// Перемеряем при каждом изменении размера: пока окно скрыто, у WebView бывает нулевая ширина (GTK),
// и первая мерка врёт. requestAnimationFrame не годится: в скрытом окне кадры не рисуются.
new ResizeObserver(measure).observe(stack);
Events.On("toasts", refresh);
refresh();
