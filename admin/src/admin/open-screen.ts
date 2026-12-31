import { go } from "./router";

// Goes to a screen, then puts the focus in one of its controls once it is there.
export function goAndFocus(to: string, selector: string) {
  // The control of the screen being left, if another is wanted.
  const stale = location.hash !== to && document.querySelector(selector);
  const focus = () => {
    const found = document.querySelector<HTMLElement>(selector);
    if (!found || found === stale || location.hash !== to) return false;
    found.focus();
    // The control that opens a dialog opens it: the form is where the person goes next.
    if (found.dataset.open) found.click();
    return true;
  };
  go(to);
  // After the dialog has given the focus back.
  setTimeout(() => {
    if (focus()) return;
    const observer = new MutationObserver(() => focus() && observer.disconnect());
    observer.observe(document, { childList: true, subtree: true });
    setTimeout(() => observer.disconnect(), 5000);
  });
}
