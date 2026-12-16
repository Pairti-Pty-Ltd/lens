// Recordings load and play only when they come near the screen, and pause
// when they leave it. Until a recording plays, its still picture shows. Without
// this script, or with reduced motion, the stills stay.
(() => {
  const quiet = window.matchMedia("(prefers-reduced-motion: reduce)");
  const figures = [...document.querySelectorAll(".window")].filter((f) => f.querySelector("video.motion"));
  if (!figures.length || !("IntersectionObserver" in window)) return;

  const watch = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        const video = entry.target.querySelector("video.motion");
        if (entry.isIntersecting && !quiet.matches) {
          video.preload = "auto";
          const started = video.play();
          if (started) started.catch(() => {});
        } else if (!video.paused) {
          video.pause();
        }
      }
    },
    { rootMargin: "25% 0px" },
  );

  for (const figure of figures) {
    const video = figure.querySelector("video.motion");
    video.addEventListener("playing", () => figure.classList.add("playing"), { once: true });
    watch.observe(figure);
  }

  quiet.addEventListener("change", () => {
    if (!quiet.matches) return;
    for (const figure of figures) {
      figure.querySelector("video.motion").pause();
      figure.classList.remove("playing");
    }
  });
})();
