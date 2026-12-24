// The language choice of the page, and what the Go client needs of it: see
// cmd/client/i18n.go. The texts are in lang/sv.js for both.
import sv from './lang/sv.js';
import { lang, onLang, pickLang, setLang } from './i18n.js';
import { mountFlags, showFlags } from './flags.js';

const KEY = 'stardefender.lang';

let saved = '';
try { saved = localStorage.getItem(KEY); } catch { /* storage blocked */ }
setLang(pickLang(saved));
mountFlags((code) => {
  try { localStorage.setItem(KEY, code); } catch { /* storage blocked */ }
  // Give the keyboard back to the game after a choice made with a key.
  if (document.activeElement?.closest('#lang-flags')) document.activeElement.blur();
});
globalThis.i18n = { sv, lang, onLang, showFlags };
