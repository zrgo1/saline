// The site works without this file. It draws formulas and adds conveniences.

// Commands that papers use and KaTeX does not have.
const macros = {
  "\\ensuremath": "#1", "\\mbox": "\\text{#1}", "\\textsc": "\\text{#1}", "\\textsl": "\\textit{#1}", "\\mathds": "\\mathbb{#1}", "\\mathbbm": "\\mathbb{#1}",
  "\\lowercase": "#1", "\\uppercase": "#1", "\\MakeLowercase": "#1", "\\MakeUppercase": "#1", "\\normalfont": "", "\\scshape": "", "\\sc": "", "\\upshape": "", "\\boldmath": "",
  "\\widebar": "\\overline{#1}", "\\Tilde": "\\tilde{#1}", "\\Vec": "\\vec{#1}", "\\Hat": "\\hat{#1}", "\\Bar": "\\bar{#1}", "\\mleft": "\\left", "\\mright": "\\right",
  "\\nicefrac": "{#1}/{#2}", "\\Call": "\\text{#1}(#2)", "\\ref": "\\text{#1}", "\\cref": "\\text{#1}", "\\eqref": "\\text{#1}", "\\num": "#1", "\\xspace": "", "\\qedhere": "",
  "\\abs": "\\left|#1\\right|", "\\norm": "\\left\\|#1\\right\\|",
};
for (const el of document.querySelectorAll(".math")) {
  const source = el.textContent;
  try {
    // Copied, because a formula could redefine them.
    katex.render(source, el, { displayMode: el.classList.contains("display"), strict: false, maxSize: 20, macros: { ...macros } });
  } catch {
    el.textContent = source;
    el.classList.add("undrawn");
  }
}

if (navigator.clipboard) {
  for (const command of document.querySelectorAll(".command")) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "Copy";
    button.setAttribute("aria-live", "polite");
    let timer;
    button.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(command.firstElementChild.textContent);
        button.textContent = "Copied";
      } catch {
        button.textContent = "Failed";
      }
      clearTimeout(timer);
      timer = setTimeout(() => (button.textContent = "Copy"), 2000);
    });
    command.append(button);
  }
}

// Long results are cut, so that the next one is in reach.
for (const excerpt of document.querySelectorAll(".result .excerpt")) {
  if (excerpt.scrollHeight < 560) continue;
  excerpt.classList.add("cut");
  const button = document.createElement("button");
  button.type = "button";
  button.className = "more";
  button.textContent = "Show all";
  button.addEventListener("click", () => {
    excerpt.classList.remove("cut");
    excerpt.tabIndex = -1;
    excerpt.focus({ preventScroll: true });
    button.remove();
  });
  excerpt.after(button);
}

// Choosing a kind searches again, except with the arrow keys, which pass over
// the kinds in between. Enter searches then.
const form = document.querySelector("form[role=search]");
let arrow = false;
form?.addEventListener("keydown", (event) => (arrow = event.key.startsWith("Arrow")));
form?.addEventListener("pointerdown", () => (arrow = false));
form?.addEventListener("change", (event) => {
  if (event.target.name === "kind" && !arrow && form.elements.q.value.trim()) form.requestSubmit();
});

// Marks the section being read in the sidebar.
const links = new Map([...document.querySelectorAll("#contents ul ul a")].filter((a) => a.pathname === location.pathname && document.querySelector(a.hash)).map((a) => [a.hash.slice(1), a]));
if (links.size) {
  const headings = [...links.keys()].map((id) => document.getElementById(id));
  const mark = () => {
    const end = document.documentElement.scrollHeight - innerHeight;
    const start = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop);
    const top = (h) => h.getBoundingClientRect().top;
    // The section in the address stays marked while the page is about where its
    // link leads. For the last sections that is the end of the page.
    const linked = headings.find((h) => h.id === location.hash.slice(1));
    let current = linked;
    if (!linked || Math.abs(Math.min(top(linked) + scrollY - start, end) - scrollY) > 80) {
      // Otherwise it is the last one above a line under the header. The line
      // moves down near the end, so that every section gets its turn.
      const zone = Math.min(end, innerHeight - start);
      const line = zone > 0 ? innerHeight - (innerHeight - start) * Math.min((end - scrollY) / zone, 1) : start;
      current = headings.findLast((h) => top(h) <= line + 1);
    }
    for (const [id, a] of links) {
      a.classList.toggle("current", id === current?.id);
      if (id === current?.id) a.setAttribute("aria-current", "location");
      else a.removeAttribute("aria-current");
    }
  };
  addEventListener("hashchange", mark);
  addEventListener("scroll", mark, { passive: true });
  addEventListener("resize", mark);
  mark();
}

const bar = document.querySelector(".top");
const underline = () => bar.classList.toggle("scrolled", scrollY > 0);
addEventListener("scroll", underline, { passive: true });
underline();

// The menu is a column on wide screens, open unless it was closed before. On
// narrow ones it covers the page, and starts closed.
const root = document.documentElement;
const menu = document.querySelector("#menu");
const wide = matchMedia("(min-width: 60rem)");
const showMenu = (open) => {
  root.classList.toggle("open", open && !wide.matches);
  if (wide.matches) root.classList.toggle("closed", !open);
  menu.setAttribute("aria-expanded", open);
  for (const el of document.querySelectorAll("main, .end")) el.inert = open && !wide.matches;
};
const resetMenu = () => showMenu(wide.matches && !root.classList.contains("closed"));
menu.addEventListener("click", () => {
  const open = menu.getAttribute("aria-expanded") !== "true";
  root.classList.add("slides");
  setTimeout(() => root.classList.remove("slides"), 300);
  showMenu(open);
  if (!wide.matches) return;
  try {
    localStorage.setItem("menu", open ? "open" : "closed");
  } catch {
    // Storage is blocked. The choice lasts until the next page.
  }
});
document.addEventListener("click", (event) => {
  if (!wide.matches && event.target.closest("#contents a, .skip")) showMenu(false);
});
// Going back can show the page as it was left, with the menu of that time.
addEventListener("pageshow", (event) => {
  if (!event.persisted) return;
  try {
    root.classList.toggle("closed", localStorage.getItem("menu") === "closed");
  } catch {
    // Storage is blocked.
  }
  resetMenu();
});
addEventListener("keydown", (event) => {
  if (event.key === "Escape" && root.classList.contains("open")) {
    showMenu(false);
    menu.focus();
  }
});
wide.addEventListener("change", resetMenu);
resetMenu();
