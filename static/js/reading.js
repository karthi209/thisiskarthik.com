// Deferred enhancements; the tiny preference bootstrap has already set the page.
(() => {
  const prefs = window.notebookPreferences;
  const { root, save } = prefs;
  let { theme, size, leading, measure, quiet } = prefs;
  const applyTheme = () => { prefs.theme = theme; prefs.applyTheme(); };
  const applyType = () => { Object.assign(prefs, { size, leading, measure, quiet }); prefs.applyType(); };
  document.addEventListener('DOMContentLoaded', () => {
    const tools = document.querySelector('.reading-tools');
    if (tools) {
      tools.hidden = false;
      root.classList.add('reading-ready');
      const summary = tools.querySelector('summary');
      const sizeControl = document.getElementById('reading-size');
      const sizeValue = document.getElementById('reading-size-value');
      const leadingControl = document.getElementById('reading-leading');
      const widthControl = document.getElementById('reading-width');
      const focusControl = document.getElementById('reading-focus');
      const status = document.getElementById('reading-status');
      const defaults = () => matchMedia('(max-width: 699px)').matches ? 18 : 20;
      const presets = () => ({ book: [defaults(), '1.5', '68'], compact: [defaults(), '1.4', '80'], large: [24, '1.7', '56'] });
      const sync = () => {
        const actual = size ?? defaults();
        sizeControl.value = actual;
        sizeValue.value = `${actual} px`;
        leadingControl.value = leading;
        widthControl.value = measure;
        focusControl.checked = quiet;
        summary.setAttribute('aria-label', quiet ? 'Reading settings, quiet view on' : 'Reading settings');
        summary.title = quiet ? 'Reading settings · quiet view on' : 'Reading settings';
        for (const control of tools.querySelectorAll('[data-reading-theme]')) {
          control.setAttribute('aria-pressed', String(control.dataset.readingTheme === theme));
        }
        for (const control of tools.querySelectorAll('[data-reading-preset]')) {
          const preset = presets()[control.dataset.readingPreset];
          control.setAttribute('aria-pressed', String(preset[0] === actual && preset[1] === leading && preset[2] === measure));
        }
      };
      const persist = () => {
        save('notebook-size', size === null ? '' : String(size));
        save('notebook-leading', leading);
        save('notebook-width', measure);
        save('notebook-quiet', String(quiet));
        applyType(); sync();
      };
      for (const control of tools.querySelectorAll('[data-reading-theme]')) {
        control.addEventListener('click', () => {
          theme = control.dataset.readingTheme;
          save('notebook-theme', theme);
          applyTheme(); sync();
        });
      }
      for (const control of tools.querySelectorAll('[data-reading-preset]')) {
        control.addEventListener('click', () => {
          [size, leading, measure] = presets()[control.dataset.readingPreset];
          persist();
        });
      }
      sizeControl.addEventListener('input', () => { size = Number(sizeControl.value); persist(); });
      leadingControl.addEventListener('change', () => { leading = leadingControl.value; persist(); });
      widthControl.addEventListener('change', () => { measure = widthControl.value; persist(); });
      focusControl.addEventListener('change', () => { quiet = focusControl.checked; persist(); });
      document.getElementById('reading-reset').addEventListener('click', () => {
        theme = 'dark'; size = null; leading = '1.5'; measure = '68'; quiet = false;
        save('notebook-theme', theme); save('notebook-text', 'normal');
        applyTheme(); persist();
        status.textContent = 'Default page restored';
      });
      const close = () => { tools.open = false; summary.focus({ preventScroll: true }); };
      document.getElementById('reading-close').addEventListener('click', close);
      document.addEventListener('keydown', event => {
        if (event.key === 'Escape' && tools.open) { event.preventDefault(); close(); }
      });
      document.addEventListener('pointerdown', event => { if (tools.open && !tools.contains(event.target)) tools.open = false; });
      tools.addEventListener('focusout', event => { if (event.relatedTarget && !tools.contains(event.relatedTarget)) tools.open = false; });
      tools.addEventListener('toggle', () => { if (tools.open) { status.textContent = 'Saved on this device'; sync(); } });
      window.addEventListener('resize', sync);
      sync();
    }

    const article = document.querySelector('.post-article');
    if (article) {
      const contents = article.querySelector('.essay-contents');
      if (contents) contents.open = matchMedia('(min-width: 1000px)').matches;
      const headings = [...article.querySelectorAll('h2[id], h3[id]')].filter(h => h.id !== 'related-memories');
      if (contents) {
        const links = new Map(headings.map(heading => [heading, contents.querySelector(`a[href="#${heading.id}"]`)]));
        const observer = new IntersectionObserver(entries => {
          for (const entry of entries) {
            if (!entry.isIntersecting) continue;
            for (const link of links.values()) link?.removeAttribute('aria-current');
            links.get(entry.target)?.setAttribute('aria-current', 'location');
          }
        }, { rootMargin: '0px 0px -65% 0px' });
        headings.forEach(heading => observer.observe(heading));
      }
      for (const heading of headings) {
        const anchor = document.createElement('a'); anchor.className = 'heading-anchor';
        anchor.href = `#${heading.id}`; anchor.textContent = ' §';
        anchor.setAttribute('aria-label', `Link to ${heading.textContent}`); heading.append(anchor);
      }
    }

    if (article) {
      const body = article.querySelector('.essay-body');
      const related = body.querySelector('#related-memories');
      if (related) {
        related.classList.add('related-memories-heading');
        related.nextElementSibling?.classList.add('related-memories-list');
      }
      const footnotes = body.querySelector('.footnotes');
      const notes = [];
      const wideScreen = matchMedia('(min-width: 1350px)');
      for (const [index, ref] of [...body.querySelectorAll('.footnote-ref')].entries()) {
        const source = document.getElementById(decodeURIComponent(ref.hash.slice(1)));
        const paragraph = ref.closest('p');
        if (!source || !paragraph) continue;
        const note = document.createElement('details');
        note.className = 'margin-note';
        note.id = `margin-note-${index + 1}`;
        const summary = document.createElement('summary');
        summary.textContent = `Note ${index + 1}`;
        const content = document.createElement('div');
        content.className = 'margin-note-body';
        const copy = source.cloneNode(true);
        copy.querySelectorAll('.footnote-backref').forEach(link => link.remove());
        content.append(...copy.childNodes);
        note.append(summary, content);
        paragraph.after(note);
        ref.href = `#${note.id}`;
        ref.setAttribute('aria-controls', note.id);
        ref.setAttribute('aria-label', `Read note ${index + 1}`);
        ref.addEventListener('click', event => {
          event.preventDefault();
          const wide = wideScreen.matches && root.dataset.quiet !== 'true';
          note.open = wide || !note.open;
          notes.forEach(item => item.note.classList.remove('is-referred'));
          note.classList.add('is-referred');
          if (note.open) summary.focus({ preventScroll: true });
        });
        note.addEventListener('toggle', () => ref.setAttribute('aria-expanded', String(note.open)));
        note.addEventListener('keydown', event => {
          if (event.key === 'Escape' && note.open) {
            if (!wideScreen.matches || root.dataset.quiet === 'true') note.open = false;
            note.classList.remove('is-referred');
            ref.focus({ preventScroll: true });
          }
        });
        notes.push({ note, ref });
      }
      if (notes.length) {
        body.classList.add('has-margin-notes');
        footnotes.hidden = true;
        let mode, frame;
        const arrange = () => {
          frame = 0;
          const wide = wideScreen.matches && root.dataset.quiet !== 'true';
          const changed = mode !== wide;
          mode = wide;
          let edge = 0;
          for (const { note, ref } of notes) {
            if (changed) note.open = wide;
            ref.setAttribute('aria-expanded', String(note.open));
            if (wide) {
              const top = Math.max(edge, ref.getBoundingClientRect().top - body.getBoundingClientRect().top);
              note.style.top = `${top}px`;
              edge = top + note.getBoundingClientRect().height + 12;
            } else note.style.removeProperty('top');
          }
        };
        const schedule = () => { if (!frame) frame = requestAnimationFrame(arrange); };
        const observer = new ResizeObserver(schedule);
        observer.observe(body);
        notes.forEach(({ note }) => observer.observe(note));
        window.addEventListener('resize', schedule);
        new MutationObserver(schedule).observe(root, { attributes: true, attributeFilter: ['data-quiet'] });
        arrange();
      }
    }

    // Essay pictures become small plates; the original remains one click away.
    for (const image of document.querySelectorAll('.essay-body img')) {
      if (image.closest('a')) continue;
      const link = document.createElement('a');
      link.className = 'essay-photo-link';
      link.href = image.currentSrc || image.src;
      link.setAttribute('aria-label', `View full photo: ${image.alt || 'Essay illustration'}`);
      const parent = image.parentElement;
      const figure = document.createElement('figure');
      figure.className = 'essay-figure';
      image.before(link);
      link.append(image);
      if (parent.tagName === 'P' && parent.textContent.trim() === '' && parent.children.length === 1) {
        parent.replaceWith(figure);
        figure.append(link);
      } else {
        link.before(figure);
        figure.append(link);
      }
    }
    for (const figure of document.querySelectorAll('.memory-image, .essay-figure')) {
      if (figure.querySelector('figcaption')) continue;
      const caption = document.createElement('figcaption');
      caption.className = 'photo-invitation';
      caption.textContent = 'View photo';
      caption.setAttribute('aria-hidden', 'true');
      figure.append(caption);
    }

    if (article) {
      const progress = document.createElement('progress');
      progress.className = 'reading-progress';
      progress.max = 1;
      progress.setAttribute('aria-label', 'Essay reading progress');
      document.body.append(progress);
      const update = () => {
        const body = article.querySelector('.essay-body');
        const rect = body.getBoundingClientRect();
        const distance = rect.height - innerHeight;
        progress.value = distance <= 0 ? 1 : Math.min(1, Math.max(0, -rect.top / distance));
      };
      let frame;
      window.addEventListener('scroll', () => {
        if (frame) return;
        frame = requestAnimationFrame(() => { frame = 0; update(); });
      }, { passive: true });
      new ResizeObserver(update).observe(article);
      update();
    }

    // A quiet reading preview; clicking the title still follows the ordinary link.
    const essayLinks = [...document.querySelectorAll('.essay-index-note .timeline-entry-title a')];
    if (essayLinks.length) {
      const preview = document.createElement('aside');
      preview.className = 'essay-link-preview';
      preview.id = 'essay-link-preview';
      preview.setAttribute('role', 'tooltip');
      preview.hidden = true;
      document.body.append(preview);
      const cache = new Map();
      let timer, active;
      const hide = () => {
        clearTimeout(timer);
        active?.removeAttribute('aria-describedby');
        active = null;
        preview.hidden = true;
      };
      const reveal = async link => {
        const url = new URL(link.href);
        if (url.origin !== location.origin) return;
        active = link;
        try {
          if (!cache.has(url.href)) {
            cache.set(url.href, fetch(url.href).then(response => {
              if (!response.ok) throw new Error('Preview unavailable');
              return response.text();
            }).then(html => {
              const doc = new DOMParser().parseFromString(html, 'text/html');
              const paragraphs = [...doc.querySelectorAll('.essay-body > p')];
              return paragraphs.find(p => p.firstChild?.nodeType === Node.TEXT_NODE && p.firstChild.textContent.trim())?.textContent.trim();
            }));
          }
          const excerpt = await cache.get(url.href);
          if (active !== link || !excerpt) return;
          const label = document.createElement('small');
          label.textContent = link.title || 'Essay';
          const text = document.createElement('p');
          text.textContent = excerpt.length > 350 ? `${excerpt.slice(0, 347).replace(/\s+\S*$/, '')}…` : excerpt;
          preview.replaceChildren(label, text);
          const rect = link.getBoundingClientRect();
          preview.style.left = `${Math.max(12, Math.min(rect.left, innerWidth - 352))}px`;
          preview.style.top = `${rect.bottom + 9}px`;
          preview.hidden = false;
          const box = preview.getBoundingClientRect();
          if (box.bottom > innerHeight - 12) preview.style.top = `${Math.max(12, rect.top - box.height - 9)}px`;
          link.setAttribute('aria-describedby', preview.id);
        } catch { cache.delete(url.href); }
      };
      for (const link of essayLinks) {
        const queue = () => { hide(); active = link; timer = setTimeout(() => reveal(link), 300); };
        if (matchMedia('(hover: hover) and (pointer: fine)').matches) {
          link.addEventListener('pointerenter', queue);
          link.addEventListener('pointerleave', hide);
        }
        link.addEventListener('focus', queue);
        link.addEventListener('blur', hide);
        link.addEventListener('click', hide);
      }
      document.addEventListener('keydown', event => { if (event.key === 'Escape') hide(); });
      window.addEventListener('scroll', hide, { passive: true });
    }

    if (typeof HTMLDialogElement === 'undefined') return;
    const photos = [...document.querySelectorAll('.memory-image-link, .essay-photo-link, .photo-original')];
    const painting = document.querySelector('.horizon');
    if (!photos.length && !painting) return;
    let gallery = photos;
    const viewer = document.createElement('dialog');
    viewer.className = 'photo-viewer';
    viewer.setAttribute('aria-label', 'Photo');
    const bar = document.createElement('div');
    bar.className = 'photo-viewer-bar';
    const button = (text, label) => {
      const control = document.createElement('button');
      control.type = 'button'; control.textContent = text;
      control.setAttribute('aria-label', label);
      return control;
    };
    const previous = button('Previous', 'Previous photo');
    const next = button('Next', 'Next photo');
    const zoom = button('Zoom', 'Enlarge photo');
    zoom.setAttribute('aria-pressed', 'false');
    const close = button('Close', 'Close photo');
    close.autofocus = true;
    const position = document.createElement('span');
    position.className = 'photo-viewer-position';
    position.setAttribute('aria-live', 'polite');
    const photo = document.createElement('img');
    const caption = document.createElement('p');
    caption.className = 'photo-viewer-caption';
    bar.append(previous, position, next, zoom, close);
    const plate = document.createElement('div'); plate.className = 'photo-viewer-plate';
    plate.append(photo);
    viewer.append(bar, plate, caption);
    document.body.append(viewer);
    let trigger, current = 0;
    const show = index => {
      current = index;
      const link = gallery[index];
      const image = link.querySelector('img');
      viewer.classList.remove('is-zoomed');
      zoom.setAttribute('aria-pressed', 'false');
      if (link === painting) {
        photo.removeAttribute('width');
        photo.removeAttribute('height');
      } else {
        photo.width = Number(image.getAttribute('width')) || image.naturalWidth;
        photo.height = Number(image.getAttribute('height')) || image.naturalHeight;
      }
      photo.src = link.href;
      photo.alt = image.alt;
      caption.textContent = link.dataset.caption || image.alt;
      position.textContent = `${index + 1} / ${gallery.length}`;
      previous.disabled = index === 0;
      next.disabled = index === gallery.length - 1;
      previous.hidden = next.hidden = position.hidden = gallery.length < 2;
    };
    previous.addEventListener('click', () => { if (current > 0) show(current - 1); });
    next.addEventListener('click', () => { if (current < gallery.length - 1) show(current + 1); });
    zoom.addEventListener('click', () => {
      const enlarged = viewer.classList.toggle('is-zoomed');
      zoom.setAttribute('aria-pressed', String(enlarged));
    });
    close.addEventListener('click', () => viewer.close());
    viewer.addEventListener('keydown', event => {
      if (event.key === 'ArrowLeft' && current > 0) { event.preventDefault(); show(current - 1); }
      if (event.key === 'ArrowRight' && current < gallery.length - 1) { event.preventDefault(); show(current + 1); }
    });
    let backdropStart = false;
    viewer.addEventListener('pointerdown', event => { backdropStart = event.target === viewer; });
    viewer.addEventListener('click', event => {
      if (backdropStart && event.target === viewer) viewer.close();
      backdropStart = false;
    });
    viewer.addEventListener('close', () => {
      root.classList.remove('photo-viewing');
      trigger?.focus({ preventScroll: true });
    });
    document.addEventListener('click', event => {
      const link = event.target.closest('.memory-image-link, .essay-photo-link, .photo-original, .horizon');
      if (!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      // The masthead is a separate plate, outside the personal photo sequence.
      gallery = link === painting ? [painting] : photos;
      viewer.classList.toggle("painting-viewer", link === painting);
      const kind = link === painting ? 'painting' : 'photo';
      viewer.setAttribute('aria-label', kind);
      zoom.setAttribute('aria-label', 'Enlarge ' + kind);
      close.setAttribute('aria-label', 'Close ' + kind);
      const index = gallery.indexOf(link);
      if (index < 0 || !link.querySelector('img')) return;
      event.preventDefault();
      trigger = link;
      show(index);
      viewer.showModal();
      root.classList.add('photo-viewing');
    });
  });
})();
