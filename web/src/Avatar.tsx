import { hueFor, profileFace } from "./profiles";

/**
 * A glossy rounded square with a friendly face, colored per person. Kids
 * accounts get a little star.
 */
export default function Avatar({
  name,
  kids = false,
  size = "lg",
  hue: fixedHue,
  className = "",
}: {
  name: string;
  kids?: boolean;
  size?: "sm" | "lg";
  hue?: number;
  className?: string;
}) {
  const hue = fixedHue ?? hueFor(name);
  const face = profileFace(name);
  const big = size === "lg";
  return (
    <span
      aria-hidden="true"
      className={`relative inline-flex shrink-0 items-center justify-center overflow-hidden ${big ? "size-24 rounded-[1.6rem] sm:size-32 sm:rounded-[2rem]" : "size-9 rounded-xl"} ${className}`}
      style={{
        background: `linear-gradient(150deg, hsl(${hue} 90% 66%), hsl(${hue} 80% 48%) 55%, hsl(${(hue + 25) % 360} 75% 36%))`,
        boxShadow: `inset 0 2px 1px rgb(255 255 255 / 0.45), inset 0 -6px 14px rgb(0 0 0 / 0.25), 0 12px 30px -10px hsl(${hue} 80% 40% / 0.8)`,
      }}
    >
      {/* Glass highlight across the top. */}
      <span className="absolute inset-x-[8%] top-[5%] h-[38%] rounded-[45%] bg-gradient-to-b from-white/45 to-white/0" />
      <svg viewBox="0 0 64 64" className="relative size-[70%]" fill="none" stroke="white" strokeLinecap="round" strokeWidth="4.5">
        {face === 0 && (
          <>
            <circle cx="21" cy="26" r="3.5" fill="white" stroke="none" />
            <circle cx="43" cy="26" r="3.5" fill="white" stroke="none" />
            <path d="M19 40c7 7 19 7 26 0" />
          </>
        )}
        {face === 1 && (
          <>
            <path d="M16 27c3-4 7-4 10 0M38 27c3-4 7-4 10 0" />
            <path d="M20 40c6 6 18 6 24 0" />
          </>
        )}
        {face === 2 && (
          <>
            <circle cx="21" cy="26" r="3.5" fill="white" stroke="none" />
            <path d="M39 26h8" />
            <path d="M22 41c5 4 15 4 20-2" />
          </>
        )}
        {face === 3 && (
          <>
            <circle cx="21" cy="25" r="4" fill="white" stroke="none" />
            <circle cx="43" cy="25" r="4" fill="white" stroke="none" />
            <path d="M22 38h20c0 6-4 10-10 10s-10-4-10-10z" fill="white" stroke="none" />
          </>
        )}
      </svg>
      {kids && (
        <svg viewBox="0 0 24 24" className={`absolute ${big ? "top-2 right-2 size-6 sm:size-7" : "top-0.5 right-0.5 size-3"}`} aria-hidden="true">
          <path d="M12 2l2.9 6.3 6.9.7-5.2 4.6 1.5 6.8L12 17l-6.1 3.4 1.5-6.8L2.2 9l6.9-.7z" fill="#fde047" stroke="#a16207" strokeWidth="1" />
        </svg>
      )}
    </span>
  );
}
