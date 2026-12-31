import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { readAnswer } from "./admin/sso/answer";
import "./app.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element");
}
// The admin follows the system's colour scheme: the Ink theme of the design system is the `dark` class.
if (location.pathname.startsWith("/admin")) {
  readAnswer();
  const scheme = matchMedia("(prefers-color-scheme: dark)");
  // Set once, then again when the system changes.
  (scheme.onchange = () => document.documentElement.classList.toggle("dark", scheme.matches))();
}
createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
