// Deadfront: a second interface for the deck. A panel of real controls: dark until
// something has something to say. This file only puts it on the list; the panel's code,
// styles and fonts load the first time it is shown, so Classic carries none of it.
// It stays off the Interface list in Deck settings for now (?ui=deadfront shows it).
(function () {
  'use strict';
  if (!window.DeckInterfaces) return;
  const base = (document.currentScript && document.currentScript.src.replace(/[^/]*$/, '')) || 'deadfront/';
  const FILES = ['../cockpit.js', 'relief.js', 'makers.js', 'panel.js', 'parts.js', 'rsi.js', 'lenses.js', 'ship.js'];
  let loading = null;
  const load = () => loading || (loading = new Promise((resolve, reject) => {
    const css = document.createElement('link'); css.rel = 'stylesheet'; css.href = base + 'deadfront.css'; document.head.appendChild(css);
    let i = 0;
    const next = () => {
      if (i === FILES.length) { resolve(); return; }
      const s = document.createElement('script'); s.src = base + FILES[i++]; s.onload = next;
      s.onerror = () => { loading = null; reject(new Error('Deadfront: ' + s.src + ' did not load')); };
      document.head.appendChild(s);
    };
    next();
  }));

  let current = null;
  // The deck gets its handle at once; the panel fills in behind it when the code is here.
  function render(layout, D) {
    if (current) current.dispose();
    // The panel is drawn for a tablet so far: a phone keeps Classic until the panel has
    // an arrangement that fits one.
    const classic = window.DeckInterfaces.get('classic');
    if (document.documentElement.dataset.device === 'phone' && classic && classic.id === 'classic') {
      document.documentElement.dataset.ui = 'classic';
      return classic.render(layout, D);
    }
    const host = document.getElementById('canvas');
    let impl = null, gone = false, fell = false;
    const call = (name, none) => (...a) => (impl && impl[name] ? impl[name](...a) : none);
    // A device that can't draw the panel gets Classic, and is told so.
    const fail = (err) => {
      console.error(err); if (gone) return;
      if (impl) { impl.dispose(); impl = null; }
      host.querySelectorAll('.df-deck').forEach((el) => el.remove()); host.style.width = host.style.height = host.style.transform = '';
      D.toast('Deadfront could not be drawn on this device', 3200);
      if (classic && classic.id === 'classic') { document.documentElement.dataset.ui = 'classic'; impl = classic.render(layout, D); fell = true; }
    };
    const mount = () => { impl = window.Deadfront.mount(layout, D, host, fail); };
    const handle = current = {
      dispose() { gone = true; if (impl) impl.dispose(); impl = null; if (current === handle) current = null; },
      // The deck asks for a redraw when a setting changes. Only the theme changes this
      // panel: another maker's panel is built in its place.
      render() {
        if (gone || !impl) return;
        if (fell) { impl.render(); return; }
        if (impl.maker !== window.Deadfront.makerNow()) { impl.dispose(); mount(); }
      },
      pageAt: call('pageAt'), showPanels: call('showPanels', false), showPanel: call('showPanel', false), panelList: call('panelList', []),
      primaryPanel: call('primaryPanel', ''), pressed: call('pressed'), editPlates: call('editPlates', false), sizeClass: call('sizeClass', 'large'),
    };
    load().then(() => { if (!gone) mount(); }).catch(fail);
    return handle;
  }
  window.DeckInterfaces.register({ id: 'deadfront', name: 'Deadfront', hidden: true, render });
})();
