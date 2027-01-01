"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";

const calm = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Glides to a new value, so live numbers change visibly but without jumping. */
export function Glide({ value, format, instant }: { value: number; format: (v: number) => string; instant?: boolean }) {
  const [shown, setShown] = useState(value);
  const at = useRef(value);
  useEffect(() => {
    if (instant || calm() || document.hidden) { at.current = value; setShown(value); return; }
    const from = at.current, start = performance.now();
    let frame = requestAnimationFrame(function step(now) {
      const k = Math.min(1, Math.max(0, (now - start) / 600));
      at.current = from + (value - from) * (1 - (1 - k) ** 3);
      setShown(at.current);
      if (k < 1) frame = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(frame);
  }, [value, instant]);
  return <>{format(instant ? value : shown)}</>;
}

/** The highlight behind the active navigation item slides to its new place. */
export function NavPill({ path }: { path: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [box, setBox] = useState<{ left: number; width: number } | null>(null);
  useLayoutEffect(() => {
    const nav = ref.current?.parentElement;
    if (!nav) return;
    const measure = () => {
      const el = nav.querySelector<HTMLElement>("[aria-current=page]");
      setBox(el && el.offsetWidth ? { left: el.offsetLeft, width: el.offsetWidth } : null);
    };
    measure();
    const ro = new ResizeObserver(measure); // also fires once the web font is in
    nav.querySelectorAll("a").forEach((a) => ro.observe(a));
    return () => ro.disconnect();
  }, [path]);
  return <span ref={ref} aria-hidden className="absolute inset-y-0 left-0 -z-10 rounded-lg bg-raised transition-[transform,width] duration-300 ease-out" style={box ? { width: box.width, transform: `translateX(${box.left}px)` } : { width: 0 }} />;
}
