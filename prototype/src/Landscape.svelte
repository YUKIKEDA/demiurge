<script lang="ts">
  // Seeded ridge lines keep the home illustration stable across renders.
  let seed = 3147;
  function rnd() {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  }
  function ridge(y: number[]) {
    let d = "M0 300";
    for (let i = 0; i < 500; i++) {
      let t = (i / 500) * (y.length - 1),
        k = Math.floor(t);
      d +=
        "L" +
        i * 2 +
        " " +
        (
          y[k] +
          (t - k) * (y[k + 1] - y[k]) +
          Math.sin(i * 0.19) * 1.3 +
          Math.sin(i * 0.45) +
          rnd() * 3
        ).toFixed(1);
    }
    return d + "L1000 300Z";
  }
  const hills = [
    [
      "#a9d9d9",
      [
        155, 144, 128, 134, 110, 105, 84, 96, 63, 89, 45, 52, 77, 55, 68, 37,
        51, 33,
      ],
    ],
    [
      "#78bfbe",
      [
        188, 165, 150, 151, 131, 108, 121, 87, 105, 93, 70, 84, 55, 69, 89, 67,
        61, 50,
      ],
    ],
    [
      "#469f9e",
      [
        205, 214, 201, 154, 144, 138, 114, 128, 117, 109, 95, 116, 82, 100, 73,
        54, 80, 58,
      ],
    ],
    [
      "#267e80",
      [
        236, 222, 209, 163, 148, 159, 136, 128, 156, 139, 108, 129, 121, 101,
        110, 85, 60, 82,
      ],
    ],
    [
      "#155966",
      [
        260, 259, 255, 219, 189, 178, 146, 173, 151, 160, 137, 147, 158, 136,
        117, 106, 81, 72,
      ],
    ],
  ].map(([color, points]) => ({
    color: color as string,
    path: ridge(points as number[]),
  }));
  const trees = Array.from({ length: 78 }, (_, i) => ({
    x: 820 + i * 2.45,
    y: 142 - i * 0.88,
    h: 9 + rnd() * (9 + i * 0.52),
  }));
</script>

<svg
  class="land"
  viewBox="0 0 1000 250"
  preserveAspectRatio="none"
  aria-hidden="true"
>
  <defs>
    <linearGradient id="sky" x2=".1" y2="1">
      <stop stop-color="#c6e9e9" /><stop
        offset=".45"
        stop-color="#ffefd1"
      /><stop offset="1" stop-color="#f1fcf9" />
    </linearGradient>
    <linearGradient id="mist">
      <stop stop-color="#e4f4f1" /><stop
        offset=".38"
        stop-color="#e4f4f1"
        stop-opacity=".93"
      /><stop offset=".73" stop-color="#ebf8f5" stop-opacity="0" />
    </linearGradient>
    <filter id="noise">
      <feTurbulence
        type="fractalNoise"
        baseFrequency=".72"
        numOctaves="3"
        stitchTiles="stitch"
      />
    </filter>
  </defs>
  <rect width="1000" height="250" fill="url(#sky)" />
  <circle cx="782" cy="60" r="32" fill="#fff8d6" />
  {#each hills as hill}<path d={hill.path} fill={hill.color} />{/each}
  {#each trees as t}
    <path
      d="M0 0l-2 5h1l-2 4h1l-2 4h8l-2-4h1l-2-4h1z"
      transform={"translate(" +
        t.x +
        " " +
        (t.y - t.h) +
        ") scale(" +
        t.h / 21 +
        " " +
        t.h / 12 +
        ")"}
      fill="#155966"
    />
  {/each}
  <rect width="1000" height="250" fill="url(#mist)" />
  <rect
    width="1000"
    height="250"
    filter="url(#noise)"
    opacity=".13"
    style="mix-blend-mode:multiply"
  />
  <g stroke="#31686b" stroke-linecap="round" stroke-width="1.5" fill="none">
    <path
      d="M627 42q6 0 9 4q2-6 9-8 M664 29q4 0 7 3q2-4 6-5 M669 57q5-1 7 2q2-5 7-6"
    />
  </g>
</svg>

<style>
  .land {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
  @media (max-width: 650px) {
    .land {
      width: 160%;
      left: -60%;
      opacity: 0.55;
    }
  }
</style>
