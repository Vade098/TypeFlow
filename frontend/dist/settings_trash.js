/**
 * TypeFlow Settings, Hotkeys & Trash Module
 * Extracted from main.js to keep modal logic modular and maintainable.
 */
(function() {
  const U = window.TypeFlowUtils;

  function validateSettingsHotkeys() {
    const searchEl = document.getElementById('setting-hotkey-search');
    const captureEl = document.getElementById('setting-hotkey-capture');
    const foldersEl = document.getElementById('setting-hotkey-folders');
    const warnEl = document.getElementById('setting-hotkey-conflict');
    const saveBtn = document.getElementById('btn-save-settings');
    if (!searchEl || !captureEl || !foldersEl || !warnEl) return true;

    const specs = [
      { name: 'Поиск', val: searchEl.value.trim() },
      { name: 'Захват текста', val: captureEl.value.trim() },
      { name: 'Панель папок', val: foldersEl.value.trim() }
    ];

    const invalid = specs.filter(s => !U.isValidHotkeyFormat(s.val));
    if (invalid.length > 0) {
      warnEl.textContent = `Неверный формат: ${invalid.map(i => i.name).join(', ')}. Пример: Alt+Space, Ctrl+Alt+S`;
      warnEl.style.display = 'block';
      if (saveBtn) saveBtn.disabled = true;
      return false;
    }

    const seen = new Map();
    for (const s of specs) {
      const norm = U.normalizeHotkey(s.val);
      if (seen.has(norm)) {
        warnEl.textContent = `Конфликт клавиш: «${seen.get(norm)}» и «${s.name}» используют ${norm}`;
        warnEl.style.display = 'block';
        if (saveBtn) saveBtn.disabled = true;
        return false;
      }
      seen.set(norm, s.name);
    }

    warnEl.style.display = 'none';
    warnEl.textContent = '';
    if (saveBtn) saveBtn.disabled = false;
    return true;
  }

  async function openSettingsModal() {
    if (window.pywebview && window.pywebview.api) {
      const s = await window.pywebview.api.get_settings();
      if (s) {
        const pasteEl = document.getElementById('setting-paste-delay');
        const restoreEl = document.getElementById('setting-restore-delay');
        const bkEnabled = document.getElementById('setting-backup-enabled');
        const bkDays = document.getElementById('setting-backup-keep-days');
        const hkSearch = document.getElementById('setting-hotkey-search');
        const hkCapture = document.getElementById('setting-hotkey-capture');
        const hkFolders = document.getElementById('setting-hotkey-folders');
        const themeSel = document.getElementById('setting-theme-select');

        if (themeSel) {
          themeSel.value = typeof window.normalizeTypeFlowTheme === 'function'
            ? window.normalizeTypeFlowTheme(s.theme)
            : (s.theme || 'classic-dark');
        }
        if (pasteEl) pasteEl.value = s.paste_delay_ms || 15;
        if (restoreEl) restoreEl.value = s.restore_delay_ms || 120;
        if (bkEnabled) bkEnabled.checked = s.backup_enabled !== false;
        if (bkDays) bkDays.value = s.backup_keep_days > 0 ? s.backup_keep_days : 7;
        if (hkSearch) hkSearch.value = s.hotkey_search || 'Alt+Space';
        if (hkCapture) hkCapture.value = s.hotkey_capture || 'Ctrl+Alt+S';
        if (hkFolders) hkFolders.value = s.hotkey_folders || 'Ctrl+Alt+F';
      }
    }
    validateSettingsHotkeys();
    if (typeof window.openModal === 'function') {
      window.openModal('modal-settings');
    } else {
      document.getElementById('modal-settings')?.classList.add('open');
    }
  }

  async function saveSettingsFromModal() {
    if (!validateSettingsHotkeys()) return;

    const pasteDelay = parseInt(document.getElementById('setting-paste-delay')?.value, 10) || 15;
    const restoreDelay = parseInt(document.getElementById('setting-restore-delay')?.value, 10) || 120;
    const backupEnabled = !!document.getElementById('setting-backup-enabled')?.checked;
    const backupKeepDays = Math.max(1, parseInt(document.getElementById('setting-backup-keep-days')?.value, 10) || 7);
    const hotkeySearch = document.getElementById('setting-hotkey-search')?.value.trim() || 'Alt+Space';
    const hotkeyCapture = document.getElementById('setting-hotkey-capture')?.value.trim() || 'Ctrl+Alt+S';
    const hotkeyFolders = document.getElementById('setting-hotkey-folders')?.value.trim() || 'Ctrl+Alt+F';
    const rawTheme = document.getElementById('setting-theme-select')?.value || 'classic-dark';
    const theme = typeof window.normalizeTypeFlowTheme === 'function'
      ? window.normalizeTypeFlowTheme(rawTheme)
      : rawTheme;

    if (typeof window.applyTypeFlowTheme === 'function') {
      window.applyTypeFlowTheme(theme);
    }

    if (window.pywebview && window.pywebview.api) {
      const existing = (await window.pywebview.api.get_settings()) || {};
      await window.pywebview.api.save_settings(Object.assign({}, existing, {
        theme: theme,
        paste_delay_ms: pasteDelay,
        restore_delay_ms: restoreDelay,
        backup_enabled: backupEnabled,
        backup_keep_days: backupKeepDays,
        hotkey_search: hotkeySearch,
        hotkey_capture: hotkeyCapture,
        hotkey_folders: hotkeyFolders
      }));
      if (typeof window.showToast === 'function') {
        window.showToast('Настройки сохранены', 'success');
      }
    }
    if (typeof window.closeModal === 'function') {
      window.closeModal('modal-settings');
    } else {
      document.getElementById('modal-settings')?.classList.remove('open');
    }
  }

  async function renderTrashList() {
    const listEl = document.getElementById('trash-list');
    if (!listEl || !window.pywebview?.api) return;

    const items = await window.pywebview.api.get_trash() || [];
    if (items.length === 0) {
      listEl.innerHTML = '<div style="padding: 24px; text-align: center; color: var(--text-muted); font-size: 13px;">Корзина пуста</div>';
      return;
    }

    listEl.innerHTML = items.map(t => `
      <div class="trash-item" style="display:flex; justify-content:space-between; align-items:center; padding:8px 10px; border:1px solid var(--border-subtle); border-radius:var(--radius-sm); background:var(--bg-surface-2);">
        <div style="min-width:0; flex:1; padding-right:10px;">
          <div style="font-weight:500; font-size:13px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">${U.escapeHtml(t.title || 'Без названия')}</div>
          <div style="font-size:11px; color:var(--text-muted); font-family:var(--font-mono);">${t.trigger ? U.escapeHtml(t.trigger) : 'без триггера'}</div>
        </div>
        <button class="btn btn-secondary btn-sm btn-restore-trash" data-id="${U.escapeHtml(t.id)}">Восстановить</button>
      </div>
    `).join('');

    listEl.querySelectorAll('.btn-restore-trash').forEach(btn => {
      btn.addEventListener('click', async () => {
        const id = btn.getAttribute('data-id');
        if (!id) return;
        await window.pywebview.api.restore_template(id);
        if (typeof window.showToast === 'function') {
          window.showToast('Шаблон восстановлен', 'success');
        }
        await renderTrashList();
        if (typeof window.refreshAllData === 'function') {
          await window.refreshAllData();
        }
      });
    });
  }

  async function openTrashModal() {
    await renderTrashList();
    if (typeof window.openModal === 'function') {
      window.openModal('modal-trash');
    } else {
      document.getElementById('modal-trash')?.classList.add('open');
    }
  }

  function initSettingsAndTrash() {
    document.getElementById('setting-theme-select')?.addEventListener('change', (e) => {
      if (typeof window.applyTypeFlowTheme === 'function') {
        window.applyTypeFlowTheme(e.target.value);
      }
    });
    ['setting-hotkey-search', 'setting-hotkey-capture', 'setting-hotkey-folders'].forEach(id => {
      document.getElementById(id)?.addEventListener('input', validateSettingsHotkeys);
    });
    document.getElementById('btn-open-trash')?.addEventListener('click', openTrashModal);
    document.getElementById('btn-empty-trash')?.addEventListener('click', async () => {
      if (!confirm('Очистить корзину безвозвратно?')) return;
      const removed = await window.pywebview?.api?.empty_trash();
      if (typeof window.showToast === 'function') {
        window.showToast(`Удалено шаблонов: ${removed ?? 0}`, 'success');
      }
      await renderTrashList();
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initSettingsAndTrash);
  } else {
    initSettingsAndTrash();
  }

  window.TypeFlowSettings = {
    openSettingsModal,
    saveSettingsFromModal,
    openTrashModal,
    validateSettingsHotkeys
  };
})();
