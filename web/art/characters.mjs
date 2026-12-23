// Local placeholders adapted from the approved sketches in docs/wireframes.
export const looks = ["sprout", "fold", "orbit"];
export const actions = ["idle", "walk", "talk", "greet"];
export const count = 8;
export const size = 160;

function face(blink, speech) {
  return `<g fill="#233c37">
    <ellipse cx="67" cy="82" rx="3" ry="${blink ? 1 : 5}"/>
    <ellipse cx="94" cy="82" rx="3" ry="${blink ? 1 : 5}"/>
    ${speech > 0.1 ? `<ellipse cx="80" cy="92" rx="5" ry="${1 + 4 * speech}"/>`
      : '<path d="M75 89q5 5 10 0" stroke="#233c37" fill="none" stroke-width="2.5"/>'}
  </g>`;
}

function sprout({ stride, wave, breathe, expression }) {
  const left = Math.max(0, stride) * 9;
  const right = Math.max(0, -stride) * 9;
  return `<defs><radialGradient id="peach" cx=".32" cy=".2" r=".8">
    <stop stop-color="#ffdda0"/><stop offset="1" stop-color="#e98c57"/>
    </radialGradient></defs>
    <g stroke="#473e2e" stroke-width="2.5" fill="url(#peach)">
      <path transform="rotate(${breathe * 7 + stride * 10} 80 51)"
        d="M80 51Q48 32 59 10q23 4 21 41Q94 11 111 21Q107 42 80 51Z" fill="#91b889"/>
      <path transform="rotate(${stride * 20} 48 94)" d="M48 106q-28 15-21-1l19-22"/>
      <path transform="rotate(${24 + stride * 20 - wave * 55} 112 98)" d="M112 94q24-32 25-14t-25 34"/>
      <path d="M35 93q6-50 45-50t45 50q6 33-22 34Q97 ${154-right} 81 ${130-right}Q69 ${154-left} 58 128Q30 127 35 93Z"/>
    </g>${expression}`;
}

function fold({ stride, wave, expression }) {
  return `<g stroke="#233c37" stroke-width="2.5" fill="none">
    <path d="M58 107L${50 + stride * 9} ${139 - Math.max(0,stride) * 10}
      M102 107L${112 + stride * 9} ${139 + Math.min(0,stride) * 10}"/>
    <path fill="#a9b9db" d="M26 115L${35+wave*8} ${22+wave*18}l${32-wave*8} ${22-wave*18}q13-5 26 0l32-22 9 93q-54 27-108 0Z"/>
    <path fill="#f6e5c4" d="M37 99q-2-60 43-36q45-24 43 36Q80 114 37 99Z"/>
    </g>${expression}`;
}

function orbit({ stride, wave, breathe, expression }) {
  return `<g stroke="#244339" stroke-width="2.5" fill="#98c9b6">
    <circle cx="77" cy="82" r="49"/>
    <path transform="rotate(${stride * 8 + wave * 12} 80 82)"
      d="M42 113Q-5 144 75 120T153 68L123 80" fill="#f7cd86"/>
    <circle cx="${116 - wave * 53 + stride * 7}" cy="${25 + breathe * 4}" r="9"/>
    </g>${expression}`;
}

export function frame(look, action, index) {
  const phase = index * 2 * Math.PI / count;
  const breathe = Math.sin(phase);
  const stride = action === "walk" ? breathe : 0;
  const wave = action === "greet" ? Math.sin(phase) ** 2 : 0;
  const speech = action === "talk" ? Math.sin(phase) ** 2 : 0;
  const expression = face(action === "idle" && index === 6, speech);
  const body = { sprout, fold, orbit }[look]({ stride, wave, breathe, expression });
  const scale = 1 + 0.023 * breathe - 0.04 * Math.abs(stride) - 0.035 * wave;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 160" width="160" height="160">
    <g transform="translate(${stride * 3} 140) scale(1 ${scale}) translate(0 -140)">${body}</g>
  </svg>`;
}
