// Keep native disclosures as a fallback when modal dialogs are unavailable.
const collectionEntries = document.querySelectorAll('.shelf-entry, .game-entry');
const supportsCollectionDialog = typeof HTMLDialogElement !== 'undefined';
let collectionDialog;
let collectionTrigger;
let previousBodyOverflow;
// Rearrange the original game or book cards, keeping one disclosure and one stable ID.
function createCollectionBrowser() {
  const controls = document.querySelector('.game-browser-controls');
  const results = document.getElementById('game-browser-results');
  if (!controls || !results) return null;
  const isBooks = document.body.classList.contains('books-page');
  const itemName = isBooks ? 'book' : 'game';
  const arrange = document.getElementById('game-arrange');
  const search = document.getElementById('game-search');
  const chips = controls.querySelector('.game-filter-chips');
  const clear = controls.querySelector('.game-filter-clear');
  const count = controls.querySelector('.game-result-count');
  const layouts = controls.querySelectorAll('[data-layout]');
  const pick = controls.querySelector('.shelf-pick');
  function setLayout(layout) {
    results.classList.toggle('shelf-index', layout === 'index');
    for (const button of layouts) button.setAttribute('aria-pressed', String(button.dataset.layout === layout));
  }
  if (isBooks) {
    try { setLayout(localStorage.getItem('shelf-layout')); } catch { setLayout('covers'); }
  } else setLayout('covers');
  for (const button of layouts) button.addEventListener('click', () => {
    setLayout(button.dataset.layout);
    try { localStorage.setItem('shelf-layout', button.dataset.layout); } catch {}
  });
  if (pick) pick.hidden = !supportsCollectionDialog;
  pick?.addEventListener('click', () => {
    const entries = results.querySelectorAll('.shelf-entry');
    if (entries.length) showCollectionEntry(entries[Math.floor(Math.random() * entries.length)], pick);
  });
  const panels = document.querySelectorAll('[data-game-panel]');
  const records = [...document.querySelectorAll('[data-game-panel] li[data-game-title], .games-playing li[data-game-title]')].map(node => {
    const d = node.dataset;
    const year = node.closest('.game-year')?.querySelector('h3')?.textContent.trim() || (isBooks ? (d.gameDate || '').slice(0, 4) : '');
    return { node, id: node.id.replace(/^(?:now|game)-/, ''), title: d.gameTitle, searchText: `${d.gameTitle} ${d.gameAuthor || ''}`, genre: d.gameGenre || 'Unknown',
      tier: d.gameTier || '', tierLabel: d.gameTierLabel || '',
      home: node.parentElement, status: d.gameStatus, recent: d.gameRecent === 'true', scope: node.closest('[data-game-panel]')?.dataset.gamePanel || 'playing', backlog: !!node.closest('[data-game-panel="backlog"]'),
      date: d.gameDate, year, yearNumber: Number(d.gameDate.slice(0, 4)) || Number(d.gameYear) || 0,
      rating: d.gameRating === '' ? null : Number(d.gameRating),
      hours: d.gameHours === '' ? null : Number(d.gameHours), hoursLabel: d.gameHoursLabel || '' };
  });
  const yearContexts = [...document.querySelectorAll('[data-game-year-context]')].map(node => ({
    node, label: node.dataset.contextYear, sortYear: Number(node.dataset.contextSort)
  }));
  let scope = 'history';
  let genre = null;
  let rating = null;
  const byTitle = (a, b) => a.title.localeCompare(b.title);

  function render() {
    const y = window.scrollY;
    const mode = arrange.value;
    const includePlaying = scope === 'history' && (mode === 'rating' || (!isBooks && mode === 'hours'));
    let shown = records.filter(g => (scope === 'history' ? (isBooks ? g.scope === 'years' || (includePlaying && g.scope === 'playing') : mode === 'years' ? g.scope === 'years' : true) : g.scope === scope) &&
      (isBooks || scope !== 'history' || (mode !== 'rating' || !!g.tier) && (mode !== 'hours' || g.hours > 0)) &&
      g.searchText.toLocaleLowerCase().includes((search?.value || '').trim().toLocaleLowerCase()) &&
      (genre === null || g.genre === genre) && (rating === null || g.tier === rating));
    // Recently played games may also have a permanent card in the history.
    // Prefer that card when both copies belong in the current view.
    const unique = new Map();
    for (const g of shown) {
      if (!unique.has(g.id) || g.scope !== 'playing') unique.set(g.id, g);
    }
    shown = [...unique.values()];
    shown.sort((a, b) => {
      if (!isBooks && scope === 'backlog') return byTitle(a, b);
      if (mode === 'rating') return (b.rating ?? -1) - (a.rating ?? -1) || byTitle(a, b);
      if (mode === 'hours') return (b.hours ?? -1) - (a.hours ?? -1) || byTitle(a, b);
      if (scope === 'backlog') return byTitle(a, b);
      return b.yearNumber - a.yearNumber || b.date.localeCompare(a.date) || byTitle(a, b);
    });
    // Detach hidden records as well: IDs stay unique and filtered deep links remain available.
    for (const g of records) {
      g.node.remove();
      if (g.scope === 'playing' && !includePlaying && scope !== 'playing') g.home.append(g.node);
    }
    const playingSection = document.querySelector('.games-playing');
    if (playingSection) playingSection.hidden = includePlaying || scope === 'playing';
    const fragment = document.createDocumentFragment();
    const groups = new Map();
    function ensureGroup(label, sortYear) {
      if (!groups.has(label)) {
        const section = document.createElement('section');
        section.className = 'game-browser-group collection-section';
        section.dataset.sortYear = String(sortYear);
        const heading = document.createElement('h2');
        heading.textContent = label;
        const shelf = document.createElement('ul');
        shelf.className = 'collection-shelf game-chronology-grid';
        section.append(heading, shelf);
        fragment.append(section);
        groups.set(label, shelf);
      }
      return groups.get(label);
    }
    for (const g of shown) {
      let label;
      if (scope === 'backlog' && !isBooks) label = 'Backlogged';
      else if (mode === 'rating') label = !g.tier ? 'Unrated' : `${g.tier} · ${g.tierLabel}`;
      else if (mode === 'hours') label = g.hours === null ? 'Unrecorded hours' : 'Recorded hours';
      else label = scope === 'history' ? g.year || 'Earlier' : ({ backlog: isBooks ? 'Want to read' : 'Backlog', 'open-ended': 'Open-ended', wanted: 'Want to play', dropped: 'Dropped' }[scope]);
      ensureGroup(label, g.yearNumber);
      const value = g.node.querySelector('.game-arranged-value');
      value.hidden = mode !== 'hours' || (!isBooks && scope === 'backlog');
      value.textContent = mode === 'rating' ? (!g.tier ? 'Unrated' : g.tier) :
        (g.hours === null ? 'Unrecorded' : g.hoursLabel || `${g.hours}h`);
      groups.get(label).append(g.node);
    }
    // Hardware is context for the unfiltered chronology, never for tiers or hours.
    for (const context of yearContexts) context.node.remove();
    if (scope === 'history' && mode === 'years' && !search.value.trim() && genre === null && rating === null) {
      for (const context of yearContexts) {
        const shelf = ensureGroup(context.label, context.sortYear);
        shelf.before(context.node);
      }
      const sections = [...fragment.children].sort((a, b) => Number(b.dataset.sortYear) - Number(a.dataset.sortYear));
      fragment.replaceChildren(...sections);
    }
    if (!shown.length) {
      const empty = document.createElement('p');
      empty.className = 'game-browser-empty';
      empty.textContent = `No ${itemName}s match these filters.`;
      fragment.append(empty);
    }
    results.replaceChildren(fragment);
    if (pick) pick.disabled = !shown.length;
    if (!isBooks) arrange.disabled = scope === 'backlog';
    count.textContent = `${shown.length} ${itemName}${shown.length === 1 ? '' : 's'}`;
    chips.replaceChildren();
    for (const [key, value] of [['genre', genre], ['rating', rating]]) {
      if (value === null) continue;
      const chip = document.createElement('button');
      chip.type = 'button';
      chip.textContent = `${key === 'rating' ? 'Tier ' : ''}${value} ×`;
      chip.setAttribute('aria-label', `Remove ${key} filter: ${value}`);
      chip.addEventListener('click', () => {
        if (key === 'genre') genre = null; else rating = null;
        render();
        (chips.querySelector('button') || arrange).focus({ preventScroll: true });
      });
      chips.append(chip);
    }
    clear.hidden = genre === null && rating === null && !(search?.value || '');
    for (const button of controls.querySelectorAll('[data-game-scope]')) {
      const active = button.dataset.gameScope === scope;
      button.classList.toggle('is-active', active);
      button.setAttribute('aria-pressed', String(active));
    }
    for (const button of document.querySelectorAll('[data-game-filter-genre]')) {
      button.setAttribute('aria-pressed', String(button.dataset.gameFilterGenre === genre));
    }
    for (const button of document.querySelectorAll('[data-game-filter-rating]')) {
      button.setAttribute('aria-pressed', String(button.dataset.gameFilterRating === rating));
    }
    // Retain enough document height for the controls to stay where the user left them.
    results.style.minHeight = `${Math.max(240, window.innerHeight - controls.getBoundingClientRect().height)}px`;
    window.scrollTo({ top: y, behavior: 'instant' });
  }
  for (const button of controls.querySelectorAll('[data-game-scope]')) {
    button.addEventListener('click', () => { scope = button.dataset.gameScope; render(); });
  }
  arrange.addEventListener('change', render);
  search?.addEventListener('input', render);
  clear.addEventListener('click', () => {
    genre = null; rating = null; if (search) search.value = ''; render(); arrange.focus({ preventScroll: true });
  });
  for (const button of document.querySelectorAll('[data-game-filter-genre], [data-game-filter-rating]')) {
    button.disabled = false;
    button.addEventListener('click', () => {
      if (button.dataset.gameFilterGenre !== undefined) {
        const value = button.dataset.gameFilterGenre;
        genre = genre === value ? null : value;
      } else {
        const value = button.dataset.gameFilterRating;
        rating = rating === value ? null : value;
        arrange.value = 'rating';
      }
      render();
    });
  }
  for (const panel of panels) panel.hidden = true;
  controls.hidden = false;
  results.hidden = false;
  render();
  return {
    find(id) {
      const g = records.find(g => g.node.id === id || g.node.id === id.replace(/^playtime-/, 'game-'));
      if (!g) return document.getElementById(id);
      if (!g.node.isConnected) {
        scope = g.scope === 'years' ? 'history' : g.scope; genre = null; rating = null; if (search) search.value = ''; render();
      }
      return g.node;
    }
  };
}
// Keep the native disclosures in place as link targets and a no-script archive.
function createGameDiary() {
  const tools = document.querySelector('.diary-tools');
  if (!tools || !supportsCollectionDialog) return null;
  const results = document.querySelector('#game-browser-results');
  const search = tools.querySelector('#game-search');
  const views = tools.querySelector('#game-arrange');
  const period = tools.querySelector('select');
  const childhood = tools.querySelector('#game-childhood');
  const games = new Map();
  const periods = new Set();
  for (const node of document.querySelectorAll('li[data-game-title]')) {
    const d = node.dataset;
    const id = node.id.replace(/^(now|game)-/, '');
    const annual = new Map();
    for (const entry of node.querySelectorAll('[data-period]')) {
      if (+entry.dataset.duration > 0) {
        annual.set(entry.dataset.period, +entry.dataset.duration);
        periods.add(entry.dataset.period);
      }
    }
    games.set(id, {node, annual, title: d.gameTitle, status: d.gameStatus,
      hours: d.gameHours ? +d.gameHours : null, duration: d.gameHoursLabel,
      childhood: d.childhood === 'true', grade: d.gameTier, rank: +d.rank || Infinity, tierRank: +d.tierRank || Infinity, rating: d.gameRating === '' ? null : Number(d.gameRating), origin: d.origin});
  }
  // The generator has already resolved legacy finishes and ordered replays.
  const completions = [...document.querySelectorAll('[data-completion]')].map(({dataset}) => ({
    ...games.get(dataset.titleId), year: dataset.completion.slice(0,4), replay: dataset.replay === 'true'
  }));
  for (const year of [...periods].sort().reverse()) period.add(new Option(year, year));
  const held = new Set([...document.querySelectorAll('[data-hold-id]')].map(node => node.dataset.holdId));
  let mode = 'years';
  let scope = 'history';
  const byTitle = (a,b) => a.title.localeCompare(b.title);
  const element = (tag, name, text) => {
    const el = document.createElement(tag);
    el.className = name;
    if (text) el.textContent = text;
    return el;
  };
  function render() {
    const view = childhood.checked ? 'childhood' : scope === 'history' ? mode : scope;
    const hours = g => period.value ? g.annual.get(period.value) : g.hours;
    const query = search.value.trim().toLocaleLowerCase();
    const shown = (view === 'years' ? completions : [...games.values()]).filter(g => {
      if (!g.title.toLocaleLowerCase().includes(query)) return false;
      if (view === 'childhood') return g.childhood;
      if (view === 'hours') return hours(g) > 0;
      if (view === 'rating') return !!g.grade;
      if (view === 'hold') return held.has(g.node.id.replace(/^(now|game)-/, ''));
      return view !== 'backlog' || g.status === 'backlog';
    });
    const unit = view === 'years' ? 'play' : 'game';
    const countLabel = n => n + ' ' + unit + (n === 1 ? '' : 's');
    const tiers = new Map([...document.querySelectorAll('[data-grade]')].map(el => [el.dataset.grade, el.textContent]));
    if (view === 'hours') shown.sort((a,b) => hours(b)-hours(a) || byTitle(a,b));
    else if (view === 'rating') shown.sort((a,b) => a.tierRank-b.tierRank || a.rank-b.rank || (b.rating ?? -1)-(a.rating ?? -1));
    else if (scope !== 'history' || view === 'childhood') shown.sort(byTitle);

    const fragment = document.createDocumentFragment();
    const groups = new Map();
    function group(label) {
      if (!groups.has(label)) {
        const section = element('section','diary-group');
        const list = element('ol','diary-list');
        if (label) {
          const heading = element('h3','');
          if (view === 'rating') {
            const [grade, name] = label.split(' · ');
            heading.append(element('span','tier-grade',grade), element('span','tier-name',name));
          } else heading.textContent = label;
          section.append(heading);
        }
        section.append(list);
        fragment.append(section);
        groups.set(label,list);
      }
      return groups.get(label);
    }
    if (view === 'rating' && !query) for (const label of tiers.values()) group(label);
    for (const g of shown) {
      const list = group(view === 'years' ? g.year : view === 'rating' ? tiers.get(g.grade) : '');
      const item = element('li','');
      const link = element('a','diary-link');
      link.href = '#' + g.node.id;
      link.setAttribute('aria-haspopup','dialog');
      const art = g.node.querySelector('summary img')?.cloneNode();
      if (art) { art.alt = ''; art.loading = 'eager'; }
      const cover = element('span','diary-cover');
      cover.append(art || element('span','blank-cover'));
      link.append(cover, element('span','diary-title',g.title));
      if (view === 'hours') {
        const bar = element('span','time-track');
        const fill = element('span','');
        fill.style.width = 100 * hours(g) / hours(shown[0]) + '%';
        bar.append(fill);
        const duration = element('span','duration',period.value ? hours(g)+'h' : g.duration);
        link.append(bar,duration);
      } else if (g.replay) {
        link.querySelector('.diary-title').append(element('small','replay-label','Replay'));
      }
      item.append(link);
      list.append(item);
    }
    if (view === 'years') {
      for (const [year,list] of groups) {
        if (/^\d{4}$/.test(year)) list.previousElementSibling.append(element('small','',countLabel(list.childElementCount)));
      }
    }
    if (!shown.length && !groups.size) fragment.append(element('p','','No games found.'));
    results.dataset.view = view;
    results.replaceChildren(fragment);
    views.hidden = scope !== 'history' || childhood.checked;
    period.hidden = view !== 'hours' || !periods.size;
    tools.querySelector('output').textContent = countLabel(shown.length);
    for (const b of tools.querySelectorAll('button')) {
      b.setAttribute('aria-pressed',String(b.dataset.gameScope ? scope === b.dataset.gameScope : b.value === mode));
    }
  }
  tools.addEventListener('click', event => {
    const b = event.target.closest('button');
    if (!b) return;
    if (b.dataset.gameScope) { scope = b.dataset.gameScope; childhood.checked = false; }
    else mode = b.value;
    render();
  });
  search.addEventListener('input',render);
  childhood.addEventListener('change',render);
  period.addEventListener('change',render);
  render();
  document.querySelectorAll('[data-game-panel]').forEach(panel => panel.hidden = true);
  tools.hidden = results.hidden = false;
  return {find(id) {
    const match = /^(?:game|now|playtime)-(.+)$/.exec(id);
    return match && games.get(match[1])?.node;
  }};
}
const collectionBrowser = createGameDiary() || createCollectionBrowser();

function createCollectionDialog() {
  collectionDialog = document.createElement('dialog');
  collectionDialog.className = 'collection-dialog';
  collectionDialog.setAttribute('aria-labelledby', 'collection-dialog-title');
  collectionDialog.innerHTML = `
    <div class="collection-dialog-tools">
      <span class="collection-dialog-running-title">${document.body.classList.contains('books-page') ? 'Book notes' : 'Game notes'}</span>
      <button type="button" class="collection-dialog-close" aria-label="Close details" autofocus>Close</button>
    </div>
    <div class="collection-dialog-body"></div>`;
  document.body.append(collectionDialog);
  collectionDialog.querySelector('button').addEventListener('click', closeCollectionDialog);
  // The sticky toolbar can move during a pointer press as the dialog settles.
  let toolbarPress = false;
  const toolbar = collectionDialog.querySelector('.collection-dialog-tools');
  toolbar.addEventListener('pointerdown', event => { toolbarPress = event.target === toolbar; });
  toolbar.addEventListener('pointerup', event => {
    if (toolbarPress && event.target.closest('.collection-dialog-close')) closeCollectionDialog();
    toolbarPress = false;
  });
  toolbar.addEventListener('pointercancel', () => { toolbarPress = false; });
  collectionDialog.addEventListener('cancel', event => { event.preventDefault(); closeCollectionDialog(); });
  // Only dismiss a click that both starts and ends on the backdrop.
  let backdropStart = false;
  collectionDialog.addEventListener('pointerdown', event => {
    backdropStart = event.target === collectionDialog;
  });
  collectionDialog.addEventListener('click', event => {
    if (backdropStart && event.target === collectionDialog) closeCollectionDialog();
    backdropStart = false;
  });
  collectionDialog.addEventListener('close', () => {
    document.body.style.overflow = previousBodyOverflow;
    collectionTrigger?.focus({ preventScroll: true });
  });
}

function closeCollectionDialog() {
  if (collectionDialog?.open) collectionDialog.close();
}

function showCollectionEntry(entry, trigger) {
  if (!supportsCollectionDialog) {
    entry.open = true;
    return;
  }
  if (!collectionDialog) createCollectionDialog();
  collectionTrigger = trigger || entry.querySelector('summary');
  const title = entry.querySelector('.shelf-title, .game-card-title, .game-title');
  const content = entry.querySelector('.shelf-notes, .game-entry-details');
  collectionDialog.classList.toggle('collection-dialog--detail', !!entry.querySelector('.game-entry-details, .shelf-notes'));
  const body = collectionDialog.querySelector('.collection-dialog-body');
  body.replaceChildren();

  // Ranked game rows use the same reviewed cover as their shelf entry.
  const shelfID = entry.closest('li')?.id.replace(/^playtime-/, 'game-');
  const cover = entry.querySelector('summary img') || document.getElementById(shelfID)?.querySelector('summary img');
  if (cover) {
    const art = document.createElement('div');
    art.className = 'collection-dialog-art';
    const image = cover.cloneNode(true);
    image.loading = 'eager';
    art.append(image);
    body.append(art);
  }
  body.classList.toggle('collection-dialog-body--text', !cover);
  const writing = document.createElement('div');
  writing.className = 'collection-dialog-writing';
  const heading = document.createElement('h2');
  heading.id = 'collection-dialog-title';
  heading.textContent = title?.textContent.trim() || 'Details';
  if (!entry.querySelector('.game-entry-details')) body.prepend(heading);
  if (content) {
    const details = content.cloneNode(true);
    // A saved artifact is useful only when it is different from the main cover.
    for (const artifact of details.querySelectorAll('.game-artifact')) {
      if (cover && artifact.querySelector('img')?.getAttribute('src') === cover.getAttribute('src')) artifact.remove();
    }
    if (details.matches('.game-entry-details')) {
      const inside = details.querySelector('.game-entry-writing');
      const kicker = inside?.querySelector('.game-kicker');
      if (kicker) kicker.after(heading); else inside?.prepend(heading);
    }
    writing.append(details);
  }
  body.append(writing);

  if (!collectionDialog.open) {
    previousBodyOverflow = document.body.style.overflow;
    collectionDialog.showModal();
    document.body.style.overflow = 'hidden';
    collectionDialog.querySelector('button').focus({ preventScroll: true });
  }
  collectionDialog.scrollTop = 0;
}

// One handler per interaction, rather than listeners on every game and book.
for (const entry of collectionEntries) {
  if (supportsCollectionDialog) entry.querySelector('summary').setAttribute('aria-haspopup', 'dialog');
}

document.addEventListener('click', event => {
  const link = event.target.closest('a[href^="#now-"], a[href^="#game-"], a[href^="#playtime-"], a[href^="#book-"]');
  if (link && collectionBrowser && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
    const id = link.getAttribute('href').slice(1);
    const target = collectionBrowser.find(id);
    if (target) {
      event.preventDefault();
      history.replaceState(null, '', `#${id}`);
      showCollectionEntry(target.querySelector('.shelf-entry'), link);
      if (!supportsCollectionDialog) target.scrollIntoView({ block: 'start' });
      return;
    }
  }
  if (!supportsCollectionDialog) return;
  const summary = event.target.closest('summary');
  const entry = summary?.parentElement;
  if (!entry?.matches('.shelf-entry, .game-entry')) return;
  event.preventDefault();
  showCollectionEntry(entry);
});

document.addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  const entry = event.target.closest('.shelf-entry[open], .game-entry[open]');
  if (!entry) return;
  event.preventDefault();
  entry.open = false;
  entry.querySelector('summary').focus({ preventScroll: true });
});

function openCollectionTarget() {
  let id;
  try { id = decodeURIComponent(location.hash.slice(1)); } catch { return; }
  const target = collectionBrowser?.find(id) || document.getElementById(id);
  const entry = target?.querySelector('.shelf-entry, .game-entry');
  if (!entry) return;
  showCollectionEntry(entry);
  if (!supportsCollectionDialog) requestAnimationFrame(() => target.scrollIntoView({ block: 'start' }));
}

openCollectionTarget();
window.addEventListener('hashchange', openCollectionTarget);

// Keep hover previews inside the viewport, flipping below covers near the top.
function gamePreviewPosition(rect, width, height, viewportWidth, viewportHeight) {
  const inset = 12;
  const left = Math.max(inset, Math.min(rect.left + rect.width / 2 - width / 2, viewportWidth - width - inset));
  const above = rect.top - height - 12;
  const preferredTop = above >= inset ? above : rect.bottom + 12;
  return { left, top: Math.max(inset, Math.min(preferredTop, viewportHeight - height - inset)) };
}

let previewSummary;
let previewFrame;
function positionGamePreview() {
  cancelAnimationFrame(previewFrame);
  previewFrame = requestAnimationFrame(() => {
    if (!previewSummary?.isConnected || !matchMedia('(hover: hover) and (pointer: fine)').matches) return;
    const preview = previewSummary.querySelector('.game-hover-preview');
    if (!preview || getComputedStyle(preview).display === 'none') return;
    const width = Math.min(270, window.innerWidth - 24);
    Object.assign(preview.style, {
      position: 'fixed', width: `${width}px`, maxHeight: `${window.innerHeight - 24}px`,
      overflowY: 'auto', bottom: 'auto', right: 'auto', transform: 'none', zIndex: '30'
    });
    const point = gamePreviewPosition(previewSummary.getBoundingClientRect(), width, preview.offsetHeight, window.innerWidth, window.innerHeight);
    preview.style.left = `${point.left}px`;
    preview.style.top = `${point.top}px`;
  });
}
for (const eventName of ['pointerover', 'focusin']) {
  document.addEventListener(eventName, event => {
    const summary = event.target.closest('.game-card > summary, .book-entry > summary');
    if (!summary) return;
    previewSummary = summary;
    positionGamePreview();
  });
}
window.addEventListener('resize', positionGamePreview);
window.addEventListener('scroll', positionGamePreview, { passive: true, capture: true });

// Keep the current shelf and collection within reach on phones.
function mobileCollectionSummary() {
  const heading = document.querySelector('.collection-intro');
  if (!heading) return;
  const phone = matchMedia('(max-width: 680px)');
  const panels = [];
  for (const [selector, label] of [['.game-totals, .collection-stats', 'Stats'], ['.record-board, .book-picks', 'Favourites']]) {
    const panel = document.querySelector(selector);
    if (!panel) continue;
    const marker = document.createComment(label);
    panel.before(marker);
    const toggle = document.createElement('button');
    toggle.type = 'button';
    toggle.textContent = label;
    panel.id ||= 'summary-' + label.toLowerCase();
    toggle.setAttribute('aria-controls', panel.id);
    toggle.addEventListener('click', () => {
      for (const item of panels) {
        item.panel.hidden = item.panel !== panel || !item.panel.hidden;
        item.toggle.setAttribute('aria-expanded', String(!item.panel.hidden));
      }
    });
    panels.push({panel, marker, toggle});
  }
  function update() {
    for (const {panel, marker, toggle} of panels) {
      panel.hidden = phone.matches;
      if (phone.matches) {
        heading.append(toggle);
        toggle.setAttribute('aria-expanded', 'false');
        heading.after(panel);
      } else {
        toggle.remove();
        marker.after(panel);
      }
    }
  }
  phone.addEventListener('change', update);
  update();
}
mobileCollectionSummary();
