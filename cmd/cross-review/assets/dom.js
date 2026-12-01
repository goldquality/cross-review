// Отрисовка без разбора HTML: всё, что пришло из Go (а там бывают строки брокера), попадает в DOM
// только через textContent. Свойств и методов, которые разбирают строку как разметку, в этих
// файлах нет — это проверяет TestAssetsRenderTextOnly.

import { Call } from "/wails/runtime.js";

export function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined && text !== null) e.textContent = String(text);
  return e;
}

export function fill(parent, children) {
  parent.replaceChildren(...children);
}

export function text(id, value) {
  document.getElementById(id).textContent = value ?? "";
}

export function errorText(err) {
  return (err && err.message) || String(err);
}

// Английская система: русские тексты страницы (и из Go, и из самой страницы) Go заменяет на английские
// после каждой перерисовки. Что уже переводили, помним; без перевода остаётся русский.
const cache = new Map();
const cyrillic = /[А-Яа-яЁё]/;
async function translate() {
  const items = [];
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    if (n.nodeType === Node.TEXT_NODE) {
      if (cyrillic.test(n.data)) items.push([n, "data"]);
    } else {
      for (const a of ["title", "placeholder", "aria-label"]) {
        if (cyrillic.test(n.getAttribute(a) || "")) items.push([n, a]);
      }
    }
  }
  const get = (n, a) => (a === "data" ? n.data : n.getAttribute(a));
  const fresh = [...new Set(items.map(([n, a]) => get(n, a).trim()).filter((s) => !cache.has(s)))];
  if (fresh.length) {
    const out = await Call.ByName("main.UI.Tr", fresh);
    fresh.forEach((s, i) => cache.set(s, out[i]));
  }
  for (const [n, a] of items) {
    const s = get(n, a), t = cache.get(s.trim());
    if (t && t !== s.trim()) {
      const v = s.replace(s.trim(), () => t);
      if (a === "data") n.data = v; else n.setAttribute(a, v);
    }
  }
}
let queued = false;
new MutationObserver(() => {
  if (!queued) {
    queued = true;
    queueMicrotask(() => { queued = false; translate(); });
  }
}).observe(document, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["title", "placeholder", "aria-label"] });
translate();
