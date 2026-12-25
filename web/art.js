// All art is local. Only the tree's LED colors come over the wire.
function seeded(n) {
  return () => (n = (Math.imul(n, 1664525) + 1013904223) >>> 0) / 4294967296
}
function glow(c, x, y, r, color, power = 1) {
  const g = c.createRadialGradient(x, y, 0, x, y, r)
  g.addColorStop(0, color)
  g.addColorStop(1, color + '00')
  c.globalAlpha = power
  c.fillStyle = g
  c.fillRect(x - r, y - r, 2 * r, 2 * r)
  c.globalAlpha = 1
}
function star(c, x, y, r) {
  c.fillStyle = '#ffdf98'
  c.beginPath()
  for (let i = 0; i < 10; i++) {
    const a = (Math.PI * i) / 5 - Math.PI / 2,
      k = i % 2 ? 0.43 : 1
    c.lineTo(x + r * k * Math.cos(a), y + r * k * Math.sin(a))
  }
  c.fill()
}
function pine(c, x, y, h, color, rng) {
  c.fillStyle = color
  c.fillRect(x - h * 0.018, y - h, h * 0.036, h)
  for (let j = 0; j < 10; j++) {
    const p = j / 10,
      r = h * (0.05 + p * 0.19),
      b = y - h + p * h * 0.85
    c.beginPath()
    c.moveTo(x, b - 0.09 * h)
    for (let k = -10; k <= 10; k++)
      c.lineTo(
        x + (r * k) / 10,
        b + h * (0.04 + 0.115 * Math.abs(k / 10) + rng() * 0.05),
      )
    c.fill()
  }
}
const sky = document.getElementById('sky').getContext('2d'),
  leds = document.getElementById('lights').getContext('2d')
function landscape(c) {
  const rand = seeded(241),
    bg = c.createLinearGradient(0, 0, 0, 440)
  ;['#0c1c30', '#194052', '#437477', '#95b1b2'].forEach((v, i) =>
    bg.addColorStop(i / 3, v),
  )
  c.fillStyle = bg
  c.fillRect(0, 0, 900, 440)
  glow(c, 650, 240, 400, '#4dd9bd', 0.26)
  for (let i = 0; i < 190; i++) {
    const x = rand() * 900,
      y = rand() * 310,
      r = rand() * 1.8 + 0.45
    if (i % 11 === 0) glow(c, x, y, r * 6, '#fff6d2', 0.5)
    c.fillStyle = '#eefaffb5'
    c.beginPath()
    c.arc(x, y, r, 0, 7)
    c.fill()
  }
  for (let layer = 0; layer < 3; layer++) {
    const color = ['#315567', '#203e50', '#132f3a'][layer]
    for (let x = 0; x < 960; x += 6) {
      const y = 277 + layer * 43 + 40 * Math.sin(x * 0.012 + layer * 2)
      c.fillStyle = color
      c.fillRect(x, y, 7, 440)
      if (rand() < 0.55)
        pine(c, x, y + 10, 30 + rand() * (38 + 30 * layer), color, rand)
    }
  }
  c.fillStyle = '#91b7c2'
  c.beginPath()
  c.moveTo(0, 395)
  c.bezierCurveTo(460, 310, 640, 420, 900, 352)
  c.lineTo(900, 440)
  c.lineTo(0, 440)
  c.fill()
  for (const [x, y, h] of [
    [468, 384, 174],
    [514, 393, 140],
    [852, 391, 220],
    [903, 392, 325],
    [806, 388, 164],
  ])
    pine(c, x, y, h, '#0d282b', rand)
  c.fillStyle = '#517584'
  c.beginPath()
  c.ellipse(708, 446, 360, 59, 0, 0, 7)
  c.fill()
  glow(c, 672, 408, 160, '#def8ff', 0.55)
  pine(c, 671, 393, 321, '#071e20', rand)
  for (let i = 0; i < 2100; i++) {
    const y = rand(),
      x = 671 + (rand() - 0.5) * y * 255,
      b = 74 + y * 309
    c.strokeStyle = ['#164344', '#195356', '#112e31', '#071f25', '#22605b'][
      i % 5
    ]
    c.lineWidth = 1 + rand() * 4
    c.beginPath()
    c.moveTo(x, b)
    c.lineTo(x + (x - 671) * 0.18, b + rand() * 16)
    c.stroke()
  }
  const shade = c.createLinearGradient(0, 0, 900, 0)
  shade.addColorStop(0, '#0a1e2cf8')
  shade.addColorStop(0.32, '#0a202edb')
  shade.addColorStop(0.68, '#091b2700')
  c.fillStyle = shade
  c.fillRect(0, 0, 900, 440)
  for (let i = 0; i < 60; i++) {
    let x = rand() * 900,
      y = rand() * 440
    if (x > 510 || y < 55 || y > 380)
      glow(c, x, y, 2 + rand() * 4, '#ecfeff', 0.75)
  }
}
landscape(sky)
function drawLights(rgb, on) {
  const c = leds
  c.clearRect(0, 0, 900, 440)
  c.globalCompositeOperation = 'lighter'
  for (let i = 0; i < 180; i++) {
    const f = 1 - i / 180,
      a = f * 54,
      k = Math.sin(a),
      x = 671 + k * (12 + 118 * f),
      y = 88 + 297 * f + Math.cos(a) * 8
    const channels = [...rgb.slice(3 * i, 3 * i + 3)],
      v = Math.max(...channels) / 255
    if (v < 0.02) continue
    const col =
      '#' +
      channels
        .map((n) =>
          Math.floor(n / v)
            .toString(16)
            .padStart(2, '0'),
        )
        .join('')
    const p = Math.sqrt(v) * (0.65 + 0.35 * Math.cos(a))
    glow(c, x, y, 32, col, 0.27 * p)
    glow(c, x, y, 11, col, p)
    glow(c, x, y, 5, '#fff9de', p)
  }
  if (on) {
    glow(c, 671, 66, 62, '#ffd790', 0.55)
    star(c, 671, 66, 22)
  }
}
function tileArt(canvas, id) {
  const c = canvas.getContext('2d'),
    rand = seeded(342),
    w = 440,
    h = 210,
    pi = Math.PI
  const colors = {
    aurora: ['#1af7a7', '#38bafe', '#aa6aff'],
    snow: ['#9ee6ff', '#4fa6e5'],
    peppermint: ['#ec4250', '#ffeac2', '#51ab79'],
    hearth: ['#fe611c', '#ffb532'],
    starburst: ['#ff937b', '#ffe7b2', '#e46bc7'],
    fireflies: ['#7bbc45', '#ffd25e'],
    solstice: ['#51d2ff', '#ffb73e'],
    glass: ['#ff5976', '#ffad34', '#28e4ae', '#6285ff', '#c55afc'],
  }[id]
  c.fillStyle = '#0c1824'
  c.fillRect(0, 0, w, h)
  glow(c, 222, 34, 290, colors[0], 0.25)
  c.globalCompositeOperation = 'lighter'
  function dot(x, y, col, r) {
    glow(c, x, y, r, col, 0.75)
    glow(c, x, y, r * 0.28, '#ffffed')
  }
  if (id === 'aurora' || id === 'glass') {
    colors.forEach((col, i) => {
      for (let x = -5; x < w + 5; x += 2) {
        let y =
          id === 'aurora'
            ? 65 + 32 * Math.sin(x / 63 + i * 1.8) + 14 * Math.cos(x / 37)
            : ((x * 0.48 + i * 54) % 270) - 60
        glow(c, x, y, 23, col, 0.055)
        glow(c, x, y, 62, col, 0.011)
      }
    })
  } else if (id === 'peppermint') {
    for (let i = -2; i < 6; i++) {
      let x = i * 120
      c.lineWidth = 58
      c.strokeStyle = '#bc2233'
      c.beginPath()
      c.moveTo(x, 220)
      c.lineTo(x + 143, -10)
      c.stroke()
      c.lineWidth = 35
      c.strokeStyle = '#edcba2'
      c.beginPath()
      c.moveTo(x + 50, 220)
      c.lineTo(x + 193, -10)
      c.stroke()
      c.lineWidth = 13
      c.strokeStyle = '#399469'
      c.beginPath()
      c.moveTo(x + 77, 220)
      c.lineTo(x + 220, -10)
      c.stroke()
    }
  } else if (id === 'starburst') {
    for (let j = 0; j < 3; j++)
      for (let i = 0; i < 22; i++) {
        let a = i * 2.4,
          r = rand() * 68 + 16
        for (let k = 0; k < 12; k++)
          glow(
            c,
            80 + j * 140 + (Math.cos(a) * r * k) / 12,
            45 + 36 * (j % 2) + (Math.sin(a) * r * k) / 12,
            6,
            colors[j],
            0.45,
          )
        dot(
          80 + j * 140 + Math.cos(a) * r,
          45 + 36 * (j % 2) + Math.sin(a) * r,
          colors[j],
          8,
        )
      }
  } else if (id === 'solstice') {
    for (let i = 0; i < 2; i++)
      for (let j = 0; j < 90; j++) {
        const x = 3.6 * j,
          y = 67 + (i ? 1 : -1) * 45 * Math.sin(x / 70 + 1.4)
        glow(c, i ? w - x : x, y, 7 + j * 0.3, colors[i], 0.085)
        if (j === 89) dot(i ? w - x : x, y, colors[i], 45)
      }
  } else {
    for (let i = 0; i < 80; i++) {
      const x = rand() * w,
        y = rand() * h,
        r = rand()
      if (id === 'hearth') glow(c, x, 160 - y * 0.53, 55, colors[i % 2], 0.22)
      if (id === 'snow') {
        c.strokeStyle = '#d1e8ff44'
        c.lineWidth = 2
        c.beginPath()
        c.moveTo(x, y)
        c.lineTo(x + 13 * r, y - 28 * r)
        c.stroke()
      }
      dot(x, y, colors[i % 2], (id === 'fireflies' ? 25 : 13) * r + 3)
    }
  }
  c.globalCompositeOperation = 'source-over'
  const g = c.createLinearGradient(0, 0, 0, h)
  g.addColorStop(0, '#07111b0d')
  g.addColorStop(0.43, '#06101630')
  g.addColorStop(0.93, '#071319f5')
  c.fillStyle = g
  c.fillRect(0, 0, w, h)
}
