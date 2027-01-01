"use client";

import { useEffect, useRef } from "react";

const CELL = 4;
const bayer = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => (v + 0.5) / 16);
// night sky to lit ridge; neighbouring steps are mixed by ordered dithering
const ramp = ["#04060f", "#081233", "#073486", "#075bdd", "#098aff", "#32d2ff", "#adf2ff"].map((h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)));
const noise = (x: number, y: number) => { const v = Math.sin(x * 127.1 + y * 311.7) * 43758.5453; return v - Math.floor(v); };

/**
 * A pixel landscape whose ridges are the load of real servers (0 to 1, oldest
 * first). `beat` changes with every new sample and sends a light along the ridge.
 */
export function PixelHorizon({ ridges, beat = 0, className = "" }: { ridges?: number[][]; beat?: number; className?: string }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const data = useRef(ridges);
  const sparks = useRef<{ x: number; layer: number }[]>([]);
  data.current = ridges;

  useEffect(() => { if (beat && sparks.current.length < 6) sparks.current.push({ x: 0, layer: beat % 3 }); }, [beat]);

  useEffect(() => {
    const canvas = ref.current!;
    const ctx = canvas.getContext("2d")!;
    const still = matchMedia("(prefers-reduced-motion: reduce)");
    let w = 0, h = 0, visible = true, time = 0, last = 0, frame = 0, image: ImageData;
    let eased: number[][] = [];

    const target = (layer: number, x: number) => {
      const set = data.current?.filter((r) => r.length > 1);
      if (!set?.length) { // no data yet: a calm heartbeat-like skyline
        const p = (x * 3 + layer * 0.37) % 1;
        return 0.24 + Math.sin(x * 9 + layer * 2) * 0.07 + Math.exp(-(((p - 0.5) * 22) ** 2)) * 0.5;
      }
      const r = set[layer % set.length]!;
      const shifted = layer < set.length ? x : (x + layer * 0.31) % 1;
      const i = shifted * (r.length - 1), a = Math.floor(i);
      return r[a]! + ((r[a + 1] ?? r[a]!) - r[a]!) * (i - a);
    };

    const draw = () => {
      const px = image.data;
      const tops = [0, 1, 2].map((l) => {
        const line = (eased[l] ??= new Array<number>(w).fill(0));
        for (let x = 0; x < w; x++) {
          const from = line[x]!;
          line[x] = from + (target(l, x / w) - from) * (still.matches ? 1 : 0.16);
        }
        return line.map((v, x) => h * (0.59 + l * 0.113 - v * 0.22 + Math.sin(x / 26 + time * 0.35 + l * 2) * 0.046));
      });
      for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
        let v = Math.max(0, 1 - Math.abs(y - tops[0]![x]!) / (h * 0.42)) ** 2 * 1.3; // glow above the ridge
        for (let l = 0; l < 3; l++) {
          const d = y - tops[l]![x]!;
          if (d >= 0) v = d < 1 ? 5.6 - (2 - l) * 0.9 : Math.max(0.3, (3.5 - (2 - l) * 0.7) * (1 - d / (h * 0.62)) + Math.sin(x / 9 + l * 4 + d / 5) * 0.25);
        }
        v *= Math.min(1, (h - y) / (h * 0.3)); // sink into the page
        const step = Math.min(ramp.length - 1, Math.floor(v) + (v % 1 > bayer[(y & 3) * 4 + (x & 3)]! ? 1 : 0));
        let c = ramp[step]!;
        if (step === 0 && y < h * 0.7 && noise(x, y) > 0.9975 && Math.sin(time * 1.4 + noise(y, x) * 40) > -0.3) c = [170, 190, 235];
        const i = (y * w + x) * 4;
        px[i] = c[0]!; px[i + 1] = c[1]!; px[i + 2] = c[2]!; px[i + 3] = step === 0 && c === ramp[0] ? 0 : 255;
      }
      sparks.current = sparks.current.filter((s) => s.x < w);
      for (const s of sparks.current) {
        for (let t = 0; t < 14; t++) {
          const x = Math.floor(s.x) - t;
          if (x < 0 || x >= w || (t > 2 && t % 2)) continue;
          const y = Math.round(tops[s.layer]![x]!) - 1;
          for (let dy = 0; dy < (t < 2 ? 2 : 1); dy++) { const i = ((y - dy) * w + x) * 4; if (i >= 0 && i < px.length) { px[i] = 246; px[i + 1] = 185 - t * 5; px[i + 2] = 96; } }
        }
        s.x += Math.max(1.5, w / 90);
      }
      ctx.putImageData(image, 0, 0);
    };

    const loop = (now: number) => {
      frame = 0;
      if (now - last > 48) { last = now; time += 0.05; draw(); }
      run();
    };
    const run = () => { if (!frame && visible && !document.hidden && !still.matches) frame = requestAnimationFrame(loop); };
    const stop = () => { cancelAnimationFrame(frame); frame = 0; };
    const resize = () => {
      w = Math.max(1, Math.ceil(canvas.clientWidth / CELL)); h = Math.max(1, Math.ceil(canvas.clientHeight / CELL));
      canvas.width = w; canvas.height = h; image = ctx.createImageData(w, h); eased = []; draw(); run();
    };
    const ro = new ResizeObserver(resize);
    const io = new IntersectionObserver(([e]) => { visible = e!.isIntersecting; if (visible) run(); else stop(); });
    const wake = () => (document.hidden ? stop() : run());
    const motion = () => { stop(); sparks.current = []; draw(); run(); };
    resize(); ro.observe(canvas); io.observe(canvas);
    document.addEventListener("visibilitychange", wake); still.addEventListener("change", motion);
    return () => { stop(); ro.disconnect(); io.disconnect(); document.removeEventListener("visibilitychange", wake); still.removeEventListener("change", motion); };
  }, []);

  return <canvas ref={ref} aria-hidden className={`horizon pointer-events-none [image-rendering:pixelated] ${className}`} />;
}
