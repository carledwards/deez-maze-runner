// A small canvas "terminal". The Go side (screen_web.go) hands over a grid of
// cells and this paints them; keys, clicks and resizes go back the other way.
(() => {
  'use strict';
  const canvas = document.getElementById('screen');
  const status = document.getElementById('status');
  const ctx = canvas.getContext('2d', { alpha: false });
  const half = document.createElement('canvas'); // one pixel per half cell
  const hctx = half.getContext('2d', { alpha: false });
  const [minCols, minRows, maxCols, maxRows] = canvas.dataset.grid.split(' ').map(Number);
  const READABLE = 7; // smallest comfortable cell width in CSS pixels
  const NORMAL = 9; // cell width at a fixed size, like an ordinary terminal
  const picker = document.getElementById('sizes');
  const touch = matchMedia('(pointer: coarse)').matches;
  let cellW = 8, cols = 0, rows = 0, image = null, pixels = null;

  // chosen returns the picked [cols, rows], or null to fill the window. Touch
  // screens have no picker and always fill.
  function chosen() {
    if (!picker || touch) return null;
    const on = picker.querySelector('[aria-pressed=true]');
    return on.dataset.size === 'max' ? null : on.dataset.size.split('x').map(Number);
  }

  // measure sizes the grid and its cells. A fixed size keeps its grid and only
  // shrinks if the window is too small for it. Otherwise fill the space without
  // passing the largest grid the game draws.
  function measure() {
    const box = canvas.parentElement.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    const fixed = chosen();
    const fit = (c, r) => Math.min(box.width / c, box.height / 2 / r);
    if (fixed) {
      [cols, rows] = fixed;
      cellW = Math.max(3, Math.floor(Math.min(NORMAL, fit(cols, rows)) * dpr));
    } else {
      const w = Math.max(box.width / maxCols, box.height / 2 / maxRows, READABLE);
      cellW = Math.max(3, Math.floor(Math.min(w, fit(minCols, minRows)) * dpr));
      cols = Math.min(maxCols, Math.floor(box.width * dpr / cellW));
      rows = Math.min(maxRows, Math.floor(box.height * dpr / cellW / 2));
    }
    canvas.width = cols * cellW;
    canvas.height = rows * cellW * 2;
    canvas.style.width = canvas.width / dpr + 'px';
    canvas.style.height = canvas.height / dpr + 'px';
    half.width = cols;
    half.height = rows * 2;
    image = hctx.createImageData(cols, rows * 2);
    pixels = new Uint32Array(image.data.buffer);
    return [cols, rows];
  }

  const HALF = 0x2580, DOT = 0x25cf;
  const abgr = (c) => 0xff000000 | (c & 0xff) << 16 | (c & 0xff00) | (c >> 16 & 0xff);
  const css = (c) => '#' + (c & 0xffffff).toString(16).padStart(6, '0');

  function paint(w, h, bytes) {
    if (w !== cols || h !== rows) return; // a frame from before a resize
    const cell = new Uint32Array(bytes.buffer);
    for (let y = 0, i = 0; y < h; y++) {
      for (let x = 0; x < w; x++, i += 3) {
        const bg = abgr(cell[i + 2]);
        pixels[2 * y * w + x] = cell[i] === HALF ? abgr(cell[i + 1]) : bg;
        pixels[(2 * y + 1) * w + x] = bg;
      }
    }
    hctx.putImageData(image, 0, 0);
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(half, 0, 0, canvas.width, canvas.height);

    const cellH = cellW * 2;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    let font = '';
    for (let y = 0, i = 0; y < h; y++) {
      for (let x = 0; x < w; x++, i += 3) {
        const r = cell[i];
        if (r === HALF || r === 32 || r === 0) continue;
        const cx = (x + 0.5) * cellW, cy = (y + 0.5) * cellH;
        ctx.fillStyle = css(cell[i + 1]);
        if (r === DOT) {
          ctx.beginPath();
          ctx.arc(cx, cy, cellW * 0.42, 0, 7);
          ctx.fill();
          continue;
        }
        const f = `${cell[i + 1] >> 24 & 1 ? 'bold ' : ''}${cellW / 0.602}px ui-monospace, "SF Mono", Menlo, Consolas, "DejaVu Sans Mono", monospace`;
        if (f !== font) ctx.font = font = f;
        // U+FE0E asks for a plain glyph where phones would draw an emoji.
        ctx.fillText(String.fromCodePoint(r) + (r >= 0x2190 ? '\ufe0e' : ''), cx, cy);
      }
    }
  }

  // resting is called when a run ends or starts.
  const resting = (on) => { document.body.classList.toggle('resting', on); placeHint(); };
  window.term = { size: measure, paint, touch, resting };

  // ---- phone controls: which side they are on, and the picture of the stick
  const stick = document.getElementById('stick'), swap = document.getElementById('swap');
  const knob = stick && stick.querySelector('.knob');
  const drawStick = (x, y, dx, dy) => {
    const far = Math.max(1, Math.hypot(dx, dy) / 50); // the knob stays in its ring
    stick.style.transform = `translate(${x}px, ${y}px)`;
    knob.style.transform = `translate(${dx / far}px, ${dy / far}px)`;
  };
  // Untouched, the stick waits where the free thumb is likely to land. It never
  // disappears: that looks as if it had stopped working.
  function placeHint() {
    if (!stick || stick.classList.contains('on')) return;
    const left = document.body.classList.contains('swap');
    drawStick(left ? 90 : innerWidth - 90, innerHeight - 130, 0, 0);
  }
  if (swap) {
    try { document.body.classList.toggle('swap', localStorage.getItem('side') === 'right'); } catch { /* storage is off */ }
    swap.addEventListener('click', () => {
      const right = document.body.classList.toggle('swap');
      placeHint();
      swap.blur();
      try { localStorage.setItem('side', right ? 'right' : 'left'); } catch { /* storage is off */ }
    });
  }

  // ---- input
  const live = () => window.game;
  const onKey = (down) => (e) => {
    if (!live() || e.metaKey && down || e.altKey && down) return; // leave browser shortcuts alone
    if (down && e.repeat && canvas.dataset.repeat === undefined) { e.preventDefault(); return; }
    if (e.target.closest && e.target.closest('a, button') && (e.key === 'Enter' || e.key === 'Tab')) return;
    if (game.key(e.key, down, e.ctrlKey)) e.preventDefault();
  };
  addEventListener('keydown', onKey(true));
  addEventListener('keyup', onKey(false));
  addEventListener('blur', () => live() && game.blur());
  document.addEventListener('visibilitychange', () => document.hidden && live() && game.blur());

  const mouse = (down) => (e) => {
    if (!live()) return;
    const r = canvas.getBoundingClientRect();
    game.mouse(Math.floor((e.clientX - r.left) / r.width * cols),
      Math.floor((e.clientY - r.top) / r.height * rows), down);
  };
  canvas.addEventListener('pointerdown', mouse(true));
  canvas.addEventListener('pointerup', mouse(false));
  canvas.addEventListener('pointercancel', mouse(false));

  // Touch, anywhere on the picture. Everything happens while the finger moves,
  // not when it lifts.
  // A joystick centred where the thumb lands. Like a real one, how far it is
  // pushed sets how much happens:
  //   sideways    rolls that way, faster the further; a flick is one lane
  //   up, down    turbo or slow, more the further
  //   quick tap   jump, or start a run
  if (canvas.dataset.swipe !== undefined) {
    const FULL = 50, SIDE = 6, UPDOWN = 20; // pixels: a full push, and the slack around the middle
    const FLICK = 22; // pixels sideways that can't be just a tap
    const REACH = 56, REACH_UP = 80; // pixels the thumb may be from the centre
    const STILL_MS = 130, TAP_MS = 250, TAP_SLOP = 45, WOBBLE = 14;
    const area = canvas.parentElement;
    const press = (k) => { game.key(k, true, false); game.key(k, false, false); };
    let s = null;

    // show draws the stick around its centre, with the knob under the thumb.
    const show = () => {
      stick.classList.toggle('on', !!s);
      stick.classList.toggle('turbo', !!s && s.up > 0);
      stick.classList.toggle('slow', !!s && s.up < 0);
      if (s) drawStick(s.x, s.centre, s.lastX - s.x, s.lastY - s.centre);
      else placeHint();
    };

    // push works out how far the stick is pushed, from -1 to 1 each way, and
    // tells the game. Quick touches are left alone, as taps are rarely still.
    const past = (d, slack) => Math.sign(d) * Math.min(1, Math.max(0, Math.abs(d) - slack) / (FULL - slack));
    const push = (now) => {
      const dx = s.lastX - s.x, dy = s.centre - s.lastY;
      const age = now - s.began;
      if (!s.used && age < STILL_MS && (Math.abs(dx) < FLICK || Math.abs(dx) < Math.abs(dy))) return;
      if (!s.used && age < TAP_MS && Math.hypot(dx, dy) < WOBBLE) return;
      // The further one way, the more slack the other: a thumb never moves
      // perfectly straight.
      const side = past(dx, Math.max(SIDE, Math.abs(dy) * 0.4)), up = past(dy, Math.max(UPDOWN, Math.abs(dx) * 0.7));
      if (side === s.side && up === s.up) return;
      s.side = side; s.up = up; s.used = true;
      game.stick(side, up);
    };

    // The centre is towed along by a thumb that slides too far, so there is
    // always room to push and turning back never takes a long slide.
    const tow = (centre, at, reach) => Math.min(at + reach, Math.max(at - reach, centre));

    const move = (x, y, now) => {
      s.lastX = x; s.lastY = y;
      push(now);
      s.x = tow(s.x, x, REACH);
      s.centre = tow(s.centre, y, REACH_UP);
      show();
    };

    area.addEventListener('pointerdown', (e) => {
      if (e.pointerType === 'mouse' || s || !live()) return;
      e.preventDefault();
      const x = e.clientX, y = e.clientY, now = e.timeStamp;
      s = { id: e.pointerId, x, centre: y, began: now, lastX: x, lastY: y, side: 0, up: 0, used: false };
      const mine = s; // the finger may stop early and send nothing more
      for (const ms of [STILL_MS, TAP_MS]) setTimeout(() => { if (s === mine) { push(now + ms); show(); } }, ms + 5);
      show();
    });
    area.addEventListener('pointermove', (e) => {
      if (s && e.pointerId === s.id) move(e.clientX, e.clientY, e.timeStamp);
    });
    const lift = (e) => {
      if (!s || e.pointerId !== s.id) return;
      if (s.used) game.stick(0, 0);
      const quick = e.timeStamp - s.began < TAP_MS && Math.abs(e.clientY - s.centre) < TAP_SLOP;
      if (e.type === 'pointerup' && !s.used && quick) press('Tap');
      s = null;
      show();
    };
    area.addEventListener('pointerup', lift);
    area.addEventListener('pointercancel', lift);
  }

  // On-screen buttons act as held keys.
  for (const b of document.querySelectorAll('[data-key]')) {
    const send = (down) => (e) => { e.preventDefault(); b.classList.toggle('on', down); if (live()) game.key(b.dataset.key, down, false); };
    b.addEventListener('pointerdown', send(true));
    for (const t of ['pointerup', 'pointercancel']) b.addEventListener(t, send(false));
    b.addEventListener('contextmenu', (e) => e.preventDefault());
  }

  // ---- size picker, remembered between visits
  if (picker) {
    const pick = (size) => {
      const b = picker.querySelector(`[data-size="${size}"]`);
      if (!b) return;
      for (const o of picker.children) o.setAttribute('aria-pressed', o === b);
    };
    try { pick(localStorage.getItem('size')); } catch { /* storage is off */ }
    picker.addEventListener('click', (e) => {
      const b = e.target.closest('[data-size]');
      if (!b) return;
      pick(b.dataset.size);
      b.blur(); // so the next key goes to the game
      try { localStorage.setItem('size', b.dataset.size); } catch { /* storage is off */ }
      if (live()) game.resize(...measure());
    });
  }

  new ResizeObserver(() => {
    placeHint();
    if (live()) game.resize(...measure());
  }).observe(canvas.parentElement);

  // ---- start: ?seed=42 in the address works like -seed 42 in a terminal
  const go = new Go();
  const query = new URLSearchParams(location.search);
  go.argv = ['game'];
  for (const name of canvas.dataset.flags.split(' ')) {
    if (query.has(name)) go.argv.push(query.get(name) ? `-${name}=${query.get(name)}` : `-${name}`);
  }
  const fail = (msg) => { status.textContent = msg; status.hidden = false; };
  WebAssembly.instantiateStreaming(fetch('game.wasm'), go.importObject)
    .then((r) => {
      status.hidden = true;
      return go.run(r.instance);
    })
    .then(() => fail('The game stopped. Check the options in the address, or reload.'))
    .catch((e) => fail('Could not start the game: ' + e.message));
})();
