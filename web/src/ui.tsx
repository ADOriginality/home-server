import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";

export function Field({ label, ...props }: InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  return (
    <label className="block text-sm">
      <span className="mb-1 block text-zinc-400">{label}</span>
      <input
        {...props}
        className="min-h-11 w-full rounded-lg bg-zinc-800 px-3 text-zinc-100 ring-1 ring-zinc-700 focus:ring-2 focus:ring-red-600 focus:outline-none"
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
    primary: "bg-red-600 text-white hover:bg-red-500",
    plain: "bg-zinc-800 text-zinc-100 ring-1 ring-zinc-700 hover:bg-zinc-700",
    danger: "text-red-300 ring-1 ring-red-900 hover:bg-red-950",
  }[variant];
  return (
    <button
      {...props}
      className={`min-h-11 rounded-lg px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-50 ${styles} ${className}`}
    />
  );
}

export function Card({ title, children, actions }: { title: string; children: ReactNode; actions?: ReactNode }) {
  return (
    <section className="w-full max-w-3xl rounded-lg bg-[#1f1f1f] p-5 text-sm shadow-lg shadow-black/30 sm:p-6">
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
