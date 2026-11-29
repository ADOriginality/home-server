import { useEffect, useState } from "react";

const listeners = new Set<(msg: string) => void>();

/** Shows a short message at the bottom of the screen. */
export function toast(msg: string) {
  listeners.forEach((fn) => fn(msg));
}

/** Renders toasts; mounted once in the app shell. */
export function Toasts() {
  const [msg, setMsg] = useState<{ text: string; n: number } | null>(null);
  useEffect(() => {
    let n = 0;
    const show = (text: string) => setMsg({ text, n: ++n });
    listeners.add(show);
    return () => {
      listeners.delete(show);
    };
  }, []);
  useEffect(() => {
    if (!msg) return;
    const id = window.setTimeout(() => setMsg(null), 2600);
    return () => window.clearTimeout(id);
  }, [msg]);
  if (!msg) return null;
  return (
    <div
      key={msg.n}
      role="status"
      className="glass-strong glass-menu toast fixed bottom-[calc(6.5rem+env(safe-area-inset-bottom))] left-1/2 z-[60] max-w-[90vw] -translate-x-1/2 rounded-full px-5 py-3 text-sm font-semibold text-white sm:bottom-10"
    >
      {msg.text}
    </div>
  );
}
