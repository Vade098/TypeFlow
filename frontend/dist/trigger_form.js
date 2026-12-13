/**
 * TypeFlow Trigger Form Controller
 * Manages dynamic protocol form, matrix deselect, show_if conditions,
 * real-time calc evaluation, and live diff line-flash preview.
 */
(function() {
let currentTemplate = null;
let formValues = {};
let previousPreviewLines = [];
let currentTheme = 'dark';
let previewLayout = 'right'; // 'right', 'bottom', 'hidden'
let previewWidth = 420;
let previewHeight = 240;
let isListenersInitialized = false;

const CALC_PRESET_VARS = {
  nascet: [
    { id: 'd_stenosis', label: 'Остаточный просвет d', default: '1.4', unit: 'мм' },
    { id: 'd_normal', label: 'Нормальный просвет D', default: '7.0', unit: 'мм' }
  ],
  ellipsoid_cm: [
    { id: 'a', label: 'Размер A', default: '4.5', unit: 'см' },
    { id: 'b', label: 'Размер B', default: '2.0', unit: 'см' },
    { id: 'c', label: 'Размер C', default: '1.8', unit: 'см' }
  ],
  ellipsoid_mm: [
    { id: 'a', label: 'Размер A', default: '45', unit: 'мм' },
    { id: 'b', label: 'Размер B', default: '20', unit: 'мм' },
    { id: 'c', label: 'Размер C', default: '18', unit: 'мм' }
  ],
  bmi: [
    { id: 'weight', label: 'Вес', default: '75', unit: 'кг' },
    { id: 'height', label: 'Рост', default: '178', unit: 'см' }
  ],
  adrenal_apw: [
    { id: 'enhanced', label: 'Портальная (E)', default: '95', unit: 'HU' },
    { id: 'delayed', label: 'Отсроченная (D)', default: '45', unit: 'HU' },
    { id: 'unenhanced', label: 'Нативная (U)', default: '25', unit: 'HU' }
  ],
  adrenal_rpw: [
    { id: 'enhanced', label: 'Портальная (E)', default: '95', unit: 'HU' },
    { id: 'delayed', label: 'Отсроченная (D)', default: '45', unit: 'HU' }
  ],
  recist: [
    { id: 'lesions', label: 'Диаметры очагов', default: '15, 22, 10', unit: 'мм' }
  ]
};

function getKnownTagVariableIds(blocks, excludeBlockId = null) {
  const ids = new Set();
  (blocks || []).forEach(x => {
    if (!x || !x.id || x.id === excludeBlockId) return;
    if (x.type === 'input') {
      ids.add(x.id);
    } else if (x.type === 'radio') {
      ids.add(x.id);
      ids.add(`${x.id}_num`);
      ids.add(`${x.id}_count`);
    } else if (x.type === 'matrix_checkbox' || x.type === 'matrix_radio') {
      ids.add(`${x.id}_count`);
      ids.add(`${x.id}_rows_count`);
      ids.add(`${x.id}_sum`);
      (x.cols || []).forEach((_, idx) => {
        ids.add(`${x.id}_col_${idx + 1}_count`);
      });
    } else if (x.type === 'calc') {
      ids.add(x.id);
      ids.add(`${x.id}_raw`);
      ids.add(`${x.id}_num`);
    }
  });
  return ids;
}

function getCalcVariables(b, existingInputIds) {
  let vars = [];
  if (b.preset && CALC_PRESET_VARS[b.preset]) {
    vars = CALC_PRESET_VARS[b.preset];
  } else if (b.formula) {
    const reserved = new Set(['round', 'min', 'max', 'abs', 'sqrt', 'pi']);
    const seen = new Set();
    const matches = b.formula.match(/\{?([a-zA-Z_][a-zA-Z0-9_]*)\}?/g) || [];
    matches.forEach(m => {
      const id = m.replace(/[{}]/g, '');
      if (!reserved.has(id.toLowerCase()) && !seen.has(id)) {
        seen.add(id);
        vars.push({ id, label: id, default: '', unit: '' });
      }
    });
  }
  if (!existingInputIds) return vars;
  return vars.filter(v => !existingInputIds.has(v.id));
}

// Escape HTML helper (delegates to shared utils.js)
const escapeHtml = window.TypeFlowUtils.escapeHtml;

// Icon Renderer
function renderIcons() {
  document.querySelectorAll('[data-icon]').forEach(el => {
    const iconName = el.getAttribute('data-icon');
    if (window.icons && window.icons[iconName]) {
      el.innerHTML = window.icons[iconName];
    }
  });
}

function showToast(message, type = 'info') {
  const container = document.getElementById('toast-container');
  if (!container) return;
  const toast = document.createElement('div');
  toast.className = 'toast';
  const icon = type === 'success' ? window.icons.check : (type === 'error' ? window.icons.x : window.icons.sparkles);
  toast.innerHTML = `<span>${icon}</span><span>${escapeHtml(message)}</span>`;
  container.appendChild(toast);
  setTimeout(() => {
    toast.style.opacity = '0';
    toast.style.transition = 'opacity 0.25s ease';
    setTimeout(() => toast.remove(), 260);
  }, 2200);
}

// Auto-time format helper: 1331 -> 13:31, 13 31 -> 13:31, 930 -> 09:30, 9 30 -> 09:30
function formatAutoTime(val) {
  const s = String(val).trim();
  if (!s) return '';
  if (s.includes(':')) {
    const parts = s.split(':');
    if (parts.length === 2 && parts.every(p => /^\d+$/.test(p.trim()))) {
      return `${String(parseInt(parts[0], 10)).padStart(2, '0')}:${String(parseInt(parts[1], 10)).padStart(2, '0')}`;
    }
    return s;
  }
  if (s.includes(' ')) {
    const parts = s.split(/\s+/);
    if (parts.length === 2 && parts.every(p => /^\d+$/.test(p))) {
      const h = String(parseInt(parts[0], 10)).padStart(2, '0');
      const m = String(parseInt(parts[1], 10)).padStart(2, '0');
      return `${h}:${m}`;
    }
  }
  const digits = s.replace(/\D/g, '');
  if (digits.length === 4) {
    return `${digits.slice(0, 2)}:${digits.slice(2)}`;
  } else if (digits.length === 3) {
    return `0${digits.slice(0, 1)}:${digits.slice(1)}`;
  }
  return val;
}

function parseConditionNumber(val) {
  if (val === undefined || val === null || val === '') return NaN;
  if (typeof val === 'number') return Number.isFinite(val) ? val : NaN;
  const s = String(val).trim().replace(',', '.').replace(/\s+/g, '');
  if (s === '') return NaN;
  const n = Number(s);
  return Number.isFinite(n) ? n : NaN;
}

function resolveConditionNumeric(fieldId, values) {
  const keys = [`${fieldId}_raw`, `${fieldId}_num`, fieldId, `${fieldId}_label`, `${fieldId}_selected`];
  for (const k of keys) {
    const n = parseConditionNumber(values[k]);
    if (!Number.isNaN(n)) return n;
  }
  return NaN;
}

// Check show_if condition
function checkCondition(block, values) {
  const showIf = block.show_if;
  if (!showIf || !showIf.field_id) return true;

  const op = String(showIf.operator || '').toLowerCase().trim();
  if (op === 'range') {
    const num = resolveConditionNumeric(showIf.field_id, values);
    if (Number.isNaN(num)) return false;
    const hasMin = showIf.min !== undefined && showIf.min !== null && showIf.min !== '';
    const hasMax = showIf.max !== undefined && showIf.max !== null && showIf.max !== '';
    if (!hasMin && !hasMax) return false;
    let minVal = hasMin ? parseConditionNumber(showIf.min) : -Infinity;
    let maxVal = hasMax ? parseConditionNumber(showIf.max) : Infinity;
    if (Number.isNaN(minVal) || Number.isNaN(maxVal)) return false;
    if (minVal > maxVal) [minVal, maxVal] = [maxVal, minVal];
    return num >= minVal && num <= maxVal;
  }

  if (op === 'eq' || op === 'gt' || op === 'lt' || op === 'gte' || op === 'lte') {
    const num = resolveConditionNumeric(showIf.field_id, values);
    if (Number.isNaN(num)) return false;
    const target = parseConditionNumber(showIf.equals !== undefined && showIf.equals !== '' ? showIf.equals : showIf.min);
    if (Number.isNaN(target)) return false;
    switch (op) {
      case 'eq': return Math.abs(num - target) < 1e-9;
      case 'gt': return num > target;
      case 'lt': return num < target;
      case 'gte': return num >= target;
      case 'lte': return num <= target;
    }
  }

  const actual = values[showIf.field_id];
  const raw = values[`${showIf.field_id}_raw`];
  const expected = showIf.equals;

  if (typeof expected === 'boolean') {
    return Boolean(actual) === expected;
  }
  if (Array.isArray(expected)) {
    return expected.includes(actual) || expected.map(String).includes(String(actual));
  }
  const expNum = parseConditionNumber(expected);
  const actNum = raw !== undefined ? parseConditionNumber(raw) : parseConditionNumber(actual);
  if (!Number.isNaN(expNum) && !Number.isNaN(actNum)) {
    return Math.abs(actNum - expNum) < 1e-9;
  }
  return String(actual ?? '').trim() === String(expected ?? '').trim();
}

// Initialize Trigger Form with template data
async function loadTemplateData(tpl) {
  // Always completely clear previous DOM of fields and preview before rendering new template
  const container = document.getElementById('form-fields-container');
  if (container) container.innerHTML = '';
  const previewBox = document.getElementById('live-preview-box');
  if (previewBox) previewBox.innerHTML = '';
  formValues = {};

  if (!tpl) {
    if (window.pywebview && window.pywebview.api) {
      tpl = await window.pywebview.api.get_current_trigger_template();
    }
  }
  if (!tpl) return;

  currentTemplate = tpl;

  // Header Title & Trigger (if elements exist)
  const titleEl = document.getElementById('form-template-title');
  if (titleEl) titleEl.innerText = tpl.title || 'Протокол';
  const trigEl = document.getElementById('form-template-trigger');
  if (trigEl) {
    if (tpl.trigger) {
      trigEl.style.display = 'inline-block';
      trigEl.innerText = tpl.trigger;
    } else {
      trigEl.style.display = 'none';
    }
  }

  // Populate default values
  (tpl.blocks || []).forEach(b => {
    if (b.type === 'input') {
      formValues[b.id] = b.default ?? '';
    } else if (b.type === 'radio') {
      formValues[b.id] = '';
    } else if (b.type === 'matrix_checkbox') {
      formValues[b.id] = {};
      (b.rows || []).forEach(r => {
        formValues[b.id][r] = [];
      });
    } else if (b.type === 'matrix_radio') {
      formValues[b.id] = {};
      (b.rows || []).forEach(r => {
        formValues[b.id][r] = '';
      });
    } else if (b.type === 'date') {
      formValues[b.id] = '';
    } else if (b.type === 'calc') {
      formValues[b.id] = '';
      const existingInputs = getKnownTagVariableIds(tpl.blocks || [], b.id);
      getCalcVariables(b, existingInputs).forEach(v => {
        if (formValues[v.id] === undefined) {
          formValues[v.id] = v.default ?? '';
        }
      });
    }
  });

  renderFormUI();
  await updateCalculations();
  await updateLivePreview();
  autoFocusFirstField();
}

// Render dynamic Form UI
function renderFormUI() {
  const container = document.getElementById('form-fields-container');
  if (!container || !currentTemplate) return;
  container.innerHTML = '';

  const blocks = currentTemplate.blocks || [];

  blocks.forEach(b => {
    // Only render interactive blocks or text blocks that act as section titles
    if (b.type === 'text') {
      const textTrim = (b.content || '').trim();
      const isHeader = /^(\d+\.|\b(Описание|Заключение|Протокол|Цель)\b)/i.test(textTrim) ||
                       (textTrim.length > 2 && textTrim.length < 50 && textTrim === textTrim.toUpperCase() && !textTrim.startsWith('.') && !textTrim.startsWith('мЗв'));
      if (isHeader) {
        const titleEl = document.createElement('div');
        titleEl.className = 'form-section-title';
        titleEl.innerText = textTrim.replace(/[\n\r]+/g, ' ');
        container.appendChild(titleEl);
      }
      return;
    }

    if (b.type === 'date') {
      // Date preview item
      return;
    }

    const blockCard = document.createElement('div');
    blockCard.className = 'form-group block-control-wrapper';
    blockCard.id = `block-wrapper-${b.id}`;
    blockCard.setAttribute('data-block-id', b.id);

    // If block has show_if, wrap in conditional block
    if (b.show_if) {
      blockCard.classList.add('conditional-block');
      blockCard.setAttribute('data-parent-field', b.show_if.field_id);
    }

    if (b.type === 'input') {
      const isRequired = Boolean(b.required);
      blockCard.innerHTML = `
        <div class="form-label-row" style="display: flex; justify-content: space-between; align-items: center;">
          <label class="form-label">
            ${escapeHtml(b.label || 'Поле')}
            ${isRequired ? '<span class="required-star">*</span>' : ''}
          </label>
          ${b.input_type === 'number' ? `
            <label style="display: flex; align-items: center; gap: 4px; font-size: 11px; color: var(--text-muted); cursor: pointer; font-weight: normal;" title="Не вставлять это число в итоговый протокол">
              <input type="checkbox" class="toggle-hide-emit" ${b.emit === false ? 'checked' : ''}>
              <span>Скрыть в протоколе</span>
            </label>
          ` : ''}
        </div>
        <div class="form-input-wrapper">
          ${b.prefix ? `<div class="form-input-prefix">${escapeHtml(b.prefix)}</div>` : ''}
          <input
            type="${b.input_type === 'number' ? 'number' : 'text'}"
            step="any"
            class="form-input ${b.prefix ? 'has-prefix' : ''} ${b.suffix ? 'has-suffix' : ''}"
            value="${escapeHtml(formValues[b.id] ?? '')}"
            ${isRequired ? 'required' : ''}
            autocomplete="off"
          >
          ${b.suffix ? `<div class="form-input-suffix">${escapeHtml(b.suffix)}</div>` : ''}
        </div>
      `;

      const hideEmitToggle = blockCard.querySelector('.toggle-hide-emit');
      if (hideEmitToggle) {
        hideEmitToggle.addEventListener('change', async (e) => {
          b.emit = !e.target.checked;
          await updateLivePreview(b.id);
        });
      }

      const inputEl = blockCard.querySelector('input.form-input');
      inputEl.addEventListener('input', async (e) => {
        let val = e.target.value;
        if (b.auto_time_format) {
          const trimmed = val.trim();
          if (trimmed.length === 4 && /^\d{4}$/.test(trimmed)) {
            val = formatAutoTime(trimmed);
            e.target.value = val;
          } else if (trimmed.includes(' ')) {
            const parts = trimmed.split(/\s+/);
            if (parts.length === 2 && parts.every(p => /^\d+$/.test(p)) && (parts[1].length >= 2 || parts[0].length >= 2)) {
              val = formatAutoTime(trimmed);
              e.target.value = val;
            }
          }
        }
        formValues[b.id] = val;
        inputEl.classList.remove('is-invalid');
        await onFieldChanged(b.id);
      });

      inputEl.addEventListener('blur', async (e) => {
        if (b.auto_time_format && e.target.value) {
          const formatted = formatAutoTime(e.target.value);
          if (formatted !== e.target.value) {
            e.target.value = formatted;
            formValues[b.id] = formatted;
            await onFieldChanged(b.id);
          }
        }
      });
    }

    else if (b.type === 'radio') {
      blockCard.classList.add('block-collapsible');
      blockCard.innerHTML = `
        <div class="form-label-row block-collapsible-header" style="display: flex; align-items: center; gap: 6px;">
          <span class="block-collapse-chevron" data-icon="chevronDown"></span>
          <label class="form-label" style="cursor: pointer; margin: 0;">${escapeHtml(b.label || 'Выберите вариант')}</label>
        </div>
        <div class="radio-options-list block-collapsible-body" id="radio-group-${b.id}"></div>
      `;

      blockCard.querySelector('.block-collapsible-header')?.addEventListener('click', () => {
        blockCard.classList.toggle('is-collapsed');
      });

      const listEl = blockCard.querySelector('.radio-options-list');
      const optionRows = [];
      const syncRadioOptionStates = () => {
        const curVal = formValues[b.id] || '';
        const hasSelection = curVal !== '';
        optionRows.forEach(({ opt: rowOpt, optEl, cb }) => {
          const isThisSelected = hasSelection && (curVal === rowOpt.label || curVal === rowOpt.output);
          const isLocked = hasSelection && !isThisSelected;
          cb.checked = isThisSelected;
          cb.disabled = isLocked;
          optEl.classList.toggle('selected', isThisSelected);
          optEl.classList.toggle('is-disabled', isLocked);
        });
      };

      (b.options || []).forEach((opt) => {
        const optEl = document.createElement('label');
        optEl.className = 'radio-option-item';
        optEl.innerHTML = `
          <input type="checkbox" class="custom-checkbox" value="${escapeHtml(opt.label)}">
          <div class="radio-option-text">${escapeHtml(opt.label)}</div>
        `;
        const cb = optEl.querySelector('input.custom-checkbox');
        optionRows.push({ opt, optEl, cb });

        cb.addEventListener('change', async () => {
          if (cb.checked) {
            formValues[b.id] = opt.label;
          } else {
            formValues[b.id] = '';
          }
          syncRadioOptionStates();
          await onFieldChanged(b.id);
        });

        listEl.appendChild(optEl);
      });
      syncRadioOptionStates();
    }

    else if (b.type === 'matrix_checkbox') {
      blockCard.classList.add('block-collapsible');
      blockCard.innerHTML = `
        <div class="form-label-row block-collapsible-header" style="display: flex; align-items: center; gap: 6px;">
          <span class="block-collapse-chevron" data-icon="chevronDown"></span>
          <label class="form-label" style="cursor: pointer; margin: 0;">${escapeHtml(b.label || 'Матрица параметров')}</label>
        </div>
        <div class="matrix-container block-collapsible-body">
          <table class="matrix-table">
            <thead>
              <tr>
                <th class="matrix-row-title-th">Анатомическая зона</th>
                ${(b.cols || []).map(c => `<th>${escapeHtml(c)}</th>`).join('')}
              </tr>
            </thead>
            <tbody id="matrix-body-${b.id}"></tbody>
          </table>
        </div>
      `;

      blockCard.querySelector('.block-collapsible-header')?.addEventListener('click', () => {
        blockCard.classList.toggle('is-collapsed');
      });

      const tbody = blockCard.querySelector('tbody');
      (b.rows || []).forEach(row => {
        const tr = document.createElement('tr');
        tr.innerHTML = `<td class="matrix-row-title-td">${escapeHtml(row)}</td>`;

        (b.cols || []).forEach(col => {
          const selectedList = formValues[b.id]?.[row] || [];
          const isChecked = selectedList.includes(col);

          const td = document.createElement('td');
          td.className = `matrix-cell-clickable ${isChecked ? 'is-selected' : ''}`;
          td.innerHTML = `<input type="checkbox" class="custom-checkbox" ${isChecked ? 'checked' : ''}>`;

          td.addEventListener('click', async (e) => {
            if (e.target.tagName !== 'INPUT') {
              const cb = td.querySelector('input');
              cb.checked = !cb.checked;
            }
            const cbChecked = td.querySelector('input').checked;
            if (cbChecked) {
              td.classList.add('is-selected');
              if (!formValues[b.id][row]) formValues[b.id][row] = [];
              if (!formValues[b.id][row].includes(col)) formValues[b.id][row].push(col);
            } else {
              td.classList.remove('is-selected');
              if (formValues[b.id][row]) {
                formValues[b.id][row] = formValues[b.id][row].filter(c => c !== col);
              }
            }
            await onFieldChanged(b.id);
          });

          tr.appendChild(td);
        });

        tbody.appendChild(tr);
      });
    }

    else if (b.type === 'matrix_radio') {
      blockCard.classList.add('block-collapsible');
      blockCard.innerHTML = `
        <div class="form-label-row block-collapsible-header" style="display: flex; align-items: center; gap: 6px;">
          <span class="block-collapse-chevron" data-icon="chevronDown"></span>
          <label class="form-label" style="cursor: pointer; margin: 0;">${escapeHtml(b.label || 'Матрица выбора')}</label>
        </div>
        <div class="matrix-container block-collapsible-body">
          <table class="matrix-table">
            <thead>
              <tr>
                <th class="matrix-row-title-th">Анатомическая зона</th>
                ${(b.cols || []).map(c => `<th>${escapeHtml(c)}</th>`).join('')}
              </tr>
            </thead>
            <tbody id="matrix-body-${b.id}"></tbody>
          </table>
        </div>
      `;

      blockCard.querySelector('.block-collapsible-header')?.addEventListener('click', () => {
        blockCard.classList.toggle('is-collapsed');
      });

      const tbody = blockCard.querySelector('tbody');
      (b.rows || []).forEach(row => {
        const tr = document.createElement('tr');
        tr.innerHTML = `<td class="matrix-row-title-td">${escapeHtml(row)}</td>`;

        (b.cols || []).forEach(col => {
          const isSelected = formValues[b.id]?.[row] === col;

          const td = document.createElement('td');
          td.className = `matrix-cell-clickable ${isSelected ? 'is-selected' : ''}`;
          td.innerHTML = `<input type="radio" name="mradio_${escapeHtml(b.id)}_${escapeHtml(row)}" class="custom-radio" ${isSelected ? 'checked' : ''}>`;

          // STRICT REQUIREMENT: "в matrix_radio повторный клик снимает выбор"
          td.addEventListener('click', async (e) => {
            const currentSelected = formValues[b.id]?.[row];
            if (currentSelected === col) {
              // Deselect on repeat click
              formValues[b.id][row] = '';
              tr.querySelectorAll('td.matrix-cell-clickable').forEach(cell => {
                cell.classList.remove('is-selected');
                const radio = cell.querySelector('input');
                if (radio) radio.checked = false;
              });
            } else {
              // Select this column
              formValues[b.id][row] = col;
              tr.querySelectorAll('td.matrix-cell-clickable').forEach(cell => {
                cell.classList.remove('is-selected');
                const radio = cell.querySelector('input');
                if (radio) radio.checked = false;
              });
              td.classList.add('is-selected');
              td.querySelector('input').checked = true;
            }
            await onFieldChanged(b.id);
          });

          tr.appendChild(td);
        });

        tbody.appendChild(tr);
      });
    }

    else if (b.type === 'calc') {
      const existingInputs = getKnownTagVariableIds(currentTemplate.blocks || [], b.id);
      const calcVars = getCalcVariables(b, existingInputs);
      const inputsHtml = calcVars.length > 0 ? `
        <div class="calc-widget-inputs">
          ${calcVars.map(v => `
            <div class="calc-var-field">
              <label class="calc-var-label">${escapeHtml(v.label)}${v.unit ? ` (${escapeHtml(v.unit)})` : ''}</label>
              <input
                type="${v.id === 'lesions' ? 'text' : 'number'}"
                step="any"
                class="form-input calc-var-input"
                data-var-id="${escapeHtml(v.id)}"
                value="${escapeHtml(formValues[v.id] ?? v.default ?? '')}"
                autocomplete="off"
              >
            </div>
          `).join('')}
        </div>
      ` : '';

      blockCard.classList.add('block-collapsible');
      blockCard.innerHTML = `
        <div class="calc-widget calc-widget-column" id="calc-box-${b.id}">
          <div class="calc-widget-header block-collapsible-header">
            <div class="calc-widget-info">
              <div class="calc-widget-title">
                <span class="block-collapse-chevron" data-icon="chevronDown"></span>
                <span data-icon="calculator" style="color: var(--accent-primary);"></span>
                <span>${escapeHtml(b.label || b.prefix || 'Расчетный показатель')}</span>
              </div>
              <div class="calc-widget-formula">${escapeHtml(b.preset ? `Пресет: ${b.preset}` : (b.formula || ''))}</div>
            </div>
            <div class="calc-widget-result" id="calc-val-${b.id}">0.00</div>
          </div>
          <div class="block-collapsible-body">
            ${inputsHtml}
            <div class="calc-widget-footer">
              <label class="calc-hide-toggle" title="Вставлять в протокол только итоговый результат без введённых чисел">
                <input type="checkbox" class="calc-hide-inputs-checkbox" ${b.hide_inputs ? 'checked' : ''}>
                <span>Скрыть числа в готовом протоколе</span>
              </label>
            </div>
          </div>
        </div>
      `;

      blockCard.querySelector('.block-collapsible-header')?.addEventListener('click', () => {
        blockCard.classList.toggle('is-collapsed');
      });

      let calcDebounceTimer = null;
      blockCard.querySelectorAll('.calc-var-input').forEach(inp => {
        const commitCalcInput = async () => {
          if (calcDebounceTimer) {
            clearTimeout(calcDebounceTimer);
            calcDebounceTimer = null;
          }
          const varId = inp.getAttribute('data-var-id');
          formValues[varId] = inp.value;
          await onFieldChanged(b.id);
        };
        inp.addEventListener('input', (e) => {
          const varId = inp.getAttribute('data-var-id');
          formValues[varId] = e.target.value;
          if (calcDebounceTimer) clearTimeout(calcDebounceTimer);
          calcDebounceTimer = setTimeout(commitCalcInput, 450);
        });
        inp.addEventListener('change', commitCalcInput);
        inp.addEventListener('blur', commitCalcInput);
      });

      const hideChk = blockCard.querySelector('.calc-hide-inputs-checkbox');
      if (hideChk) {
        hideChk.addEventListener('change', async (e) => {
          b.hide_inputs = e.target.checked;
          await updateLivePreview(b.id);
        });
      }
    }

    container.appendChild(blockCard);
  });

  renderIcons();
  updateConditionalVisibility();
}

// Auto-focus first empty required field or first input field
function autoFocusFirstField() {
  setTimeout(() => {
    const container = document.getElementById('form-fields-container');
    if (!container) return;

    // 1. First empty required input that is visible
    const requiredInputs = container.querySelectorAll('input.form-input[required]');
    for (const input of requiredInputs) {
      const wrapper = input.closest('.block-control-wrapper');
      if (wrapper && wrapper.classList.contains('conditional-block') && !wrapper.classList.contains('is-visible')) {
        continue;
      }
      if (!input.value.trim()) {
        input.focus();
        input.select();
        return;
      }
    }

    // 2. Otherwise first text/number input that is visible
    const allInputs = container.querySelectorAll('input.form-input:not([disabled])');
    for (const input of allInputs) {
      const wrapper = input.closest('.block-control-wrapper');
      if (wrapper && wrapper.classList.contains('conditional-block') && !wrapper.classList.contains('is-visible')) {
        continue;
      }
      input.focus();
      input.select();
      return;
    }
  }, 60);
}

// Evaluate show_if conditions and smoothly toggle visibility
function updateConditionalVisibility() {
  if (!currentTemplate) return;
  (currentTemplate.blocks || []).forEach(b => {
    if (b.show_if) {
      const card = document.getElementById(`block-wrapper-${b.id}`);
      if (card) {
        const visible = checkCondition(b, formValues);
        if (visible) {
          card.classList.add('is-visible');
        } else {
          card.classList.remove('is-visible');
        }
      }
    }
  });
}

// Evaluate calculations for calc blocks
async function updateCalculations() {
  if (!currentTemplate) return;
  const blocks = currentTemplate.blocks || [];

  for (const b of blocks) {
    if (b.type === 'calc') {
      const target = b.preset || b.formula;
      if (!target) continue;

      if (window.pywebview && window.pywebview.api) {
        try {
          let res = null;
          if (typeof window.pywebview.api.calculate_template_field === 'function') {
            res = await window.pywebview.api.calculate_template_field(blocks, target, formValues, b.precision ?? 2);
          }
          if (!res) {
            res = await window.pywebview.api.calculate_field(target, formValues, b.precision ?? 2);
          }
          const valEl = document.getElementById(`calc-val-${b.id}`);
          if (valEl && res) {
            valEl.innerText = `${res.formatted}${b.unit || ''}`;
          }
          if (res) {
            formValues[b.id] = `${b.prefix || ''}${res.formatted}${b.unit || ''}`;
            formValues[`${b.id}_num`] = res.formatted;
            formValues[`${b.id}_raw`] = res.numeric;
          }
        } catch (err) {
          console.error('Calculation error for', b.id, err);
        }
      }
    }
  }
}

// Handle field change event
async function onFieldChanged(changedBlockId) {
  await updateCalculations();
  updateConditionalVisibility();
  await updateLivePreview(changedBlockId);
}

// Update live preview and perform diff line flash animation
async function updateLivePreview(triggeredBlockId = null) {
  if (!currentTemplate) return;
  if (!window.pywebview || !window.pywebview.api) return;

  try {
    const rendered = await window.pywebview.api.render_template_preview(currentTemplate.blocks, formValues);
    const counterEl = document.getElementById('form-preview-counter');
    if (counterEl) counterEl.innerText = `${window.TypeFlowUtils.stripRichTags(rendered).length} симв.`;

    const box = document.getElementById('live-preview-box');
    if (!box) return;

    const newLines = rendered.split('\n');
    box.innerHTML = '';

    newLines.forEach((lineText, idx) => {
      const lineDiv = document.createElement('div');
      lineDiv.className = 'preview-line';
      lineDiv.innerHTML = lineText ? window.TypeFlowUtils.renderSafeRichHtml(lineText) : '&nbsp;';

      // Highlight line if it differs from previous render
      const prevLine = previousPreviewLines[idx];
      const isChanged = prevLine !== undefined && prevLine !== lineText;
      if (isChanged) {
        lineDiv.classList.add('line-flash');
      }

      box.appendChild(lineDiv);
    });

    previousPreviewLines = [...newLines];
  } catch (err) {
    console.error('Error rendering live preview:', err);
  }
}

// Validate required fields
function validateForm() {
  if (!currentTemplate) return true;
  let isValid = true;
  let firstInvalid = null;

  (currentTemplate.blocks || []).forEach(b => {
    if (b.type === 'input' && b.required) {
      if (checkCondition(b, formValues)) {
        const val = formValues[b.id];
        const isEmpty = val === undefined || val === null || String(val).trim() === '';
        const card = document.getElementById(`block-wrapper-${b.id}`);
        const inputEl = card ? card.querySelector('input.form-input') : null;
        if (isEmpty) {
          isValid = false;
          if (inputEl) {
            inputEl.classList.add('is-invalid');
            if (!firstInvalid) firstInvalid = inputEl;
          }
        } else {
          if (inputEl) inputEl.classList.remove('is-invalid');
        }
      }
    }
  });

  if (!isValid && firstInvalid) {
    firstInvalid.scrollIntoView({ behavior: 'smooth', block: 'center' });
    firstInvalid.focus();
    showToast('Пожалуйста, заполните обязательные поля (*)', 'error');
  }

  return isValid;
}

// Submit & Insert (Ctrl+Enter)
async function submitAndInsert() {
  if (!validateForm()) return;

  if (window.pywebview && window.pywebview.api) {
    const rendered = await window.pywebview.api.render_template_preview(currentTemplate.blocks, formValues);
    currentTemplate = null;
    await window.pywebview.api.submit_trigger_form(rendered);
  }
}

// Copy text to clipboard
async function copyFormText() {
  if (!currentTemplate) return;
  if (window.pywebview && window.pywebview.api) {
    const rendered = await window.pywebview.api.render_template_preview(currentTemplate.blocks, formValues);
    await window.pywebview.api.copy_to_clipboard(rendered);
    showToast('Протокол скопирован в буфер обмена', 'success');
  }
}

// Reset to norm (Ctrl+R)
async function resetToNorm() {
  if (!currentTemplate) return;
  (currentTemplate.blocks || []).forEach(b => {
    if (b.type === 'input') {
      formValues[b.id] = b.default ?? '';
      const card = document.getElementById(`block-wrapper-${b.id}`);
      const inputEl = card ? card.querySelector('input.form-input') : null;
      if (inputEl) inputEl.value = b.default ?? '';
    } else if (b.type === 'radio') {
      formValues[b.id] = '';
    } else if (b.type === 'matrix_checkbox') {
      formValues[b.id] = {};
      (b.rows || []).forEach(r => formValues[b.id][r] = []);
    } else if (b.type === 'matrix_radio') {
      formValues[b.id] = {};
      (b.rows || []).forEach(r => formValues[b.id][r] = '');
    }
  });

  renderFormUI();
  await updateCalculations();
  await updateLivePreview();
  showToast('Поля сброшены к нормальным значениям', 'info');
}

// Cancel & Close (Esc)
async function cancelForm() {
  currentTemplate = null;
  if (window.pywebview && window.pywebview.api) {
    await window.pywebview.api.cancel_trigger_form();
  }
}

// Theme handling
async function toggleTheme() {
  const active = document.documentElement.getAttribute('data-theme') || currentTheme || 'dark';
  currentTheme = active === 'dark' ? 'light' : 'dark';
  if (typeof window.applyTypeFlowTheme === 'function') {
    window.applyTypeFlowTheme(currentTheme);
  } else {
    document.documentElement.setAttribute('data-theme', currentTheme);
    const icon = document.getElementById('form-theme-icon');
    if (icon) {
      icon.setAttribute('data-icon', currentTheme === 'dark' ? 'sun' : 'moon');
      renderIcons();
    }
  }
  if (window.pywebview && window.pywebview.api) {
    try {
      const settings = (await window.pywebview.api.get_settings()) || {};
      settings.theme = currentTheme;
      await window.pywebview.api.save_settings(settings);
    } catch (e) {
      console.debug('Error saving theme from form:', e);
    }
  }
}

// Preview Layout Management (Right, Bottom, Hidden)
async function loadPreviewSettings() {
  if (window.pywebview && window.pywebview.api) {
    try {
      const settings = await window.pywebview.api.get_settings();
      if (settings) {
        if (settings.form_preview_mode && ['right', 'bottom', 'hidden'].includes(settings.form_preview_mode)) {
          previewLayout = settings.form_preview_mode;
        }
        if (typeof settings.form_preview_width === 'number' && settings.form_preview_width >= 250) {
          previewWidth = settings.form_preview_width;
        }
        if (typeof settings.form_preview_height === 'number' && settings.form_preview_height >= 100) {
          previewHeight = settings.form_preview_height;
        }
      }
    } catch (e) {
      console.debug('Error loading preview settings:', e);
    }
  }
  applyPreviewLayout(previewLayout, false);
}

async function savePreviewSettings() {
  if (window.pywebview && window.pywebview.api) {
    try {
      const settings = (await window.pywebview.api.get_settings()) || {};
      settings.form_preview_mode = previewLayout;
      settings.form_preview_width = previewWidth;
      settings.form_preview_height = previewHeight;
      await window.pywebview.api.save_settings(settings);
    } catch (e) {
      console.debug('Error saving preview settings:', e);
    }
  }
}

function applyPreviewLayout(mode, shouldSave = true) {
  previewLayout = mode;
  const splitView = document.getElementById('form-split-view');
  const previewPane = document.getElementById('form-preview-pane');
  const btnShowPreview = document.getElementById('btn-show-preview');

  if (!splitView || !previewPane) return;

  splitView.classList.remove('layout-right', 'layout-bottom', 'layout-hidden');
  splitView.classList.add(`layout-${mode}`);

  // Update layout button states in header
  document.querySelectorAll('.btn-layout-opt').forEach(btn => {
    btn.classList.toggle('active', btn.getAttribute('data-layout') === mode);
  });

  if (mode === 'hidden') {
    if (btnShowPreview) btnShowPreview.style.display = 'inline-flex';
    previewPane.style.width = '';
    previewPane.style.height = '';
  } else {
    if (btnShowPreview) btnShowPreview.style.display = 'none';
    if (mode === 'bottom') {
      previewPane.style.width = '100%';
      previewPane.style.height = `${previewHeight}px`;
    } else {
      previewPane.style.height = '100%';
      previewPane.style.width = `${previewWidth}px`;
    }
  }

  if (shouldSave) {
    savePreviewSettings();
  }
}

function initResizer() {
  const resizer = document.getElementById('trigger-preview-resizer');
  const previewPane = document.getElementById('form-preview-pane');
  if (!resizer || !previewPane) return;

  let isDragging = false;
  let startX = 0;
  let startY = 0;
  let startWidth = 0;
  let startHeight = 0;

  resizer.addEventListener('mousedown', (e) => {
    if (previewLayout === 'hidden') return;
    e.preventDefault();
    isDragging = true;
    startX = e.clientX;
    startY = e.clientY;
    startWidth = previewPane.offsetWidth;
    startHeight = previewPane.offsetHeight;

    resizer.classList.add('is-dragging');
    document.body.style.cursor = previewLayout === 'bottom' ? 'row-resize' : 'col-resize';
    document.body.style.userSelect = 'none';

    function onMouseMove(moveEvent) {
      if (!isDragging) return;
      if (previewLayout === 'bottom') {
        const deltaY = startY - moveEvent.clientY;
        const newH = Math.max(100, Math.min(window.innerHeight - 150, startHeight + deltaY));
        previewHeight = Math.round(newH);
        previewPane.style.height = `${previewHeight}px`;
      } else if (previewLayout === 'right') {
        const deltaX = startX - moveEvent.clientX;
        const newW = Math.max(250, Math.min(window.innerWidth - 300, startWidth + deltaX));
        previewWidth = Math.round(newW);
        previewPane.style.width = `${previewWidth}px`;
      }
    }

    function onMouseUp() {
      if (!isDragging) return;
      isDragging = false;
      resizer.classList.remove('is-dragging');
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
      window.removeEventListener('mousemove', onMouseMove);
      window.removeEventListener('mouseup', onMouseUp);
      savePreviewSettings();
    }

    window.addEventListener('mousemove', onMouseMove);
    window.addEventListener('mouseup', onMouseUp);
  });
}

// Listeners Setup
function initListeners() {
  document.getElementById('btn-insert-form')?.addEventListener('click', submitAndInsert);
  document.getElementById('btn-copy-form-text')?.addEventListener('click', copyFormText);
  document.getElementById('btn-reset-norm')?.addEventListener('click', resetToNorm);
  document.getElementById('btn-close-form')?.addEventListener('click', cancelForm);
  document.getElementById('btn-form-theme')?.addEventListener('click', toggleTheme);
  document.getElementById('btn-expand-all-blocks')?.addEventListener('click', () => {
    document.querySelectorAll('#form-fields-container .block-collapsible').forEach(el => el.classList.remove('is-collapsed'));
  });
  document.getElementById('btn-collapse-all-blocks')?.addEventListener('click', () => {
    document.querySelectorAll('#form-fields-container .block-collapsible').forEach(el => el.classList.add('is-collapsed'));
  });

  // Layout switcher buttons
  document.querySelectorAll('.btn-layout-opt').forEach(btn => {
    btn.addEventListener('click', () => {
      const mode = btn.getAttribute('data-layout');
      if (mode) applyPreviewLayout(mode, true);
    });
  });

  document.getElementById('btn-show-preview')?.addEventListener('click', () => {
    applyPreviewLayout('right', true);
  });

  initResizer();

  // Global Keybindings: Enter (submit), Shift+Enter (textarea newline), Esc (cancel), Ctrl+R (reset)
  window.addEventListener('keydown', async (e) => {
    if (window.currentMode && window.currentMode !== 'trigger') return;

    if (e.code === 'Escape' || e.key === 'Escape') {
      e.preventDefault();
      cancelForm();
      return;
    }

    if ((e.code === 'KeyR' || e.key === 'r' || e.key === 'R') && (e.ctrlKey || e.metaKey) && !e.altKey) {
      e.preventDefault();
      resetToNorm();
      return;
    }

    if (e.code === 'Enter' || e.code === 'NumpadEnter' || e.key === 'Enter') {
      const target = e.target;
      const isTextArea = target && target.tagName === 'TEXTAREA';
      if (isTextArea && e.shiftKey) {
        // Shift+Enter inserts newline in textarea
        return;
      }
      e.preventDefault();
      if (target && target.classList && target.classList.contains('calc-var-input')) {
        const varId = target.getAttribute('data-var-id');
        if (varId) formValues[varId] = target.value;
        await updateCalculations();
        updateConditionalVisibility();
      }
      submitAndInsert();
    }
  });
}

// Sync helper
async function syncTriggerTemplate() {
  if (!window.pywebview || !window.pywebview.api) return;
  try {
    const tpl = await window.pywebview.api.get_current_trigger_template();
    if (tpl) {
      if (currentTemplate && currentTemplate.id === tpl.id) {
        return;
      }
      await loadTemplateData(tpl);
    }
  } catch (err) {
    console.error('Error syncing trigger template:', err);
  }
}

// Entry Points
window.initTriggerForm = async function(tpl) {
  if (tpl) {
    await loadTemplateData(tpl);
  }
};

window.loadTriggerForm = loadTemplateData;

window.addEventListener('pywebviewready', async () => {
  renderIcons();
  if (!isListenersInitialized) {
    initListeners();
    isListenersInitialized = true;
  }
  await loadPreviewSettings();
});

document.addEventListener('DOMContentLoaded', () => {
  renderIcons();
  if (!isListenersInitialized) {
    initListeners();
    isListenersInitialized = true;
  }
});
})();
