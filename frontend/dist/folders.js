/**
 * TypeFlow Quick Folders Switcher Controller (Ctrl+Alt+F)
 */
(function() {
  let folders = [];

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

  function getDescendantFolderIds(folderId) {
    const descendants = new Set();
    function findChildren(pid) {
      folders.forEach(f => {
        if (f && f.parent_id === pid && !descendants.has(f.id)) {
          descendants.add(f.id);
          findChildren(f.id);
        }
      });
    }
    findChildren(folderId);
    return descendants;
  }

  function buildFolderTree(list) {
    if (!Array.isArray(list)) return [];
    const byParent = {};
    const byId = {};
    list.forEach(f => {
      if (!f || !f.id) return;
      byId[f.id] = f;
      const p = (f.parent_id && f.parent_id !== '') ? f.parent_id : '__root__';
      if (!byParent[p]) byParent[p] = [];
      byParent[p].push(f);
    });

    Object.keys(byParent).forEach(p => {
      byParent[p].sort((a, b) => (a.sort_order - b.sort_order) || (a.name || '').localeCompare(b.name || ''));
    });

    const result = [];
    const visited = new Set();
    function traverse(parentId, depth) {
      const children = byParent[parentId] || [];
      children.forEach(c => {
        if (!visited.has(c.id)) {
          visited.add(c.id);
          result.push({ folder: c, depth: depth });
          traverse(c.id, depth + 1);
        }
      });
    }
    traverse('__root__', 0);

    list.forEach(f => {
      if (f && f.id && !visited.has(f.id)) {
        visited.add(f.id);
        result.push({ folder: f, depth: 0 });
      }
    });

    return result;
  }

  async function loadFolders() {
    try {
      const wailsApp = window.go && window.go.main && (window.go.main.WailsApp || window.go.main.App);
      if (wailsApp && typeof wailsApp.GetFolders === 'function') {
        const res = await wailsApp.GetFolders();
        if (Array.isArray(res) && res.length > 0) folders = res;
      } else if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.get_folders === 'function') {
        const res = await window.pywebview.api.get_folders();
        if (Array.isArray(res) && res.length > 0) folders = res;
      }
    } catch (e) {
      console.error('loadFolders error:', e);
    }
    if ((!Array.isArray(folders) || folders.length === 0) && window.allFolders && Array.isArray(window.allFolders) && window.allFolders.length > 0) {
      folders = window.allFolders;
    }
    renderFolderList();
  }

  function renderFolderList() {
    const container = document.getElementById('folders-list-container');
    if (!container) return;
    container.innerHTML = '';

    if (!Array.isArray(folders) || folders.length === 0) {
      container.innerHTML = `
        <div style="padding: 24px; text-align: center; color: var(--text-muted); font-size: 13px;">
          Папки не найдены или загружаются...
        </div>
      `;
      return;
    }

    const items = buildFolderTree(folders);
    items.forEach(({ folder: f, depth }) => {
      const row = document.createElement('div');
      row.className = 'folder-toggle-row';
      row.style.paddingLeft = `${depth * 18 + 12}px`;
      row.innerHTML = `
        <div style="display: flex; align-items: center; gap: 8px;">
          <span data-icon="folder" data-icon-folder-id="${f.id}" style="color: ${f.enabled ? 'var(--accent-primary)' : 'var(--text-muted)'};"></span>
          <span style="font-weight: ${depth === 0 ? '600' : '500'}; font-size: 13px;">${escapeHtml(f.name)}</span>
        </div>
        <label class="switch">
          <input type="checkbox" class="folder-switch-input" data-folder-id="${f.id}" ${f.enabled ? 'checked' : ''}>
          <span class="slider"></span>
        </label>
      `;

      const input = row.querySelector('.folder-switch-input');
      input.addEventListener('change', async (e) => {
        const enabled = e.target.checked;

        // 1. Instantly cascade checked state to all descendants in DOM & local data
        const targetIds = getDescendantFolderIds(f.id);
        targetIds.add(f.id);

        targetIds.forEach(id => {
          const item = folders.find(x => x && x.id === id);
          if (item) item.enabled = enabled;
          const chk = container.querySelector(`input[data-folder-id="${id}"]`);
          if (chk) chk.checked = enabled;
          const icon = container.querySelector(`[data-icon-folder-id="${id}"]`);
          if (icon) icon.style.color = enabled ? 'var(--accent-primary)' : 'var(--text-muted)';
        });

        // 2. Call backend ToggleFolder
        if (window.pywebview && window.pywebview.api) {
          await window.pywebview.api.toggle_folder(f.id, enabled);
        }

        // 3. Keep main tree in sync if open
        if (typeof window.loadMainData === 'function') {
          window.loadMainData();
        }
      });

      container.appendChild(row);
    });

    renderIcons();
  }

  async function toggleAll(enable) {
    const container = document.getElementById('folders-list-container');
    folders.forEach(f => {
      const lower = (f.name || '').trim().toLowerCase();
      if (lower !== 'входящие' && lower !== 'inbox') {
        f.enabled = enable;
        if (container) {
          const chk = container.querySelector(`input[data-folder-id="${f.id}"]`);
          if (chk) chk.checked = enable;
          const icon = container.querySelector(`[data-icon-folder-id="${f.id}"]`);
          if (icon) icon.style.color = enable ? 'var(--accent-primary)' : 'var(--text-muted)';
        }
      }
    });

    if (window.pywebview && window.pywebview.api) {
      await window.pywebview.api.toggle_all_folders(enable);
    }
    if (typeof window.loadMainData === 'function') {
      window.loadMainData();
    }
  }

  async function closeFoldersWindow() {
    if (window.pywebview && window.pywebview.api) {
      await window.pywebview.api.close_window('folders');
    }
  }

  // Window focus/show hook
  window.onFoldersShown = function(initialFolders) {
    if (Array.isArray(initialFolders) && initialFolders.length > 0) {
      folders = initialFolders;
      renderFolderList();
    }
    loadFolders();
  };
  window.loadFolders = loadFolders;

  document.addEventListener('DOMContentLoaded', () => {
    renderIcons();
    document.getElementById('btn-close-folders')?.addEventListener('click', closeFoldersWindow);
    document.getElementById('btn-enable-all')?.addEventListener('click', () => toggleAll(true));
    document.getElementById('btn-disable-all')?.addEventListener('click', () => toggleAll(false));

    window.addEventListener('keydown', (e) => {
      if (window.currentMode && window.currentMode !== 'folders') return;
      if (e.key === 'Escape') {
        e.preventDefault();
        closeFoldersWindow();
      }
    });
  });

  window.addEventListener('pywebviewready', () => {
    renderIcons();
    loadFolders();
  });

  // Listen for bi-directional folder updates
  window.addEventListener('typeflow:folders_updated', (e) => {
    if (Array.isArray(e.detail) && e.detail.length > 0) {
      folders = e.detail;
      renderFolderList();
    }
  });
})();
