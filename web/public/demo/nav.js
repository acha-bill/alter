(() => {
  const destinations = {
    world: ['World', '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c-5 4-5 14 0 18 5-4 5-14 0-18Z"/>'],
    agent: ['Agent', '<path d="M4 15c0-5 3-8 8-8s8 3 8 8-4 5-8 5-8 0-8-5ZM12 7Q6 7 7 2q5 0 5 5Zm0 0q1-5 6-4-1 4-6 4ZM9 13v2m6-2v2"/>'],
    discoveries: ['Discoveries', '<path d="M10 4Q9 12 2 13q7 1 8 9 1-8 8-9-7-1-8-9Zm8-2q0 4-4 4 4 0 4 4 0-4 4-4-4 0-4-4Z"/>'],
    chats: ['Chats', '<path d="M21 11c0 5-4 8-9 8q-2 0-4-1l-5 2 1-5q-1-2-1-4c0-4 4-8 9-8s9 4 9 8Z"/><path d="M8 10h8m-8 4h5"/>'],
    intentions: ['Intentions', '<path d="M5 21V4c5-4 9 3 15 0v10c-6 3-10-4-15 0"/>'],
  };
  const buttons = new Map();
  let active;

  function show(tab, push = true) {
    if (!buttons.has(tab)) return;
    if (push && tab !== active) {
      history.pushState({ ...history.state, demoTab: tab }, '');
    }
    // Browser Back can change tabs behind an open dialog.
    if (tab !== active && $('journal').open) $('journal').close();
    active = tab;
    document.documentElement.dataset.demoTab = tab;
    for (const [key, button] of buttons) {
      if (key === tab) button.setAttribute('aria-current', 'page');
      else button.removeAttribute('aria-current');
    }
    if (tab === 'world') window.renderWorldTab();
    else window.renderDemoTab(tab);
    buttons.get(tab).focus({ preventScroll: true });
  }

  function init() {
    if (buttons.size) return;
    const nav = document.createElement('nav');
    nav.id = 'demo-nav';
    nav.setAttribute('aria-label', 'Primary');
    for (const [tab, [label, drawing]] of Object.entries(destinations)) {
      const button = document.createElement('button');
      button.type = 'button';
      button.innerHTML = `<svg aria-hidden="true" viewBox="0 0 24 24">${drawing}</svg>${label}`;
      button.addEventListener('click', () => show(tab));
      buttons.set(tab, button);
      nav.append(button);
    }
    nav.addEventListener('keydown', event => {
      if (event.metaKey || event.altKey || event.ctrlKey) return;
      const items = [...buttons.values()];
      const index = items.indexOf(event.target);
      const shortcuts = {
        ArrowLeft: (index + items.length - 1) % items.length,
        ArrowRight: (index + 1) % items.length,
        Home: 0,
        End: items.length - 1,
      };
      if (Object.hasOwn(shortcuts, event.key)) {
        event.preventDefault();
        items[shortcuts[event.key]].focus();
      }
    });
    document.body.append(nav);
    window.addEventListener('popstate', event => {
      if (buttons.has(event.state?.demoTab)) show(event.state.demoTab, false);
    });
    history.replaceState({ ...history.state, demoTab: 'world' }, '');
    show('world', false);
  }

  window.demoNav = { init, show };
})();
