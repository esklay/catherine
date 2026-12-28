/* ЧЕЛОВЕКОВЕДЕНИЕ — интерактив без зависимостей */
(function () {
  "use strict";

  var doc = document;
  var reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  /* ---------- шапка ---------- */
  var header = doc.querySelector("[data-header]");
  if (header) {
    var onScroll = function () {
      header.classList.toggle("is-scrolled", window.scrollY > 8);
    };
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
  }

  /* ---------- мобильное меню ---------- */
  var burger = doc.querySelector("[data-burger]");
  var menu = doc.querySelector("[data-menu]");
  if (burger && menu) {
    var setMenu = function (open) {
      burger.setAttribute("aria-expanded", open ? "true" : "false");
      menu.classList.toggle("is-open", open);
      doc.body.classList.toggle("is-locked", open);
      if (open) {
        menu.hidden = false;
        window.setTimeout(function () { menu.style.pointerEvents = "auto"; }, 10);
      } else {
        window.setTimeout(function () {
          if (burger.getAttribute("aria-expanded") === "false") menu.hidden = true;
        }, 560);
      }
    };
    setMenu(false);
    burger.addEventListener("click", function () {
      setMenu(burger.getAttribute("aria-expanded") !== "true");
    });
    menu.addEventListener("click", function (e) {
      if (e.target.closest("a")) setMenu(false);
    });
    doc.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && burger.getAttribute("aria-expanded") === "true") {
        setMenu(false);
        burger.focus();
      }
    });
    window.addEventListener("resize", function () {
      if (window.innerWidth > 1180 && burger.getAttribute("aria-expanded") === "true") setMenu(false);
    });
  }

  /* ---------- выпадающий список языков ---------- */
  var langSwitch = doc.querySelector("[data-lang-switch]");
  if (langSwitch) {
    var langToggle = langSwitch.querySelector(".lang-toggle");
    var setLang = function (open) {
      langSwitch.classList.toggle("is-open", open);
      if (langToggle) langToggle.setAttribute("aria-expanded", open ? "true" : "false");
    };
    langToggle.addEventListener("click", function (e) {
      e.stopPropagation();
      setLang(langSwitch.classList.contains("is-open") === false);
    });
    doc.addEventListener("click", function (e) {
      if (!langSwitch.contains(e.target)) setLang(false);
    });
    langSwitch.addEventListener("focusout", function (e) {
      if (!langSwitch.contains(e.relatedTarget)) setLang(false);
    });
    doc.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && langSwitch.classList.contains("is-open")) {
        setLang(false);
        langToggle.focus();
      }
    });
  }

  /* ---------- слайдер ---------- */
  var slider = doc.querySelector("[data-slider]");
  if (slider) {
    var track = slider.querySelector("[data-track]");
    var slides = Array.prototype.slice.call(slider.querySelectorAll("[data-slide]"));
    var dotsBox = slider.querySelector("[data-dots]");
    var counter = slider.querySelector("[data-counter]");
    var btnPrev = slider.querySelector("[data-prev]");
    var btnNext = slider.querySelector("[data-next]");
    var index = 0;
    var timer = null;
    var DELAY = 7500;

    var pad = function (n) { return (n < 10 ? "0" : "") + n; };

    var dots = slides.map(function (_, i) {
      var b = doc.createElement("button");
      b.type = "button";
      b.className = "hero-dot";
      b.setAttribute("aria-label", "Слайд " + (i + 1));
      b.addEventListener("click", function () { go(i); });
      if (dotsBox) dotsBox.appendChild(b);
      return b;
    });

    var go = function (i) {
      if (!slides.length) return;
      index = (i + slides.length) % slides.length;
      track.style.transform = "translateX(" + (-index * 100) + "%)";
      slides.forEach(function (s, k) {
        s.classList.toggle("is-active", k === index);
        s.setAttribute("aria-hidden", k === index ? "false" : "true");
      });
      dots.forEach(function (d, k) { d.classList.toggle("is-active", k === index); });
      if (counter) counter.textContent = pad(index + 1);
    };

    var start = function () {
      if (reduce || slides.length < 2) return;
      stop();
      timer = window.setInterval(function () { go(index + 1); }, DELAY);
    };
    var stop = function () { if (timer) { window.clearInterval(timer); timer = null; } };

    go(0);
    start();

    if (btnNext) btnNext.addEventListener("click", function () { go(index + 1); start(); });
    if (btnPrev) btnPrev.addEventListener("click", function () { go(index - 1); start(); });

    slider.addEventListener("mouseenter", stop);
    slider.addEventListener("mouseleave", start);
    slider.addEventListener("focusin", stop);
    slider.addEventListener("focusout", start);
    doc.addEventListener("visibilitychange", function () {
      doc.hidden ? stop() : start();
    });
    doc.addEventListener("keydown", function (e) {
      if (e.key === "ArrowRight" && isVisible(slider)) { go(index + 1); start(); }
      if (e.key === "ArrowLeft" && isVisible(slider)) { go(index - 1); start(); }
    });

    /* свайпы */
    var startX = null, startY = null;
    slider.addEventListener("touchstart", function (e) {
      startX = e.touches[0].clientX;
      startY = e.touches[0].clientY;
      stop();
    }, { passive: true });
    slider.addEventListener("touchend", function (e) {
      if (startX === null) return;
      var dx = e.changedTouches[0].clientX - startX;
      var dy = e.changedTouches[0].clientY - startY;
      if (Math.abs(dx) > 44 && Math.abs(dx) > Math.abs(dy)) go(index + (dx < 0 ? 1 : -1));
      startX = startY = null;
      start();
    }, { passive: true });
  }

  var isVisible = function (el) {
    var r = el.getBoundingClientRect();
    return r.bottom > 120 && r.top < window.innerHeight - 120;
  };

  /* ---------- появление блоков ---------- */
  var reveals = Array.prototype.slice.call(doc.querySelectorAll(".reveal"));
  if (reveals.length) {
    if (reduce || !("IntersectionObserver" in window)) {
      reveals.forEach(function (el) { el.classList.add("is-in"); });
    } else {
      var io = new IntersectionObserver(function (entries) {
        entries.forEach(function (entry) {
          if (entry.isIntersecting) {
            entry.target.classList.add("is-in");
            io.unobserve(entry.target);
          }
        });
      }, { rootMargin: "0px 0px -8% 0px", threshold: 0.08 });
      reveals.forEach(function (el) { io.observe(el); });
    }
  }

  /* ---------- фильтры библиотеки ---------- */
  var filters = doc.querySelector("[data-filters]");
  var grid = doc.querySelector("[data-grid]");
  if (filters && grid) {
    var cards = Array.prototype.slice.call(grid.querySelectorAll("[data-tag]"));
    filters.addEventListener("click", function (e) {
      var btn = e.target.closest("[data-filter]");
      if (!btn) return;
      var value = btn.getAttribute("data-filter");
      Array.prototype.forEach.call(filters.querySelectorAll("[data-filter]"), function (b) {
        b.classList.toggle("is-active", b === btn);
      });
      cards.forEach(function (card) {
        var show = value === "*" || card.getAttribute("data-tag") === value;
        card.hidden = !show;
      });
      if (window.history && window.history.replaceState) {
        var url = value === "*" ? window.location.pathname : window.location.pathname + "?tag=" + encodeURIComponent(value);
        window.history.replaceState(null, "", url);
      }
    });
    var preset = new URLSearchParams(window.location.search).get("tag");
    if (preset) {
      var match = filters.querySelector('[data-filter="' + preset.replace(/"/g, '\\"') + '"]');
      if (match) match.click();
    }
  }

  /* ---------- форма обращения ---------- */
  var form = doc.querySelector("[data-form]");
  if (form) {
    var status = form.querySelector("[data-form-status]");
    var setStatus = function (text, isError) {
      if (!status) return;
      status.hidden = false;
      status.textContent = text;
      status.classList.toggle("is-error", !!isError);
    };
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var data = new FormData(form);
      var name = (data.get("name") || "").toString().trim();
      var contact = (data.get("contact") || "").toString().trim();
      var bad = false;
      [["name", name], ["contact", contact]].forEach(function (pair) {
        var field = form.querySelector('[name="' + pair[0] + '"]');
        var empty = !pair[1];
        if (field) field.classList.toggle("is-invalid", empty);
        if (empty) bad = true;
      });
      if (bad) {
        setStatus(form.getAttribute("data-invalid-text") || "Заполните имя и контакт — так я смогу ответить.", true);
        return;
      }
      var endpoint = form.getAttribute("data-endpoint");
      if (endpoint) {
        var btn = form.querySelector('button[type="submit"]');
        if (btn) btn.disabled = true;
        fetch(endpoint, { method: "POST", body: data, headers: { Accept: "application/json" } })
          .then(function (r) {
            if (!r.ok) throw new Error("bad status");
            form.reset();
            setStatus(form.getAttribute("data-success-text") || "Спасибо! Сообщение отправлено — отвечу в течение дня.");
          })
          .catch(function () {
            setStatus((form.getAttribute("data-error-text") || "Не удалось отправить форму.") + " " + mailLink(data, form.getAttribute("data-mail")), true);
          })
          .then(function () { if (btn) btn.disabled = false; });
        return;
      }
      var mail = form.getAttribute("data-mail");
      if (mail) {
        window.location.href = mailtoHref(data, mail);
        setStatus(form.getAttribute("data-success-text") || "Открываю почтовую программу…");
      } else {
        setStatus("Форма ещё не подключена: укажите form_endpoint или email в site.yaml.", true);
      }
    });

    var mailtoHref = function (data, mail) {
      var subject = "Обращение с сайта";
      var body = "";
      data.forEach(function (value, key) { body += key + ": " + value + "\n"; });
      return "mailto:" + mail + "?subject=" + encodeURIComponent(subject) + "&body=" + encodeURIComponent(body);
    };
    var mailLink = function (data, mail) {
      if (!mail) return "";
      return "Напишите напрямую: " + mail + ".";
    };
  }
})();
