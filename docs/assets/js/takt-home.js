// Takt home page: the scenes that replay what Takt prints.
// A scene plays once, when it comes into view; seen again, it shows its last
// frame. Reduced motion shows the final state. Without JS the commands
// and captions are still readable.
(function () {
  var root = document.querySelector('.tk');
  if (!root) return;

  const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  var wide = window.matchMedia('(min-width: 1080px)');
  const dashboard = root.dataset.dashboard;
  const stories = root.querySelectorAll('.tk-story');

  window.taktScene = function () {
    const active = Array.from(root.querySelectorAll('.tk-scene.active'));
    return active.find(fig => fig.getBoundingClientRect().bottom > 0 && fig.getBoundingClientRect().top < window.innerHeight)?.dataset.title || '';
  };

  stories.forEach(function setupStory(story) {
    var panel = story.querySelector('.tk-panel');
    var sections = Array.prototype.slice.call(story.querySelectorAll('section[data-scene]'));
    var scenes = sections.map(function (s) { return s.querySelector('.tk-scene'); });

    // The frame runs the shipped dashboard with a synthetic status feed.
    // A sandboxed document has an opaque origin. Send only a step and theme.
    const frames = scenes.map((fig, i) => {
      const frame = document.createElement('iframe');
      frame.title = fig.dataset.title;
      frame.sandbox = 'allow-scripts';
      frame.tabIndex = -1;
      frame.height = 440;
      const url = new URL(dashboard, document.baseURI);
      url.searchParams.set('scene', sections[i].dataset.scene);
      frame.src = url.href;
      frame.addEventListener('load', () => update(fig));
      fig.insertBefore(frame, fig.querySelector('figcaption'));
      return frame;
    });
    function update(fig, step) {
      if (step !== undefined) fig.dataset.step = step;
      fig.querySelector('iframe').contentWindow?.postMessage({
        step: Number(fig.dataset.step ?? (reduce ? 99 : 0)),
        dark: document.documentElement.classList.contains('dark')
      }, '*');
    }
    window.addEventListener('message', event => {
      const frame = frames.find(f => f.contentWindow === event.source);
      const height = event.data?.height;
      if (frame && Number.isInteger(height) && height > 0 && height < 3000 && +frame.height !== height) frame.height = height;
    });
    new MutationObserver(() => scenes.forEach(fig => update(fig)))
      .observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
    if (reduce) return;
    root.classList.add('js');
    scenes.forEach(fig => fig.querySelectorAll('.cmd .t').forEach(t => t.dataset.text = t.textContent));

    function reset(fig) {
      fig.querySelectorAll('[data-d]').forEach(function (el) { el.classList.remove('on', 'typing'); });
      fig.querySelectorAll('.cmd .t').forEach(function (t) { t.textContent = ''; });
    }

    // Steps play in document order, or by data-seq when a scene gives one, so
    // a command and the job it puts on the dashboard can play one after the other.
    function ordered(fig) {
      var steps = Array.prototype.slice.call(fig.querySelectorAll('[data-d]'));
      if (!fig.querySelector('[data-seq]')) return steps;
      return steps.map(function (el, i) { return { el: el, i: i, seq: +(el.dataset.seq || 0) }; })
        .sort(function (a, b) { return a.seq - b.seq || a.i - b.i; })
        .map(function (s) { return s.el; });
    }

    // The last frame at once: every step shown, every command typed.
    function finish(fig) {
      run++;
      reset(fig);
      ordered(fig).forEach(function (el) {
        el.classList.add('on');
        var t = el.classList.contains('cmd') && el.querySelector('.t');
        if (t) t.textContent = t.dataset.text;
      });
      update(fig, 99);
      fig.querySelectorAll('.tk-term').forEach(function (term) { term.scrollTop = term.scrollHeight; });
    }

    var run = 0;
    var played = [];
    function play(fig) {
      if (played.indexOf(fig) >= 0) return finish(fig);
      played.push(fig);
      var token = ++run;
      reset(fig);
      var steps = ordered(fig);
      update(fig, 0);
      var i = 0;
      function next() {
        if (token !== run) return;
        if (i >= steps.length) return;
        var el = steps[i++];
        setTimeout(function () {
          if (token !== run) return;
          var t = el.classList.contains('cmd') && el.querySelector('.t');
          el.classList.add('on');
          if (!t) update(fig, el.dataset.seq);
          fig.querySelectorAll('.tk-term').forEach(function (term) { term.scrollTop = term.scrollHeight; });
          if (!t) return next();
          var text = t.dataset.text, n = 0;
          el.classList.add('typing');
          (function type() {
            if (token !== run) return;
            t.textContent = text.slice(0, ++n);
            if (n < text.length) setTimeout(type, 7);
            else setTimeout(function () {
              if (token !== run) return;
              el.classList.remove('typing');
              update(fig, el.dataset.seq);
              next();
            }, 250);
          })();
        }, +el.dataset.d);
      }
      next();
    }

    var current = null;
    var panelSeen = false;
    function show(fig) {
      if (fig === current || root.hasAttribute('data-still')) return;
      if (current) { finish(current); current.classList.remove('active'); }
      current = fig;
      fig.classList.add('active');
      fit();
      // Desktop: wait until the pinned panel is on screen.
      if (wide.matches && !panelSeen) { reset(fig); update(fig, 0); return; }
      play(fig);
    }

    new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (!e.isIntersecting || panelSeen) return;
        panelSeen = true;
        if (wide.matches && current) play(current);
      });
    }, { threshold: 0.4 }).observe(panel);

    // Desktop: scale the pinned panel down when its scene is taller than the
    // room under the nav, so every scene shows whole on a short screen.
    function fit() {
      panel.style.transform = '';
      if (!wide.matches || !current || current.parentNode !== panel) return;
      // The last demo shares its row with the final paragraphs. Fit it to
      // their height so it clears the following full-width section.
      panel.style.setProperty('--tk-tail', current === scenes[scenes.length - 1]
        ? sections[sections.length - 1].offsetHeight + 'px' : '100vh');
      var room = parseFloat(getComputedStyle(panel).maxHeight);
      var h = current.offsetHeight;
      if (h > room) panel.style.transform = 'scale(' + (room / h).toFixed(4) + ')';
    }
    window.addEventListener('resize', fit);
    // The job rows can make the active scene taller as it plays.
    var sizes = new ResizeObserver(fit);
    scenes.forEach(function (fig) { sizes.observe(fig); });
    sizes.observe(sections[sections.length - 1]);

    // Desktop: the scene follows the section whose heading has passed a line a
    // third of the way down the viewport. Switching needs the heading to clear
    // the line by a margin, so scrolling slowly near a boundary doesn't flicker.
    var LINE = 0.33, MARGIN = 40;
    var heads = sections.map(function (s) { return s.querySelector('h2'); });
    var index = 0, ticking = false;
    function pick() {
      ticking = false;
      var line = window.innerHeight * LINE;
      var cand = 0;
      heads.forEach(function (h, i) { if (h.getBoundingClientRect().top <= line) cand = i; });
      if (cand > index && heads[cand].getBoundingClientRect().top > line - MARGIN) cand = index;
      if (cand < index && heads[index].getBoundingClientRect().top < line + MARGIN) cand = index;
      if (cand !== index || !current) { index = cand; show(scenes[index]); }
    }
    function onScroll() { if (!ticking) { ticking = true; requestAnimationFrame(pick); } }

    var observer;
    function layout() {
      if (observer) observer.disconnect();
      window.removeEventListener('scroll', onScroll);
      run++;
      current = null;
      if (wide.matches) {
        scenes.forEach(function (fig) { panel.appendChild(fig); });
        index = 0;
        window.addEventListener('scroll', onScroll, { passive: true });
        pick();
      } else {
        // Phones: each scene sits in its own section and plays when it comes into view.
        sections.forEach(function (s, i) { s.insertBefore(scenes[i], s.firstChild); scenes[i].classList.remove('active'); });
        observer = new IntersectionObserver(function (entries) {
          entries.forEach(function (e) { if (e.isIntersecting) show(e.target); });
        }, { threshold: 0.25 });
        scenes.forEach(function (fig) { observer.observe(fig); });
      }
    }

    layout();
    wide.addEventListener('change', layout);
  });
})();
