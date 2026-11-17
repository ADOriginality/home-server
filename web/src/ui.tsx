import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";

export function Field({ label, ...props }: InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  return (
    <label className="block text-sm">
      <span className="mb-1 block text-zinc-400">{label}</span>
      <input
        {...props}
        className="min-h-12 w-full rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15 transition placeholder:text-zinc-500 focus:bg-black/40 focus:ring-2 focus:ring-red-500 focus:outline-none"
      />
    </label>
  );
}

export function Button({
  variant = "primary",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "plain" | "danger" }) {
  const styles = {
    primary: "bg-gradient-to-b from-red-500 to-red-700 text-white shadow-[0_8px_24px_-8px_rgb(229_9_20/0.8),inset_0_1px_0_rgb(255_255_255/0.3)] hover:from-red-400 hover:to-red-600",
    plain: "glass text-zinc-100 hover:bg-white/15",
    danger: "text-red-300 ring-1 ring-red-500/40 hover:bg-red-500/15",
  }[variant];
  return (
    <button
      {...props}
      className={`press min-h-11 rounded-xl px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-50 ${styles} ${className}`}
    />
  );
}

export function Card({ title, children, actions }: { title: string; children: ReactNode; actions?: ReactNode }) {
  return (
    <section className="glass-strong page-in w-full max-w-3xl rounded-3xl p-5 text-sm sm:p-7">
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 className="font-semibold text-zinc-200">{title}</h2>
        {actions}
      </div>
      {children}
    </section>
  );
}

export function Logo({ className = "" }: { className?: string }) {
  return <h1 className={`font-black tracking-tight text-red-600 ${className}`}>DriveFlix</h1>;
}
