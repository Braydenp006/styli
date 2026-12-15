// This browser's own accessibility settings (Settings, Accessibility), kept on this device only. Each follows the system
// until set: outlines on controls with the system's "more contrast", less motion with its "reduce motion". They show as
// classes on <html> ("outlines", "calm") that the style sheets key on, so a change applies at once.
const KEY = "styli.a11y";
const hasWindow = typeof window !== "undefined" && typeof window.matchMedia === "function";
const noMedia = { matches: false, addEventListener() {} };
const system = {
  calm: hasWindow ? window.matchMedia("(prefers-reduced-motion: reduce)") : noMedia,
  contrast: hasWindow ? window.matchMedia("(prefers-contrast: more)") : noMedia,
};

/** The settings: outlines "", "on" or "off"; motion "", "reduce" or "full" ("" follows the system). */
export function a11y() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || "{}");
    return { outlines: ["on", "off"].includes(v.outlines) ? v.outlines : "", motion: ["reduce", "full"].includes(v.motion) ? v.motion : "" };
  } catch {
    return { outlines: "", motion: "" }; // storage blocked (a private window): follow the system
  }
}

export function setA11y(change) {
  try { localStorage.setItem(KEY, JSON.stringify({ ...a11y(), ...change })); } catch { /* not remembered */ }
  apply();
}

/** Less motion, by this setting or else the system's. */
export function calm() {
  const m = a11y().motion;
  return m === "reduce" || (m !== "full" && system.calm.matches);
}

function apply() {
  if (typeof document === "undefined") return;
  const o = a11y().outlines;
  document.documentElement.classList.toggle("calm", calm());
  document.documentElement.classList.toggle("outlines", o === "on" || (o !== "off" && system.contrast.matches));
}

system.calm.addEventListener("change", apply);
system.contrast.addEventListener("change", apply);
apply();
