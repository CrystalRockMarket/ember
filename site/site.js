// Ember by Kituwa — small progressive enhancements. Everything works without JS.
(() => {
  // sticky nav border
  const nav = document.querySelector('.nav');
  const onScroll = () => nav && nav.classList.toggle('scrolled', scrollY > 8);
  addEventListener('scroll', onScroll, { passive: true }); onScroll();

  // copy buttons
  document.querySelectorAll('[data-copy]').forEach(b => b.addEventListener('click', async () => {
    const t = document.getElementById(b.dataset.copy).textContent;
    try { await navigator.clipboard.writeText(t); b.textContent = 'Copied'; } catch { b.textContent = 'Select & copy'; }
    setTimeout(() => (b.textContent = 'Copy'), 1600);
  }));

  // the mark's states
  const stage = document.getElementById('stage');
  const cap = document.getElementById('statecap');
  const caps = {
    idle: 'Idle: the mark rests between tasks.',
    thinking: 'Thinking: the walls brighten in sequence.',
    writing: 'Talking: the whole mark breathes while Ember answers.',
    working: 'Working: the ring turns around a steady, hot prompt.',
    progress: 'Progress: each wall catches fire as a step completes (3 of 7 checks done).',
  };
  let progTimer = null;
  const walls = stage ? [...stage.querySelectorAll('.ember-wall')] : [];
  function setState(st) {
    if (!stage) return;
    clearInterval(progTimer);
    walls.forEach(w => w.classList.remove('lit'));
    stage.dataset.state = st;
    if (st === 'progress') {
      let n = 0;
      const tick = () => {
        walls.forEach((w, i) => w.classList.toggle('lit', i < n));
        cap.textContent = `Progress: each wall catches fire as a step completes (${n} of 7 checks done).`;
        n = n >= 7 ? 0 : n + 1;
      };
      tick(); progTimer = setInterval(tick, 700);
    } else cap.textContent = caps[st];
    document.querySelectorAll('[data-st]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.st === st)));
  }
  document.querySelectorAll('[data-st]').forEach(b => b.addEventListener('click', () => setState(b.dataset.st)));

  // power levels
  const levels = [
    ['observe', 'Read-only. Watches, explains, reports.'],
    ['advise', 'Read-only, plus proposals you approve.'],
    ['maintain', 'Routine self-healing.'],
    ['admin', 'Most admin work; destructive needs you.'],
    ['full', 'Top-down control. Denylist & locks still apply.'],
  ];
  // y = on its own, a = asks you, n = no, x = never (any level)
  const rows = [
    ['Read logs, files, status (outside locks)', 'yyyyy'],
    ['Restart a failed service', 'nayyy'],
    ['Renice / stop a runaway process', 'nayyy'],
    ['Install security updates', 'nayyy'],
    ['Clean apt cache, trim journal', 'nayyy'],
    ['Stop a service, SIGKILL', 'naayy'],
    ['Full apt upgrade, other admin commands', 'naayy'],
    ['Destructive: rm -r, purge, firewall reset', 'naaay'],
    ['Reboot (also per reboot policy)', 'naayy'],
    ['Hard denylist: wipe disks, touch Ember…', 'xxxxx'],
    ['Anything inside a locked path', 'xxxxx'],
  ];
  const label = { y: ['yes', 'on its own'], a: ['ask', 'asks you first'], n: ['no', 'refused'], x: ['never', 'refused at every level'] };
  const cls = { y: 'yes', a: 'ask', n: 'no', x: 'never' };
  const lv = document.getElementById('levels'), al = document.getElementById('allowed');
  if (lv && al) {
    levels.forEach(([name, blurb], i) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.innerHTML = `<b>${name}</b><span>${blurb}</span><div class="meter">${[0,1,2,3,4].map(k => `<i class="${k <= i ? 'on' : ''}"></i>`).join('')}</div>`;
      b.addEventListener('click', () => show(i));
      lv.appendChild(b);
    });
    function show(i) {
      [...lv.children].forEach((b, k) => b.setAttribute('aria-pressed', String(k === i)));
      al.innerHTML = rows.map(([what, v]) => {
        const c = v[i];
        return `<div class="${cls[c]}"><b>${label[c][0]}</b><span>${what}</span></div>`;
      }).join('');
    }
    show(2);
  }

  // docs: highlight current section in the table of contents
  const toc = document.querySelectorAll('.toc a[href^="#"]');
  if (toc.length && 'IntersectionObserver' in window) {
    const map = new Map([...toc].map(a => [a.getAttribute('href').slice(1), a]));
    const io = new IntersectionObserver(es => es.forEach(e => {
      if (e.isIntersecting) { toc.forEach(a => a.classList.remove('active')); map.get(e.target.id)?.classList.add('active'); }
    }), { rootMargin: '-20% 0px -70% 0px' });
    map.forEach((_, id) => { const el = document.getElementById(id); if (el) io.observe(el); });
  }
})();
