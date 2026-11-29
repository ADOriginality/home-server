/**
 * The last answer to each page's request, kept in memory only. Going back
 * to a page shows it at once from here while a fresh copy loads behind it.
 * Emptied whenever the person watching changes, so one profile never sees
 * another's page.
 */
const answers = new Map<string, unknown>();
const MAX = 80;

export function recall<T>(key: string): T | undefined {
  return answers.get(key) as T | undefined;
}

export function keep<T>(key: string, p: Promise<T>): Promise<T> {
  return p.then((v) => {
    answers.delete(key); // newest last, so the oldest is dropped first
    answers.set(key, v);
    if (answers.size > MAX) answers.delete(answers.keys().next().value as string);
    return v;
  });
}

export function forgetAll() {
  answers.clear();
  seenPictures.clear();
}

/** Pictures that have already been shown once appear without a fade. */
const seenPictures = new Set<string>();
export const pictureSeen = (src: string) => seenPictures.has(src);
export function markPictureSeen(src: string) {
  if (seenPictures.size > 2000) seenPictures.clear();
  seenPictures.add(src);
}
