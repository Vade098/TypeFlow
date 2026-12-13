/**
 * TypeFlow Command Palette Controller (Alt+Space)
 * Cross-layout search, keyboard navigation, fast template launching.
 */
(function() {
  let allTemplates = [];
  let allFolders = [];
  let allNotes = [];
  let filteredItems = []; // { kind: 'template' | 'note', item }
  let selectedIndex = 0;
  let lastPreviewPlainText = '';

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

  function buildNoteSearchIndex(n) {
    if (n._searchIndex) return n._searchIndex;
    const parts = [n.title || '', n.content || '', Array.isArray(n.tags) ? n.tags.join(' ') : ''];
    const idx = parts.join(' ').toLowerCase();
    n._searchIndex = idx;
    return idx;
  }

  function noteMatchesSearch(query, n) {
    if (!query || !query.trim()) return true;
    return matchesSearchMultiWord(query, buildNoteSearchIndex(n));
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

  const escapeHtml = window.TypeFlowUtils.escapeHtml;

  async function loadData() {
    if (window.pywebview && window.pywebview.api) {
      allTemplates = (await window.pywebview.api.get_templates()) || [];
      allFolders = (await window.pywebview.api.get_folders()) || [];
      if (typeof window.pywebview.api.get_notes === 'function') {
        allNotes = (await window.pywebview.api.get_notes()) || [];
      }
    } else if (window.allTemplates && Array.isArray(window.allTemplates)) {
      allTemplates = window.allTemplates;
      allFolders = window.allFolders || [];
    }
    filterResults(document.getElementById('palette-search-input')?.value || '');
  }

  function filterResults(query) {
    const q = (query || '').trim();
    const tList = (!q ? allTemplates : allTemplates.filter(t => templateMatchesSearch(q, t)))
      .map(item => ({ kind: 'template', item }));
    const nList = (!q ? allNotes : allNotes.filter(n => noteMatchesSearch(q, n)))
      .map(item => ({ kind: 'note', item }));

    filteredItems = [...tList, ...nList];

    selectedIndex = 0;
    renderResults();
    if (filteredItems.length > 0) {
      updatePreviewPane(filteredItems[0]);
    } else {
      updatePreviewPane(null);
    }
  }

  async function updatePreviewPane(entry) {
    const titleEl = document.getElementById('palette-preview-title');
    const folderEl = document.getElementById('palette-preview-folder');
    const triggerEl = document.getElementById('palette-preview-trigger');
    const textEl = document.getElementById('palette-preview-text');
    const tagsEl = document.getElementById('palette-preview-tags');
    const imagesEl = document.getElementById('palette-preview-images');
    const insertBtn = document.getElementById('palette-btn-insert');

    if (tagsEl) {
      tagsEl.innerHTML = '';
      tagsEl.style.display = 'none';
    }
    if (imagesEl) {
      imagesEl.innerHTML = '';
      imagesEl.style.display = 'none';
    }

    if (!entry || !entry.item) {
      lastPreviewPlainText = '';
      if (titleEl) titleEl.textContent = 'Ничего не найдено';
      if (folderEl) folderEl.textContent = '';
      if (triggerEl) triggerEl.style.display = 'none';
      if (textEl) textEl.textContent = 'Нет результатов для отображения';
      if (insertBtn) insertBtn.style.display = 'none';
      return;
    }

    if (entry.kind === 'note') {
      const note = entry.item;
      if (titleEl) titleEl.textContent = note.title || 'Заметка';
      if (folderEl) folderEl.textContent = 'Заметка';
      if (triggerEl) triggerEl.style.display = 'none';
      if (insertBtn) insertBtn.style.display = 'none';

      if (tagsEl && Array.isArray(note.tags) && note.tags.length > 0) {
        tagsEl.innerHTML = note.tags.map(t => `<span class="note-tag-chip">${escapeHtml(t)}</span>`).join('');
        tagsEl.style.display = 'flex';
      }

      const content = note.content || '';
      lastPreviewPlainText = content;
      if (textEl) {
        textEl.textContent = content.trim() ? content : (note.images && note.images.length ? '' : '(Пустая заметка)');
      }

      if (imagesEl && Array.isArray(note.images) && note.images.length > 0) {
        imagesEl.style.display = 'grid';
        for (const fname of note.images) {
          const url = typeof window.getTypeFlowNoteImageUrl === 'function'
            ? await window.getTypeFlowNoteImageUrl(fname)
            : '';
          if (!url) continue;
          const wrap = document.createElement('div');
          wrap.className = 'palette-note-thumb';
          wrap.title = 'Нажмите, чтобы открыть и приблизить изображение';
          wrap.innerHTML = `<img src="${url}" alt="${escapeHtml(note.title || 'Изображение')}">`;
          wrap.addEventListener('click', () => {
            if (typeof window.openImageLightbox === 'function') {
              window.openImageLightbox(url, note.title || 'Заметка');
            }
          });
          imagesEl.appendChild(wrap);
        }
      }
      return;
    }

    // Template preview
    const tpl = entry.item;
    if (insertBtn) insertBtn.style.display = 'inline-flex';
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
          rendered = tpl.blocks.map(b => b.content || b.default || (b.options && b.options[0] ? b.options[0].output : '')).join(' ');
        }
        lastPreviewPlainText = window.TypeFlowUtils.stripRichTags(rendered || '');
        if (rendered && rendered.trim()) {
          textEl.innerHTML = window.TypeFlowUtils.renderSafeRichHtml(rendered);
        } else {
          textEl.textContent = '(Пустой шаблон)';
        }
      } catch (err) {
        console.error('Preview render error:', err);
        lastPreviewPlainText = '';
        textEl.textContent = '(Ошибка отображения предпросмотра)';
      }
    }
  }

  function renderResults() {
    const container = document.getElementById('palette-results-list');
    const countEl = document.getElementById('palette-count');
    if (!container) return;

    container.innerHTML = '';
    if (countEl) countEl.innerText = `${filteredItems.length} найдено`;

    if (filteredItems.length === 0) {
      container.innerHTML = `
        <div style="padding: 24px; text-align: center; color: var(--text-muted); font-size: 13px;">
          Шаблоны и заметки не найдены
        </div>
      `;
      return;
    }

    filteredItems.forEach((entry, idx) => {
      const isSelected = idx === selectedIndex;
      const item = document.createElement('div');
      item.className = `palette-item ${isSelected ? 'selected' : ''}`;
      item.setAttribute('data-idx', idx);

      if (entry.kind === 'note') {
        const n = entry.item;
        const firstTags = (n.tags || []).slice(0, 2).join(', ');
        item.innerHTML = `
          <div class="palette-item-left">
            <span data-icon="fileText" style="color: ${isSelected ? 'var(--accent-primary)' : 'var(--text-muted)'}; flex-shrink: 0;"></span>
            <span class="palette-item-title">${escapeHtml(n.title || 'Заметка')}</span>
            <span class="palette-item-folder">${firstTags ? escapeHtml(firstTags) : ''}</span>
          </div>
          <div>
            <span class="trigger-badge">Заметка</span>
          </div>
        `;
      } else {
        const t = entry.item;
        const folder = allFolders.find(f => f.id === t.folder_id);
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
      }

      item.addEventListener('click', () => {
        selectedIndex = idx;
        updateSelectionHighlight();
        updatePreviewPane(entry);
      });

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

  async function copyPaletteText() {
    const sel = window.getSelection();
    const textEl = document.getElementById('palette-preview-text');
    let toCopy = '';
    if (sel && !sel.isCollapsed && textEl && textEl.contains(sel.anchorNode)) {
      toCopy = sel.toString();
    } else {
      toCopy = lastPreviewPlainText || (textEl ? textEl.innerText : '');
    }
    if (!toCopy) return;
    if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.copy_to_clipboard === 'function') {
      await window.pywebview.api.copy_to_clipboard(toCopy);
    } else if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(toCopy).catch(() => {});
    }
    if (typeof window.showToast === 'function') {
      window.showToast('Скопировано в буфер обмена', 'success');
    }
  }

  async function launchSelected() {
    if (selectedIndex < 0 || selectedIndex >= filteredItems.length) return;
    const entry = filteredItems[selectedIndex];
    if (entry.kind === 'note') {
      const firstThumb = document.querySelector('#palette-preview-images .palette-note-thumb');
      if (firstThumb && !(lastPreviewPlainText || '').trim()) {
        firstThumb.click();
      } else {
        await copyPaletteText();
      }
      return;
    }
    const tpl = entry.item;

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

    document.getElementById('palette-btn-copy')?.addEventListener('click', () => {
      copyPaletteText();
    });

    document.getElementById('btn-close-palette')?.addEventListener('click', () => {
      closePalette();
    });

    window.addEventListener('keydown', (e) => {
      if (window.currentMode && window.currentMode !== 'palette') return;
      if (document.getElementById('modal-image-viewer')?.classList.contains('open')) return;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        if (filteredItems.length > 0) {
          selectedIndex = (selectedIndex + 1) % filteredItems.length;
          updateSelectionHighlight();
          updatePreviewPane(filteredItems[selectedIndex]);
        }
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        if (filteredItems.length > 0) {
          selectedIndex = (selectedIndex - 1 + filteredItems.length) % filteredItems.length;
          updateSelectionHighlight();
          updatePreviewPane(filteredItems[selectedIndex]);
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
