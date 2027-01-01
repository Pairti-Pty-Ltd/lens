// The section spine. Without this script the nav is a plain list of links.
// With it, the names sit on a drum that turns as the page scrolls, and the
// current section faces the reader beside the blue tick.
(() => {
  const nav = document.querySelector(".spine");
  if (!nav) return;
  const links = [...nav.querySelectorAll('a[href^="#"]')];
  const items = links.map((a) => a.parentElement);
  const targets = links.map((a) => document.getElementById(a.hash.slice(1)));
  if (!links.length || targets.some((t) => !t)) return;

  const STEP = 24; // degrees between names on the drum
  const RADIUS = 120; // px from the drum's axis to its face
  const motion = window.matchMedia("(prefers-reduced-motion: no-preference)");
  let tops = [];
  let focused = -1;
  let queued = false;

  const measure = () => {
    tops = targets.map((t) => t.getBoundingClientRect().top + window.scrollY);
  };

  // Position along the page in sections. Section k faces front at k + 0.5.
  const position = () => {
    const ref = window.scrollY + window.innerHeight * 0.4;
    const end = document.documentElement.scrollHeight - window.innerHeight;
    let p = 0;
    for (let i = 0; i < tops.length; i++) {
      if (ref < tops[i]) break;
      const next = i + 1 < tops.length ? tops[i + 1] : tops[i] + window.innerHeight;
      p = i + Math.min(1, (ref - tops[i]) / Math.max(1, next - tops[i]));
    }
    if (window.scrollY >= end - 2) p = tops.length - 0.5;
    return Math.min(tops.length - 0.5, Math.max(0.5, p));
  };

  const render = () => {
    queued = false;
    const p = focused >= 0 ? focused + 0.5 : position();
    const current = Math.min(items.length - 1, Math.floor(p));
    const turning = motion.matches;
    nav.classList.toggle("drum", turning);
    nav.style.setProperty("--turn", p.toFixed(3));
    items.forEach((li, k) => {
      const here = k === current;
      if (here) links[k].setAttribute("aria-current", "true");
      else links[k].removeAttribute("aria-current");
      if (!turning) {
        li.style.transform = "";
        li.style.opacity = "";
        li.style.pointerEvents = "";
        return;
      }
      const angle = (k + 0.5 - p) * STEP;
      const face = Math.cos((angle * Math.PI) / 180);
      li.style.transform = `translateY(-50%) translateZ(${-RADIUS}px) rotateX(${-angle}deg) translateZ(${RADIUS}px)`;
      li.style.opacity = Math.max(0, face) ** 2.2;
      li.style.pointerEvents = Math.abs(angle) > 84 ? "none" : "";
    });
  };

  const queue = () => {
    if (!queued) {
      queued = true;
      window.requestAnimationFrame(render);
    }
  };

  nav.addEventListener("focusin", (e) => {
    const k = links.indexOf(e.target);
    if (k >= 0) {
      focused = k;
      queue();
    }
  });
  nav.addEventListener("focusout", () => {
    focused = -1;
    queue();
  });

  const remeasure = () => {
    measure();
    queue();
  };
  window.addEventListener("scroll", queue, { passive: true });
  window.addEventListener("resize", remeasure);
  window.addEventListener("load", remeasure);
  motion.addEventListener("change", queue);
  if ("ResizeObserver" in window) new ResizeObserver(remeasure).observe(document.body);
  remeasure();
})();


// The menu button on smaller screens. On wider screens the menu is inline.
(() => {
  const button = document.querySelector(".menu-toggle");
  const menu = document.getElementById("site-menu");
  if (!button || !menu) return;
  const header = button.closest("header");
  const wide = window.matchMedia("(min-width: 48rem)");

  const setOpen = (open) => {
    button.setAttribute("aria-expanded", String(open));
  };
  const isOpen = () => button.getAttribute("aria-expanded") === "true";

  button.addEventListener("click", () => setOpen(!isOpen()));
  menu.addEventListener("click", (event) => {
    if (event.target.closest("a")) setOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && isOpen()) {
      setOpen(false);
      button.focus();
    }
  });
  document.addEventListener("click", (event) => {
    if (isOpen() && !header.contains(event.target)) setOpen(false);
  });
  header.addEventListener("focusout", (event) => {
    if (isOpen() && event.relatedTarget && !header.contains(event.relatedTarget)) setOpen(false);
  });
  wide.addEventListener("change", () => setOpen(false));
})();
