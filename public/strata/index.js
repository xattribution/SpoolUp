// Strata: a third interface for the deck. Each panel is a plate of edge-lit glass, and
// the plates stand one behind another. This file only puts it on the list; the deck's
// code, styles and fonts load the first time it is shown, so Classic carries none of it.
// It stays off the Interface list in Deck settings for now (?ui=strata shows it).
(function () {
  'use strict';
  if (!window.DeckInterfaces) return;
  const base = (document.currentScript && document.currentScript.src.replace(/[^/]*$/, '')) || 'strata/';
  const FILES = ['../cockpit.js', 'draw.js', 'icons.js', 'makers.js', 'parts.js', 'deck.js'];
  let loading = null;
  const load = () => loading || (loading = new Promise((resolve, reject) => {
    const css = document.createElement('link'); css.rel = 'stylesheet'; css.href = base + 'strata.css'; document.head.appendChild(css);
    let i = 0;
    const next = () => {
      if (i === FILES.length) { resolve(); return; }
      const s = document.createElement('script'); s.src = base + FILES[i++]; s.onload = next;
      s.onerror = () => { loading = null; reject(new Error('Strata: ' + s.src + ' did not load')); };
      document.head.appendChild(s);
    };
    next();
  }));

  let current = null;
  // The deck gets its handle at once; the plates fill in behind it when the code is here.
  function render(layout, D) {
    if (current) current.dispose();
    // The plates are cut for a tablet so far: a phone keeps Classic until there is an
    // arrangement that fits one.
    const classic = window.DeckInterfaces.get('classic');
    if (document.documentElement.dataset.device === 'phone' && classic && classic.id === 'classic') {
      document.documentElement.dataset.ui = 'classic';
      return classic.render(layout, D);
    }
    const host = document.getElementById('canvas');
    let impl = null, gone = false, fell = false;
    const call = (name, none) => (...a) => (impl && impl[name] ? impl[name](...a) : none);
    // A device that can't draw the plates gets Classic, and is told so.
    const fail = (err) => {
      console.error(err); if (gone) return;
      if (impl) { impl.dispose(); impl = null; }
      host.querySelectorAll('.st-deck').forEach((el) => el.remove()); host.style.width = host.style.height = host.style.transform = '';
      D.toast('Strata could not be drawn on this device', 3200);
      if (classic && classic.id === 'classic') { document.documentElement.dataset.ui = 'classic'; impl = classic.render(layout, D); fell = true; }
    };
    const mount = () => { try { impl = window.Strata.mount(layout, D, host, fail); } catch (err) { fail(err); } };
    const handle = current = {
      dispose() { gone = true; if (impl) impl.dispose(); impl = null; if (current === handle) current = null; },
      // The deck asks for a redraw when a setting changes: another maker's plates are
      // built when the theme calls for them, and the same ones are drawn again otherwise.
      render() {
        if (gone || !impl) return;
        if (fell) { impl.render(); return; }
        if (impl.maker !== window.Strata.makerNow()) { impl.dispose(); mount(); } else impl.redraw();
      },
      pageAt: call('pageAt'), showPanels: call('showPanels', false), showPanel: call('showPanel', false), panelList: call('panelList', []),
      primaryPanel: call('primaryPanel', ''), pressed: call('pressed'), editPlates: call('editPlates', false), sizeClass: call('sizeClass', 'large'),
    };
    load().then(() => { if (!gone) mount(); }).catch(fail);
    return handle;
  }
  window.DeckInterfaces.register({ id: 'strata', name: 'Strata', hidden: true, render });
})();
