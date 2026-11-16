/**
 * Points a <video> at a stream. Direct play sets src; HLS (converted
 * playback, Phase 6) uses the browser's own HLS support where available.
 * Returns a cleanup function.
 */
export function attachStream(video: HTMLVideoElement, url: string, isHLS: boolean, onError: (msg: string) => void): () => void {
  if (isHLS && video.canPlayType("application/vnd.apple.mpegurl") === "") {
    onError("This browser cannot play converted streams yet.");
    return () => undefined;
  }
  video.src = url;
  const fail = () => {
    const code = video.error?.code;
    if (code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) onError("This browser cannot play this file.");
    else if (code) onError("Playback stopped because of a network or file problem. Try again.");
  };
  video.addEventListener("error", fail);
  return () => {
    video.removeEventListener("error", fail);
    video.removeAttribute("src");
    video.load();
  };
}
