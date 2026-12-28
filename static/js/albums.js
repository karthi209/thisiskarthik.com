// Curated selections reuse the published photographs and their original captions.
const albums = {
  archive: ['By date', []],
  railways: ['Railways', ['tracks-toward-the-horizon','the-curve-of-the-metro','beach-train','tracks-through-the-girders','station-roofline','railway-panorama','the-train-below','tracks-through-the-station']],
  architecture: ['Architecture', ['the-white-clock-tower','evening-facades','white-civic-tower','the-civic-courtyard','clock-tower-in-blue','domes-beneath-the-trees','weathered-windows','the-colonnade']],
  night: ['After dark', ['market-after-dark','flowers-under-yellow-lights','blue-sign-after-dark','petals-and-lamplight','tower-after-dark','bridge-lights']],
  coast: ['The coast', ['birds-over-the-beach','dome-beyond-the-sand','still-water-to-the-sea']]
};
const nav = document.querySelector('.albums');
const picker = document.createElement('select');
picker.className = 'album-picker';
picker.setAttribute('aria-label', 'Photo album');
picker.addEventListener('change', () => { location.hash = picker.value; });
nav.previousElementSibling.append(picker);
for (const [id,[title]] of Object.entries(albums)) {
  const link = document.createElement('a');
  link.href = '#' + id;
  link.textContent = title;
  nav.append(link);
  picker.add(new Option(title, id));
}
function showAlbum() {
  const key = location.hash.slice(1);
  const active = Object.hasOwn(albums,key) ? key : 'archive';
  picker.value = active;
  const selection = albums[active][1];
  for (const link of nav.children) {
    if (link.hash === '#' + active) link.setAttribute('aria-current','true');
    else link.removeAttribute('aria-current');
  }
  for (const item of document.querySelectorAll('[data-photo]')) {
    item.hidden = selection.length > 0 && !selection.includes(item.dataset.photo);
  }
  for (const section of document.querySelectorAll('.photo-month,.photo-year')) {
    section.hidden = !section.querySelector('[data-photo]:not([hidden])');
  }
}
nav.hidden = false;
window.addEventListener('hashchange',showAlbum);
showAlbum();
