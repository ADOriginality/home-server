import { useState } from "react";
import { errorMessage } from "./api";
import { canSaveInApp, downloadToDevice, formatBytes, getDownloadLink, saveInApp, type DownloadLink } from "./offline";
import { useUser } from "./userContext";

type Action = "download" | "save";

/**
 * Download (and, on Android, "Save in app") buttons for one file. When a
 * data saver copy exists it asks which version to get, since the smaller
 * one is usually a third of the size.
 */
export default function DownloadButton({ fileId, titleId, label, compact = false }: { fileId: number; titleId?: number; label: string; compact?: boolean }) {
  const user = useUser();
  const [progress, setProgress] = useState<number | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [choice, setChoice] = useState<{ action: Action; link: DownloadLink } | null>(null);
  if (!user?.can_download) return null;

  const base = compact
    ? "flex min-h-11 min-w-11 items-center justify-center rounded-full text-zinc-300 hover:bg-zinc-800"
    : "flex min-h-11 items-center gap-2 rounded-md bg-zinc-700/80 px-5 font-semibold hover:bg-zinc-600";

  const run = (action: Action, link: DownloadLink, saver: boolean) => {
    setChoice(null);
    setMsg(null);
    if (action === "download") {
      downloadToDevice(fileId, saver, link).catch((e) => setMsg(errorMessage(e)));
      return;
    }
    setProgress(0);
    saveInApp(fileId, label, titleId, setProgress, saver, link).then(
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

  const start = (action: Action) => {
    setMsg(null);
    getDownloadLink(fileId).then(
      (link) => (link.saver ? setChoice({ action, link }) : run(action, link, false)),
      (e) => setMsg(errorMessage(e)),
    );
  };

  return (
    <span className="relative flex flex-wrap items-center gap-2" onClick={(e) => e.stopPropagation()}>
      <button type="button" onClick={() => start("download")} className={base} aria-label={`Download ${label}`} title="Download">
        <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="M12 4v11m0 0l-4-4m4 4l4-4M5 19h14" />
        </svg>
        {!compact && "Download"}
      </button>
      {canSaveInApp() && !compact && (
        <button type="button" onClick={() => start("save")} disabled={progress !== null} className={base}>
          {progress !== null ? `Saving ${Math.round(progress * 100)}%` : "Save in app"}
        </button>
      )}
      {choice && (
        <span
          role="dialog"
          aria-label="Choose a version"
          className={`z-30 w-64 overflow-hidden rounded-lg bg-zinc-900 text-sm shadow-2xl ring-1 ring-zinc-700 ${compact ? "absolute top-12 right-0" : "absolute top-12 left-0"}`}
        >
          <button type="button" onClick={() => run(choice.action, choice.link, true)} className="block min-h-12 w-full px-4 py-2 text-left hover:bg-zinc-800">
            <span className="font-semibold text-white">Smaller (data saver)</span>
            <span className="block text-xs text-zinc-400">480p, {formatBytes(choice.link.saver!.size)}. Best for phones.</span>
          </button>
          <button type="button" onClick={() => run(choice.action, choice.link, false)} className="block min-h-12 w-full border-t border-zinc-800 px-4 py-2 text-left hover:bg-zinc-800">
            <span className="font-semibold text-white">Full quality</span>
            <span className="block text-xs text-zinc-400">{formatBytes(choice.link.size)}</span>
          </button>
          <button type="button" onClick={() => setChoice(null)} className="block min-h-11 w-full border-t border-zinc-800 px-4 text-left text-zinc-400 hover:bg-zinc-800">
            Cancel
          </button>
        </span>
      )}
      {msg && <span className="text-sm text-zinc-300">{msg}</span>}
    </span>
  );
}
