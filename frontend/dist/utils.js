/**
 * TypeFlow Shared Frontend Utilities
 * Single source of truth for HTML escaping, layout conversion, search matching, and hotkey validation.
 */
(function() {
  const EN_RU = {
    '`':'ё','~':'Ё','q':'й','w':'ц','e':'у','r':'к','t':'е','y':'н','u':'г','i':'ш','o':'щ','p':'з','[':'х','{':'Х',']':'ъ','}':'Ъ',
    'a':'ф','s':'ы','d':'в','f':'а','g':'п','h':'р','j':'о','k':'л','l':'д',';':'ж',':':'Ж','\'':'э','"':'Э',
    'z':'я','x':'ч','c':'с','v':'м','b':'и','n':'т','m':'ь',',':'б','<':'Б','.':'ю','>':'Ю','/':'.','?':','
  };
  const RU_EN = {};
  for (const [en, ru] of Object.entries(EN_RU)) {
    RU_EN[ru] = en;
  }

  function escapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#039;');
  }

  function convertLayout(str) {
    if (!str) return { original: '', toRu: '', toEn: '' };
    const toRu = str.split('').map(c => EN_RU[c] || c).join('');
    const toEn = str.split('').map(c => RU_EN[c] || c).join('');
    return { original: str, toRu, toEn };
  }

  function matchesSearchMultiWord(query, target) {
    if (!query || !query.trim()) return true;
    if (!target) return false;
    const words = query.trim().split(/\s+/).filter(w => w.length > 0);
    if (words.length === 0) return true;

    const tLower = target.toLowerCase();
    for (const w of words) {
      const wLower = w.toLowerCase();
      if (tLower.includes(wLower)) continue;
      const conv = convertLayout(wLower);
      const inRu = conv.toRu && tLower.includes(conv.toRu.toLowerCase());
      const inEn = conv.toEn && tLower.includes(conv.toEn.toLowerCase());
      if (!inRu && !inEn) return false;
    }
    return true;
  }

  function formatAutoTime(val) {
    if (!val) return '';
    const s = String(val).trim();
    const spaceMatch = s.match(/^(\d{1,2})\s+(\d{2})$/);
    if (spaceMatch) {
      return `${spaceMatch[1].padStart(2, '0')}:${spaceMatch[2]}`;
    }
    const fourMatch = s.match(/^(\d{2})(\d{2})$/);
    if (fourMatch) {
      return `${fourMatch[1]}:${fourMatch[2]}`;
    }
    const threeMatch = s.match(/^(\d{1})(\d{2})$/);
    if (threeMatch) {
      return `0${threeMatch[1]}:${threeMatch[2]}`;
    }
    return s;
  }

  function normalizeHotkey(spec) {
    if (!spec) return '';
    return String(spec)
      .split('+')
      .map(p => p.trim().toUpperCase())
      .filter(Boolean)
      .join('+');
  }

  function isValidHotkeyFormat(spec) {
    const norm = normalizeHotkey(spec);
    if (!norm) return false;
    const parts = norm.split('+');
    const mods = new Set(['CTRL', 'CONTROL', 'ALT', 'MENU', 'SHIFT', 'WIN', 'META', 'SUPER']);
    let hasMod = false;
    let hasKey = false;
    for (const p of parts) {
      if (mods.has(p)) {
        hasMod = true;
      } else if (/^([A-Z0-9]|SPACE|TAB|ENTER|RETURN|ESC|ESCAPE|F[1-9]|F1[0-2])$/.test(p)) {
        hasKey = true;
      } else {
        return false;
      }
    }
    return hasMod && hasKey;
  }

  function stripRichTags(str) {
    if (str === null || str === undefined) return '';
    return String(str).replace(/<\/?(b|strong|i|em|u)>/gi, '');
  }

  function renderSafeRichHtml(str) {
    if (str === null || str === undefined) return '';
    const tokens = [];
    const text = String(str).replace(/<\/?(b|strong|i|em|u)>/gi, (m) => {
      const idx = tokens.length;
      const lower = m.toLowerCase();
      let norm = lower;
      if (lower === '<strong>') norm = '<b>';
      else if (lower === '</strong>') norm = '</b>';
      else if (lower === '<em>') norm = '<i>';
      else if (lower === '</em>') norm = '</i>';
      tokens.push(norm);
      return `\u0000TF_TAG_${idx}\u0000`;
    });
    let escaped = escapeHtml(text);
    tokens.forEach((tag, idx) => {
      escaped = escaped.replace(`\u0000TF_TAG_${idx}\u0000`, tag);
    });
    return escaped;
  }

  window.TypeFlowUtils = {
    EN_RU,
    RU_EN,
    escapeHtml,
    stripRichTags,
    renderSafeRichHtml,
    convertLayout,
    matchesSearchMultiWord,
    matchesSearch: matchesSearchMultiWord,
    formatAutoTime,
    normalizeHotkey,
    isValidHotkeyFormat
  };
})();
