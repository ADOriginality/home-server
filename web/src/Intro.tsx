import { useEffect } from "react";

const WORD = "DriveFlix";
const RAYS = ["#e50914", "#ff3d47", "#b0060f", "#ff7a59", "#e50914", "#ffffff", "#e50914", "#ff3d47", "#8a0410"];

/** True when the intro should play: once per visit, and after signing in. */
export function shouldPlayIntro(): boolean {
  try {
    return sessionStorage.getItem("driveflix.intro") !== "1";
  } catch {
    return true;
  }
}

export function markIntroPlayed(played = true) {
  try {
    if (played) sessionStorage.setItem("driveflix.intro", "1");
    else sessionStorage.removeItem("driveflix.intro");
  } catch {
    // Storage blocked: the intro may simply play again.
  }
}

/**
 * The opening title: light rays fan out, the DriveFlix letters land one by
 * one, a highlight sweeps across, then the camera flies through the word
 * into the app. About two seconds; a tap or key skips it.
 */
export default function Intro({ onDone, kids = false }: { onDone: () => void; kids?: boolean }) {
  useEffect(() => {
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    const id = window.setTimeout(onDone, reduce ? 800 : 2500);
    const skip = () => onDone();
    window.addEventListener("keydown", skip);
    return () => {
      window.clearTimeout(id);
      window.removeEventListener("keydown", skip);
    };
  }, [onDone]);

  const rays = kids ? ["#fbbf24", "#f472b6", "#38bdf8", "#a3e635", "#fbbf24", "#ffffff", "#f472b6", "#38bdf8", "#c084fc"] : RAYS;
  return (
    <div className="intro" onClick={onDone} role="presentation" aria-hidden="true">
      <div className="intro-rays">
        {Array.from({ length: 41 }, (_, i) => (
          <span key={i} style={{ ["--i" as string]: Math.abs(20 - i), ["--c" as string]: rays[i % rays.length] }} />
        ))}
      </div>
      <div className="intro-word">
        {WORD.split("").map((ch, i) => (
          <span key={i} style={{ ["--i" as string]: i }}>
            {ch}
          </span>
        ))}
      </div>
    </div>
  );
}
