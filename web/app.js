'use strict'
const $ = (id) => document.getElementById(id)
const $$ = (selector) => document.querySelectorAll(selector)
const api = '/api/v1/'
let state,
  connected = false,
  source,
  toastTimer
function toast(text) {
  $('toast').textContent = text
  $('toast').hidden = false
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => ($('toast').hidden = true), 3200)
}
function connection(ok) {
  connected = ok
  $('sub').disabled = $('subReset').disabled = !ok || !Number.isInteger(state?.sub_db)
  $('status').textContent = ok ? 'Live' : 'Reconnecting'
  $('status').classList.toggle('online', ok)
}
async function send(op, data = {}) {
  if (!connected) {
    toast('Waiting for the tree to reconnect')
    return false
  }
  try {
    const res = await fetch(api + op, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data),
      signal: AbortSignal.timeout(3000),
    })
    if (!res.ok)
      throw Error(
        {
          400: 'Check your settings',
          409: 'A performance is playing or a scheduled chime is too close',
          429: 'Too many taps',
          503: 'Tree unavailable',
        }[res.status] || 'Command failed',
      )
    return true
  } catch (e) {
    toast(e.message)
    return false
  }
}
function build(effects) {
  for (const { id, name } of effects) {
    const b = document.createElement('button')
    b.className = 'tile'
    b.dataset.effect = id
    const art = document.createElement('canvas')
    art.width = 440
    art.height = 210
    tileArt(art, id)
    const text = document.createElement('span')
    text.textContent = name
    b.append(art, text)
    b.onclick = () =>
      send('effect', { effect: id, seconds: +$('duration').value })
    $('gallery').append(b)
  }
}
function clockText(h, m) {
  return `${+h % 12 || 12}:${m} ${+h >= 12 ? 'PM' : 'AM'}`
}
const concerts = {
  virtuoso: ['Flight of the Bumblebee', 'A · Virtuoso'],
  chaos: ['Flight of the Bumblebee', 'B · Absolute Chaos'],
  mars: ['Mars, the Bringer of War', 'Holst · The Planets'],
  mountain: ['In the Hall of the Mountain King', 'Grieg · Peer Gynt'],
  bach: ['Little Fugue in G minor', 'Bach · Exposition'],
  prelude: ['Prelude in C♯ minor', 'Rachmaninoff · Lento'],
  kyiv: ['The Great Gate of Kyiv', 'Mussorgsky · Opening'],
}
function concertDetail(id, seconds) {
  return `${concerts[id][1]} · ${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}
for (const [id, [title]] of Object.entries(concerts)) {
  const row = document.createElement('div')
  row.className = 'row'
  row.id = id + 'Row'
  row.hidden = true
  row.innerHTML = `<div><b>${title}</b><p></p></div><button class="play" data-kind="${id}" aria-label="Play ${title}, ${concerts[id][1]}">▶ &nbsp; Play</button>`
  $('concerts').append(row)
}
const kind = (p) => concerts[p.kind]?.[0] ??
  ({
    carol: 'Carol of the Bells',
    cathedral: 'Cathedral Edition',
    shchedryk: 'Shchedryk',
    satb: 'Shchedryk',
    temple: 'Temple bell',
    hourly: 'Westminster',
    newyear: 'New Year’s Eve',
  })[p.kind]
function update(s) {
  if (!state) {
    build(s.effects)
    $('count').value = +s.local_time.slice(11, 13) % 12 || 12
  }
  if (s.error && s.error !== state?.error) toast('Audio failed: ' + s.error)
  state = s
  $('satbRow').hidden = !s.satb
  $('concerts').hidden = !Object.keys(concerts).some(id => s.concerts?.[id])
  for (const id of Object.keys(concerts)) {
    const row = $(id + 'Row')
    row.hidden = !s.concerts?.[id]
    if (!row.hidden) row.querySelector('p').textContent = concertDetail(id, s.concerts[id])
  }
  $$('#keys .gong').forEach((b) => (b.hidden = !s.gongs))
  $('subHelp').textContent = (s.gongs ? 'Toll & gongs' : 'Hour toll only') + ' · shared across remotes'
  if (!subPending && !subTimer && Number.isInteger(s.sub_db)) showSub(s.sub_db)
  connection(true)
  const iso = s.local_time,
    hr = iso.slice(11, 13),
    min = iso.slice(14, 16),
    offset = iso.slice(19)
  const time = clockText(hr, min)
  $('time').textContent = time
  $('clockTime').textContent = iso.slice(11, 19)
  $('date').textContent = new Date(
    iso.slice(0, 10) + 'T12:00:00',
  ).toLocaleDateString('en-US', {
    weekday: 'short',
    month: 'long',
    day: 'numeric',
  })
  $('zone').textContent = 'Pi local time · UTC' + (offset === 'Z' ? '' : offset)
  const busy = s.playing || s.pending
  $('mode').textContent = s.playing
    ? 'Now playing'
    : s.lights
      ? s.hold
        ? 'Scene held'
        : 'Now showing'
      : 'Quiet hours'
  $('current').textContent = s.playing
    ? kind(s.playing)
    : s.lights
      ? s.effects.find((e) => e.id === s.effect)?.name
      : 'Lights off'
  $('detail').textContent = s.playing
    ? s.concerts?.[s.playing.kind]
      ? concertDetail(s.playing.kind, s.concerts[s.playing.kind])
      : ({
        carol: 'Bell choir · 1:15',
        cathedral: 'Four choirs · 1:44',
        shchedryk: '1922 Edition · 1:17',
        satb: 'SATB Edition · 1:15',
        temple: 'Violet wave',
      }[s.playing.kind]
      ?? s.playing.count + ' hour strike' + (s.playing.count === 1 ? '' : 's'))
    : !s.lights
      ? 'Back at 6:00 AM'
      : !s.hold
        ? 'Shuffle · 8 scenes'
        : s.until_ms
          ? Math.ceil((s.until_ms - s.now_ms) / 60000) + ' min remaining'
          : 'Until changed'
  const midnight = s.new_year_ms - s.now_ms
  if (s.playing?.kind === 'newyear' || (!busy && midnight > 63000 && midnight <= 300000)) {
    const seconds = Math.ceil(midnight / 1000)
    $('mode').textContent = midnight > 0 ? 'New Year’s Eve' : 'Happy New Year!'
    $('current').textContent = midnight > 0
      ? `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')} to midnight`
      : 'Midnight fireworks'
    $('detail').textContent = midnight > 0
      ? seconds > 60 ? 'The countdown begins' : 'The final minute'
      : `Toll ${Math.min(12, 1 + Math.floor(-midnight / 4500))} of 12`
  }
  $('shuffle').setAttribute('aria-pressed', !s.hold)
  $$('.tile').forEach((b) =>
    b.setAttribute('aria-pressed', b.dataset.effect === (s.hold || s.effect)),
  )
  // Show the Pi's wall time even when the client is in another time zone.
  const next = new Date(
    s.next.strike_ms + (Date.parse(iso.slice(0, 19) + 'Z') - Date.parse(iso)),
  )
  $('nextTime').textContent = busy
    ? ''
    : clockText(
        next.getUTCHours(),
        String(next.getUTCMinutes()).padStart(2, '0'),
      )
  $('nextName').textContent = s.pending
    ? `${kind(s.pending)} in ${Math.max(0, Math.ceil((s.pending.start_ms - s.now_ms) / 1000))}s`
    : s.playing
      ? `${s.playing.source === 'manual' ? 'Manual' : 'Scheduled'} performance`
      : 'Next · ' + kind(s.next)
  $('stop').hidden = !busy
  $$('[data-kind]').forEach((b) => (b.disabled = !!busy))
  $$('#keys button').forEach((b) => (b.disabled = !!s.playing))
}
function connect() {
  source?.close()
  source = new EventSource(api + 'events?pixels=1')
  source.addEventListener('state', (e) => update(JSON.parse(e.data)))
  source.addEventListener('pixels', (e) =>
    drawLights(
      Uint8Array.from(atob(JSON.parse(e.data)), (ch) => ch.charCodeAt(0)),
      state?.lights,
    ),
  )
  source.addEventListener('strike', (e) => {
    const b = [...$$('#keys button')].find(
      (b) => b.dataset.note === JSON.parse(e.data).note,
    )
    if (b) flash(b)
  })
  source.onerror = () => connection(false)
}
function flash(b) {
  b.classList.add('down')
  clearTimeout(b.timer)
  b.timer = setTimeout(() => b.classList.remove('down'), 180)
}
$$('[data-tab]').forEach(
  (b) =>
    (b.onclick = () =>
      $$('[data-tab]').forEach((x) => {
        x.setAttribute('aria-pressed', x === b)
        $(x.dataset.tab).hidden = x !== b
      })),
)
$('shuffle').onclick = () => send('effect', { effect: 'shuffle' })
$('stop').onclick = () => send('stop')
$('velocity').oninput = () => ($('value').textContent = $('velocity').value)
let subPending = false, subTimer
function showSub(db) {
  $('sub').value = db
  $('sub').setAttribute('aria-valuetext', `${db} decibels`)
  $('subValue').textContent = `−${Math.abs(db)} dB`
}
// Coalesce slider motion. Keep only one command in flight so slow Wi-Fi
// cannot deliver an earlier, louder setting after the final one.
async function sendSub() {
  subTimer = null
  if (subPending) return
  subPending = true
  const db = +$('sub').value
  const ok = await send('sub', { sub_db: db })
  subPending = false
  if (+$('sub').value !== db) queueSub(0)
  else if (!ok) showSub(state.sub_db)
}
function queueSub(delay) {
  clearTimeout(subTimer)
  subTimer = setTimeout(sendSub, delay)
}
$('sub').oninput = () => {
  showSub(+$('sub').value)
  queueSub(120)
}
$('sub').onchange = () => queueSub(0)
$('subReset').onclick = () => {
  showSub(+$('sub').defaultValue)
  queueSub(0)
}
for (let i = 1; i <= 12; i++)
  $('count').add(new Option(`${i} strike${i === 1 ? '' : 's'}`, i))
$$('[data-kind]').forEach(
  (b) =>
    (b.onclick = () =>
      send('play', {
        kind: b.dataset.kind,
        count: b.dataset.kind === 'hourly' ? +$('count').value : 1,
        delay_ms: $('lead').checked ? 60000 : 0,
      })),
)
$('signal').onclick = async () => {
  if (!state || !$('signalTime').value) {
    toast('Choose a time first')
    return
  }
  const local_time =
    state.local_time.slice(0, 11) +
    $('signalTime').value.slice(0, 5) +
    ':00' +
    state.local_time.slice(19)
  if (await send('signal', { local_time })) toast('Time signal broadcast')
}
;['B3', 'E4', 'F#4', 'G#4', 'TOLL', 'AIRHORN', 'GONG', 'TAMTAM', 'RISING'].forEach((note, i) => {
  const b = document.createElement('button')
  b.dataset.note = note
  b.style.setProperty(
    '--tint',
    ['#946039', '#456e65', '#365580', '#684782', '#895b23', '#aa3454', '#a35b20', '#396192', '#7d469a'][i],
  )
  if (note === 'TOLL') {
    b.innerHTML = '<svg aria-hidden="true"><use href="#bell"/></svg> Hour toll'
  } else if (note === 'AIRHORN') {
    b.innerHTML =
      '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 8h5l9-5v16l-9-5H2zM5 14l2 7h4l-2-6M20 11h3m-4-5 2-2m-2 12 2 2"/></svg> DJ airhorn'
  } else if (i >= 6) {
    b.className = 'gong'
    b.hidden = true
    b.textContent = ['Temple', 'Tam-tam', 'Rising'][i - 6]
    b.setAttribute('aria-label', b.textContent + ' gong')
  } else b.textContent = note.replace('#', '♯')
  const strike = () => {
    flash(b)
    send('strike', { note, velocity: +$('velocity').value })
  }
  b.onpointerdown = (e) => {
    if (e.button === 0 && !b.disabled) {
      e.preventDefault()
      strike()
    }
  }
  b.onclick = (e) => {
    if (e.detail === 0) strike()
  }
  b.oncontextmenu = (e) => e.preventDefault()
  $('keys').append(b)
})
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    source.close()
    connection(false)
  } else connect()
})
connect()
