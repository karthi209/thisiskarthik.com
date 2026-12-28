// Some browsers report a smaller viewport inside isolated frames during
// device emulation. Measure a sandboxed frame without reading Spotify's DOM.
(() => {
  const players = document.querySelectorAll('.playlist-player');
  if (!players.length) return;

  function measure() {
    const ratio = window.devicePixelRatio;
    for (const player of players) player.style.removeProperty('--frame-size');
    if (ratio <= 1) return;

    const probe = document.createElement('iframe');
    probe.sandbox = 'allow-scripts';
    probe.setAttribute('aria-hidden', 'true');
    probe.tabIndex = -1;
    probe.style.cssText = 'position:fixed;inset:0;width:256px;height:16px;border:0;opacity:0;pointer-events:none';
    probe.srcdoc = '<script>new ResizeObserver(() => { if (innerWidth) parent.postMessage(innerWidth, "*") }).observe(document.documentElement)<\/script>';
    function cleanup() {
      window.removeEventListener('message', receive);
      probe.remove();
    }
    function receive(event) {
      if (event.source !== probe.contentWindow || typeof event.data !== 'number') return;
      if (event.data < 255 && Math.abs(event.data - 256 / ratio) < 1) {
        for (const player of players) player.style.setProperty('--frame-size', ratio * 100 + '%');
      }
      cleanup();
    }
    window.addEventListener('message', receive);
    document.body.append(probe);
    setTimeout(cleanup, 3000);
  }

  function watchDensity() {
    matchMedia('(resolution: ' + window.devicePixelRatio + 'dppx)').addEventListener('change', watchDensity, {once: true});
    measure();
  }
  watchDensity();
})();
