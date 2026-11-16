import { useEffect, useState } from "react";
import { canSaveInApp, formatBytes, isIOS, listSaved, removeSaved, savedVideoURL, type SavedVideo } from "../offline";
import { Card } from "../ui";

/** Saved videos (Android) and help for every device. Works offline. */
export default function DownloadsPage() {
  const [saved, setSaved] = useState<SavedVideo[]>(() => listSaved());
  const [used, setUsed] = useState<number | null>(null);
  const [playing, setPlaying] = useState<{ url: string; label: string } | null>(null);

  useEffect(() => {
    navigator.storage?.estimate?.().then((e) => setUsed(e.usage ?? null), () => undefined);
  }, [saved]);
  useEffect(() => () => {
    if (playing) URL.revokeObjectURL(playing.url);
  }, [playing]);

  if (playing) {
    return (
      <div className="fixed inset-0 z-50 flex flex-col bg-black">
        <div className="flex items-center gap-3 p-3">
          <button type="button" onClick={() => setPlaying(null)} className="min-h-11 rounded-md bg-zinc-800 px-4">
            Back
          </button>
          <span className="truncate font-semibold">{playing.label}</span>
        </div>
        <video src={playing.url} controls autoPlay playsInline className="min-h-0 flex-1" />
      </div>
    );
  }

  return (
    <div className="gutter flex flex-col items-center gap-6 pt-20 pb-16 sm:pt-24">
      <h1 className="w-full max-w-3xl text-2xl font-bold sm:text-3xl">Downloads</h1>
      {canSaveInApp() && (
        <Card title="Saved on this device">
          {saved.length === 0 ? (
            <p className="text-zinc-400">Nothing saved yet. Use "Save in app" on a movie or episode to watch it without internet.</p>
          ) : (
            <ul className="divide-y divide-zinc-800">
              {saved.map((v) => (
                <li key={v.fileId} className="flex items-center justify-between gap-3 py-3">
                  <span className="min-w-0">
                    <span className="block truncate text-zinc-100">{v.label}</span>
                    <span className="text-xs text-zinc-500">{formatBytes(v.size)}</span>
                  </span>
                  <span className="flex shrink-0 gap-2">
                    <button
                      type="button"
                      className="min-h-11 rounded-md bg-white px-4 font-semibold text-black"
                      onClick={() => void savedVideoURL(v.fileId).then((url) => setPlaying({ url, label: v.label }), () => alert("This video is missing; delete it and save it again."))}
                    >
                      Play
                    </button>
                    <button
                      type="button"
                      className="min-h-11 rounded-md px-4 text-red-300 ring-1 ring-red-900"
                      onClick={() => void removeSaved(v.fileId).then(() => setSaved(listSaved()))}
                    >
                      Delete
                    </button>
                  </span>
                </li>
              ))}
            </ul>
          )}
          {used !== null && <p className="mt-3 text-xs text-zinc-500">DriveFlix is using {formatBytes(used)} on this device.</p>}
        </Card>
      )}
      <Card title="Watching without internet">
        {isIOS() ? (
          <div className="space-y-2 text-zinc-300">
            <p>On iPhone and iPad, tap Download on a movie or episode. Safari asks to download it; it goes to the Files app, in Downloads.</p>
            <p>To watch, open the Files app and tap the video (or open it in VLC). It plays with no connection.</p>
          </div>
        ) : canSaveInApp() ? (
          <p className="text-zinc-300">
            Save in app keeps the video inside DriveFlix (add DriveFlix to your home screen for the best experience). Download saves a normal
            MP4 to your Downloads folder instead.
          </p>
        ) : (
          <p className="text-zinc-300">Download saves an MP4 to your Downloads folder. It plays in any video player with no connection.</p>
        )}
      </Card>
    </div>
  );
}
