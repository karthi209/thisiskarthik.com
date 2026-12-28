(() => {
  const openLinkedNote = () => {
    const id = window.location.hash.slice(1);
    if (!/^note-[a-z0-9]+(?:-[a-z0-9]+)*$/.test(id)) return;
    const note = document.getElementById(id);
    if (note instanceof HTMLDetailsElement) note.open = true;
  };
  window.addEventListener('hashchange', openLinkedNote);
  openLinkedNote();
})();
