// The orb: a small sphere of moving light. Its colours, pace and size show what Jarvis is doing, and it swells with sound.

// Motion is how much it shows of each: rings that come in, a swirl, and a sound wave.
const calm = [0, 0, 0]
const looks = {
  idle: { pace: 0.25, motion: calm, colours: ['#0a2a4a', '#2aa7c9', '#c9fbff'] },
  listening: { pace: 0.7, motion: [1, 0, 0], colours: ['#0a2fc4', '#22c3ff', '#e6fdff'] },
  working: { pace: 1.1, motion: [0, 1, 0], colours: ['#3a0ca8', '#b04dff', '#ffc27a'] },
  speaking: { pace: 0.8, motion: [0, 0, 1], colours: ['#02503f', '#12b886', '#eafff4'] },
  asking: { pace: 0.5, motion: calm, colours: ['#7a3a00', '#ffab40', '#fff3d6'] },
  done: { pace: 0.6, motion: calm, colours: ['#0b3bd6', '#2ee6c5', '#f0fffb'] },
  problem: { pace: 0.4, motion: calm, colours: ['#5a0a24', '#ff5470', '#ffe1e1'] },
  paused: { pace: 0.08, motion: calm, colours: ['#1b1f27', '#4a5261', '#9aa4b5'] },
}
const calmFramesSkipped = 3
const reaction = 0.18
const fading = 0.9

const vertices = 'attribute vec2 at; varying vec2 p; void main() { p = at; gl_Position = vec4(at, 0., 1.); }'
const pixels = `
precision mediump float;
varying vec2 p;
uniform float phase, level;
uniform vec3 deep, bright, spark, motion;
float hash(vec2 v) { return fract(sin(dot(v, vec2(41.3, 289.1))) * 45758.5); }
float noise(vec2 v) {
  vec2 cell = floor(v), f = fract(v); f = f * f * (3. - 2. * f);
  return mix(mix(hash(cell), hash(cell + vec2(1, 0)), f.x), mix(hash(cell + vec2(0, 1)), hash(cell + vec2(1, 1)), f.x), f.y);
}
float cloud(vec2 v) { return .55 * noise(v) + .3 * noise(v * 2.1 + 7.) + .15 * noise(v * 4.3 - 3.); }
void main() {
  float angle = atan(p.y, p.x), far = length(p);
  float edge = .7 + .1 * level + (.02 + .1 * level) * (noise(vec2(cos(angle), sin(angle)) * 1.6 + phase) - .5);
  float inside = smoothstep(edge + .025, edge - .025, far);
  vec2 onBall = p / edge / (1. + sqrt(max(0., 1. - far * far / edge / edge)));
  vec2 across = p / edge;
  float turn = motion.y * (phase * 1.5 + 4. * (1. - min(1., far / edge)));
  onBall = mat2(cos(turn), sin(turn), -sin(turn), cos(turn)) * onBall;
  vec2 bent = onBall * 2.4 + vec2(cloud(onBall * 2. + phase * .7), cloud(onBall * 2. - phase * .6)) * 2.2;
  float flow = cloud(bent + vec2(phase * .4, -phase * .25));
  float veins = pow(1. - abs(flow * 2. - 1.), 6.);
  float rim = pow(clamp(far / edge, 0., 1.), 4.);
  vec3 light = mix(deep, bright, smoothstep(.25, .7, flow)) + spark * veins * (.45 + .5 * level) * (1. - .75 * max(motion.x, motion.z)) + bright * rim * .55;
  float rings = pow(.5 + .5 * sin(far * 24. + phase * 6.), 6.) * smoothstep(0., .2, far);
  light += spark * rings * motion.x * (.45 + .55 * level);
  float behind = fract((phase * 4. - angle) / 6.2832);
  light += spark * motion.y * pow(1. - behind, 5.) * smoothstep(0., .1, behind) * smoothstep(.62, .86, far / edge) * 1.3;
  float room = max(0., 1. - across.x * across.x), loud = .1 + .55 * level;
  float wave = loud * room * sin(across.x * 8. - phase * 8.), echo = loud * room * .6 * sin(across.x * 5. + phase * 6.);
  light = mix(light, light * .55, motion.z);
  light += motion.z * room * (spark * smoothstep(.13, .03, abs(across.y - wave)) + bright * .8 * smoothstep(.12, .02, abs(across.y - echo)));
  light += vec3(1) * pow(max(0., 1. - length(p - vec2(-.24, .3)) * 2.6), 3.) * .5;
  float glow = (1. - inside) * smoothstep(1., edge, far) * (.3 + .4 * level);
  float cover = clamp(inside + glow * .7, 0., 1.);
  gl_FragColor = vec4(light * inside + bright * glow * .7, cover);
}`

const rgb = (hex) => [1, 3, 5].map((start) => parseInt(hex.slice(start, start + 2), 16) / 255)
const nearer = (now, goal, by) => now + (goal - now) * by

function program(gl) {
  const made = gl.createProgram()
  for (const [kind, source] of [[gl.VERTEX_SHADER, vertices], [gl.FRAGMENT_SHADER, pixels]]) {
    const shader = gl.createShader(kind)
    gl.shaderSource(shader, source)
    gl.compileShader(shader)
    gl.attachShader(made, shader)
  }
  gl.linkProgram(made)
  if (!gl.getProgramParameter(made, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(made))
  gl.useProgram(made)
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer())
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW)
  gl.enableVertexAttribArray(0)
  gl.bindAttribLocation(made, 0, 'at')
  gl.vertexAttribPointer(gl.getAttribLocation(made, 'at'), 2, gl.FLOAT, false, 0, 0)
  return made
}

/** Draws on the canvas and returns { look(name), hear(level from 0 to 1) }. Without WebGL it removes the canvas, and the CSS orb behind it shows. */
export function orb(canvas) {
  const gl = canvas.getContext('webgl', { premultipliedAlpha: true, antialias: false, powerPreference: 'low-power' })
  if (!gl) {
    canvas.remove()
    return { look() {}, hear() {} }
  }
  const made = program(gl)
  const at = Object.fromEntries(['phase', 'level', 'deep', 'bright', 'spark', 'motion'].map((name) => [name, gl.getUniformLocation(made, name)]))
  const still = matchMedia('(prefers-reduced-motion: reduce)')
  let goal = looks.idle
  let colours = goal.colours.map(rgb)
  let motion = goal.motion
  let [pace, phase, level, heard, last, frame] = [goal.pace, 0, 0, 0, performance.now(), 0]

  function draw() {
    gl.viewport(0, 0, canvas.width, canvas.height)
    gl.uniform1f(at.phase, phase)
    gl.uniform1f(at.level, level)
    ;['deep', 'bright', 'spark'].forEach((name, i) => gl.uniform3fv(at[name], colours[i]))
    gl.uniform3fv(at.motion, motion)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
  }

  function move(now) {
    requestAnimationFrame(move)
    const isQuiet = goal === looks.idle || goal === looks.paused
    if (still.matches || (isQuiet && frame++ % (calmFramesSkipped + 1) !== 0)) return
    const passed = Math.min(0.1, (now - last) / 1000)
    last = now
    pace = nearer(pace, goal.pace, 0.06)
    level = nearer(level, heard, reaction)
    heard *= fading
    phase += passed * (pace + level)
    colours = colours.map((colour, i) => rgb(goal.colours[i]).map((part, j) => nearer(colour[j], part, 0.08)))
    motion = motion.map((part, i) => nearer(part, goal.motion[i], 0.1))
    draw()
  }

  draw()
  requestAnimationFrame(move)
  return {
    look(name) {
      goal = looks[name]
      if (!still.matches) return
      colours = goal.colours.map(rgb)
      motion = goal.motion
      draw()
    },
    hear(loudness) { heard = Math.max(heard, Math.min(1, loudness)) },
  }
}
