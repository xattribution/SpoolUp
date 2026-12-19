// The website's few behaviors: the live-state story, the theme tabs and the live demo frame.
// No requests leave this site; the demo is the deck itself, copied to demo/ by the build.
"use strict";
(function () {
  var reduce = window.matchMedia("(prefers-reduced-motion: reduce)");

  // ---- The story: real frames from the simulated game, advancing on their own (unless the
  // reader asked for less motion), and by hand.
  var story = document.querySelector("[data-story]");
  if (story) {
    var frames = story.querySelectorAll(".screen img");
    var steps = story.querySelectorAll(".story-steps li");
    var at = 0, timer = null, visible = false, hovering = false;
    var show = function (i) {
      at = (i + frames.length) % frames.length;
      for (var k = 0; k < frames.length; k++) {
        frames[k].classList.toggle("on", k === at);
        steps[k].classList.toggle("on", k === at);
        steps[k].querySelector("button").setAttribute("aria-current", k === at ? "step" : "false");
      }
      // on narrow screens the steps are a strip: keep the current one in it (never scrolls the page)
      var strip = steps[at].parentNode;
      if (strip.scrollWidth > strip.clientWidth) strip.scrollTo({ left: steps[at].offsetLeft - 20, behavior: reduce.matches ? "auto" : "smooth" });
    };
    var run = function () {
      clearInterval(timer); timer = null;
      if (visible && !hovering && !reduce.matches) timer = setInterval(function () { show(at + 1); }, 3600);
      story.classList.toggle("playing", !!timer);
    };
    Array.prototype.forEach.call(steps, function (li, i) {
      li.querySelector("button").addEventListener("click", function () { show(i); run(); });
    });
    story.addEventListener("pointerenter", function () { hovering = true; run(); });
    story.addEventListener("pointerleave", function () { hovering = false; run(); });
    if ("IntersectionObserver" in window) {
      new IntersectionObserver(function (es) {
        visible = es[0].isIntersecting;
        // load the other frames once the story is near, so the page itself stays light
        if (visible) for (var k = 0; k < frames.length; k++) if (frames[k].dataset.src) { frames[k].src = frames[k].dataset.src; delete frames[k].dataset.src; }
        run();
      }, { rootMargin: "400px" }).observe(story);
    }
    show(0);
  }

  // ---- The live demo: an iframe of the real deck at a tablet's 1280 × 800, scaled to its frame.
  var demo = document.querySelector("[data-demo]");
  var full = document.querySelector("[data-fullscreen]");
  var switches = document.querySelectorAll(".switcher button");
  var theme = "meridian";
  var frame = null;
  var url = function () { return "demo/?demo=takeoff&theme=" + theme; };
  var fit = function () {
    if (!frame) return;
    var w = demo.querySelector(".screen").clientWidth;
    frame.style.transform = "scale(" + (w / 1280) + ")";
  };
  var start = function () {
    if (frame) return;
    demo.classList.add("loading");
    frame = document.createElement("iframe");
    frame.title = "SpoolUp live demo: the deck running a simulated game";
    frame.src = url();
    frame.setAttribute("allow", "autoplay");
    frame.addEventListener("load", function () {
      demo.classList.remove("loading");
      var p = demo.querySelector(".play"), poster = demo.querySelector(".poster");
      if (p) p.remove();
      if (poster) poster.remove();
    });
    demo.querySelector(".screen").appendChild(frame);
    fit();
  };
  var setTheme = function (id, load) {
    theme = id;
    Array.prototype.forEach.call(switches, function (b) { b.setAttribute("aria-pressed", String(b.dataset.theme === id)); });
    if (full) full.href = url();
    var poster = demo && demo.querySelector(".poster");
    if (poster) poster.src = "img/deck-" + id + ".webp";
    if (frame) frame.src = url();
    else if (load) start();
  };
  if (demo) {
    var wide = window.matchMedia("(min-width: 900px)");
    demo.querySelector("[data-play]").addEventListener("click", function () {
      // phones and small tablets get the deck full screen: that's how it's meant to be held
      if (!wide.matches) { location.href = url(); return; }
      start();
    });
    Array.prototype.forEach.call(switches, function (b) {
      b.addEventListener("click", function () { setTheme(b.dataset.theme, wide.matches); });
    });
    if ("ResizeObserver" in window) new ResizeObserver(fit).observe(demo);
    else window.addEventListener("resize", fit);
    // on a large screen, start the deck once the frame is mostly in view
    var saveData = navigator.connection && navigator.connection.saveData;
    if ("IntersectionObserver" in window && !saveData) {
      var io = new IntersectionObserver(function (es) {
        if (es[0].isIntersecting && wide.matches) { start(); io.disconnect(); }
      }, { threshold: 0.45 });
      io.observe(demo);
    }
  }

  // ---- Theme tabs (a tablist over screenshots), with a link into the live demo.
  var tabs = document.querySelectorAll("[data-themes] [role=tab]");
  var img = document.querySelector("[data-theme-img]");
  var panel = document.getElementById("panel-themes");
  var tryLink = document.querySelector("[data-try-theme]");
  var pick = function (tab, focus) {
    Array.prototype.forEach.call(tabs, function (t) {
      var on = t === tab;
      t.setAttribute("aria-selected", String(on));
      t.tabIndex = on ? 0 : -1;
    });
    panel.setAttribute("aria-labelledby", tab.id);
    if (focus) tab.focus();
    if (img.getAttribute("src") === tab.dataset.img) return;
    img.classList.add("swap");
    var next = new Image();
    next.onload = next.onerror = function () { img.src = tab.dataset.img; img.alt = tab.dataset.alt; img.classList.remove("swap"); };
    next.src = tab.dataset.img;
    tryLink.textContent = "Try " + tab.querySelector("b").textContent + " live";
    tryLink.dataset.theme = tab.dataset.theme;
  };
  Array.prototype.forEach.call(tabs, function (t, i) {
    t.addEventListener("click", function () { pick(t); });
    t.addEventListener("keydown", function (e) {
      var d = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key];
      if (e.key === "Home") d = -i; else if (e.key === "End") d = tabs.length - 1 - i;
      if (d === undefined) return;
      e.preventDefault();
      pick(tabs[(i + d + tabs.length) % tabs.length], true);
    });
  });
  if (tryLink) {
    tryLink.dataset.theme = "meridian";
    tryLink.addEventListener("click", function () { setTheme(tryLink.dataset.theme, window.matchMedia("(min-width: 900px)").matches); });
  }
})();
