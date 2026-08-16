// Runs before the page is drawn, so that a closed menu does not flash.
document.documentElement.classList.add("js");
try {
  if (localStorage.getItem("menu") === "closed") document.documentElement.classList.add("closed");
} catch {
  // Storage is blocked. The menu starts open.
}
