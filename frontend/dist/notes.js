/**
 * TypeFlow Notes & Zoomable Image Lightbox Controller
 * Supports JPEG/PNG images (upload, drag-drop, Ctrl+V paste), tags, text, and zoom/pan viewer.
 */
(function() {
  const { escapeHtml, matchesSearchMultiWord } = window.TypeFlowUtils;

  let notes = [];
  let selectedNoteId = null;
  let draftImages = []; // array of stored filenames
  const imageCache = new Map(); // filename -> dataURL

  // =========================================================================
  // Global Zoomable / Pannable Image Lightbox
  // =========================================================================
  const lightbox = {
    scale: 1,
    panX: 0,
    panY: 0,
    dragging: false,
    startX: 0,
    startY: 0,
    origX: 0,
    origY: 0,
    inited: false
  };

  function applyLightboxTransform() {
    const img = document.getElementById('image-viewer-img');
    const lbl = document.getElementById('image-viewer-zoom-label');
    if (img) {
      img.style.transform = `translate(${lightbox.panX}px, ${lightbox.panY}px) scale(${lightbox.scale})`;
    }
    if (lbl) {
      lbl.textContent = `${Math.round(lightbox.scale * 100)}%`;
    }
  }

  function fitLightboxImage() {
    const stage = document.getElementById('image-viewer-stage');
    const img = document.getElementById('image-viewer-img');
    if (!stage || !img || !img.naturalWidth || !img.naturalHeight) {
      lightbox.scale = 1;
      lightbox.panX = 0;
      lightbox.panY = 0;
      applyLightboxTransform();
      return;
    }
    const sw = Math.max(200, stage.clientWidth - 48);
    const sh = Math.max(200, stage.clientHeight - 48);
    const fit = Math.min(1, sw / img.naturalWidth, sh / img.naturalHeight);
    lightbox.scale = Math.max(0.15, fit);
    lightbox.panX = 0;
    lightbox.panY = 0;
    applyLightboxTransform();
  }

  function closeImageLightbox() {
    const modal = document.getElementById('modal-image-viewer');
    if (modal) modal.classList.remove('open');
  }

  function initImageLightbox() {
    if (lightbox.inited) return;
    lightbox.inited = true;

    const modal = document.getElementById('modal-image-viewer');
    const stage = document.getElementById('image-viewer-stage');
    const img = document.getElementById('image-viewer-img');

    document.getElementById('btn-img-zoom-in')?.addEventListener('click', () => {
      lightbox.scale = Math.min(6, lightbox.scale * 1.25);
      applyLightboxTransform();
    });
    document.getElementById('btn-img-zoom-out')?.addEventListener('click', () => {
      lightbox.scale = Math.max(0.15, lightbox.scale * 0.8);
      applyLightboxTransform();
    });
    document.getElementById('btn-img-zoom-100')?.addEventListener('click', () => {
      lightbox.scale = 1;
      lightbox.panX = 0;
      lightbox.panY = 0;
      applyLightboxTransform();
    });
    document.getElementById('btn-img-zoom-fit')?.addEventListener('click', fitLightboxImage);
    document.getElementById('btn-img-viewer-close')?.addEventListener('click', closeImageLightbox);

    if (modal) {
      modal.addEventListener('click', (e) => {
        if (e.target === modal || e.target === stage) {
          closeImageLightbox();
        }
      });
    }

    if (stage) {
      stage.addEventListener('wheel', (e) => {
        e.preventDefault();
        const factor = e.deltaY < 0 ? 1.15 : 0.87;
        lightbox.scale = Math.max(0.15, Math.min(6, lightbox.scale * factor));
        applyLightboxTransform();
      }, { passive: false });

      stage.addEventListener('mousedown', (e) => {
        if (e.button !== 0 || e.target !== img) return;
        e.preventDefault();
        lightbox.dragging = true;
        lightbox.startX = e.clientX;
        lightbox.startY = e.clientY;
        lightbox.origX = lightbox.panX;
        lightbox.origY = lightbox.panY;
        stage.classList.add('is-panning');
      });

      window.addEventListener('mousemove', (e) => {
        if (!lightbox.dragging) return;
        lightbox.panX = lightbox.origX + (e.clientX - lightbox.startX);
        lightbox.panY = lightbox.origY + (e.clientY - lightbox.startY);
        applyLightboxTransform();
      });

      window.addEventListener('mouseup', () => {
        if (!lightbox.dragging) return;
        lightbox.dragging = false;
        stage.classList.remove('is-panning');
      });
    }

    if (img) {
      img.addEventListener('dblclick', (e) => {
        e.stopPropagation();
        if (Math.abs(lightbox.scale - 1) < 0.08) {
          fitLightboxImage();
        } else {
          lightbox.scale = 1;
          lightbox.panX = 0;
          lightbox.panY = 0;
          applyLightboxTransform();
        }
      });
    }

    // Intercept Escape when image viewer is open (before palette/modal closes)
    window.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        const m = document.getElementById('modal-image-viewer');
        if (m && m.classList.contains('open')) {
          e.preventDefault();
          e.stopImmediatePropagation();
          closeImageLightbox();
        }
      }
    }, true);
  }

  window.openImageLightbox = function(src, caption = '') {
    initImageLightbox();
    const modal = document.getElementById('modal-image-viewer');
    const img = document.getElementById('image-viewer-img');
    const cap = document.getElementById('image-viewer-caption');
    if (!modal || !img) return;
    if (cap) cap.textContent = caption || 'Просмотр изображения';
    img.onload = () => {
      fitLightboxImage();
    };
    img.src = src;
    modal.classList.add('open');
    if (img.complete && img.naturalWidth) {
      setTimeout(fitLightboxImage, 20);
    }
  };

  async function getNoteImageUrl(filename) {
    if (!filename) return '';
    if (imageCache.has(filename)) return imageCache.get(filename);
    if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.get_note_image_data_url === 'function') {
      const url = await window.pywebview.api.get_note_image_data_url(filename);
      if (url) {
        imageCache.set(filename, url);
        return url;
      }
    }
    return '';
  }
  window.getTypeFlowNoteImageUrl = getNoteImageUrl;

  // =========================================================================
  // Notes Workspace Modal
  // =========================================================================
  async function loadNotes() {
    if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.get_notes === 'function') {
      notes = (await window.pywebview.api.get_notes()) || [];
    }
    renderNotesList();
  }

  function renderNotesList() {
    const listEl = document.getElementById('notes-list');
    const q = (document.getElementById('notes-search-input')?.value || '').trim();
    if (!listEl) return;

    const filtered = notes.filter(n => {
      if (!q) return true;
      const hay = [n.title || '', n.content || '', (n.tags || []).join(' ')].join(' ').toLowerCase();
      return matchesSearchMultiWord(q, hay);
    });

    if (filtered.length === 0) {
      listEl.innerHTML = `<div style="padding: 20px; text-align: center; color: var(--text-muted); font-size: 12px;">${notes.length === 0 ? 'Заметок пока нет' : 'Ничего не найдено'}</div>`;
      return;
    }

    listEl.innerHTML = '';
    filtered.forEach(n => {
      const item = document.createElement('div');
      item.className = `note-list-item${n.id === selectedNoteId ? ' selected' : ''}`;
      const tagsHtml = (n.tags || []).slice(0, 3).map(t => `<span class="note-tag-chip">${escapeHtml(t)}</span>`).join('');
      const imgCount = (n.images || []).length;
      item.innerHTML = `
        <div class="note-list-title">${escapeHtml(n.title || 'Без названия')}</div>
        <div class="note-list-meta">
          ${imgCount > 0 ? `<span class="note-img-count">${imgCount} изобр.</span>` : ''}
          ${tagsHtml}
        </div>
      `;
      item.addEventListener('click', () => selectNote(n.id));
      listEl.appendChild(item);
    });
  }

  function selectNote(id) {
    selectedNoteId = id;
    const note = notes.find(n => n.id === id) || null;
    const titleEl = document.getElementById('note-title-input');
    const tagsEl = document.getElementById('note-tags-input');
    const contentEl = document.getElementById('note-content-input');
    const delBtn = document.getElementById('btn-delete-note');

    if (note) {
      if (titleEl) titleEl.value = note.title || '';
      if (tagsEl) tagsEl.value = (note.tags || []).join(', ');
      if (contentEl) contentEl.value = note.content || '';
      draftImages = [...(note.images || [])];
      if (delBtn) delBtn.style.display = 'inline-flex';
    } else {
      if (titleEl) titleEl.value = '';
      if (tagsEl) tagsEl.value = '';
      if (contentEl) contentEl.value = '';
      draftImages = [];
      if (delBtn) delBtn.style.display = 'none';
    }
    renderNotesList();
    renderNoteImages();
  }

  async function renderNoteImages() {
    const grid = document.getElementById('note-images-grid');
    if (!grid) return;
    grid.innerHTML = '';

    if (draftImages.length === 0) {
      grid.innerHTML = '<div style="font-size: 11.5px; color: var(--text-muted); padding: 8px 4px;">Перетащите JPEG/PNG сюда, вставьте через Ctrl+V или нажмите кнопку выше.</div>';
      return;
    }

    for (let idx = 0; idx < draftImages.length; idx++) {
      const fname = draftImages[idx];
      const url = await getNoteImageUrl(fname);
      const card = document.createElement('div');
      card.className = 'note-thumb-card';
      card.innerHTML = `
        <img src="${url}" alt="Изображение" class="note-thumb-img" title="Нажмите для увеличения">
        <button type="button" class="note-thumb-del" title="Удалить изображение">×</button>
      `;
      card.querySelector('.note-thumb-img')?.addEventListener('click', () => {
        const title = document.getElementById('note-title-input')?.value || 'Заметка';
        if (url) window.openImageLightbox(url, title);
      });
      card.querySelector('.note-thumb-del')?.addEventListener('click', (e) => {
        e.stopPropagation();
        draftImages.splice(idx, 1);
        renderNoteImages();
      });
      grid.appendChild(card);
    }
  }

  async function uploadImageFile(file) {
    if (!file) return;
    const ext = (file.name || '').toLowerCase();
    const isValidType = ['image/png', 'image/jpeg', 'image/jpg'].includes(file.type) ||
      ext.endsWith('.png') || ext.endsWith('.jpg') || ext.endsWith('.jpeg');
    if (!isValidType) {
      if (typeof window.showToast === 'function') window.showToast('Поддерживаются только JPEG и PNG', 'error');
      return;
    }

    const reader = new FileReader();
    reader.onload = async (ev) => {
      const dataUrl = ev.target?.result;
      if (!dataUrl || !window.pywebview?.api?.save_note_image) return;
      try {
        const name = file.name || (file.type === 'image/png' ? 'pasted.png' : 'pasted.jpg');
        const stored = await window.pywebview.api.save_note_image(name, String(dataUrl));
        if (stored) {
          imageCache.set(stored, String(dataUrl));
          draftImages.push(stored);
          renderNoteImages();
          if (typeof window.showToast === 'function') window.showToast('Изображение добавлено', 'success');
        }
      } catch (err) {
        console.error('Save image error:', err);
        if (typeof window.showToast === 'function') window.showToast('Ошибка при сохранении изображения', 'error');
      }
    };
    reader.readAsDataURL(file);
  }

  async function saveCurrentNote() {
    const title = (document.getElementById('note-title-input')?.value || '').trim();
    const content = (document.getElementById('note-content-input')?.value || '').trim();
    const tagsRaw = document.getElementById('note-tags-input')?.value || '';
    const tags = tagsRaw.split(',').map(s => s.trim()).filter(Boolean);

    if (!title && !content && draftImages.length === 0) {
      if (typeof window.showToast === 'function') window.showToast('Заполните название, текст или добавьте картинку', 'error');
      return;
    }

    const payload = {
      id: selectedNoteId || '',
      title: title || 'Заметка без названия',
      content,
      tags,
      images: [...draftImages]
    };

    if (window.pywebview?.api?.save_note) {
      const saved = await window.pywebview.api.save_note(payload);
      await loadNotes();
      if (saved && saved.id) {
        selectNote(saved.id);
      }
      if (typeof window.showToast === 'function') window.showToast('Заметка сохранена', 'success');
    }
  }

  async function deleteCurrentNote() {
    if (!selectedNoteId) return;
    if (!confirm('Удалить выбранную заметку?')) return;
    if (window.pywebview?.api?.delete_note) {
      await window.pywebview.api.delete_note(selectedNoteId);
      selectedNoteId = null;
      await loadNotes();
      if (notes.length > 0) {
        selectNote(notes[0].id);
      } else {
        selectNote(null);
      }
      if (typeof window.showToast === 'function') window.showToast('Заметка удалена', 'info');
    }
  }

  async function openNotesModal() {
    await loadNotes();
    if (notes.length > 0 && !selectedNoteId) {
      selectNote(notes[0].id);
    } else if (selectedNoteId) {
      selectNote(selectedNoteId);
    } else {
      selectNote(null);
    }
    if (typeof window.openModal === 'function') {
      window.openModal('modal-notes');
    } else {
      document.getElementById('modal-notes')?.classList.add('open');
    }
  }

  function initNotesModule() {
    initImageLightbox();

    document.getElementById('btn-open-notes')?.addEventListener('click', openNotesModal);
    document.getElementById('btn-new-note')?.addEventListener('click', () => {
      selectNote(null);
      document.getElementById('note-title-input')?.focus();
    });
    document.getElementById('btn-save-note')?.addEventListener('click', saveCurrentNote);
    document.getElementById('btn-delete-note')?.addEventListener('click', deleteCurrentNote);
    document.getElementById('notes-search-input')?.addEventListener('input', renderNotesList);

    const fileInput = document.getElementById('note-image-file-input');
    document.getElementById('btn-note-add-image')?.addEventListener('click', () => {
      fileInput?.click();
    });
    fileInput?.addEventListener('change', (e) => {
      const files = Array.from(e.target.files || []);
      files.forEach(uploadImageFile);
      e.target.value = '';
    });

    const dropZone = document.getElementById('note-images-dropzone');
    if (dropZone) {
      dropZone.addEventListener('dragover', (e) => {
        e.preventDefault();
        dropZone.classList.add('is-drag-over');
      });
      dropZone.addEventListener('dragleave', () => {
        dropZone.classList.remove('is-drag-over');
      });
      dropZone.addEventListener('drop', (e) => {
        e.preventDefault();
        dropZone.classList.remove('is-drag-over');
        const files = Array.from(e.dataTransfer?.files || []);
        files.forEach(uploadImageFile);
      });
    }

    // Paste image from clipboard via Ctrl+V while Notes modal is open
    document.addEventListener('paste', (e) => {
      const modal = document.getElementById('modal-notes');
      if (!modal || !modal.classList.contains('open')) return;
      const items = Array.from(e.clipboardData?.items || []);
      const imgItem = items.find(it => it.type && it.type.startsWith('image/'));
      if (imgItem) {
        const file = imgItem.getAsFile();
        if (file) {
          e.preventDefault();
          uploadImageFile(file);
        }
      }
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initNotesModule);
  } else {
    initNotesModule();
  }
})();
