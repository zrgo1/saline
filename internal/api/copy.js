// The button only appears if it can work.
const button = document.querySelector("#copy");
if (navigator.clipboard) {
  button.hidden = false;
  let timer;
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(document.querySelector("#command").textContent);
      button.textContent = "Copied";
    } catch {
      button.textContent = "Not copied";
    }
    clearTimeout(timer);
    timer = setTimeout(() => (button.textContent = "Copy"), 2000);
  });
}
