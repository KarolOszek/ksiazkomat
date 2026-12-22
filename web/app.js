'use strict';
// ---- drobne narzędzia ----
const $ = s => document.querySelector(s);
const SVG = 'http://www.w3.org/2000/svg';
function h(tag, props, ...kids) {
  const svg = /^(svg|circle|text|g|title)$/.test(tag) && props && props.svg;
  const e = svg ? document.createElementNS(SVG, tag) : document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false || k === 'svg') continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'style') for (const [p, x] of Object.entries(v)) e.style.setProperty(p, x);
    else if (k === 'value') e.value = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  e.append(...kids.flat(9).filter(x => x != null && x !== false));
  return e;
}
const MON = ['styczeń', 'luty', 'marzec', 'kwiecień', 'maj', 'czerwiec', 'lipiec', 'sierpień', 'wrzesień', 'październik', 'listopad', 'grudzień'];
const MONG = ['stycznia', 'lutego', 'marca', 'kwietnia', 'maja', 'czerwca', 'lipca', 'sierpnia', 'września', 'października', 'listopada', 'grudnia'];
const MONL = ['styczniu', 'lutym', 'marcu', 'kwietniu', 'maju', 'czerwcu', 'lipcu', 'sierpniu', 'wrześniu', 'październiku', 'listopadzie', 'grudniu'];
const MONS = ['sty', 'lut', 'mar', 'kwi', 'maj', 'cze', 'lip', 'sie', 'wrz', 'paź', 'lis', 'gru'];
const cap = s => s[0].toUpperCase() + s.slice(1);
const num = n => Math.round(n).toLocaleString('pl-PL', { useGrouping: 'always' });
function pl(n, one, few, many) {
  if (n === 1) return one;
  const d = n % 10, s = n % 100;
  return d >= 2 && d <= 4 && (s < 12 || s > 14) ? few : many;
}
const books = n => num(n) + ' ' + pl(n, 'książka', 'książki', 'książek');
const pages = n => num(n) + ' ' + pl(n, 'strona', 'strony', 'stron');
const iso = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const today = () => iso(new Date());
const dateWords = s => { const [y, m, d] = s.split('-').map(Number); return `${d} ${MONG[m - 1]} ${y}`; };
const fold = s => s.toLowerCase().replace(/ł/g, 'l').normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
const when = b => b.noDay ? `${MON[+b.date.slice(5, 7) - 1]} ${b.date.slice(0, 4)}` : dateWords(b.date);
const seriesOf = b => [b.series, b.volume && 'tom ' + b.volume].filter(Boolean).join(', ');
const keyOf = b => fold(b.title) + '|' + fold(b.author.split(',')[0]).split(' ').pop();
const sum = (a, f) => a.reduce((s, x) => s + f(x), 0);

async function api(method, path, body, raw) {
  let r;
  try {
    r = await fetch(path, { method, headers: { 'X-Ksiazkomat': '1' }, body: raw ? body : body && JSON.stringify(body) });
  } catch { throw new Error('Program nie odpowiada. Zamknij okno i uruchom go ponownie.'); }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || 'Coś poszło nie tak. Spróbuj jeszcze raz.');
  return j;
}

// ---- stan ----
let lib = { books: [], want: [], goals: {}, textSize: 0 };
let genres = [], status = { ready: false };
const now = new Date();
const st = { tab: 'all', period: 'all', year: now.getFullYear(), y: now.getFullYear(), m: now.getMonth(), date: today(), noDay: false, measure: 'n', filter: '', sort: 'new', fresh: null };

// Kolor należy do gatunku, nie do miejsca w rankingu: ten sam w każdym widoku.
const SLOT = [['--s1', '#fff'], ['--s2', '#14302b'], ['--s3', '#14302b'], ['--s4', '#14302b'], ['--s5', '#14302b'], ['--s6', '#fff'], ['--s7', '#fff']];
let color = new Map();
function assignColors() {
  const names = new Set([...tally(lib.books, b => b.genre), ...tally(lib.want, b => b.genre)].map(g => g.name));
  color = new Map([...names].slice(0, SLOT.length).map((g, i) => [g, SLOT[i]]));
}
const colorOf = g => { const c = color.get(g) || ['--s0', '#14302b']; return { '--c': `var(${c[0]})`, '--t': c[1] }; };

function tally(list, f) {
  const m = new Map();
  for (const b of list) {
    const k = f(b);
    if (!k) continue;
    const e = m.get(k) || { name: k, n: 0, p: 0 };
    e.n++; e.p += b.pages; m.set(k, e);
  }
  return [...m.values()].sort((a, b) => b.n - a.n || b.p - a.p || a.name.localeCompare(b.name, 'pl'));
}

// ---- części wspólne ----
function cover(b, src, cls) {
  const box = h('span', { class: 'cv ' + (cls || '') });
  const fake = h('span', { class: 'fake', style: colorOf(b.genre) }, h('b', {}, b.title), h('span', {}, b.author));
  box.append(fake);
  if (src) {
    const im = h('img', { alt: '', loading: 'lazy', src });
    im.style.position = 'relative';
    im.style.opacity = 0;
    im.onload = () => { im.style.opacity = 1; };
    im.onerror = () => im.remove();
    box.append(im);
  }
  return box;
}
const bookCover = (b, cls) => cover(b, b.cover && 'okladki/' + b.cover, cls);

function hero(list, period) {
  const total = sum(list, b => b.pages), counted = list.filter(b => b.pages > 0);
  const top3 = (title, items) => h('section', { class: 'top3' }, h('h2', {}, title),
    h('ol', {}, items.slice(0, 3).map((g, i) => h('li', {}, h('span', { class: 'r' }, i + 1), h('span', { class: 'w' }, g.name), h('span', { class: 'c' }, books(g.n))))));
  const long = counted.reduce((a, b) => !a || b.pages > a.pages ? b : a, null);
  const cm = sum(counted, b => b.pages * .005 + .3);
  return h('section', { class: 'hero', 'aria-label': 'Podsumowanie' },
    h('div', { class: 'big' },
      h('div', {}, h('div', { class: 'n n1', 'data-n': list.length }, num(list.length)), h('div', { class: 'u' }, pl(list.length, 'przeczytana książka', 'przeczytane książki', 'przeczytanych książek') + ' ' + period)),
      h('div', {}, h('div', { class: 'n n2', 'data-n': total }, num(total)), h('div', { class: 'u' }, pl(total, 'przeczytana strona', 'przeczytane strony', 'przeczytanych stron')))),
    top3('Najczęściej czytane gatunki', tally(list, b => b.genre)),
    top3('Najczęściej czytani autorzy', tally(list, b => b.author)),
    long && h('p', { class: 'facts' },
      h('span', {}, 'Średnia książka: ', h('b', {}, pages(Math.round(total / counted.length)))),
      h('span', {}, 'Najgrubsza: ', h('b', {}, `${long.title}, ${pages(long.pages)}`)),
      h('span', {}, 'Stos tych książek: ok. ', h('b', {}, cm < 100 ? Math.max(1, Math.round(cm)) + ' cm' : (cm / 100).toLocaleString('pl-PL', { maximumFractionDigits: 1 }) + ' m'), ' wysokości')));
}

function shelf(list) {
  const max = 150, shown = [...list].sort((a, b) => a.date.localeCompare(b.date) || a.added - b.added).slice(-max);
  const card = h('section', { class: 'card' }, h('header', {}, h('h2', {}, 'Twoja półka'),
    h('p', { class: 'sub' }, list.length > max ? `Ostatnie ${max} książek. ` : '', 'Im grubszy grzbiet, tym więcej stron. Kolor to gatunek.')));
  const width = Math.min(1240, document.documentElement.clientWidth) - 56 - 52 - 22;
  let row, left = -1;
  shown.forEach((b, i) => {
    const w = Math.round(Math.min(60, Math.max(22, 12 + (b.pages || 250) / 15)));
    if (left < w + 2) { row = h('div', { class: 'shelf-row' }); card.append(row); left = width; }
    left -= w + 2;
    const hgt = 138 + (fold(b.title).split('').reduce((s, c) => (s * 31 + c.charCodeAt(0)) % 997, 7) % 48);
    row.append(h('button', { class: 'spine', style: { ...colorOf(b.genre), width: w + 'px', height: hgt + 'px', '--i': i % 60 }, 'aria-label': `${b.title}, ${b.author}`, onclick: () => edit(b),
      ...tip(b.title, `${b.author}\n${b.genre}${b.pages ? ', ' + pages(b.pages) : ''}\n${when(b)}`) }, h('span', {}, b.title)));
  });
  return card;
}

function tip(title, text) {
  const show = e => {
    const t = $('#tip');
    t.replaceChildren(h('b', {}, title), ...text.split('\n').map(l => h('div', {}, l)));
    t.hidden = false;
    const r = e.currentTarget.getBoundingClientRect(), w = t.offsetWidth, hh = t.offsetHeight;
    t.style.left = Math.max(8, Math.min(innerWidth - w - 8, r.left + r.width / 2 - w / 2)) + 'px';
    t.style.top = (r.top - hh - 10 < 8 ? r.bottom + 10 : r.top - hh - 10) + 'px';
  };
  const hide = () => { $('#tip').hidden = true; };
  return { onmouseenter: show, onmouseleave: hide, onfocus: show, onblur: hide };
}

function columns(title, items) {
  const val = x => st.measure === 'n' ? x.n : x.p;
  const top = Math.max(1, ...items.map(val));
  const wide = items.length <= 12;
  const seg = (k, l) => h('button', { 'aria-pressed': String(st.measure === k), onclick: () => { st.measure = k; render(); } }, l);
  return h('section', { class: 'card' }, h('header', {}, h('h2', {}, title), h('div', { class: 'seg' }, seg('n', 'Książki'), seg('p', 'Strony'))),
    h('div', { class: 'cols' }, items.map((x, i) => h('button', { class: 'col', onclick: x.go, 'aria-label': `${x.full}: ${books(x.n)}, ${pages(x.p)}`, ...tip(x.full, `${books(x.n)}\n${pages(x.p)}`) },
      val(x) > 0 && wide && h('b', {}, num(val(x))),
      val(x) > 0 && h('i', { style: { height: val(x) / top * 86 + '%', '--i': i } })))),
    h('div', { class: 'colx', 'aria-hidden': 'true' }, items.map(x => h('span', {}, x.label))));
}

function donut(list) {
  const t = tally(list, b => b.genre), n = list.length;
  const main = t.filter(g => color.has(g.name)), rest = t.filter(g => !color.has(g.name));
  const parts = main.map(g => ({ ...g, c: colorOf(g.name)['--c'] }));
  if (rest.length === 1) parts.push({ ...rest[0], c: 'var(--s0)' });
  else if (rest.length) parts.push({ name: 'Pozostałe gatunki', n: sum(rest, x => x.n), c: 'var(--s0)', list: rest.map(r => r.name).join(', ') });
  const R = 74, C = 2 * Math.PI * R, gap = parts.length > 1 ? 2.5 : 0;
  let at = 0;
  const svg = h('svg', { svg: 1, viewBox: '0 0 190 190', role: 'img', 'aria-label': 'Udział gatunków' });
  for (const p of parts) {
    const len = p.n / n * C;
    svg.append(h('circle', { svg: 1, class: 'arc', cx: 95, cy: 95, r: R, fill: 'none', 'stroke-width': 30, stroke: p.c, 'stroke-dasharray': `${Math.max(1, len - gap)} ${C}`, transform: `rotate(${at / C * 360 - 90} 95 95)`,
      ...tip(p.name, `${books(p.n)}, ${Math.round(p.n / n * 100)}%` + (p.list ? '\n' + p.list : '')) }));
    at += len;
  }
  svg.append(h('text', { svg: 1, x: 95, y: 101 }, num(n)), h('text', { svg: 1, x: 95, y: 119 }, pl(n, 'książka', 'książki', 'książek')));
  return h('section', { class: 'card' }, h('header', {}, h('h2', {}, 'Gatunki')),
    h('div', { class: 'donut' }, svg, h('ul', { class: 'leg' }, parts.map(p => h('li', {}, h('i', { style: { background: p.c } }), h('span', {}, p.name), h('b', {}, p.n))))));
}

function grid(list) {
  return h('div', { class: 'grid' }, list.map(bookCard));
}
function bookCard(b) {
  return h('button', { class: 'book' + (st.fresh === b.id ? ' new' : ''), onclick: () => edit(b), title: 'Kliknij, żeby zobaczyć lub poprawić' },
    bookCover(b), h('span', { class: 't' }, b.title), h('span', {}, b.author || 'Autor nieznany'),
    seriesOf(b) && h('span', { class: 'm' }, seriesOf(b)),
    h('span', { class: 'm g' }, h('i', { style: { background: colorOf(b.genre)['--c'] } }), b.genre),
    h('span', { class: 'm' }, [b.pages ? pages(b.pages) : 'Brak liczby stron', b.year > 0 && 'wyd. ' + b.year].filter(Boolean).join(', ')),
    b.rating > 0 && h('span', { class: 'stars', 'aria-label': `Ocena ${b.rating} na 5` }, '★'.repeat(b.rating)));
}

// ---- strona główna ----
function go(tab) { st.tab = tab; closeDrop(); render(true); scrollTo(0, 0); }
const inYear = y => lib.books.filter(b => +b.date.slice(0, 4) === y);
const inMonth = (y, m) => { const p = `${y}-${String(m + 1).padStart(2, '0')}`; return lib.books.filter(b => b.date.startsWith(p)); };
const firstYear = () => Math.min(now.getFullYear(), ...lib.books.map(b => +b.date.slice(0, 4)));

function yearSelect(val, on) {
  const last = new Date().getFullYear(), ys = [];
  for (let y = last; y >= Math.min(firstYear(), last - 15); y--) ys.push(y);
  return h('select', { class: 'sel', 'aria-label': 'Rok', value: null, onchange: e => on(+e.target.value) }, ys.map(y => h('option', { value: y, selected: y === val }, y)));
}

function viewAll() {
  const yearly = st.period === 'year';
  const list = yearly ? inYear(st.year) : lib.books;
  const seg = (k, l) => h('button', { 'aria-pressed': String(st.period === k), onclick: () => { st.period = k; render(true); } }, l);
  const out = [h('div', { class: 'bar' }, h('h1', {}, yearly ? `Podsumowanie roku ${st.year}` : 'Podsumowanie ogólne'),
    h('div', { class: 'bar noprint' }, h('div', { class: 'seg' }, seg('all', 'Od początku'), seg('year', 'Jeden rok')), yearly && yearSelect(st.year, y => { st.year = y; render(true); })))];
  if (yearly) out.push(goal(list.length));
  if (!list.length) {
    out.push(h('section', { class: 'card empty' }, h('img', { src: 'ikona.svg', alt: '' }), h('h2', {}, lib.books.length ? `W roku ${st.year} nie ma jeszcze żadnej książki` : 'Tu pojawi się podsumowanie Twoich książek'),
      h('p', {}, 'Wpisz tytuł albo autora, kliknij właściwą książkę i gotowe. Okładkę, gatunek i liczbę stron program znajdzie sam.'),
      h('button', { class: 'btn', onclick: () => { go('month'); $('#q').focus(); } }, 'Dodaj pierwszą książkę')));
    return out;
  }
  out.push(hero(list, yearly ? `w ${st.year} roku` : 'łącznie'));
  const years = [...new Set(lib.books.map(b => +b.date.slice(0, 4)))];
  let chart;
  if (!yearly && years.length > 1) {
    const items = [];
    for (let y = Math.min(...years); y <= Math.max(...years); y++) { const l = inYear(y); items.push({ label: items.length % Math.ceil((Math.max(...years) - Math.min(...years) + 1) / 12) ? '' : y, full: 'Rok ' + y, n: l.length, p: sum(l, b => b.pages), go: () => { st.period = 'year'; st.year = y; render(true); scrollTo(0, 0); } }); }
    chart = columns('Rok po roku', items);
  } else {
    const y = yearly ? st.year : years[0];
    chart = columns(`Miesiąc po miesiącu, ${y}`, MONS.map((s, m) => { const l = inMonth(y, m); return { label: s, full: `${cap(MON[m])} ${y}`, n: l.length, p: sum(l, b => b.pages), go: () => openMonth(y, m) }; }));
  }
  out.push(h('div', { class: 'two' }, chart, donut(list)), shelf(list));

  const holder = h('div');
  const fill = () => {
    const toks = fold(st.filter).split(' ').filter(Boolean);
    const l = list.filter(b => { const s = fold(`${b.title} ${b.author} ${b.genre} ${b.series || ''}`); return toks.every(t => s.includes(t)); });
    const by = { new: (a, b) => b.date.localeCompare(a.date) || b.added - a.added, title: (a, b) => a.title.localeCompare(b.title, 'pl'), author: (a, b) => a.author.split(' ').pop().localeCompare(b.author.split(' ').pop(), 'pl'), pages: (a, b) => b.pages - a.pages, rating: (a, b) => (b.rating || 0) - (a.rating || 0) };
    holder.replaceChildren(l.length ? grid(l.sort(by[st.sort])) : h('p', { class: 'sub' }, 'Na Twojej liście nie ma takiej książki.'));
  };
  fill();
  out.push(h('section', { class: 'card' }, h('header', {}, h('h2', {}, yearly ? `Książki z ${st.year} roku` : 'Wszystkie przeczytane książki'),
    list.length > 5 && h('div', { class: 'bar noprint' },
      h('input', { class: 'sel', type: 'search', placeholder: 'Szukaj na swojej liście', 'aria-label': 'Szukaj na swojej liście', value: st.filter, oninput: e => { st.filter = e.target.value; fill(); } }),
      h('select', { class: 'sel', 'aria-label': 'Kolejność', onchange: e => { st.sort = e.target.value; fill(); } }, [['new', 'Od najnowszych'], ['title', 'Według tytułu'], ['author', 'Według autora'], ['pages', 'Od najgrubszych'], ['rating', 'Od najlepiej ocenionych']].map(([v, l]) => h('option', { value: v, selected: v === st.sort }, l))))), holder));
  return out;
}

function goal(n) {
  const g = lib.goals[st.year] || 0;
  const change = () => {
    const inp = h('input', { type: 'number', min: 1, max: 9999, value: g || 24, id: 'goal-n' });
    openDialog(h('form', { class: 'dl', onsubmit: async e => {
      e.preventDefault();
      try { lib = await api('PUT', 'api/settings', { goals: { ...lib.goals, [st.year]: +inp.value }, textSize: lib.textSize }); $('#dlg').close(); render(); } catch (x) { toast(x.message, { bad: 1 }); }
    } }, h('h2', {}, `Cel na rok ${st.year}`), h('div', { class: 'form' }, h('div', { class: 'w' }, h('label', { for: 'goal-n' }, 'Ile książek chcesz przeczytać?'), inp)),
      h('div', { class: 'act' }, h('button', { type: 'button', class: 'btn lite', onclick: () => $('#dlg').close() }, 'Anuluj'), h('button', { class: 'btn' }, 'Zapisz cel'))));
    inp.select();
  };
  if (!g) return h('div', { class: 'noprint' }, h('button', { class: 'btn lite', onclick: change }, `Ustaw cel na rok ${st.year}`));
  return h('section', { class: 'card goal' }, h('h2', {}, 'Cel roczny'),
    h('div', {}, h('b', {}, `${num(n)} z ${num(g)}`), h('span', { class: 'sub' }, n >= g ? '. Cel osiągnięty, brawo!' : `. ${pl(g - n, 'Została', 'Zostały', 'Zostało')} ${books(g - n)}.`), h('div', { class: 'track' }, h('i', { style: { width: Math.min(100, n / g * 100) + '%' } }))),
    h('button', { class: 'btn lite noprint', onclick: change }, 'Zmień cel'));
}

// ---- miesiąc ----
function openMonth(y, m) {
  const t = new Date();
  const cur = y === t.getFullYear() && m === t.getMonth();
  if (y > t.getFullYear() || (y === t.getFullYear() && m > t.getMonth())) return;
  st.y = y; st.m = m; st.date = cur ? today() : iso(new Date(y, m + 1, 0));
  go('month');
}

function viewMonth() {
  const { y, m } = st, list = inMonth(y, m), t = new Date();
  const future = (yy, mm) => yy > t.getFullYear() || (yy === t.getFullYear() && mm > t.getMonth());
  const step = d => { const x = new Date(y, m + d, 1); openMonth(x.getFullYear(), x.getMonth()); };
  const next = new Date(y, m + 1, 1);
  const out = [h('div', { class: 'bar' }, h('h1', {}, `${cap(MON[m])} ${y}`),
    h('div', { class: 'bar noprint' }, h('button', { class: 'btn lite', onclick: () => step(-1) }, '← Poprzedni'), h('button', { class: 'btn lite', disabled: future(next.getFullYear(), next.getMonth()), onclick: () => step(1) }, 'Następny →'),
      yearSelect(y, yy => openMonth(yy, yy === t.getFullYear() ? Math.min(m, t.getMonth()) : m)))),
  finder(),
  h('div', { class: 'months noprint', role: 'group', 'aria-label': 'Wybierz miesiąc' }, MONS.map((s, i) => { const n = inMonth(y, i).length; return h('button', { 'aria-pressed': String(i === m), disabled: future(y, i), 'aria-label': `${MON[i]} ${y}, ${books(n)}`, onclick: () => openMonth(y, i) }, cap(s), h('small', {}, n ? books(n) : '–')); }))];
  if (!list.length) {
    out.push(h('section', { class: 'card empty' }, h('img', { src: 'ikona.svg', alt: '' }), h('h2', {}, `W ${MONL[m]} ${y} nie ma jeszcze żadnej książki`), h('p', {}, 'Zacznij pisać tytuł albo nazwisko autora w zielonym polu powyżej. Pojawią się podpowiedzi, wystarczy kliknąć właściwą.'),
      !lib.books.length && !status.demo && h('button', { class: 'btn lite', onclick: demo }, 'Zobacz pokaz na testowych książkach')));
    return out;
  }
  out.push(hero(list, `w ${MONL[m]} ${y}`), h('div', { class: 'two' }, calendar(list), donut(list)), shelf(list),
    h('section', { class: 'card' }, h('header', {}, h('h2', {}, `Książki przeczytane w ${MONL[m]}`)), grid([...list].sort((a, b) => b.date.localeCompare(a.date) || b.added - a.added))));
  return out;
}

function calendar(list) {
  const { y, m } = st, days = new Date(y, m + 1, 0).getDate(), lead = (new Date(y, m, 1).getDay() + 6) % 7, T = today();
  const cells = ['pn', 'wt', 'śr', 'cz', 'pt', 'so', 'nd'].map(d => h('div', { class: 'dn' }, d));
  for (let i = 0; i < lead; i++) cells.push(h('div'));
  for (let d = 1; d <= days; d++) {
    const s = iso(new Date(y, m, d)), l = list.filter(b => !b.noDay && b.date === s);
    const cls = 'd' + (l.length ? ' has' : '') + (s === T ? ' today' : '') + (s === st.date && s !== T ? ' pick' : '');
    if (s > T) { cells.push(h('div', { class: cls, style: { opacity: .5 } }, d)); continue; }
    cells.push(h('button', { class: cls, 'aria-label': `${d} ${MONG[m]}, ${books(l.length)}. Wybierz ten dzień`, onclick: () => { st.date = s; render(); $('#q').focus(); scrollTo({ top: 0, behavior: 'smooth' }); },
      ...tip(`${d} ${MONG[m]}`, l.length ? l.map(b => b.title).join('\n') : 'Kliknij, żeby dodać książkę z tego dnia') }, d, l.length > 0 && h('em', {}, l.length)));
  }
  return h('section', { class: 'card' }, h('header', {}, h('h2', {}, 'Kalendarz'), h('p', { class: 'sub' }, 'Liczba oznacza książki skończone tego dnia.')), h('div', { class: 'cal' }, cells),
    list.some(b => b.noDay) && h('p', { class: 'sub' }, `Bez zapisanego dnia: ${books(list.filter(b => b.noDay).length)}.`));
}

// ---- wyszukiwarka ----
// ---- do przeczytania ----
function viewWant() {
  const list = [...lib.want].sort((a, b) => b.added - a.added), total = sum(list, b => b.pages);
  const out = [h('div', { class: 'bar' }, h('h1', {}, 'Do przeczytania')), finder(true)];
  if (!list.length) {
    out.push(h('section', { class: 'card empty' }, h('img', { src: 'ikona.svg', alt: '' }), h('h2', {}, 'Tu zapiszesz książki na później'), h('p', {}, 'Ktoś polecił Ci dobrą książkę? Wpisz jej tytuł powyżej i kliknij. Gdy ją skończysz, jednym przyciskiem przeniesiesz ją do przeczytanych.')));
    return out;
  }
  // Tempo liczymy z ostatnich 90 dni i tylko wtedy, gdy jest z czego.
  const from = iso(new Date(Date.now() - 90 * 864e5)), recent = lib.books.filter(b => b.date > from && b.pages);
  const months = recent.length > 2 ? total / (sum(recent, b => b.pages) / 3) : 0, m = Math.max(1, Math.round(months));
  out.push(h('section', { class: 'card wantsum' }, h('div', {}, h('p', { class: 'wn' }, books(list.length), total > 0 && `, ${pages(total)}`),
    months > 0 && h('p', { class: 'sub' }, `W Twoim obecnym tempie to około ${m} ${pl(m, 'miesiąc', 'miesiące', 'miesięcy')} czytania.`)),
    list.length > 1 && h('button', { class: 'btn noprint', onclick: draw }, 'Wylosuj, co teraz czytać')),
  h('section', { class: 'card' }, h('div', { class: 'grid' }, list.map(b => h('div', { class: 'wantbook' }, bookCard(b), h('button', { class: 'btn noprint', 'aria-label': `Przeczytana: ${b.title}`, onclick: () => markRead(b, today()) }, 'Przeczytana'))))));
  return out;
}
let lastDraw = '';
function draw() {
  const pool = lib.want.filter(b => b.id !== lastDraw), b = pool[Math.floor(Math.random() * pool.length)];
  if (!b) return;
  lastDraw = b.id;
  openDialog(h('div', { class: 'dl drawn' }, h('p', { class: 'sub' }, 'Teraz czas na'), bookCover(b), h('h2', {}, b.title), h('p', {}, [b.author, b.pages && pages(b.pages)].filter(Boolean).join(', ')),
    h('div', { class: 'act' }, lib.want.length > 1 && h('button', { class: 'btn lite', onclick: draw }, 'Losuj jeszcze raz'), h('button', { class: 'btn', onclick: () => $('#dlg').close() }, 'Dobrze'))));
}
async function markRead(b, date, noDay) {
  try {
    lib = await api('POST', `api/want/${b.id}/read?date=${date}${noDay ? '&noDay=1' : ''}`);
    render();
    toast(`„${b.title}” jest już w przeczytanych, ${when({ date, noDay })}.`, { acts: [['Zmień datę lub oceń', () => edit(lib.books.find(x => x.id === b.id) || b)], ['Cofnij', async () => { try { lib = await api('POST', `api/books/${b.id}/unread`); render(); toast('Książka wróciła na listę do przeczytania.'); } catch (x) { toast(x.message, { bad: 1 }); } }]] });
    if (!b.pages) edit(lib.books.find(x => x.id === b.id), 'Nie znamy liczby stron. Zajrzyj na ostatnią stronę książki i wpisz ją tutaj.');
  } catch (x) { toast(x.message, { bad: 1 }); }
}
async function addWant(b) {
  if (lib.want.some(x => keyOf(x) === keyOf(b))) { closeDrop(); return toast(`„${b.title}” już czeka na tej liście.`); }
  S.adding = true;
  try {
    const nb = await api('POST', 'api/want', { title: b.title, author: b.author, genre: b.genre || 'Inne', pages: b.pages || 0, year: b.year || 0, isbn: b.isbn || '', coverUrl: b.cover || '' });
    lib.want.push(nb);
    clearSearch(); st.fresh = nb.id; render(true); st.fresh = null;
    const read = lib.books.filter(x => keyOf(x) === keyOf(b)).pop();
    toast(`Zapisano „${nb.title}” na później.${read ? ` Tę książkę masz już przeczytaną, ${when(read)}.` : ''}`, { acts: [['Cofnij', () => remove(nb, true)]] });
  } catch (x) { toast(x.message, { bad: 1 }); }
  S.adding = false;
}
const clearSearch = () => { S.q = ''; S.local = []; S.live = []; S.seq++; clearTimeout(S.timer); S.open = false; };

const S = { q: '', local: [], live: [], sel: 0, open: false, busy: false, failed: false, seq: 0, timer: 0, adding: false };
function finder(want) {
  const inp = h('input', { id: 'q', type: 'text', autocomplete: 'off', spellcheck: 'false', placeholder: 'Na przykład: Lalka albo Tokarczuk', role: 'combobox', 'aria-expanded': 'false', 'aria-controls': 'opts', 'aria-autocomplete': 'list', value: S.q,
    oninput: e => type(e.target.value), onfocus: () => { if (S.q.trim().length > 1) { S.open = true; drawDrop(); } }, onkeydown: keys });
  return h('section', { class: 'find noprint', 'aria-label': 'Dodawanie książki' }, h('div', { class: 'find-row' + (want ? ' one' : '') },
    h('div', { class: 'box' }, h('label', { for: 'q' }, want ? 'Co chcesz przeczytać? Wpisz tytuł lub autora' : 'Jaką książkę dodać? Wpisz tytuł lub autora'), inp, h('div', { id: 'drop', class: 'drop', hidden: true })),
    !want && h('div', {}, h('label', { for: 'when' }, 'Kiedy skończona?'), h('input', { id: 'when', type: 'date', max: today(), min: '1900-01-01', value: st.date, onchange: e => { if (e.target.value) st.date = e.target.value; } }),
      h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: st.noDay, onchange: e => { st.noDay = e.target.checked; } }), ' Bez dnia, tylko miesiąc'))));
}
function closeDrop() { S.open = false; const d = $('#drop'); if (d) { d.hidden = true; $('#q').setAttribute('aria-expanded', 'false'); } }

function type(v) {
  S.q = v; clearTimeout(S.timer);
  const seq = ++S.seq, q = v.trim();
  if (q.length < 2) { S.local = []; S.live = []; return closeDrop(); }
  S.open = true; S.sel = 0; S.busy = true; S.failed = false;
  api('GET', 'api/search?q=' + encodeURIComponent(q)).then(r => { if (seq === S.seq) { S.local = r; S.live = []; drawDrop(); } }).catch(() => {});
  S.timer = setTimeout(async () => {
    try {
      const r = await api('GET', 'api/live?q=' + encodeURIComponent(q));
      if (seq !== S.seq) return;
      const have = new Map(S.local.map(b => [keyOf(b), b]));
      S.live = [];
      for (const b of r.books) {
        const l = have.get(keyOf(b));
        if (!l) S.live.push(b);
        else { l.cover ||= b.cover; l.pages ||= b.pages; }
      }
      S.failed = r.failed === r.total;
    } catch { if (seq !== S.seq) return; S.failed = true; }
    S.busy = false; drawDrop();
  }, 450);
}
const options = () => [...S.local.slice(0, 12), ...S.live];

function drawDrop() {
  const d = $('#drop');
  if (!d || !S.open) return;
  const opts = options(), old = d.querySelector('ul'), at = old ? old.scrollTop : 0;
  S.sel = Math.min(S.sel, Math.max(0, opts.length - 1));
  const li = (b, i) => {
    const src = b.cover || b.isbn ? 'api/thumb?' + new URLSearchParams({ u: b.cover || '', isbn: b.isbn || '' }) : '';
    return h('li', { role: 'option', id: 'o' + i, 'aria-selected': String(i === S.sel), onmousedown: e => e.preventDefault(), onclick: () => add(b), onmousemove: () => { if (S.sel !== i) { S.sel = i; mark(); } } },
      cover(b, src, 'thumb'), h('div', {}, h('div', { class: 't' }, b.title), h('div', {}, b.author || 'Autor nieznany'), h('div', { class: 'm' }, [b.genre !== 'Inne' && b.genre, b.pages ? pages(b.pages) : 'strony do wpisania', b.year > 0 && 'wyd. ' + b.year].filter(Boolean).join(', '))),
      h('span', { class: 'plus' }, 'Dodaj'));
  };
  const loc = S.local.slice(0, 12);
  const ul = h('ul', { id: 'opts', role: 'listbox' }, loc.map(li), S.live.length > 0 && loc.length > 0 && h('li', { class: 'sep', role: 'presentation' }, 'Znalezione w internecie'), S.live.map((b, i) => li(b, loc.length + i)));
  const msg = S.busy ? (opts.length ? 'Szukam jeszcze w internecie…' : 'Szukam…') : S.failed ? 'Brak połączenia z internetem. Pokazuję tytuły z pamięci programu.' : opts.length ? '' : 'Nic nie znalazłem. Sprawdź pisownię albo wpisz książkę samodzielnie.';
  d.replaceChildren(ul, h('footer', {}, h('span', {}, msg || 'Nie ma tu Twojej książki?'), h('button', { class: 'link', onmousedown: e => e.preventDefault(), onclick: manual }, 'Wpisz ją ręcznie')));
  d.hidden = false; ul.scrollTop = at;
  $('#q').setAttribute('aria-expanded', 'true');
  mark();
}
function mark() {
  document.querySelectorAll('#opts [role=option]').forEach((e, i) => { e.setAttribute('aria-selected', String(i === S.sel)); });
  if (options().length) $('#q').setAttribute('aria-activedescendant', 'o' + S.sel); else $('#q').removeAttribute('aria-activedescendant');
}
function keys(e) {
  const n = options().length;
  if (e.key === 'Escape') return closeDrop();
  if (!S.open || !n) return;
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault(); S.sel = (S.sel + (e.key === 'ArrowDown' ? 1 : n - 1)) % n; mark();
    $('#o' + S.sel).scrollIntoView({ block: 'nearest' });
  } else if (e.key === 'Enter') { e.preventDefault(); add(options()[S.sel]); }
}
document.addEventListener('mousedown', e => { if (!e.target.closest('.box')) closeDrop(); });

async function add(b) {
  if (S.adding) return;
  if (st.tab === 'want') return addWant(b);
  const noDay = st.noDay, date = noDay ? st.date.slice(0, 8) + '01' : st.date;
  if (date > today()) return toast('Data nie może być z przyszłości.', { bad: 1 });
  const same = lib.books.filter(x => keyOf(x) === keyOf(b));
  if (same.some(x => noDay || x.noDay ? x.date.slice(0, 7) === date.slice(0, 7) : x.date === date)) { closeDrop(); return toast(`„${b.title}” jest już zapisana: ${when({ date, noDay })}.`); }
  const waiting = lib.want.find(x => keyOf(x) === keyOf(b));
  if (waiting) { clearSearch(); st.y = +date.slice(0, 4); st.m = +date.slice(5, 7) - 1; return markRead(waiting, date, noDay); }
  S.adding = true;
  try {
    const nb = await api('POST', 'api/books', { title: b.title, author: b.author, genre: b.genre || 'Inne', pages: b.pages || 0, year: b.year || 0, isbn: b.isbn || '', date, noDay, coverUrl: b.cover || '' });
    lib.books.push(nb);
    clearSearch();
    st.fresh = nb.id; st.y = +date.slice(0, 4); st.m = +date.slice(5, 7) - 1;
    render(true); st.fresh = null;
    const again = same.length ? ` Masz ją też zapisaną: ${when(same[same.length - 1])}.` : '';
    toast(`Dodano „${nb.title}”, ${when(nb)}.${again}`, { acts: [['Popraw dane', () => edit(lib.books.find(x => x.id === nb.id) || nb)], ['Cofnij', () => remove(nb, true)]] });
    if (!nb.pages) edit(nb, 'Nie udało się ustalić liczby stron. Zajrzyj na ostatnią stronę książki i wpisz ją tutaj.');
  } catch (x) { toast(x.message, { bad: 1 }); }
  S.adding = false;
}

async function remove(b, undoOfAdd) {
  try {
    const want = lib.want.some(x => x.id === b.id), path = want ? 'want' : 'books';
    const cur = lib[path].find(x => x.id === b.id) || b;
    lib = await api('DELETE', `api/${path}/${b.id}`);
    render();
    if (undoOfAdd) toast('Cofnięto dodanie książki.');
    else toast(`Usunięto „${b.title}” z listy.`, { acts: [['Przywróć', async () => { try { lib[path].push(await api('POST', 'api/' + path, cur)); render(); toast('Książka wróciła na listę.'); } catch (x) { toast(x.message, { bad: 1 }); } }]] });
  } catch (x) { toast(x.message, { bad: 1 }); }
}

// ---- okienka ----
function openDialog(content) { const d = $('#dlg'); $('#tip').hidden = true; d.replaceChildren(content); if (!d.open) d.showModal(); }
let onPaste = null;
document.addEventListener('paste', e => { if ($('#dlg').open && onPaste) onPaste(e); });
$('#dlg').addEventListener('close', () => { onPaste = null; });

// Jedno miejsce na wszystkie książki bez okładki: najpierw program szuka sam, resztę można wkleić.
function missingCovers() {
  const list = [...lib.books, ...lib.want].filter(b => !b.cover), busy = status.coversLeft > 0;
  openDialog(h('div', { class: 'dl', id: 'missing' }, h('h2', {}, 'Brakujące okładki'),
    h('p', {}, !list.length ? 'Wszystkie książki mają okładki.' : busy ? `Szukam okładek w internecie. Zostało do sprawdzenia: ${status.coversLeft}. Możesz zamknąć to okienko, szukanie trwa dalej.` : `Bez okładki: ${books(list.length)}. Program może poszukać ich sam. Jeśli którejś nie znajdzie, kliknij książkę i wklej okładkę.`),
    h('div', { class: 'miss' }, list.map(b => h('button', { class: 'book', onclick: () => edit(b) }, bookCover(b), h('span', { class: 't' }, b.title)))),
    h('div', { class: 'act' }, h('button', { class: 'btn lite', onclick: () => $('#dlg').close() }, 'Zamknij'),
      list.length > 0 && h('button', { class: 'btn', disabled: busy, onclick: async () => { try { await api('POST', 'api/covers'); await getStatus(); missingCovers(); } catch (x) { toast(x.message, { bad: 1 }); } } }, busy ? 'Szukam…' : 'Poszukaj automatycznie'))));
}
$('#dlg').addEventListener('mousedown', e => { if (e.target === e.currentTarget) e.currentTarget.close(); });

// ---- wczytywanie z Excela ----
async function importExcel(file, year) {
  const post = dry => api('POST', `api/import?year=${year}${dry ? '&dry=1' : ''}`, file, true);
  const close = () => $('#dlg').close();
  try {
    const r = await post(true), thisYear = new Date().getFullYear();
    const ys = h('select', { class: 'sel', id: 'imp-year', onchange: e => importExcel(file, +e.target.value) }, Array.from({ length: 16 }, (_, i) => thisYear - i).map(y => h('option', { value: y, selected: y === year }, y)));
    const go = h('button', { class: 'btn', onclick: async () => {
      go.disabled = true; go.textContent = 'Wczytuję…';
      try {
        const done = await post(false);
        lib = await api('GET', 'api/library'); close(); st.tab = 'all'; render(true); scrollTo(0, 0);
        toast(`Wczytano ${books(done.ids.length)}. Okładki będą się teraz pojawiać po kolei.`, { acts: [['Cofnij wczytanie', async () => { try { lib = await api('POST', 'api/import/undo', done.ids); render(); toast('Cofnięto wczytanie z Excela.'); } catch (x) { toast(x.message, { bad: 1 }); } }]] });
      } catch (x) { close(); toast(x.message, { bad: 1 }); }
    } }, `Dodaj ${books(r.new)}`);
    openDialog(h('div', { class: 'dl', id: 'imp' }, h('h2', {}, 'Wczytywanie listy z Excela'),
      h('p', {}, h('b', {}, `W pliku: ${books(r.found)}.`), r.found > r.new ? ` Już na liście: ${books(r.found - r.new)}.` : '', r.new ? ` Do dodania: ${books(r.new)}, ${pages(r.pages)}.` : ' Nie ma nic nowego do dodania.'),
      h('div', {}, h('label', { class: 'fl', for: 'imp-year' }, 'Z którego roku są te książki?'), ys),
      r.new > 0 && h('ul', { class: 'implist' }, r.months.map((n, i) => n > 0 && h('li', {}, h('span', {}, cap(MON[i])), h('b', {}, books(n))))),
      r.skipped.length > 0 && h('div', { class: 'note' }, h('b', {}, `Te wiersze pominę (${r.skipped.length}):`), r.skipped.slice(0, 20).map(s => h('div', {}, `wiersz ${s.row}, ${s.why}`))),
      h('div', { class: 'act' }, h('button', { class: 'btn lite', onclick: close }, 'Anuluj'), r.new > 0 && go)));
  } catch (x) { close(); toast(x.message, { bad: 1 }); }
}

function manual() {
  closeDrop();
  edit({ title: cap(S.q.trim() || ' ').trim(), author: '', genre: 'Powieść', pages: 0, date: st.date, noDay: st.noDay });
}

function edit(b, note) {
  const isNew = !b.id, want = isNew ? st.tab === 'want' : lib.want.some(x => x.id === b.id);
  let rating = b.rating || 0;
  const F = {};
  const field = (id, label, el, wide) => { F[id] = el; el.id = 'f-' + id; return h('div', { class: wide ? 'w' : '' }, h('label', { for: el.id }, label), el); };
  const stars = h('div', { class: 'rate', role: 'group', 'aria-label': 'Ocena' });
  const drawStars = () => stars.replaceChildren(...[1, 2, 3, 4, 5].map(i => h('button', { type: 'button', class: i <= rating ? 'on' : '', 'aria-label': `Ocena ${i} na 5`, 'aria-pressed': String(i === rating), onclick: () => { rating = rating === i ? 0 : i; drawStars(); stars.children[i - 1].focus(); } }, '★')));
  drawStars();
  const file = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp', hidden: true, onchange: async () => {
    put(file.files[0]);
  } });
  const cov = h('div', {}, bookCover(b));
  const put = async f => {
    if (!f || isNew) return;
    try { lib = await api('POST', `api/books/${b.id}/cover`, f, true); b = [...lib.books, ...lib.want].find(x => x.id === b.id) || b; cov.replaceChildren(bookCover(b)); err.textContent = ''; render(); toast('Okładka zapisana.'); } catch (x) { err.textContent = x.message; }
  };
  const err = h('p', { class: 'err', role: 'alert' });
  let noDay = !!b.noDay;
  const dateInput = h('input', { required: true }), dateMode = () => {
    const v = dateInput.value || b.date || '';
    dateInput.type = noDay ? 'month' : 'date';
    dateInput.max = noDay ? today().slice(0, 7) : today();
    dateInput.min = noDay ? '1900-01' : '1900-01-01';
    dateInput.value = noDay ? v.slice(0, 7) : v.length === 7 ? v + '-01' : v;
  };
  dateMode();
  const gs = genres.includes(b.genre) ? genres : [b.genre, ...genres];
  const save = async e => {
    e.preventDefault();
    const nb = { ...b, title: F.title.value.trim(), author: F.author.value.trim(), genre: F.genre.value, pages: Math.round(+F.pages.value) || 0, year: Math.round(+F.year.value) || 0, series: F.series.value.trim(), volume: F.volume.value.trim(), date: want ? '' : noDay ? F.date.value + '-01' : F.date.value, noDay: !want && noDay, rating, note: F.note.value.trim() };
    if (nb.date > today()) { err.textContent = 'Data nie może być z przyszłości.'; return; }
    try {
      if (isNew && want) { lib.want.push(await api('POST', 'api/want', nb)); clearSearch(); }
      else if (isNew) { lib.books.push(await api('POST', 'api/books', nb)); clearSearch(); st.y = +nb.date.slice(0, 4); st.m = +nb.date.slice(5, 7) - 1; }
      else lib = await api('PUT', 'api/books/' + b.id, nb);
      $('#dlg').close(); render(); toast(isNew ? `Dodano „${nb.title}”.` : 'Zapisano zmiany.');
    } catch (x) { err.textContent = x.message; }
  };
  const covers = h('div', { class: 'covbtn' },
    h('button', { type: 'button', class: 'btn lite', onclick: () => file.click() }, 'Wybierz z dysku'),
    h('button', { type: 'button', class: 'btn lite', onclick: async () => { try { await api('POST', `api/books/${b.id}/image-search`); how.hidden = false; } catch (x) { err.textContent = x.message; } } }, 'Znajdź w internecie'));
  const how = h('p', { class: 'note', hidden: true }, 'W przeglądarce kliknij okładkę prawym przyciskiem i wybierz „Kopiuj obraz”. Potem wróć tutaj i naciśnij klawisze ', h('b', {}, 'Ctrl + V'), '.');
  onPaste = e => {
    const f = [...e.clipboardData.files].find(x => x.type.startsWith('image/'));
    if (f && !isNew) { e.preventDefault(); how.hidden = true; put(f); }
  };
  openDialog(h('form', { class: 'dl', onsubmit: save }, h('h2', {}, isNew ? 'Nowa książka' : want ? 'Książka do przeczytania' : 'Książka na Twojej liście'), note && h('p', { class: 'note' }, note),
    h('div', { class: 'dl-b' },
      h('div', { style: { display: 'grid', gap: '12px' } }, cov, file, !isNew && covers, !isNew && how),
      h('div', { class: 'form' },
        field('title', 'Tytuł', h('input', { required: true, value: b.title, maxlength: 300 }), 1),
        field('author', 'Autor', h('input', { value: b.author, maxlength: 200 }), 1),
        field('genre', 'Gatunek', h('select', {}, [...gs].sort((x, y) => x === 'Inne' ? 1 : y === 'Inne' ? -1 : x.localeCompare(y, 'pl')).map(g => h('option', { value: g, selected: g === b.genre }, g)))),
        field('pages', 'Liczba stron', h('input', { type: 'number', min: 0, max: 20000, value: b.pages || '' })),
        field('year', 'Rok wydania', h('input', { type: 'number', min: 0, max: 2100, value: b.year || '' })),
        field('series', 'Seria (jeśli jest)', h('input', { value: b.series || '', maxlength: 200 })),
        field('volume', 'Tom', h('input', { value: b.volume || '', maxlength: 20 })),
        !want && field('date', 'Data przeczytania', dateInput),
        !want && h('label', { class: 'check w' }, h('input', { type: 'checkbox', checked: noDay, onchange: e => { noDay = e.target.checked; dateMode(); } }), ' Nie pamiętam dnia, tylko miesiąc'),
        !want && h('div', {}, h('span', { class: 'fl' }, 'Twoja ocena'), stars),
        field('note', 'Notatka (jeśli chcesz)', h('textarea', { rows: 2, maxlength: 5000, value: b.note || '' }), 1))), err,
    h('div', { class: 'act' }, !isNew && h('button', { type: 'button', class: 'btn red', onclick: () => { $('#dlg').close(); remove(b); } }, 'Usuń z listy'), h('button', { type: 'button', class: 'btn lite', onclick: () => $('#dlg').close() }, 'Zamknij'), h('button', { class: 'btn' }, isNew ? 'Dodaj książkę' : 'Zapisz'))));
  (note ? F.pages : isNew ? (b.title ? F.author : F.title) : F.title).focus();
}

async function demo() { $('#dlg').close(); try { await api('POST', 'api/demo'); toast('Otwieram pokaz w drugim oknie.'); } catch (x) { toast(x.message, { bad: 1 }); } }
$('#more').onclick = () => {
  const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
    const f = file.files[0]; if (!f) return;
    try { const r = await api('POST', 'api/restore', f, true); lib = await api('GET', 'api/library'); $('#dlg').close(); render(true); toast(r.added ? `Wczytano kopię. Dodano ${books(r.added)}.` : 'Wszystkie książki z tej kopii są już na liście.'); } catch (x) { $('#dlg').close(); toast(x.message, { bad: 1 }); }
  } });
  const excel = h('input', { type: 'file', accept: '.xlsx', hidden: true, onchange: () => {
    const f = excel.files[0]; if (!f) return;
    importExcel(f, +(f.name.match(/20\d\d/) || [new Date().getFullYear()])[0]);
  } });
  const opt = (t, s, on, href) => h(href ? 'a' : 'button', { class: 'btn lite', onclick: on, href, download: href ? '' : null }, t, h('small', {}, s));
  openDialog(h('div', { class: 'dl' }, h('h2', {}, 'Więcej'), h('div', { class: 'opts' },
    [...lib.books, ...lib.want].some(b => !b.cover) && opt('Uzupełnij brakujące okładki', `Bez okładki: ${books([...lib.books, ...lib.want].filter(b => !b.cover).length)}`, missingCovers),
    opt('Wczytaj listę z Excela', 'Twój arkusz z kolumnami autor, tytuł, miesiąc i innymi', () => excel.click()),
    opt('Zapisz listę do Excela', 'Gotowa tabela, otwiera się też w LibreOffice i Arkuszach Google', () => $('#dlg').close(), 'api/export.xlsx'),
    opt('Wydrukuj podsumowanie', 'Drukuje to, co widać na ekranie', () => { $('#dlg').close(); setTimeout(() => print(), 100); }),
    opt('Zrób kopię zapasową', 'Jeden plik z całą listą i okładkami, na przykład na pendrive', () => $('#dlg').close(), 'api/backup.json'),
    opt('Wczytaj kopię zapasową', 'Na nowym komputerze albo gdy coś zginęło', () => file.click()),
    !status.demo && opt('Pokaz na testowych książkach', 'Otwiera drugie okno z przykładową listą do wypróbowania', demo),
    !status.demo && opt('Sprawdź aktualizacje', `Masz wersję ${status.version}`, async () => { $('#dlg').close(); try { await api('POST', 'api/update/check'); await getStatus(); if (status.update) { updHidden = ''; drawUpdate(); scrollTo(0, 0); } else toast('Masz najnowszą wersję.'); } catch (x) { toast(x.message, { bad: 1 }); } }), file, excel),
    h('p', { class: 'sub' }, status.ready ? `W podpowiedziach: ${num(status.titles)} tytułów z katalogu Biblioteki Narodowej, stan na ${dateWords(status.synced)}. Do tego wyszukiwanie na żywo w Open Library i Apple Books.` : 'Wczytuję bazę tytułów…'),
    h('div', { class: 'act' }, h('button', { class: 'btn', onclick: () => $('#dlg').close() }, 'Zamknij'))));
};

$('#text-size').onclick = async () => {
  const v = ((lib.textSize || 0) + 1) % 3;
  try { lib = await api('PUT', 'api/settings', { goals: lib.goals, textSize: v }); render(); toast(['Litery: zwykłe', 'Litery: większe', 'Litery: największe'][v]); } catch (x) { toast(x.message, { bad: 1 }); }
};

// ---- aktualizacje ----
let updHidden = '', updating = false;
function drawUpdate() {
  if (status.demo) { $('#upd').hidden = false; $('#upd').replaceChildren(h('div', { class: 'upd' }, h('div', {}, h('b', {}, 'To jest pokaz na testowych książkach. '), 'Klikaj i zmieniaj wszystko śmiało. Twoja prawdziwa lista jest osobno i nic się z nią nie stanie.'))); return; }
  const u = status.update, box = $('#upd');
  box.hidden = !u || updHidden === u.version;
  if (box.hidden) return;
  const go = h('button', { class: 'btn', disabled: updating, onclick: async () => {
    updating = true; drawUpdate();
    try { await api('POST', 'api/update'); setTimeout(() => { if (updating) { updating = false; drawUpdate(); } }, 60000); } catch (x) { updating = false; drawUpdate(); toast(x.message, { bad: 1 }); }
  } }, updating ? 'Pobieram i instaluję…' : 'Zaktualizuj teraz');
  box.replaceChildren(h('div', { class: 'upd', role: 'status' }, h('div', {}, h('b', {}, updating ? 'Okno odświeży się samo za chwilę.' : `Jest nowa wersja programu: ${u.version}`), !updating && u.notes && h('p', {}, u.notes)),
    go, !updating && h('button', { class: 'btn lite', onclick: () => { updHidden = u.version; drawUpdate(); } }, 'Później')));
}
async function getStatus() {
  const s = await api('GET', 'api/status');
  if (status.version && s.version !== status.version) { sessionStorage.setItem('nowa', s.version); location.reload(); }
  status = s; drawUpdate();
}

let toastT;
function toast(msg, o = {}) {
  clearTimeout(toastT);
  const box = $('#toast'), hide = () => box.replaceChildren();
  box.replaceChildren(h('div', { class: 't-in' + (o.bad ? ' bad' : '') }, h('p', {}, msg), (o.acts || []).map(([l, f]) => h('button', { onclick: () => { hide(); f(); } }, l))));
  toastT = setTimeout(hide, o.acts ? 12000 : 5000);
}

// ---- rysowanie ----
function render(play) {
  document.documentElement.dataset.size = lib.textSize || 0;
  assignColors();
  $('#tip').hidden = true;
  $('#tab-all').setAttribute('aria-selected', String(st.tab === 'all'));
  $('#tab-want').setAttribute('aria-selected', String(st.tab === 'want'));
  $('#tab-month').setAttribute('aria-selected', String(st.tab === 'month'));
  const v = $('#view'), act = document.activeElement, focusQ = act && act.id === 'q';
  const w = h('div', { class: 'wrap' }, st.tab === 'all' ? viewAll() : st.tab === 'want' ? viewWant() : viewMonth());
  v.classList.toggle('play', !!play);
  v.replaceChildren(w);
  if (focusQ && $('#q')) { $('#q').focus(); }
  if (st.tab !== 'all' && S.open) drawDrop();
  if (play && !matchMedia('(prefers-reduced-motion:reduce)').matches) countUp(w);
}
function countUp(root) {
  const els = [...root.querySelectorAll('[data-n]')], t0 = performance.now();
  (function f(t) {
    const k = Math.min(1, Math.max(0, t - t0) / 700), e = 1 - (1 - k) ** 3;
    for (const x of els) x.textContent = num(x.dataset.n * e);
    if (k < 1 && els[0]?.isConnected) requestAnimationFrame(f);
  })(t0);
}
$('#tab-all').onclick = () => go('all');
$('#tab-month').onclick = () => { clearSearch(); go('month'); };
$('#tab-want').onclick = () => { clearSearch(); go('want'); };
let rz, lastW = innerWidth;
addEventListener('resize', () => { if (innerWidth === lastW) return; lastW = innerWidth; clearTimeout(rz); rz = setTimeout(() => { if (!$('#dlg').open) render(); }, 200); });

function listen() {
  const es = new EventSource('api/events');
  let lost;
  es.onopen = () => { clearTimeout(lost); lost = 0; $('#gone').hidden = true; getStatus().catch(() => {}); };
  es.onmessage = async e => {
    if (e.data === 'library') { lib = await api('GET', 'api/library'); render(); if ($('#dlg').open && $('#missing')) missingCovers(); }
    if (e.data === 'covers') { await getStatus(); if ($('#dlg').open && $('#missing')) missingCovers(); }
    if (e.data === 'status') { await getStatus(); if (S.open && S.q) type(S.q); }
  };
  es.onerror = () => { lost ||= setTimeout(() => { $('#gone').hidden = false; }, updating ? 45000 : 8000); };
}
(async () => {
  listen();
  [lib, genres, status] = await Promise.all([api('GET', 'api/library'), api('GET', 'api/genres'), api('GET', 'api/status')]);
  if (!lib.books.length) st.tab = 'month';
  render(true); drawUpdate();
  const n = sessionStorage.getItem('nowa'); if (n) { sessionStorage.removeItem('nowa'); toast(`Gotowe. Masz teraz wersję ${n}.`); }
})().catch(e => toast(e.message, { bad: 1 }));
