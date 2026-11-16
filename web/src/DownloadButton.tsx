import { useState } from "react";
import { errorMessage } from "./api";
import { canSaveInApp, downloadToDevice, saveInApp } from "./offline";
import { useUser } from "./userContext";

/** Download (and, on Android, "Save in app") buttons for one file. */
export default function DownloadButton({ fileId, titleId, label, compact = false }: { fileId: number; titleId?: number; label: string; compact?: boolean }) {
  const user = useUser();
  const [progress, setProgress] = useState<number | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  if (!user?.can_download) return null;

  const base = compact
    ? "flex min-h-11 min-w-11 items-center justify-center rounded-full text-zinc-300 hover:bg-zinc-800"
    : "flex min-h-11 items-center gap-2 rounded-md bg-zinc-700/80 px-5 font-semibold hover:bg-zinc-600";

  const download = () => {
    setMsg(null);
    downloadToDevice(fileId).catch((e) => setMsg(errorMessage(e)));
  };
  const save = () => {
    setMsg(null);
    setProgress(0);
    saveInApp(fileId, label, titleId, setProgress).then(
      () => {
        setProgress(null);
        setMsg("Saved. Find it under Downloads.");
      },
      (e) => {
        setProgress(null);
        setMsg(errorMessage(e));
      },
    );
  };

  return (
    <span className="flex flex-wrap items-center gap-2" onClick={(e) => e.stopPropagation()}>
      <button type="button" onClick={download} className={base} aria-label={`Download ${label}`} title="Download">
        <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="M12 4v11m0 0l-4-4m4 4l4-4M5 19h14" />
        </svg>
        {!compact && "Download"}
      </button>
      {canSaveInApp() && !compact && (
        <button type="button" onClick={save} disabled={progress !== null} className={base}>
          {progress !== null ? `Saving ${Math.round(progress * 100)}%` : "Save in app"}
        </button>
      )}
      {msg && <span className="text-sm text-zinc-300">{msg}</span>}
    </span>
  );
}
