const copyButton = document.querySelector("#copy-config");
const config = document.querySelector("#mcp-config");
const copyStatus = document.querySelector("#copy-status");

copyButton.hidden = false;
copyButton.addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(config.textContent);
    copyStatus.textContent = "Copied";
  } catch {
    const range = document.createRange();
    range.selectNodeContents(config);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    copyStatus.textContent = "JSON selected for copying";
  }
});
