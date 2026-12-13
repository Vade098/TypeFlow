/**
 * TypeFlow Wails Bridge
 * Adapts window.go.main.WailsApp to window.pywebview.api
 * Supports both Main Wails window and Native Frameless PopupWindow (WebView2)
 */
(function() {
  window.__pywebview_ready = false;
  window.currentMode = 'main';

  const urlParams = new URLSearchParams(window.location.search);
  const isPopupWindow = urlParams.get('popup') === '1' || (!window.go && !window.runtime);
  const popupToken = urlParams.get('token') || '';
  window.isPopupWindow = isPopupWindow;

  function popupHeaders(extra = {}) {
    return popupToken ? Object.assign({ 'X-TypeFlow-Token': popupToken }, extra) : extra;
  }

  // Helper to convert snake_case to PascalCase
  function snakeToPascal(str) {
    if (!str) return '';
    return str.split('_').map(word => word.charAt(0).toUpperCase() + word.slice(1)).join('');
  }

  // Create proxy for window.pywebview.api
  const apiProxy = new Proxy({}, {
    get(target, prop) {
      if (typeof prop !== 'string') return undefined;

      return async function(...args) {
        if (isPopupWindow) {
          try {
            const resp = await fetch('/api/call', {
              method: 'POST',
              headers: popupHeaders({ 'Content-Type': 'application/json' }),
              body: JSON.stringify({ method: prop, args: args })
            });
            const res = await resp.json();
            if (res.error) {
              console.error(`Error calling ${prop}:`, res.error);
              throw new Error(res.error);
            }
            return res.data;
          } catch (err) {
            console.error(`Network error calling ${prop}:`, err);
            return null;
          }
        }

        // Wait until window.go.main.WailsApp is available
        const wailsApp = window.go && window.go.main && (window.go.main.WailsApp || window.go.main.App);
        if (!wailsApp) {
          console.warn('WailsApp not yet available for method:', prop);
          return null;
        }

        // Try exact name, PascalCase, and camelCase
        const pascalName = snakeToPascal(prop);
        const camelName = prop.replace(/_([a-z])/g, (_, c) => c.toUpperCase());

        let fn = wailsApp[pascalName] || wailsApp[prop] || wailsApp[camelName];
        if (typeof fn === 'function') {
          return await fn.apply(wailsApp, args);
        }

        console.error(`Method ${prop} (or ${pascalName}) not found on WailsApp`);
        return null;
      };
    }
  });

  window.pywebview = {
    api: apiProxy
  };

  const VALID_THEMES = new Set([
    'classic-dark',
    'sage-dark',
    'neutral-dark',
    'classic-light',
    'cream-light',
    'neutral-light'
  ]);

  window.normalizeTypeFlowTheme = function(theme) {
    if (theme === 'dark') return 'classic-dark';
    if (theme === 'light') return 'classic-light';
    return VALID_THEMES.has(theme) ? theme : 'classic-dark';
  };

  window.applyTypeFlowTheme = function(theme) {
    const normalized = window.normalizeTypeFlowTheme(theme);
    const mode = normalized.endsWith('-light') ? 'light' : 'dark';
    window.__typeflowTheme = normalized;
    document.documentElement.setAttribute('data-theme', normalized);
    document.documentElement.setAttribute('data-theme-mode', mode);
    const selectEl = document.getElementById('setting-theme-select');
    if (selectEl) selectEl.value = normalized;
    return normalized;
  };

  window.syncTypeFlowTheme = async function() {
    try {
      if (window.pywebview && window.pywebview.api && typeof window.pywebview.api.get_settings === 'function') {
        const s = await window.pywebview.api.get_settings();
        window.applyTypeFlowTheme(s && s.theme ? s.theme : 'classic-dark');
      }
    } catch (e) {
      console.debug('Theme sync skipped:', e);
    }
  };

  // Switch active mode view in DOM
  window.switchViewMode = function(mode, data) {
    window.currentMode = mode;
    window.syncTypeFlowTheme();

    document.querySelectorAll('.typeflow-view').forEach(el => {
      if (el.id === `view-${mode}`) {
        el.classList.add('active');
        el.classList.remove('view-as-overlay');
      } else {
        el.classList.remove('active');
        el.classList.remove('view-as-overlay');
      }
    });

    // Update custom titlebar
    const titleText = document.getElementById('titlebar-title-text');
    const badgeEl = document.getElementById('titlebar-trigger-badge');
    const btnMin = document.getElementById('titlebar-btn-min');
    const btnMax = document.getElementById('titlebar-btn-max');
    const btnClose = document.getElementById('titlebar-btn-close');

    if (mode === 'main') {
      if (titleText) titleText.textContent = 'TypeFlow';
      if (badgeEl) badgeEl.style.display = 'none';
      if (btnMin) btnMin.style.display = 'inline-flex';
      if (btnMax) btnMax.style.display = 'inline-flex';
      if (btnClose) btnClose.style.display = 'inline-flex';
      if (typeof window.loadMainData === 'function') {
        window.loadMainData();
      }
    } else if (mode === 'trigger') {
      const title = data && data.title ? data.title : 'Заполнение протокола';
      if (titleText) titleText.textContent = title;
      if (badgeEl) {
        if (data && data.trigger) {
          badgeEl.textContent = data.trigger;
          badgeEl.style.display = 'inline-block';
        } else {
          badgeEl.style.display = 'none';
        }
      }
      // Trigger mode: remove minimize button (—), keep Maximize/Restore (□) and Close (×)
      if (btnMin) btnMin.style.display = 'none';
      if (btnMax) btnMax.style.display = 'inline-flex';
      if (btnClose) btnClose.style.display = 'inline-flex';
      if (typeof window.loadTriggerForm === 'function') {
        window.loadTriggerForm(data);
      }
    } else if (mode === 'palette') {
      if (titleText) titleText.textContent = 'TypeFlow — Поиск (Alt+Space)';
      if (badgeEl) badgeEl.style.display = 'none';
      if (btnMin) btnMin.style.display = 'none';
      if (btnMax) btnMax.style.display = 'none';
      if (btnClose) btnClose.style.display = 'inline-flex';
      if (typeof window.onPaletteShown === 'function') {
        window.onPaletteShown();
      }
    } else if (mode === 'folders') {
      if (titleText) titleText.textContent = 'TypeFlow — Активность папок (Ctrl+Alt+F)';
      if (badgeEl) badgeEl.style.display = 'none';
      if (btnMin) btnMin.style.display = 'none';
      if (btnMax) btnMax.style.display = 'none';
      if (btnClose) btnClose.style.display = 'inline-flex';
      if (typeof window.onFoldersShown === 'function') {
        window.onFoldersShown(data);
      }
    } else if (mode === 'notice') {
      if (titleText) titleText.textContent = 'TypeFlow';
      if (badgeEl) badgeEl.style.display = 'none';
      if (btnMin) btnMin.style.display = 'none';
      if (btnMax) btnMax.style.display = 'none';
      if (btnClose) btnClose.style.display = 'inline-flex';
    }
  };

  function setupTitlebarControls() {
    const interactiveSelector = 'button, input, select, textarea, a, label, .titlebar-ctrl-btn, [style*="--wails-draggable: no-drag"]';

    const titlebar = document.getElementById('app-titlebar');
    if (titlebar) {
      titlebar.addEventListener('mousedown', (e) => {
        if (e.button !== 0 || e.target.closest(interactiveSelector)) {
          return;
        }
        if (isPopupWindow) {
          e.preventDefault();
          fetch('/api/window/drag', { method: 'POST', headers: popupHeaders() }).catch(() => {});
        }
      });

      titlebar.addEventListener('dblclick', (e) => {
        if (e.target.closest('.titlebar-ctrl-btn')) return;
        if (window.currentMode === 'trigger' || window.currentMode === 'main') {
          if (isPopupWindow) {
            fetch('/api/window/toggle-max', { method: 'POST', headers: popupHeaders() }).catch(() => {});
          } else if (window.runtime && window.runtime.WindowToggleMaximise) {
            window.runtime.WindowToggleMaximise();
          }
        }
      });
    }

    // Allow dragging native popup windows by non-interactive upper header areas as well
    if (isPopupWindow) {
      document.addEventListener('mousedown', (e) => {
        if (e.button !== 0) return;
        const headerArea = e.target.closest('.palette-search-bar, .folders-header, .trigger-topbar, .tf-header');
        if (!headerArea || e.target.closest(interactiveSelector)) return;
        e.preventDefault();
        fetch('/api/window/drag', { method: 'POST', headers: popupHeaders() }).catch(() => {});
      });
      document.getElementById('btn-close-notice')?.addEventListener('click', () => {
        fetch('/api/window/close', { method: 'POST', headers: popupHeaders() }).catch(() => {});
      });

      document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && window.currentMode === 'notice') {
          fetch('/api/window/close', { method: 'POST', headers: popupHeaders() }).catch(() => {});
        }
      });
    }

    document.getElementById('titlebar-btn-min')?.addEventListener('click', () => {
      if (isPopupWindow) {
        fetch('/api/window/close', { method: 'POST', headers: popupHeaders() }).catch(() => {});
      } else {
        window.pywebview?.api?.close_window('main');
      }
    });

    document.getElementById('titlebar-btn-max')?.addEventListener('click', () => {
      if (isPopupWindow) {
        fetch('/api/window/toggle-max', { method: 'POST', headers: popupHeaders() }).catch(() => {});
      } else if (window.runtime && window.runtime.WindowToggleMaximise) {
        window.runtime.WindowToggleMaximise();
      }
    });

    document.getElementById('titlebar-btn-close')?.addEventListener('click', () => {
      if (isPopupWindow) {
        if (window.currentMode === 'trigger') {
          window.pywebview?.api?.cancel_trigger_form();
        } else {
          fetch('/api/window/close', { method: 'POST', headers: popupHeaders() }).catch(() => {});
        }
      } else {
        if (window.currentMode === 'trigger') {
          window.pywebview?.api?.cancel_trigger_form();
        } else {
          window.pywebview?.api?.close_window(window.currentMode || 'main');
        }
      }
    });
  }

  // Setup bridge and listeners
  function initBridge() {
    setupTitlebarControls();

    if (isPopupWindow) {
      // In popup window: hide view-main initially so it doesn't flicker before mode switch
      const mainEl = document.getElementById('view-main');
      if (mainEl) mainEl.classList.remove('active');

      window.__pywebview_ready = true;

      // Listen for custom events dispatched from Go
      window.addEventListener('typeflow:mode', function(e) {
        if (e.detail && e.detail.mode) {
          window.switchViewMode(e.detail.mode, e.detail.data);
        }
      });

      window.addEventListener('typeflow:toast', function(e) {
        if (e.detail && e.detail.message && typeof window.showToast === 'function') {
          window.showToast(e.detail.message, e.detail.type || 'info');
        }
      });

      window.addEventListener('typeflow:settings_updated', function(e) {
        if (e.detail && e.detail.theme) {
          window.applyTypeFlowTheme(e.detail.theme);
        }
      });

      window.syncTypeFlowTheme();

      try {
        window.dispatchEvent(new CustomEvent('pywebviewready'));
      } catch (e) {
        console.error('Error dispatching pywebviewready in popup:', e);
      }
      return;
    }

    // Main Wails window: wait for Wails runtime
    function waitWails() {
      if (!window.runtime || !window.go || !window.go.main) {
        setTimeout(waitWails, 10);
        return;
      }

      window.__pywebview_ready = true;

      window.runtime.EventsOn('typeflow:mode', function(payload) {
        if (payload && payload.mode) {
          window.switchViewMode(payload.mode, payload.data);
        }
      });

      window.runtime.EventsOn('typeflow:toast', function(payload) {
        if (payload && payload.message && typeof window.showToast === 'function') {
          window.showToast(payload.message, payload.type || 'info');
        }
      });

      window.runtime.EventsOn('typeflow:settings_updated', function(payload) {
        if (payload && payload.theme) {
          window.applyTypeFlowTheme(payload.theme);
        }
      });

      window.syncTypeFlowTheme();

      try {
        window.dispatchEvent(new CustomEvent('pywebviewready'));
      } catch (e) {
        console.error('Error dispatching pywebviewready:', e);
      }
    }

    waitWails();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initBridge);
  } else {
    initBridge();
  }
})();
