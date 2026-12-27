// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** @username in a text, but not in an e-mail or web address. The server has the same one (messaging/threads.go) to decide whom to wake. */
export const MENTION = /(^|[^\w@/])@([a-z0-9_]{3,32})\b/gi;

export const tags = (text: string, username?: string) => !!username && [...text.matchAll(MENTION)].some((m) => m[2].toLowerCase() === username);

/** The @name being typed right before the caret: where it starts, and what is there so far. */
export function typingTag(text: string, caret: number) {
  const m = /(?:^|[^\w@/])@(\w{0,32})$/.exec(text.slice(0, caret));
  return m && { from: caret - m[1].length - 1, q: m[1].toLowerCase() };
}
