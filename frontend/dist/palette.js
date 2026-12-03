/**
 * TypeFlow Command Palette Controller (Alt+Space)
 * Cross-layout search, keyboard navigation, fast template launching.
 */
(function() {
  let allTemplates = [];
  let allFolders = [];
  let filteredTemplates = [];
  let selectedIndex = 0;

  // Layout maps for cross-layout typing tolerance
  const EN_RU = {
    '`':'ё','~':'Ё','q':'й','w':'ц','e':'у','r':'к','t':'е','y':'н','u':'г','i':'ш','o':'щ','p':'з','[':'х','{':'Х',']':'ъ','}':'Ъ',
    'a':'ф','s':'ы','d':'в','f':'а','g':'п','h':'р','j':'о','k':'л','l':'д',';':'ж',':':'Ж','\'':'э','"':'Э',
    'z':'я','x':'ч','c':'с','v':'м','b':'и','n':'т','m':'ь',',':'б','<':'Б','.':'ю','>':'Ю','/':'.','?':','
  };
  const RU_EN = {};
  for (const [en, ru] of Object.entries(EN_RU)) {
    RU_EN[ru] = en;
  }

  function convertLayout(str) {
    if (!str) return { toRu: '', toEn: '' };
    const toRu = str.split('').map(c => EN_RU[c] || c).join('');
    const toEn = str.split('').map(c => RU_EN[c] || c).join('');
    return { toRu, toEn };
  }

  function buildTemplateSearchIndex(t) {
    if (t._searchIndex) return t._searchIndex;
    const parts = [];
    if (t.title) parts.push(t.title);
    if (t.trigger) parts.push(t.trigger);

    if (Array.isArray(t.blocks)) {
      t.blocks.forEach(b => {
        if (!b) return;
        if (b.content) parts.push(b.content);
        if (b.label) parts.push(b.label);
        if (b.prefix) parts.push(b.prefix);
        if (b.suffix) parts.push(b.suffix);
        if (b.default !== undefined && b.default !== null) parts.push(String(b.default));
        if (Array.isArray(b.options)) {
          b.options.forEach(opt => {
            if (opt) {
              if (opt.label) parts.push(opt.label);
              if (opt.output) parts.push(opt.output);
            }
          });
        }
        if (Array.isArray(b.rows)) {
          b.rows.forEach(r => { if (r) parts.push(r); });
        }
        if (Array.isArray(b.cols)) {
          b.cols.forEach(c => { if (c) parts.push(c); });
        }
      });
    }

    const idx = parts.join(' ').toLowerCase();
    t._searchIndex = idx;
    return idx;
  }

  function matchesSearchMultiWord(query, target) {
    if (!query || !query.trim()) return true;
    if (!target) return false;

    const words = query.trim().split(/\s+/).filter(w => w.length > 0);
    if (words.length === 0) return true;

    const tLower = target.toLowerCase();
    for (const w of words) {
      const wLower = w.toLowerCase();
      if (tLower.includes(wLower)) {
        continue;
      }
      const conv = convertLayout(wLower);
      const inRu = conv.toRu && tLower.includes(conv.toRu.toLowerCase());
      const inEn = conv.toEn && tLower.includes(conv.toEn.toLowerCase());
      if (!inRu && !inEn) {
        return false;
      }
    }
    return true;
  }

  function matchesSearch(query, target) {
    return matchesSearchMultiWord(query, target);
  }

  function templateMatchesSearch(query, t) {
    if (!query || !query.trim()) return true;
    const index = buildTemplateSearchIndex(t);
    return matchesSearchMultiWord(query, index);
  }

  function renderIcons() {
    document.querySelectorAll('[data-icon]').forEach(el => {
      const iconName = el.getAttribute('data-icon');
      if (window.icons && window.icons[iconName]) {
        el.innerHTML = window.icons[iconName];
      }
    });
  }

  function escapeHtml(str) {
    if (!str) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#039;');
  }

  async function loadData() {
    if (window.pywebview && window.pywebview.api) {
      allTemplates = (await window.pywebview.api.get_templates()) || [];
      allFolders = (await window.pywebview.api.get_folders()) || [];
    } else if (window.allTemplates && Array.isArray(window.allTemplates)) {
      allTemplates = window.allTemplates;
      allFolders = window.allFolders || [];
    }
    filterResults('');
  }

  function filterResults(query) {
    const q = (query || '').trim();
    if (!q) {
      filteredTemplates = [...allTemplates];
    } else {
      filteredTemplates = allTemplates.filter(t =>
        templateMatchesSearch(q, t)
      );
    }

    selectedIndex = 0;
    renderResults();
    if (filteredTemplates.length > 0) {
      updatePreviewPane(filteredTemplates[0]);
    } else {
      updatePreviewPane(null);
    }
  }

  async function updatePreviewPane(tpl) {
    const titleEl = document.getElementById('palette-preview-title');
    const folderEl = document.getElementById('palette-preview-folder');
    const triggerEl = document.getElementById('palette-preview-trigger');
    const textEl = document.getElementById('palette-preview-text');

    if (!tpl) {
      if (titleEl) titleEl.textContent = 'Шаблоны не найдены';
      if (folderEl) folderEl.textContent = '';
      if (triggerEl) triggerEl.style.display = 'none';
      if (textEl) textEl.textContent = 'Нет результатов для отображения';
      return;
    }

    if (titleEl) titleEl.textContent = tpl.title || 'Без названия';

    const folder = allFolders.find(f => f.id === tpl.folder_id);
    if (folderEl) folderEl.textContent = folder ? folder.name : '';

    if (triggerEl) {
      if (tpl.trigger) {
        triggerEl.textContent = tpl.trigger;
        triggerEl.style.display = 'inline-block';
      } else {
        triggerEl.style.display = 'none';
      }
    }

    if (textEl) {
      textEl.textContent = 'Загрузка предпросмотра...';
      try {
        let rendered = '';
        if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.render_template_preview === 'function') {
          rendered = await window.pywebview.api.render_template_preview(tpl.blocks || [], {});
        } else if (Array.isArray(tpl.blocks)) {
          // Client-side fallback
          rendered = tpl.blocks.map(b => b.content || b.default || (b.options && b.options[0] ? b.options[0].output : '')).join(' ');
        }
        textEl.textContent = rendered && rendered.trim() ? rendered : '(Пустой шаблон)';
      } catch (err) {
        console.error('Preview render error:', err);
        textEl.textContent = '(Ошибка отображения предпросмотра)';
      }
    }
  }

  function renderResults() {
    const container = document.getElementById('palette-results-list');
    const countEl = document.getElementById('palette-count');
    if (!container) return;

    container.innerHTML = '';
    if (countEl) countEl.innerText = `${filteredTemplates.length} найдено`;

    if (filteredTemplates.length === 0) {
      container.innerHTML = `
        <div style="padding: 24px; text-align: center; color: var(--text-muted); font-size: 13px;">
          Шаблоны по запросу не найдены
        </div>
      `;
      return;
    }

    filteredTemplates.forEach((t, idx) => {
      const isSelected = idx === selectedIndex;
      const folder = allFolders.find(f => f.id === t.folder_id);

      const item = document.createElement('div');
      item.className = `palette-item ${isSelected ? 'selected' : ''}`;
      item.setAttribute('data-idx', idx);

      item.innerHTML = `
        <div class="palette-item-left">
          <span data-icon="fileText" style="color: ${isSelected ? 'var(--accent-primary)' : 'var(--text-muted)'}; flex-shrink: 0;"></span>
          <span class="palette-item-title">${escapeHtml(t.title)}</span>
          <span class="palette-item-folder">${folder ? escapeHtml(folder.name) : ''}</span>
        </div>
        <div>
          ${t.trigger ? `<span class="trigger-badge">${escapeHtml(t.trigger)}</span>` : ''}
        </div>
      `;

      // Single click selects and shows preview (does NOT launch immediately)
      item.addEventListener('click', () => {
        selectedIndex = idx;
        updateSelectionHighlight();
        updatePreviewPane(t);
      });

      // Double click launches template
      item.addEventListener('dblclick', () => {
        selectedIndex = idx;
        launchSelected();
      });

      container.appendChild(item);
    });

    renderIcons();
    scrollToSelected();
  }

  function updateSelectionHighlight() {
    const items = document.querySelectorAll('.palette-item');
    items.forEach((item, idx) => {
      if (idx === selectedIndex) {
        item.classList.add('selected');
        const icon = item.querySelector('[data-icon="fileText"]');
        if (icon) icon.style.color = 'var(--accent-primary)';
      } else {
        item.classList.remove('selected');
        const icon = item.querySelector('[data-icon="fileText"]');
        if (icon) icon.style.color = 'var(--text-muted)';
      }
    });
    scrollToSelected();
  }

  function scrollToSelected() {
    const selectedEl = document.querySelector('.palette-item.selected');
    if (selectedEl) {
      selectedEl.scrollIntoView({ block: 'nearest' });
    }
  }

  async function launchSelected() {
    if (selectedIndex < 0 || selectedIndex >= filteredTemplates.length) return;
    const tpl = filteredTemplates[selectedIndex];

    if (window.pywebview && window.pywebview.api) {
      await window.pywebview.api.launch_palette_template(tpl.id);
    }
  }

  async function closePalette() {
    if (window.pywebview && window.pywebview.api) {
      await window.pywebview.api.close_window('palette');
    }
  }

  // Window focus event to reset input
  window.onPaletteShown = function() {
    const input = document.getElementById('palette-search-input');
    if (input) {
      input.value = '';
      setTimeout(() => input.focus(), 30);
      loadData();
    }
  };

  document.addEventListener('DOMContentLoaded', () => {
    renderIcons();
    const input = document.getElementById('palette-search-input');
    if (input) {
      input.addEventListener('input', (e) => {
        filterResults(e.target.value);
      });
    }

    document.getElementById('palette-btn-insert')?.addEventListener('click', () => {
      launchSelected();
    });

    document.getElementById('btn-close-palette')?.addEventListener('click', () => {
      closePalette();
    });

    window.addEventListener('keydown', (e) => {
      if (window.currentMode && window.currentMode !== 'palette') return;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        if (filteredTemplates.length > 0) {
          selectedIndex = (selectedIndex + 1) % filteredTemplates.length;
          updateSelectionHighlight();
          updatePreviewPane(filteredTemplates[selectedIndex]);
        }
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        if (filteredTemplates.length > 0) {
          selectedIndex = (selectedIndex - 1 + filteredTemplates.length) % filteredTemplates.length;
          updateSelectionHighlight();
          updatePreviewPane(filteredTemplates[selectedIndex]);
        }
      } else if (e.key === 'Enter') {
        e.preventDefault();
        launchSelected();
      } else if (e.key === 'Escape') {
        e.preventDefault();
        closePalette();
      }
    });
  });

  window.addEventListener('pywebviewready', () => {
    renderIcons();
    loadData();
  });
})();
