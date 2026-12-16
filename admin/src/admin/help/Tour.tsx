import { useEffect, useEffectEvent, useRef, useState } from "react";
import { setSeen, type HelpStep } from "./catalog";
import { h } from "./guide-words";
import "./tour.css";

// Spec: F-AIDE-01, ADR 0079: a guided tour of a few steps. It sits in a corner, points at a part of the
// screen when there is one, and never takes the keyboard or locks the page: the work goes on under it.
// Escape, "Skip the tour" or the last step end it, and the end is remembered for the person.

const mark = "data-help-current";

// The part of the screen a step points at, once it is there (a lazy screen draws late).
function usePointer(target: string | undefined) {
  useEffect(() => {
    if (!target) return;
    let pointed: Element | null = null;
    const point = () => {
      pointed = document.querySelector(`[data-help-target="${target}"]`);
      pointed?.setAttribute(mark, "");
      pointed?.scrollIntoView({ block: "nearest" });
      return !!pointed;
    };
    const watch = new MutationObserver(() => point() && watch.disconnect());
    if (!point()) watch.observe(document.body, { childList: true, subtree: true });
    return () => {
      watch.disconnect();
      pointed?.removeAttribute(mark);
    };
  }, [target]);
}

export default function Tour(props: { name: string; steps: HelpStep[]; onEnd: () => void }) {
  const [at, setAt] = useState(0);
  const card = useRef<HTMLElement>(null);
  const step = props.steps[at];
  const last = at === props.steps.length - 1;
  usePointer(step?.target);
  const end = () => {
    void setSeen(props.name, true).catch(() => undefined); // a tour that cannot be remembered is still over
    props.onEnd();
  };
  const onEscape = useEffectEvent((event: KeyboardEvent) => {
    if (event.key !== "Escape" || event.defaultPrevented) return;
    // From a field Escape belongs to the field; from the card or the page itself (its title takes the
    // focus when a screen opens) it ends the tour.
    const active = document.activeElement;
    if (
      active === document.body ||
      active?.hasAttribute("data-screen-title") ||
      card.current?.contains(active)
    )
      end();
  });
  useEffect(() => {
    const key = (event: KeyboardEvent) => onEscape(event);
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  if (!step) return null;
  const values = { step: at + 1, total: props.steps.length };
  return (
    <section ref={card} className="help-tour" aria-label={h("tour.label", values)}>
      <div aria-live="polite">
        <h2>{step.title}</h2>
        <p>{step.body}</p>
      </div>
      <p className="help-tour-count">
        {h("tour.step", values)} {h("tour.escape")}
      </p>
      <div className="help-tour-actions">
        <button type="button" className="admin-button" onClick={end}>
          {h("tour.skip")}
        </button>
        {at > 0 && (
          <button type="button" className="admin-button" onClick={() => setAt(at - 1)}>
            {h("tour.back")}
          </button>
        )}
        <button
          type="button"
          className="admin-button admin-primary"
          onClick={() => (last ? end() : setAt(at + 1))}
        >
          {last ? h("tour.done") : h("tour.next")}
        </button>
      </div>
    </section>
  );
}
