for (const box of document.querySelectorAll("[data-rubrel-player]")) {
  const button = box.querySelector("button");
  button.addEventListener("click", () => {
    const frame = document.createElement("iframe");
    frame.title = button.textContent;
    frame.setAttribute("sandbox", "allow-scripts allow-same-origin allow-presentation");
    frame.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
    frame.referrerPolicy = "strict-origin-when-cross-origin";
    frame.src = box.dataset.rubrelPlayer;
    box.replaceChildren(frame);
    frame.focus();
  });
  box.hidden = false;
}
