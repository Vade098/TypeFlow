/**
 * TypeFlow Custom Calculator Presets & Criteria-Based Clinical Scales
 */
(function() {
  const U = window.TypeFlowUtils;
  let customCalcPresets = [];
  let customScalePresets = [];

  const BUILTIN_CRITERIA_SCALES = {
    child_pugh: {
      id: 'child_pugh',
      title: 'Child-Pugh',
      fullName: 'Шкала Чайлд-Пью (Child-Pugh)',
      badge: 'Гепатология',
      description: 'Оценка тяжести цирроза печени по 5 критериям с автоматическим определением класса A / B / C.',
      label: 'Тяжесть по Чайлд-Пью',
      prefix: 'Класс по шкале Чайлд-Пью: ',
      criteria: [
        {
          id: 'bilirubin',
          label: 'Билирубин общий',
          options: [
            { label: '< 34 мкмоль/л (1)', score: 1, output: 'билирубин < 34 мкмоль/л (1 балл)' },
            { label: '34–50 мкмоль/л (2)', score: 2, output: 'билирубин 34–50 мкмоль/л (2 балла)' },
            { label: '> 50 мкмоль/л (3)', score: 3, output: 'билирубин > 50 мкмоль/л (3 балла)' }
          ]
        },
        {
          id: 'albumin',
          label: 'Альбумин',
          options: [
            { label: '> 35 г/л (1)', score: 1, output: 'альбумин > 35 г/л (1 балл)' },
            { label: '28–35 г/л (2)', score: 2, output: 'альбумин 28–35 г/л (2 балла)' },
            { label: '< 28 г/л (3)', score: 3, output: 'альбумин < 28 г/л (3 балла)' }
          ]
        },
        {
          id: 'inr',
          label: 'МНО',
          options: [
            { label: '< 1.7 (1)', score: 1, output: 'МНО < 1.7 (1 балл)' },
            { label: '1.7–2.2 (2)', score: 2, output: 'МНО 1.7–2.2 (2 балла)' },
            { label: '> 2.2 (3)', score: 3, output: 'МНО > 2.2 (3 балла)' }
          ]
        },
        {
          id: 'ascites',
          label: 'Асцит',
          options: [
            { label: 'Нет (1)', score: 1, output: 'асцит отсутствует (1 балл)' },
            { label: 'Умеренный (2)', score: 2, output: 'умеренный асцит (2 балла)' },
            { label: 'Выраженный (3)', score: 3, output: 'выраженный асцит (3 балла)' }
          ]
        },
        {
          id: 'enceph',
          label: 'Энцефалопатия',
          options: [
            { label: 'Нет (1)', score: 1, output: 'энцефалопатия отсутствует (1 балл)' },
            { label: 'I–II ст. (2)', score: 2, output: 'энцефалопатия I–II ст. (2 балла)' },
            { label: 'III–IV ст. (3)', score: 3, output: 'энцефалопатия III–IV ст. (3 балла)' }
          ]
        }
      ],
      grade_rules: [
        { min: 5, max: 6, text: 'Класс A (компенсированный цирроз)' },
        { min: 7, max: 9, text: 'Класс B (субкомпенсированный цирроз)' },
        { min: 10, max: 15, text: 'Класс C (декомпенсированный цирроз)' }
      ]
    }
  };

  let editingCriteriaScale = null;
  let activeScaleId = null;

  function createBlankCriteriaScale() {
    return {
      id: '',
      title: 'Новая шкала',
      fullName: 'Конструктор шкалы по критериям',
      badge: 'Своя шкала',
      description: 'Врач выбирает критерии на форме, программа автоматически суммирует баллы и выводит степень.',
      label: 'Оценка по шкале',
      prefix: 'Заключение по шкале: ',
      criteria: [
        {
          id: 'c1',
          label: 'Критерий 1',
          options: [
            { label: 'Норма (0)', score: 0, output: 'критерий 1 — норма (0 баллов)' },
            { label: 'Умеренно (1)', score: 1, output: 'критерий 1 — умеренно (1 балл)' },
            { label: 'Выраженно (2)', score: 2, output: 'критерий 1 — выраженно (2 балла)' }
          ]
        }
      ],
      grade_rules: [
        { min: 0, max: 0, text: 'Без патологических изменений' },
        { min: 1, max: 2, text: 'Лёгкая / умеренная степень' },
        { min: 3, max: 99, text: 'Выраженная степень' }
      ]
    };
  }

  // ---- Calculator Presets ----
  async function refreshCalcPresetsSelect(selectEl) {
    if (!selectEl || !window.pywebview?.api?.get_calc_presets) return;
    try {
      customCalcPresets = (await window.pywebview.api.get_calc_presets()) || [];
    } catch (_) {
      customCalcPresets = [];
    }
    const prevVal = selectEl.value;
    selectEl.querySelectorAll('optgroup[data-custom-calc="1"]').forEach(el => el.remove());

    if (customCalcPresets.length > 0) {
      const grp = document.createElement('optgroup');
      grp.label = 'Мои сохранённые пресеты';
      grp.setAttribute('data-custom-calc', '1');
      customCalcPresets.forEach(p => {
        const opt = document.createElement('option');
        opt.value = p.id;
        opt.textContent = p.name || p.label || p.id;
        grp.appendChild(opt);
      });
      selectEl.appendChild(grp);
    }
    if (prevVal && Array.from(selectEl.options).some(o => o.value === prevVal)) {
      selectEl.value = prevVal;
    }
    updateCalcDeleteBtn();
  }

  function getCalcPreset(id) {
    return customCalcPresets.find(p => p.id === id) || null;
  }

  function updateCalcDeleteBtn() {
    const presetSel = document.getElementById('calc-builder-preset');
    const delBtn = document.getElementById('btn-delete-calc-preset');
    if (!presetSel || !delBtn) return;
    const isCustomSaved = customCalcPresets.some(p => p.id === presetSel.value);
    delBtn.style.display = isCustomSaved ? 'inline-flex' : 'none';
  }

  async function saveCurrentCalcAsPreset() {
    if (!window.pywebview?.api?.save_calc_preset) return;
    const label = document.getElementById('calc-builder-label')?.value.trim() || 'Калькулятор';
    const formula = document.getElementById('calc-builder-formula')?.value.trim() || '';
    if (!formula) {
      window.showToast?.('Введите формулу перед сохранением в пресеты', 'error');
      return;
    }
    const name = prompt('Название пресета калькулятора:', label);
    if (!name || !name.trim()) return;

    const preset = {
      id: '',
      name: name.trim(),
      label,
      formula,
      precision: parseInt(document.getElementById('calc-builder-precision')?.value, 10) || 1,
      unit: document.getElementById('calc-builder-unit')?.value || '',
      prefix: document.getElementById('calc-builder-prefix')?.value || '',
      suffix: document.getElementById('calc-builder-suffix')?.value || '',
      format: document.getElementById('calc-builder-format')?.value || ''
    };
    const saved = await window.pywebview.api.save_calc_preset(preset);
    const sel = document.getElementById('calc-builder-preset');
    await refreshCalcPresetsSelect(sel);
    if (sel && saved?.id) {
      sel.value = saved.id;
      updateCalcDeleteBtn();
    }
    window.showToast?.(`Пресет «${name.trim()}» сохранён`, 'success');
  }

  async function deleteSelectedCalcPreset() {
    const sel = document.getElementById('calc-builder-preset');
    if (!sel || !window.pywebview?.api?.delete_calc_preset) return;
    const id = sel.value;
    if (!customCalcPresets.some(p => p.id === id)) return;
    if (!confirm('Удалить выбранный пресет калькулятора?')) return;
    await window.pywebview.api.delete_calc_preset(id);
    sel.value = 'custom';
    await refreshCalcPresetsSelect(sel);
    window.showToast?.('Пресет удалён', 'info');
  }

  // ---- Criteria-Based Scales & Scale Presets ----
  async function loadCustomScalePresets() {
    if (!window.pywebview?.api?.get_scale_presets) return;
    try {
      customScalePresets = (await window.pywebview.api.get_scale_presets()) || [];
    } catch (_) {
      customScalePresets = [];
    }
    const listEl = document.getElementById('custom-scales-tab-list');
    if (!listEl) return;
    listEl.innerHTML = '';
    customScalePresets.forEach(sp => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'scale-tab-btn';
      btn.setAttribute('data-scale', sp.id);
      btn.innerHTML = `
        <span class="scale-tab-title">${U.escapeHtml(sp.title || sp.label || 'Шкала')}</span>
        <span class="scale-tab-desc">${U.escapeHtml(sp.badge || 'Мой пресет')}</span>
      `;
      btn.addEventListener('click', () => selectScale(sp.id));
      listEl.appendChild(btn);
    });
  }

  function getCriteriaScale(scaleId) {
    if (BUILTIN_CRITERIA_SCALES[scaleId]) {
      return JSON.parse(JSON.stringify(BUILTIN_CRITERIA_SCALES[scaleId]));
    }
    const custom = customScalePresets.find(s => s.id === scaleId);
    if (custom) {
      return {
        id: custom.id,
        title: custom.title || custom.label,
        fullName: custom.full_name || custom.title || custom.label,
        badge: custom.badge || 'Мой пресет',
        description: custom.description || 'Пользовательская шкала с авторасчётом степени.',
        label: custom.label || custom.title,
        prefix: custom.prefix || '',
        criteria: JSON.parse(JSON.stringify(custom.criteria || [])),
        grade_rules: JSON.parse(JSON.stringify(custom.grade_rules || []))
      };
    }
    if (scaleId === 'custom') {
      return createBlankCriteriaScale();
    }
    return null;
  }

  function renderCriteriaEditor() {
    const critList = document.getElementById('scale-criteria-list');
    const gradeList = document.getElementById('scale-grades-list');
    if (!critList || !gradeList || !editingCriteriaScale) return;

    critList.innerHTML = '';
    (editingCriteriaScale.criteria || []).forEach((crit, cIdx) => {
      const card = document.createElement('div');
      card.style.cssText = 'border:1px solid var(--border-subtle); border-radius:var(--radius-sm); padding:8px; background:var(--bg-surface-2);';
      card.innerHTML = `
        <div style="display:flex; gap:6px; align-items:center; margin-bottom:6px;">
          <input type="text" class="form-input crit-label-input" value="${U.escapeHtml(crit.label)}" placeholder="Название критерия" style="height:26px; font-size:11.5px; flex:1;">
          <button type="button" class="btn btn-secondary btn-sm btn-add-crit-opt" style="font-size:10.5px; height:24px; padding:0 6px;">+ Вариант</button>
          <button type="button" class="btn btn-ghost btn-sm btn-del-crit" style="color:var(--status-danger-text); height:24px; padding:0 6px;">×</button>
        </div>
        <div class="crit-opts-box" style="display:flex; flex-direction:column; gap:4px;"></div>
      `;
      card.querySelector('.crit-label-input').addEventListener('input', (e) => {
        crit.label = e.target.value;
      });
      card.querySelector('.btn-del-crit').addEventListener('click', () => {
        editingCriteriaScale.criteria.splice(cIdx, 1);
        renderCriteriaEditor();
        updateCriteriaPreview();
      });
      card.querySelector('.btn-add-crit-opt').addEventListener('click', () => {
        crit.options.push({ label: 'Вариант (1)', score: 1, output: 'вариант (1 балл)' });
        renderCriteriaEditor();
        updateCriteriaPreview();
      });

      const optsBox = card.querySelector('.crit-opts-box');
      (crit.options || []).forEach((opt, oIdx) => {
        const row = document.createElement('div');
        row.style.cssText = 'display:grid; grid-template-columns: 140px 64px 1fr 24px; gap:4px; align-items:center;';
        row.innerHTML = `
          <input type="text" class="form-input opt-lbl" value="${U.escapeHtml(opt.label)}" placeholder="Кнопка" style="height:24px; font-size:11px;">
          <input type="number" step="any" class="form-input opt-score" value="${opt.score ?? 0}" title="Баллы" style="height:24px; font-size:11px;">
          <input type="text" class="form-input opt-out" value="${U.escapeHtml(opt.output)}" placeholder="Текст в протокол" style="height:24px; font-size:11px;">
          <button type="button" class="btn btn-ghost btn-xs btn-del-opt" style="color:var(--status-danger-text);">×</button>
        `;
        row.querySelector('.opt-lbl').addEventListener('input', (e) => { opt.label = e.target.value; });
        row.querySelector('.opt-score').addEventListener('input', (e) => {
          const val = parseFloat(e.target.value) || 0;
          opt.score = val;
          if (!/\(\s*-?\d/.test(opt.label)) {
            opt.label = `${opt.label} (${val})`;
          }
          updateCriteriaPreview();
        });
        row.querySelector('.opt-out').addEventListener('input', (e) => { opt.output = e.target.value; });
        row.querySelector('.btn-del-opt').addEventListener('click', () => {
          crit.options.splice(oIdx, 1);
          renderCriteriaEditor();
          updateCriteriaPreview();
        });
        optsBox.appendChild(row);
      });
      critList.appendChild(card);
    });

    gradeList.innerHTML = '';
    (editingCriteriaScale.grade_rules || []).forEach((rule, gIdx) => {
      const row = document.createElement('div');
      row.style.cssText = 'display:grid; grid-template-columns: 70px 70px 1fr 24px; gap:6px; align-items:center;';
      row.innerHTML = `
        <input type="number" step="any" class="form-input rule-min" value="${rule.min}" placeholder="От" style="height:24px; font-size:11px;">
        <input type="number" step="any" class="form-input rule-max" value="${rule.max}" placeholder="До" style="height:24px; font-size:11px;">
        <input type="text" class="form-input rule-text" value="${U.escapeHtml(rule.text)}" placeholder="Степень / заключение" style="height:24px; font-size:11px;">
        <button type="button" class="btn btn-ghost btn-xs btn-del-rule" style="color:var(--status-danger-text);">×</button>
      `;
      row.querySelector('.rule-min').addEventListener('input', (e) => { rule.min = parseFloat(e.target.value) || 0; updateCriteriaPreview(); });
      row.querySelector('.rule-max').addEventListener('input', (e) => { rule.max = parseFloat(e.target.value) || 0; updateCriteriaPreview(); });
      row.querySelector('.rule-text').addEventListener('input', (e) => { rule.text = e.target.value; updateCriteriaPreview(); });
      row.querySelector('.btn-del-rule').addEventListener('click', () => {
        editingCriteriaScale.grade_rules.splice(gIdx, 1);
        renderCriteriaEditor();
        updateCriteriaPreview();
      });
      gradeList.appendChild(row);
    });
  }

  function updateCriteriaPreview() {
    const previewEl = document.getElementById('scale-preview-output');
    if (!previewEl || !editingCriteriaScale) return;
    const prefix = document.getElementById('scale-param-prefix')?.value || '';
    const sampleScore = (editingCriteriaScale.criteria || []).reduce((acc, c) => {
      const first = c.options && c.options[0];
      return acc + (first ? (parseFloat(first.score) || 0) : 0);
    }, 0);
    const matched = (editingCriteriaScale.grade_rules || []).find(r => sampleScore >= r.min && sampleScore <= r.max);
    const gradeStr = matched ? ` — ${matched.text}` : '';
    previewEl.innerText = `${prefix}${sampleScore} баллов${gradeStr}`;
  }

  function isCriteriaMode() {
    return editingCriteriaScale !== null;
  }

  function selectScale(scaleId) {
    activeScaleId = scaleId;
    const criteriaScale = getCriteriaScale(scaleId);
    const criteriaSection = document.getElementById('scale-criteria-section');
    const customEditor = document.getElementById('scale-custom-editor');
    const optionsGroup = document.getElementById('scale-options-group');
    const delBtn = document.getElementById('btn-delete-scale-preset');
    const saveBtn = document.getElementById('btn-save-scale-preset');

    if (criteriaScale) {
      editingCriteriaScale = criteriaScale;
      document.querySelectorAll('#scales-tab-list .scale-tab-btn').forEach(btn => {
        btn.classList.toggle('active', btn.getAttribute('data-scale') === scaleId);
      });
      document.getElementById('scale-view-title').innerText = criteriaScale.fullName;
      document.getElementById('scale-view-badge').innerText = criteriaScale.badge;
      document.getElementById('scale-view-description').innerText = criteriaScale.description;
      document.getElementById('scale-param-label').value = criteriaScale.label;
      document.getElementById('scale-param-prefix').value = criteriaScale.prefix;

      if (criteriaSection) criteriaSection.style.display = 'block';
      if (customEditor) customEditor.style.display = 'none';
      if (optionsGroup) optionsGroup.style.display = 'none';
      if (saveBtn) saveBtn.style.display = 'inline-flex';
      if (delBtn) delBtn.style.display = customScalePresets.some(s => s.id === scaleId) ? 'inline-flex' : 'none';

      renderCriteriaEditor();
      updateCriteriaPreview();
      return true;
    }

    editingCriteriaScale = null;
    if (criteriaSection) criteriaSection.style.display = 'none';
    if (optionsGroup) optionsGroup.style.display = 'block';
    if (saveBtn) saveBtn.style.display = 'none';
    if (delBtn) delBtn.style.display = 'none';
    return false;
  }

  function insertActiveCriteriaScale() {
    if (!editingCriteriaScale || typeof window.insertBlockIntoCanvas !== 'function') return false;
    const label = document.getElementById('scale-param-label')?.value.trim() || editingCriteriaScale.label;
    const prefix = document.getElementById('scale-param-prefix')?.value || '';

    const criteriaIds = [];
    (editingCriteriaScale.criteria || []).forEach(crit => {
      const critId = window.generateBlockId('crit');
      criteriaIds.push(critId);
      const opts = (crit.options || []).map(o => {
        const sc = parseFloat(o.score) || 0;
        const lbl = /\(\s*-?\d/.test(o.label) ? o.label : `${o.label} (${sc})`;
        return { label: lbl, output: o.output || lbl };
      });
      if (opts.length === 0) return;
      window.insertBlockIntoCanvas({
        id: critId,
        type: 'radio',
        label: crit.label || critId,
        prefix: '',
        suffix: '; ',
        default: opts[0].label,
        options: opts,
        required: false,
        emit: false
      });
    });

    if (criteriaIds.length === 0) {
      window.showToast?.('Добавьте хотя бы один критерий', 'error');
      return true;
    }

    const formula = criteriaIds.map(id => `${id}_num`).join(' + ');
    const calcId = window.generateBlockId('scale');
    window.insertBlockIntoCanvas({
      id: calcId,
      type: 'calc',
      label,
      preset: null,
      formula,
      precision: 0,
      unit: ' баллов',
      prefix,
      suffix: '',
      format: '',
      hide_inputs: true,
      grade_rules: (editingCriteriaScale.grade_rules || []).map(r => ({
        min: Number(r.min) || 0,
        max: Number(r.max) || 0,
        text: r.text || ''
      })),
      show_if: null,
      emit: true
    });

    window.closeModal?.('modal-scales');
    window.updateLivePreview?.();
    window.showToast?.(`Шкала «${label}» добавлена в шаблон`, 'success');
    return true;
  }

  async function saveCurrentScaleAsPreset() {
    if (!editingCriteriaScale || !window.pywebview?.api?.save_scale_preset) return;
    const label = document.getElementById('scale-param-label')?.value.trim() || editingCriteriaScale.label;
    const prefix = document.getElementById('scale-param-prefix')?.value || '';
    const title = prompt('Название пресета шкалы:', label);
    if (!title || !title.trim()) return;

    const payload = {
      id: customScalePresets.some(s => s.id === activeScaleId) ? activeScaleId : '',
      title: title.trim(),
      full_name: title.trim(),
      badge: 'Мой пресет',
      description: 'Пользовательская шкала с авторасчётом степени.',
      label,
      prefix,
      criteria: editingCriteriaScale.criteria || [],
      grade_rules: editingCriteriaScale.grade_rules || []
    };
    const saved = await window.pywebview.api.save_scale_preset(payload);
    await loadCustomScalePresets();
    if (saved?.id) selectScale(saved.id);
    window.showToast?.(`Шкала «${title.trim()}» сохранена в пресеты`, 'success');
  }

  async function deleteSelectedScalePreset() {
    if (!activeScaleId || !customScalePresets.some(s => s.id === activeScaleId)) return;
    if (!confirm('Удалить выбранный пресет шкалы?')) return;
    await window.pywebview.api.delete_scale_preset(activeScaleId);
    await loadCustomScalePresets();
    selectScale('custom');
    window.showToast?.('Пресет шкалы удалён', 'info');
  }

  function init() {
    document.getElementById('calc-builder-preset')?.addEventListener('change', updateCalcDeleteBtn);
    document.getElementById('btn-save-calc-preset')?.addEventListener('click', saveCurrentCalcAsPreset);
    document.getElementById('btn-delete-calc-preset')?.addEventListener('click', deleteSelectedCalcPreset);

    document.getElementById('btn-scale-add-criterion')?.addEventListener('click', () => {
      if (!editingCriteriaScale) return;
      const n = editingCriteriaScale.criteria.length + 1;
      editingCriteriaScale.criteria.push({
        id: `c${n}`,
        label: `Критерий ${n}`,
        options: [
          { label: 'Нет (0)', score: 0, output: `критерий ${n} — нет (0 баллов)` },
          { label: 'Есть (1)', score: 1, output: `критерий ${n} — есть (1 балл)` }
        ]
      });
      renderCriteriaEditor();
      updateCriteriaPreview();
    });

    document.getElementById('btn-scale-add-grade')?.addEventListener('click', () => {
      if (!editingCriteriaScale) return;
      editingCriteriaScale.grade_rules.push({ min: 0, max: 10, text: 'Новая степень' });
      renderCriteriaEditor();
      updateCriteriaPreview();
    });

    document.getElementById('btn-save-scale-preset')?.addEventListener('click', saveCurrentScaleAsPreset);
    document.getElementById('btn-delete-scale-preset')?.addEventListener('click', deleteSelectedScalePreset);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }

  window.TypeFlowPresets = {
    refreshCalcPresetsSelect,
    getCalcPreset,
    updateCalcDeleteBtn,
    loadCustomScalePresets,
    selectScale,
    isCriteriaMode,
    insertActiveCriteriaScale
  };
})();
