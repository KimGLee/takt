// Pick a platform without starting a download. Keep all commands in the HTML.
document.querySelectorAll('[data-tabs]').forEach(box => {
  const tabs = Array.from(box.querySelectorAll('[data-tab]'));
  const copy = box.querySelector('.tk-copy');
  let reset;
  function select(tab) {
    clearTimeout(reset);
    if (copy) copy.textContent = 'Copy';
    tabs.forEach(t => {
      t.setAttribute('aria-selected', String(t === tab));
      t.tabIndex = t === tab ? 0 : -1;
    });
    box.querySelectorAll('[data-pane]').forEach(p => p.hidden = p.dataset.pane !== tab.dataset.tab);
  }
  tabs.forEach((tab, i) => {
    tab.addEventListener('click', () => select(tab));
    tab.addEventListener('keydown', event => {
      const index = { ArrowRight: i+1, ArrowLeft: i-1, Home: 0, End: tabs.length-1 }[event.key];
      if (typeof index !== 'number') return;
      event.preventDefault();
      const next = tabs[(index+tabs.length) % tabs.length];
      select(next);
      next.focus();
    });
  });
  const ua = navigator.userAgent;
  const os = /Windows/.test(ua) ? 'windows' : /Mac OS X/.test(ua) ? 'macos' : 'linux';
  select(tabs.find(tab => tab.dataset.os === os) || tabs[0]);
  if (!copy) return;
  copy.addEventListener('click', async () => {
    const code = box.querySelector('code[data-pane]:not([hidden])');
    try {
      await navigator.clipboard.writeText(code.textContent);
      if (!code.hidden) copy.textContent = 'Copied';
    } catch {
      if (code.hidden) return;
      window.getSelection().selectAllChildren(code);
      copy.textContent = 'Selected';
    }
    clearTimeout(reset);
    reset = setTimeout(() => copy.textContent = 'Copy', 1500);
  });
});
