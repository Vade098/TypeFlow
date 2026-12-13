/**
 * TypeFlow Main Window Controller
 * Strict technical UI, zero emojis, pywebview API binding.
 */
(function() {
// State
let folders = [];
let templates = [];
let selectedTemplateId = null;
let currentTheme = 'classic-dark';
let isPaused = false;
let folderCollapsedState = {};
let folderCollapsedInitialized = false;
let draggedTreeItem = null;

// Shared utilities from utils.js
const {
  EN_RU,
  RU_EN,
  escapeHtml,
  stripRichTags,
  renderSafeRichHtml,
  convertLayout,
  matchesSearchMultiWord,
  matchesSearch,
  formatAutoTime
} = window.TypeFlowUtils;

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

function templateMatchesSearch(query, t) {
  if (!query || !query.trim()) return true;
  const index = buildTemplateSearchIndex(t);
  return matchesSearchMultiWord(query, index);
}

// Icon Injection Helper
function renderIcons() {
  document.querySelectorAll('[data-icon]').forEach(el => {
    const iconName = el.getAttribute('data-icon');
    if (window.icons && window.icons[iconName]) {
      el.innerHTML = window.icons[iconName];
    }
  });
}

// Toast helper
function showToast(message, type = 'info') {
  window.showToast = showToast;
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

// Theme handling
function applyTheme(theme) {
  const normalized = (typeof window.applyTypeFlowTheme === 'function')
    ? window.applyTypeFlowTheme(theme)
    : (theme || 'classic-dark');
  currentTheme = normalized;
}

// Status handling
function updateStatusUI(paused) {
  isPaused = paused;
  const pill = document.getElementById('status-pill');
  const text = document.getElementById('status-text');
  if (pill && text) {
    if (isPaused) {
      pill.className = 'status-pill paused';
      text.innerText = 'Перехват на паузе';
    } else {
      pill.className = 'status-pill active';
      text.innerText = 'Перехват активен';
    }
  }
}

async function togglePause() {
  if (window.pywebview && window.pywebview.api) {
    const newPaused = await window.pywebview.api.toggle_pause();
    updateStatusUI(newPaused);
    showToast(newPaused ? 'Перехват триггеров приостановлен' : 'Перехват триггеров возобновлен', newPaused ? 'info' : 'success');
  }
}

// Load initial data
async function loadData() {
  if (!window.pywebview || !window.pywebview.api) {
    console.log('pywebview API not ready yet.');
    return;
  }
  try {
    const res = await window.pywebview.api.get_initial_data();
    folders = res.folders || [];
    templates = res.templates || [];
    if (!folderCollapsedInitialized) {
      folderCollapsedInitialized = true;
      folders.forEach(f => {
        if (f && f.collapsed_by_default) {
          folderCollapsedState[f.id] = true;
        }
      });
    }
    isPaused = res.status ? res.status.is_paused : false;
    updateStatusUI(isPaused);

    if (res.settings && res.settings.theme) {
      applyTheme(res.settings.theme);
    }

    renderTree();

    // Select first template by default if available
    if (templates.length > 0 && !selectedTemplateId) {
      selectTemplate(templates[0].id);
    }
  } catch (err) {
    console.error('Error loading data:', err);
  }
}

// ============================================================================
// Clinical Scales & Classifications Catalog
// ============================================================================
const CLINICAL_SCALES = {
  lirads: {
    id: 'lirads',
    title: 'LI-RADS (v2018)',
    fullName: 'LI-RADS (Liver Imaging Reporting and Data System)',
    badge: 'КТ / МРТ печени',
    description: 'Стандартизированная классификация образований печени у пациентов группы риска ГЦК (цирроз, гепатит B).',
    label: 'Категория LI-RADS',
    prefix: 'Заключение по шкале LI-RADS: ',
    suffix: '',
    options: [
      { label: 'LR-1', output: 'LR-1 (достоверно доброкачественное образование)' },
      { label: 'LR-2', output: 'LR-2 (вероятно доброкачественное образование)' },
      { label: 'LR-3', output: 'LR-3 (промежуточная вероятность малигнизации)' },
      { label: 'LR-4', output: 'LR-4 (высокая вероятность ГЦК)' },
      { label: 'LR-5', output: 'LR-5 (достоверно гепатоцеллюлярный рак, ГЦК)' },
      { label: 'LR-M', output: 'LR-M (злокачественное, не специфичное для ГЦК, подозрение на холангиокарциному)' },
      { label: 'LR-TIV', output: 'LR-TIV (опухолевый тромбоз в просвете сосуда)' },
      { label: 'LR-TR', output: 'LR-TR (оценка жизнеспособности опухоли после лечения)' }
    ]
  },
  hinchey: {
    id: 'hinchey',
    title: 'Hinchey (Хинчи)',
    fullName: 'Классификация дивертикулита по Hinchey (модификация Wasvary)',
    badge: 'КТ / Хирургия',
    description: 'Оценка степени тяжести острого дивертикулита ободочной кишки и определение хирургической тактики.',
    label: 'Стадия по Hinchey',
    prefix: 'КТ-картина острого дивертикулита: ',
    suffix: '',
    options: [
      { label: 'Стадия 0', output: 'стадия 0 по Hinchey (клинически легкий дивертикулит, изолированное утолщение стенки кишки)' },
      { label: 'Стадия Ia', output: 'стадия Ia по Hinchey (периколическое воспаление / флегмона, инфильтрация клетчатки без абсцесса)' },
      { label: 'Стадия Ib', output: 'стадия Ib по Hinchey (периколический или брыжеечный абсцесс диаметром до 4-5 см)' },
      { label: 'Стадия II', output: 'стадия II по Hinchey (тазовый, позадибрюшинный или отдаленный интраабдоминальный абсцесс)' },
      { label: 'Стадия III', output: 'стадия III по Hinchey (генерализованный гнойный перитонит)' },
      { label: 'Стадия IV', output: 'стадия IV по Hinchey (каловый перитонит при перфорации стенки кишки)' }
    ]
  },
  pirads: {
    id: 'pirads',
    title: 'PI-RADS (v2.1)',
    fullName: 'PI-RADS v2.1 (Prostate Imaging Reporting and Data System)',
    badge: 'МРТ предстательной железы',
    description: 'Стандартизированная оценка вероятности клинически значимого рака простаты по данным мпМРТ.',
    label: 'Категория PI-RADS',
    prefix: 'Категория по шкале PI-RADS v2.1: ',
    suffix: '',
    options: [
      { label: 'PI-RADS 1', output: 'PI-RADS 1 (клинически значимый рак крайне маловероятен)' },
      { label: 'PI-RADS 2', output: 'PI-RADS 2 (клинически значимый рак маловероятен)' },
      { label: 'PI-RADS 3', output: 'PI-RADS 3 (промежуточная вероятность клинически значимого рака)' },
      { label: 'PI-RADS 4', output: 'PI-RADS 4 (клинически значимый рак вероятен, рекомендована биопсия)' },
      { label: 'PI-RADS 5', output: 'PI-RADS 5 (клинически значимый рак крайне вероятен, высокий риск экстракапсулярной инвазии)' }
    ]
  },
  tirads: {
    id: 'tirads',
    title: 'TI-RADS (ACR)',
    fullName: 'ACR TI-RADS (Thyroid Imaging, Reporting and Data System)',
    badge: 'УЗИ щитовидной железы',
    description: 'Балльная система стратификации риска злокачественности узлов щитовидной железы и показаний к ТАБ.',
    label: 'Категория TI-RADS',
    prefix: 'Категория по шкале ACR TI-RADS: ',
    suffix: '',
    options: [
      { label: 'TR 1 (0 б.)', output: 'ACR TI-RADS 1 (0 баллов - доброкачественное образование, ТАБ не показана)' },
      { label: 'TR 2 (2 б.)', output: 'ACR TI-RADS 2 (2 балла - неподозрительное образование, ТАБ не показана)' },
      { label: 'TR 3 (3 б.)', output: 'ACR TI-RADS 3 (3 балла - сомнительное образование, наблюдение от 1.5 см, ТАБ от 2.5 см)' },
      { label: 'TR 4 (4-6 б.)', output: 'ACR TI-RADS 4 (4-6 баллов - умеренно подозрительное образование, наблюдение от 1.0 см, ТАБ от 1.5 см)' },
      { label: 'TR 5 (>=7 б.)', output: 'ACR TI-RADS 5 (>=7 баллов - высокоподозрительное образование, наблюдение от 0.5 см, ТАБ от 1.0 см)' }
    ]
  },
  bosniak: {
    id: 'bosniak',
    title: 'Bosniak (v2019)',
    fullName: 'Классификация кистозных образований почек Bosniak v2019',
    badge: 'КТ / МРТ почек',
    description: 'Оценка риска малигнизации кист почек по данным КТ/МРТ и определение лечебной тактики.',
    label: 'Категория Bosniak',
    prefix: 'Категория кистозного образования по Bosniak v2019: ',
    suffix: '',
    options: [
      { label: 'Категория I', output: 'Bosniak I (простая доброкачественная киста с тонкой стенкой без перегородок, риск <1%)' },
      { label: 'Категория II', output: 'Bosniak II (доброкачественная киста с тонкими перегородками <1 мм или тонкими кальцинатами, риск <1%)' },
      { label: 'Категория IIF', output: 'Bosniak IIF (минимально подозрительная киста, показан КТ/МРТ-контроль через 6-12 мес, риск ~5%)' },
      { label: 'Категория III', output: 'Bosniak III (неопределенная кистозная масса с накапливающими контраст перегородками, риск ~50%, показана резекция)' },
      { label: 'Категория IV', output: 'Bosniak IV (злокачественное кистозное новообразование с солидным компонентом, риск ~90%, показана резекция)' }
    ]
  },
  aspects: {
    id: 'aspects',
    title: 'ASPECTS',
    fullName: 'Шкала ASPECTS (Alberta Stroke Program Early CT Score)',
    badge: 'КТ головного мозга',
    description: '10-балльная шкала ранних ишемических изменений в бассейне средней мозговой артерии (СМА).',
    label: 'Оценка по шкале ASPECTS',
    prefix: 'Оценка по шкале ASPECTS: ',
    suffix: '',
    options: [
      { label: '10 баллов', output: '10 баллов (ранних ишемических изменений в бассейне СМА не выявлено)' },
      { label: '9 баллов', output: '9 баллов (ранние ишемические изменения в 1 топографической зоне СМА)' },
      { label: '8 баллов', output: '8 баллов (ранние ишемические изменения в 2 топографических зонах СМА)' },
      { label: '7 баллов', output: '7 баллов (умеренные ранние ишемические изменения в бассейне СМА)' },
      { label: '6 баллов', output: '6 баллов (пограничные изменения, кандидат на реперфузионную терапию)' },
      { label: '<= 5 баллов', output: '<=5 баллов (обширный ишемический инфаркт в бассейне СМА)' }
    ]
  },
  custom: {
    id: 'custom',
    title: 'Своя шкала',
    fullName: 'Пользовательская клиническая шкала',
    badge: 'Конструктор',
    description: 'Соберите собственную медицинскую классификацию или шкалу с индивидуальными формулировками.',
    label: 'Клиническая шкала',
    prefix: 'Оценка по шкале: ',
    suffix: '',
    options: [
      { label: 'Ступень 1', output: 'первая степень клинических изменений' },
      { label: 'Ступень 2', output: 'вторая степень клинических изменений' },
      { label: 'Ступень 3', output: 'третья степень клинических изменений' }
    ]
  }
};

// ============================================================================
// Calculator Presets Configuration
// ============================================================================
const CALC_PRESETS_CONFIG = {
  nascet: {
    label: 'NASCET %',
    formula: '((d_normal - d_stenosis) / d_normal) * 100',
    unit: '%',
    precision: 1,
    vars: [
      { id: 'd_stenosis', label: 'Остаточный просвет d', default: '1.4', unit: 'мм' },
      { id: 'd_normal', label: 'Нормальный просвет D', default: '7.0', unit: 'мм' }
    ],
    helper: 'Критерии NASCET: процент стеноза = ((D_норма - d_стеноз) / D_норма) * 100.'
  },
  ellipsoid_cm: {
    label: 'Объём эллипсоида (см³)',
    formula: '(pi / 6) * a * b * c',
    unit: ' см³',
    precision: 2,
    vars: [
      { id: 'a', label: 'Размер A (длина)', default: '4.5', unit: 'см' },
      { id: 'b', label: 'Размер B (ширина)', default: '2.0', unit: 'см' },
      { id: 'c', label: 'Размер C (толщина)', default: '1.8', unit: 'см' }
    ],
    helper: 'Формула объёма эллипсоида: V = (π / 6) * A * B * C (~0.523 * A * B * C).'
  },
  ellipsoid_mm: {
    label: 'Объём эллипсоида (см³)',
    formula: '(pi / 6) * a * b * c / 1000',
    unit: ' см³',
    precision: 2,
    vars: [
      { id: 'a', label: 'Размер A', default: '45', unit: 'мм' },
      { id: 'b', label: 'Размер B', default: '20', unit: 'мм' },
      { id: 'c', label: 'Размер C', default: '18', unit: 'мм' }
    ],
    helper: 'Формула объёма эллипсоида из миллиметров в кубические сантиметры (делится на 1000).'
  },
  bmi: {
    label: 'ИМТ',
    formula: 'weight / ((height / 100) ** 2)',
    unit: ' кг/м²',
    precision: 1,
    vars: [
      { id: 'weight', label: 'Вес', default: '75', unit: 'кг' },
      { id: 'height', label: 'Рост', default: '178', unit: 'см' }
    ],
    helper: 'Индекс массы тела: вес (кг) / рост в квадрате (м).'
  },
  adrenal_apw: {
    label: 'КТ APW %',
    formula: '((enhanced - delayed) / (enhanced - unenhanced)) * 100',
    unit: '%',
    precision: 1,
    vars: [
      { id: 'enhanced', label: 'Портальная плотность (E)', default: '95', unit: 'HU' },
      { id: 'delayed', label: 'Отсроченная плотность (D)', default: '45', unit: 'HU' },
      { id: 'unenhanced', label: 'Нативная плотность (U)', default: '25', unit: 'HU' }
    ],
    helper: 'Абсолютное процентное вымывание контраста (APW): >60% характерно для аденомы надпочечника.'
  },
  adrenal_rpw: {
    label: 'КТ RPW %',
    formula: '((enhanced - delayed) / enhanced) * 100',
    unit: '%',
    precision: 1,
    vars: [
      { id: 'enhanced', label: 'Портальная плотность (E)', default: '95', unit: 'HU' },
      { id: 'delayed', label: 'Отсроченная плотность (D)', default: '45', unit: 'HU' }
    ],
    helper: 'Относительное процентное вымывание контраста (RPW): >40% характерно для аденомы надпочечника.'
  },
  recist: {
    label: 'Сумма диаметров (RECIST 1.1)',
    formula: 'd1 + d2',
    unit: ' мм',
    precision: 1,
    vars: [
      { id: 'd1', label: 'Очаг 1', default: '24', unit: 'мм' },
      { id: 'd2', label: 'Очаг 2', default: '18', unit: 'мм' }
    ],
    helper: 'Критерии RECIST 1.1: сумма наибольших диаметров таргетных очагов поражения.'
  },
  custom: {
    label: 'Расчётный показатель',
    formula: '',
    unit: '',
    precision: 1,
    vars: [
      { id: 'x', label: 'Переменная x', default: '10', unit: '' }
    ],
    helper: 'Введите математическое выражение с использованием переменных, операторов (+ - * / **) и функций round, min, max, abs, sqrt, pi.'
  }
};

// ============================================================================
// Context Menu & Sidebar Management State
// ============================================================================
let contextMenuTarget = { type: null, id: null };
let targetActionFolderId = null;
let targetActionTemplateId = null;

function showContextMenu(e, type, id) {
  if (e && e.preventDefault) {
    e.preventDefault();
    e.stopPropagation();
  }
  contextMenuTarget = { type, id };

  const menu = document.getElementById('tree-context-menu');
  if (!menu) return;

  if (type === 'folder') {
    const f = folders.find(fold => fold.id === id);
    const fName = f ? f.name : 'папка';
    menu.innerHTML = `
      <div class="context-menu-item" data-action="cm-new-subfolder">
        <span class="btn-icon-slot" data-icon="folder"></span>
        <span>Создать подпапку</span>
      </div>
      <div class="context-menu-item" data-action="cm-new-template">
        <span class="btn-icon-slot" data-icon="plus"></span>
        <span>Создать шаблон в папке</span>
      </div>
      <div class="context-menu-item" data-action="cm-rename-folder">
        <span class="btn-icon-slot" data-icon="type"></span>
        <span>Переименовать</span>
      </div>
      <div class="context-menu-item" data-action="cm-folder-trigger-key">
        <span class="btn-icon-slot" data-icon="command"></span>
        <span>Клавиша триггера для папки...</span>
      </div>
      <div class="context-menu-item" data-action="cm-toggle-collapsed-default">
        <span class="btn-icon-slot" data-icon="${f && f.collapsed_by_default ? 'check' : 'chevronsUp'}"></span>
        <span>${f && f.collapsed_by_default ? 'Всегда сворачивать при старте ✓' : 'Всегда сворачивать при старте'}</span>
      </div>
      <div class="context-menu-divider"></div>
      <div class="context-menu-item danger" data-action="cm-delete-folder">
        <span class="btn-icon-slot" data-icon="trash" style="color: var(--status-danger-text);"></span>
        <span style="color: var(--status-danger-text);">Удалить папку...</span>
      </div>
    `;
  } else if (type === 'template') {
    const t = templates.find(tpl => tpl.id === id);
    menu.innerHTML = `
      <div class="context-menu-item" data-action="cm-rename-template">
        <span class="btn-icon-slot" data-icon="type"></span>
        <span>Переименовать</span>
      </div>
      <div class="context-menu-item" data-action="cm-duplicate-template">
        <span class="btn-icon-slot" data-icon="copy"></span>
        <span>Дублировать шаблон</span>
      </div>
      <div class="context-menu-item" data-action="cm-move-template">
        <span class="btn-icon-slot" data-icon="folder"></span>
        <span>Переместить в папку...</span>
      </div>
      <div class="context-menu-divider"></div>
      <div class="context-menu-item danger" data-action="cm-delete-template">
        <span class="btn-icon-slot" data-icon="trash" style="color: var(--status-danger-text);"></span>
        <span style="color: var(--status-danger-text);">Удалить шаблон</span>
      </div>
    `;
  }

  renderIcons();

  menu.style.display = 'flex';
  const menuWidth = 210;
  const menuHeight = menu.offsetHeight || 160;
  let left = (e && e.clientX !== undefined) ? e.clientX : 150;
  let top = (e && e.clientY !== undefined) ? e.clientY : 150;

  if (left + menuWidth > window.innerWidth) {
    left = window.innerWidth - menuWidth - 8;
  }
  if (top + menuHeight > window.innerHeight) {
    top = window.innerHeight - menuHeight - 8;
  }

  menu.style.left = `${left}px`;
  menu.style.top = `${top}px`;
}

function hideContextMenu() {
  const menu = document.getElementById('tree-context-menu');
  if (menu) menu.style.display = 'none';
  contextMenuTarget = { type: null, id: null };
}

// Sidebar Modals Openers
function openNewSubfolderModal(parentFolderId) {
  targetActionFolderId = parentFolderId;
  const parentFolder = folders.find(f => f.id === parentFolderId);
  const displayEl = document.getElementById('new-subfolder-parent-name');
  if (displayEl) displayEl.innerText = parentFolder ? parentFolder.name : 'Корневая папка';
  const inputEl = document.getElementById('new-subfolder-name');
  if (inputEl) inputEl.value = '';
  openModal('modal-new-subfolder');
  setTimeout(() => inputEl?.focus(), 50);
}

function openRenameFolderModal(folderId) {
  targetActionFolderId = folderId;
  const folder = folders.find(f => f.id === folderId);
  const inputEl = document.getElementById('rename-folder-input');
  if (inputEl) inputEl.value = folder ? folder.name : '';
  openModal('modal-rename-folder');
  setTimeout(() => {
    inputEl?.focus();
    inputEl?.select();
  }, 50);
}

function openRenameTemplateModal(templateId) {
  targetActionTemplateId = templateId;
  const tpl = templates.find(t => t.id === templateId);
  const inputEl = document.getElementById('rename-template-input');
  if (inputEl) inputEl.value = tpl ? tpl.title : '';
  openModal('modal-rename-template');
  setTimeout(() => {
    inputEl?.focus();
    inputEl?.select();
  }, 50);
}

function openMoveTemplateModal(templateId) {
  targetActionTemplateId = templateId;
  const tpl = templates.find(t => t.id === templateId);
  const titleDisplay = document.getElementById('move-template-title-display');
  if (titleDisplay) titleDisplay.innerText = tpl ? tpl.title : '';

  const select = document.getElementById('move-template-folder-select');
  if (select) {
    select.innerHTML = `<option value="">(Без папки)</option>`;
    folders.forEach(f => {
      select.innerHTML += `<option value="${f.id}">${escapeHtml(f.name)}</option>`;
    });
    select.value = tpl ? (tpl.folder_id || '') : '';
  }
  openModal('modal-move-template');
}

function openDeleteFolderModal(folderId) {
  targetActionFolderId = folderId;
  const folder = folders.find(f => f.id === folderId);
  const count = templates.filter(t => t.folder_id === folderId).length;

  const nameDisplay = document.getElementById('delete-folder-name-display');
  if (nameDisplay) nameDisplay.innerText = folder ? `«${folder.name}»` : '';

  const countDisplay = document.getElementById('delete-folder-templates-count');
  if (countDisplay) countDisplay.innerText = count;

  const notice = document.getElementById('delete-folder-count-notice');
  const optionsGroup = document.getElementById('delete-folder-options-group');
  if (count === 0) {
    if (notice) notice.style.display = 'none';
    if (optionsGroup) optionsGroup.style.display = 'none';
  } else {
    if (notice) notice.style.display = 'block';
    if (optionsGroup) optionsGroup.style.display = 'block';
  }

  const optKeep = document.getElementById('opt-del-keep');
  if (optKeep) optKeep.checked = true;

  openModal('modal-delete-folder');
}

async function duplicateTemplateAction(templateId) {
  if (window.pywebview && window.pywebview.api) {
    try {
      const dup = await window.pywebview.api.duplicate_template(templateId);
      if (dup && dup.id) {
        showToast(`Шаблон скопирован: «${dup.title}»`, 'success');
        await loadData();
        selectTemplate(dup.id);
      }
    } catch (err) {
      console.error('Error duplicating template:', err);
      showToast('Ошибка при дублировании шаблона', 'error');
    }
  }
}

async function deleteTemplateAction(templateId) {
  const tpl = templates.find(t => t.id === templateId);
  if (!confirm(`Переместить шаблон «${tpl ? tpl.title : templateId}» в корзину?`)) return;

  if (window.pywebview && window.pywebview.api) {
    try {
      await window.pywebview.api.delete_template(templateId);
      showToast(`Шаблон удален`);
      if (selectedTemplateId === templateId) {
        selectedTemplateId = null;
        currentTemplate = null;
      }
      await loadData();
    } catch (err) {
      console.error('Error deleting template:', err);
      showToast('Ошибка при удалении шаблона', 'error');
    }
  }
}

// Render Folder / Template Tree with Subfolders and Actions
function renderTree(filterQuery = '') {
  const container = document.getElementById('tree-container');
  if (!container) return;
  container.innerHTML = '';

  const q = filterQuery.trim();

  // Sort folders
  const sortedFolders = [...folders].sort((a, b) => (a.sort_order || 0) - (b.sort_order || 0));

  function isFolderDescendant(candidateId, ancestorId) {
    let curr = folders.find(f => f.id === candidateId);
    const seen = new Set();
    while (curr && curr.parent_id && !seen.has(curr.id)) {
      if (curr.parent_id === ancestorId) return true;
      seen.add(curr.id);
      curr = folders.find(f => f.id === curr.parent_id);
    }
    return false;
  }

  function clearTreeDragHighlights() {
    container.querySelectorAll('.drag-over').forEach(el => el.classList.remove('drag-over'));
  }

  function setupTemplateDrag(tplEl, t) {
    tplEl.draggable = true;
    tplEl.addEventListener('dragstart', (e) => {
      draggedTreeItem = { type: 'template', id: t.id, title: t.title };
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', t.id);
      }
      tplEl.classList.add('dragging');
    });
    tplEl.addEventListener('dragend', () => {
      draggedTreeItem = null;
      tplEl.classList.remove('dragging');
      clearTreeDragHighlights();
    });
  }

  function setupFolderDragAndDrop(headerEl, folder) {
    headerEl.draggable = true;
    headerEl.addEventListener('dragstart', (e) => {
      if (e.target.closest('input, button')) {
        e.preventDefault();
        return;
      }
      e.stopPropagation();
      draggedTreeItem = { type: 'folder', id: folder.id, name: folder.name };
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', folder.id);
      }
      headerEl.classList.add('dragging');
    });
    headerEl.addEventListener('dragend', () => {
      draggedTreeItem = null;
      headerEl.classList.remove('dragging');
      clearTreeDragHighlights();
    });

    headerEl.addEventListener('dragover', (e) => {
      if (!draggedTreeItem) return;
      if (draggedTreeItem.type === 'folder') {
        if (draggedTreeItem.id === folder.id || isFolderDescendant(folder.id, draggedTreeItem.id)) {
          return;
        }
      }
      e.preventDefault();
      e.stopPropagation();
      if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
      clearTreeDragHighlights();
      headerEl.classList.add('drag-over');
    });

    headerEl.addEventListener('dragleave', (e) => {
      if (!headerEl.contains(e.relatedTarget)) {
        headerEl.classList.remove('drag-over');
      }
    });

    headerEl.addEventListener('drop', async (e) => {
      e.preventDefault();
      e.stopPropagation();
      headerEl.classList.remove('drag-over');
      if (!draggedTreeItem) return;

      const item = draggedTreeItem;
      draggedTreeItem = null;

      if (item.type === 'template') {
        const tpl = templates.find(x => x.id === item.id);
        if (!tpl || tpl.folder_id === folder.id) return;
        try {
          if (window.pywebview && window.pywebview.api) {
            await window.pywebview.api.move_template(item.id, folder.id);
            folderCollapsedState[folder.id] = false;
            await loadMainData();
            showToast(`Шаблон «${tpl.title}» перемещён в «${folder.name}»`, 'success');
          }
        } catch (err) {
          console.error('Drop template failed:', err);
          showToast('Ошибка перемещения шаблона', 'error');
        }
      } else if (item.type === 'folder') {
        if (item.id === folder.id || isFolderDescendant(folder.id, item.id)) return;
        const srcFolder = folders.find(x => x.id === item.id);
        if (!srcFolder || srcFolder.parent_id === folder.id) return;
        try {
          if (window.pywebview && window.pywebview.api) {
            await window.pywebview.api.save_folder({ ...srcFolder, parent_id: folder.id });
            folderCollapsedState[folder.id] = false;
            await loadMainData();
            showToast(`Папка «${srcFolder.name}» перемещена в «${folder.name}»`, 'success');
          }
        } catch (err) {
          console.error('Drop folder failed:', err);
          showToast('Ошибка перемещения папки', 'error');
        }
      }
    });
  }

  function folderMatches(f) {
    if (!q) return true;
    if (matchesSearchMultiWord(q, f.name)) return true;
    const directTemplates = templates.filter(t => t.folder_id === f.id);
    if (directTemplates.some(t => templateMatchesSearch(q, t))) return true;
    const subFolders = sortedFolders.filter(child => child.parent_id === f.id);
    return subFolders.some(folderMatches);
  }

  function renderFolderRecursive(folder, depth = 0) {
    if (q && !folderMatches(folder)) {
      return null;
    }

    const folderTemplates = templates.filter(t => t.folder_id === folder.id);
    const matchingTemplates = q ? folderTemplates.filter(t =>
      templateMatchesSearch(q, t)
    ) : folderTemplates;

    const childFolders = sortedFolders.filter(f => f.parent_id === folder.id);
    const isCollapsed = q ? false : (folderCollapsedState[folder.id] || false);

    const folderEl = document.createElement('div');
    folderEl.className = `tree-folder ${depth > 0 ? 'tree-subfolder' : ''}`;
    folderEl.setAttribute('data-folder-id', folder.id);

    folderEl.innerHTML = `
      <div class="tree-folder-header" data-folder-id="${folder.id}">
        <span class="folder-chevron ${isCollapsed ? 'collapsed' : ''}" data-icon="chevronDown"></span>
        <input type="checkbox" class="custom-checkbox folder-checkbox" data-folder-id="${folder.id}" ${folder.enabled ? 'checked' : ''} title="Включить / отключить папки">
        <span class="btn-icon-slot" data-icon="${isCollapsed ? 'folder' : 'folderOpen'}"></span>
        <span class="folder-name">${escapeHtml(folder.name)}</span>
        <span class="folder-count">${matchingTemplates.length}</span>
        <div class="tree-item-actions">
          <button class="tree-action-btn" data-tree-action="new-template-in-folder" data-folder-id="${folder.id}" title="Создать шаблон в этой папке">
            <span data-icon="plus"></span>
          </button>
          <button class="tree-action-btn" data-tree-action="folder-menu" data-folder-id="${folder.id}" title="Действия с папкой">
            <span data-icon="sliders"></span>
          </button>
        </div>
      </div>
      <div class="tree-folder-items ${isCollapsed ? 'hidden' : ''}" id="folder-items-${folder.id}"></div>
    `;

    const itemsContainer = folderEl.querySelector(`#folder-items-${folder.id}`);

    // Subfolders first
    childFolders.forEach(child => {
      const childEl = renderFolderRecursive(child, depth + 1);
      if (childEl) itemsContainer.appendChild(childEl);
    });

    // Templates in folder
    matchingTemplates.forEach(t => {
      const isSelected = t.id === selectedTemplateId;
      const tplEl = document.createElement('div');
      tplEl.className = `tree-template ${isSelected ? 'selected' : ''}`;
      tplEl.setAttribute('data-template-id', t.id);
      tplEl.innerHTML = `
        <span class="btn-icon-slot" data-icon="fileText" style="color: ${isSelected ? 'var(--accent-primary)' : 'var(--text-muted)'}; flex-shrink: 0;"></span>
        <span class="template-title">${escapeHtml(t.title)}</span>
        ${t.trigger ? `<span class="trigger-badge">${escapeHtml(t.trigger)}</span>` : ''}
        <div class="tree-item-actions">
          <button class="tree-action-btn" data-tree-action="duplicate-template" data-template-id="${t.id}" title="Дублировать шаблон">
            <span data-icon="copy"></span>
          </button>
          <button class="tree-action-btn" data-tree-action="move-template" data-template-id="${t.id}" title="Переместить шаблон">
            <span data-icon="folder"></span>
          </button>
          <button class="tree-action-btn danger" data-tree-action="delete-template-quick" data-template-id="${t.id}" title="Удалить шаблон">
            <span data-icon="trash"></span>
          </button>
        </div>
      `;

      tplEl.addEventListener('click', (e) => {
        if (e.target.closest('.tree-action-btn')) return;
        e.stopPropagation();
        selectTemplate(t.id);
      });

      tplEl.addEventListener('contextmenu', (e) => {
        showContextMenu(e, 'template', t.id);
      });

      setupTemplateDrag(tplEl, t);
      itemsContainer.appendChild(tplEl);
    });

    // Folder header toggle click
    const header = folderEl.querySelector('.tree-folder-header');
    setupFolderDragAndDrop(header, folder);
    header.addEventListener('click', (e) => {
      if (e.target.classList.contains('folder-checkbox') || e.target.closest('.tree-action-btn')) return;
      folderCollapsedState[folder.id] = !folderCollapsedState[folder.id];
      renderTree(document.getElementById('tree-search-input').value);
    });

    header.addEventListener('contextmenu', (e) => {
      showContextMenu(e, 'folder', folder.id);
    });

    // Checkbox toggle with recursive cascade
    const checkbox = folderEl.querySelector('.folder-checkbox');
    checkbox.addEventListener('change', async (e) => {
      e.stopPropagation();
      const enabled = e.target.checked;
      folder.enabled = enabled;

      // Cascade checked state to all descendants in data and DOM
      function cascadeDescendants(parentId, state) {
        folders.forEach(f => {
          if (f.parent_id === parentId) {
            f.enabled = state;
            const cb = document.querySelector(`.folder-checkbox[data-folder-id="${f.id}"]`);
            if (cb) cb.checked = state;
            cascadeDescendants(f.id, state);
          }
        });
      }
      cascadeDescendants(folder.id, enabled);

      if (window.pywebview && window.pywebview.api) {
        await window.pywebview.api.toggle_folder(folder.id, enabled);
      }
      showToast(`Папка «${folder.name}» ${enabled ? 'включена' : 'отключена'}`);
    });

    return folderEl;
  }

  // Render root folders
  const rootFolders = sortedFolders.filter(f => !f.parent_id || !sortedFolders.some(p => p.id === f.parent_id));
  rootFolders.forEach(rf => {
    const el = renderFolderRecursive(rf, 0);
    if (el) container.appendChild(el);
  });

  // Templates without folder
  const unassigned = templates.filter(t => !t.folder_id || !folders.some(f => f.id === t.folder_id));
  const matchingUnassigned = q ? unassigned.filter(t =>
    templateMatchesSearch(q, t)
  ) : unassigned;

  if (matchingUnassigned.length > 0) {
    const unassignedFolderEl = document.createElement('div');
    unassignedFolderEl.className = 'tree-folder';
    unassignedFolderEl.innerHTML = `
      <div class="tree-folder-header" style="opacity: 0.85;">
        <span class="btn-icon-slot" data-icon="fileText"></span>
        <span class="folder-name">Без папки</span>
        <span class="folder-count">${matchingUnassigned.length}</span>
      </div>
      <div class="tree-folder-items" style="padding-left: 20px;"></div>
    `;
    const unItems = unassignedFolderEl.querySelector('.tree-folder-items');
    matchingUnassigned.forEach(t => {
      const isSelected = t.id === selectedTemplateId;
      const tplEl = document.createElement('div');
      tplEl.className = `tree-template ${isSelected ? 'selected' : ''}`;
      tplEl.setAttribute('data-template-id', t.id);
      tplEl.innerHTML = `
        <span class="btn-icon-slot" data-icon="fileText" style="flex-shrink: 0;"></span>
        <span class="template-title">${escapeHtml(t.title)}</span>
        ${t.trigger ? `<span class="trigger-badge">${escapeHtml(t.trigger)}</span>` : ''}
        <div class="tree-item-actions">
          <button class="tree-action-btn" data-tree-action="duplicate-template" data-template-id="${t.id}" title="Дублировать шаблон">
            <span data-icon="copy"></span>
          </button>
          <button class="tree-action-btn" data-tree-action="move-template" data-template-id="${t.id}" title="Переместить шаблон">
            <span data-icon="folder"></span>
          </button>
          <button class="tree-action-btn danger" data-tree-action="delete-template-quick" data-template-id="${t.id}" title="Удалить шаблон">
            <span data-icon="trash"></span>
          </button>
        </div>
      `;
      tplEl.addEventListener('click', (e) => {
        if (e.target.closest('.tree-action-btn')) return;
        selectTemplate(t.id);
      });
      tplEl.addEventListener('contextmenu', (e) => {
        showContextMenu(e, 'template', t.id);
      });
      setupTemplateDrag(tplEl, t);
      unItems.appendChild(tplEl);
    });
    container.appendChild(unassignedFolderEl);
  }

  // Allow dropping a folder onto the root container background to move it to top-level
  container.ondragover = (e) => {
    if (!draggedTreeItem || draggedTreeItem.type !== 'folder') return;
    if (e.target.closest('.tree-folder-header')) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  };
  container.ondrop = async (e) => {
    if (!draggedTreeItem || draggedTreeItem.type !== 'folder') return;
    if (e.target.closest('.tree-folder-header')) return;
    e.preventDefault();
    const item = draggedTreeItem;
    draggedTreeItem = null;
    clearTreeDragHighlights();
    const srcFolder = folders.find(f => f.id === item.id);
    if (!srcFolder || !srcFolder.parent_id) return;
    try {
      if (window.pywebview && window.pywebview.api) {
        await window.pywebview.api.save_folder({ ...srcFolder, parent_id: null });
        await loadMainData();
        showToast(`Папка «${srcFolder.name}» перемещена в корень`, 'success');
      }
    } catch (err) {
      console.error('Drop folder to root failed:', err);
      showToast('Ошибка перемещения папки', 'error');
    }
  };

  // Global tree action buttons delegate
  container.onclick = async (e) => {
    const btn = e.target.closest('.tree-action-btn');
    if (!btn) return;
    e.stopPropagation();
    e.preventDefault();
    const action = btn.getAttribute('data-tree-action');
    if (action === 'new-template-in-folder') {
      const fId = btn.getAttribute('data-folder-id');
      openNewTemplateModal(fId);
    } else if (action === 'folder-menu') {
      const fId = btn.getAttribute('data-folder-id');
      const rect = btn.getBoundingClientRect();
      showContextMenu({ clientX: rect.left, clientY: rect.bottom + 4, preventDefault: () => {}, stopPropagation: () => {} }, 'folder', fId);
    } else if (action === 'duplicate-template') {
      const tId = btn.getAttribute('data-template-id');
      await duplicateTemplateAction(tId);
    } else if (action === 'move-template') {
      const tId = btn.getAttribute('data-template-id');
      openMoveTemplateModal(tId);
    } else if (action === 'delete-template-quick') {
      const tId = btn.getAttribute('data-template-id');
      await deleteTemplateAction(tId);
    }
  };

  renderIcons();
}

// Visual Editor State
let currentTemplate = null;
let templateBlocksMap = {};
let selectedBlockId = null;
let savedRange = null;

// Unique ID Generator
function generateBlockId(prefix = 'fld', extraReserved = null) {
  let n = 1;
  let id;
  do {
    id = `${prefix}_${n}`;
    n++;
  } while (templateBlocksMap[id] || (extraReserved && extraReserved.has(id)));
  return id;
}
window.generateBlockId = generateBlockId;

const TF_FRAGMENT_MIME = 'application/x-typeflow-fragment';
let lastCopiedFragment = null;

// Internal clipboard for copied tag configuration
let copiedTagConfig = null;

function getPillElementById(blockId) {
  if (!blockId) return null;
  const pills = document.querySelectorAll('#editor-canvas .editor-pill');
  for (const pill of pills) {
    if (pill.getAttribute('data-block-id') === blockId) {
      return pill;
    }
  }
  return null;
}

function getBlockIdPrefix(type, block = null) {
  if (type === 'input') return (block && block.auto_time_format) ? 'time' : 'inp';
  if (type === 'radio') return 'rad';
  if (type === 'matrix_checkbox' || type === 'matrix_radio' || type === 'matrix') return 'mat';
  if (type === 'date') return 'date';
  if (type === 'time') return 'time';
  if (type === 'calc') return 'calc';
  return 'fld';
}

function cloneBlockWithNewId(block, extraReserved = null) {
  const cloned = JSON.parse(JSON.stringify(block));
  const prefix = getBlockIdPrefix(cloned.type, cloned);
  cloned.id = generateBlockId(prefix, extraReserved);
  return cloned;
}

function findBlockDefinitionById(blockId) {
  if (!blockId) return null;
  if (templateBlocksMap[blockId]) {
    return templateBlocksMap[blockId];
  }
  const trimmed = String(blockId).trim();
  for (const b of Object.values(templateBlocksMap)) {
    if (b && b.id && String(b.id).trim() === trimmed) {
      return b;
    }
  }
  if (Array.isArray(templates)) {
    for (const tpl of templates) {
      if (!tpl || !Array.isArray(tpl.blocks)) continue;
      for (const b of tpl.blocks) {
        if (b && b.type !== 'text' && b.id === blockId) {
          return b;
        }
      }
    }
    for (const tpl of templates) {
      if (!tpl || !Array.isArray(tpl.blocks)) continue;
      for (const b of tpl.blocks) {
        if (b && b.type !== 'text' && b.id && String(b.id).trim() === trimmed) {
          return b;
        }
      }
    }
  }
  return null;
}

function escapeRegExp(str) {
  return String(str).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function resolveAndRegisterPastedItems(items) {
  const clonedItems = (items || []).map(item => JSON.parse(JSON.stringify(item)));
  const reservedIds = new Set(Object.keys(templateBlocksMap));
  const idRemap = {};
  const blockItems = [];

  // Pass 1: assign unique IDs and build oldId -> newId remap
  for (const item of clonedItems) {
    if (!item || item.kind !== 'block' || !item.block) continue;
    const b = item.block;
    const oldId = b.id || '';
    if (!oldId || reservedIds.has(oldId)) {
      b.id = generateBlockId(getBlockIdPrefix(b.type, b), reservedIds);
    }
    reservedIds.add(b.id);
    if (oldId) {
      idRemap[oldId] = b.id;
    }
    blockItems.push(b);
  }

  // Pass 2: resolve show_if parent links and calc formula references, then register
  for (const b of blockItems) {
    if (b.type === 'calc') {
      for (const [oldId, newId] of Object.entries(idRemap)) {
        if (oldId === newId) continue;
        if (b.formula && /^[a-zA-Z0-9_]+$/.test(oldId)) {
          b.formula = b.formula.replace(new RegExp(`\\b${escapeRegExp(oldId)}\\b`, 'g'), newId);
        }
        if (b.format) {
          b.format = b.format.replace(new RegExp(`\\{${escapeRegExp(oldId)}\\}`, 'g'), `{${newId}}`);
        }
      }
    }

    if (b.show_if && b.show_if.field_id) {
      const origParentId = String(b.show_if.field_id);
      const trimmedParentId = origParentId.trim();

      if (idRemap[origParentId] && idRemap[origParentId] !== b.id) {
        b.show_if.field_id = idRemap[origParentId];
      } else if (templateBlocksMap[origParentId] && origParentId !== b.id) {
        b.show_if.field_id = origParentId;
      } else {
        const remappedEntry = Object.entries(idRemap).find(
          ([k, v]) => k.trim() === trimmedParentId && v !== b.id
        );
        if (remappedEntry) {
          b.show_if.field_id = remappedEntry[1];
        } else {
          const existingParent = Object.values(templateBlocksMap).find(
            other => other && other.id !== b.id && String(other.id).trim() === trimmedParentId
          );
          if (existingParent) {
            b.show_if.field_id = existingParent.id;
          } else {
            b.show_if = null;
          }
        }
      }
    } else {
      b.show_if = null;
    }

    templateBlocksMap[b.id] = b;
  }

  return clonedItems;
}

function extractSelectionFragment(canvas, range) {
  const workRange = range.cloneRange();

  let startNode = workRange.startContainer;
  if (startNode.nodeType === Node.TEXT_NODE) startNode = startNode.parentElement;
  const startPill = startNode && startNode.closest ? startNode.closest('.editor-pill') : null;
  if (startPill && canvas.contains(startPill)) {
    workRange.setStartBefore(startPill);
  }

  let endNode = workRange.endContainer;
  if (endNode.nodeType === Node.TEXT_NODE) endNode = endNode.parentElement;
  const endPill = endNode && endNode.closest ? endNode.closest('.editor-pill') : null;
  if (endPill && canvas.contains(endPill)) {
    workRange.setEndAfter(endPill);
  }

  const frag = workRange.cloneContents();
  const items = [];
  const cutBlockIds = [];
  let plainText = '';
  let textAccumulator = '';

  function flushText() {
    if (textAccumulator.length > 0) {
      if (items.length > 0 && items[items.length - 1].kind === 'text') {
        items[items.length - 1].text += textAccumulator;
      } else {
        items.push({ kind: 'text', text: textAccumulator });
      }
      plainText += textAccumulator;
      textAccumulator = '';
    }
  }

  function processNode(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      textAccumulator += node.nodeValue;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.classList && node.classList.contains('editor-pill')) {
        flushText();
        const blockId = node.getAttribute('data-block-id');
        if (blockId && templateBlocksMap[blockId]) {
          items.push({
            kind: 'block',
            block: JSON.parse(JSON.stringify(templateBlocksMap[blockId]))
          });
          cutBlockIds.push(blockId);
          plainText += `{${blockId}}`;
        } else if (blockId) {
          plainText += `{${blockId}}`;
        }
      } else if (node.tagName === 'BR') {
        textAccumulator += '\n';
      } else {
        const isBlock = ['DIV', 'P', 'LI'].includes(node.tagName);
        if (isBlock && (textAccumulator.length > 0 || items.length > 0)) {
          const prevText = textAccumulator || (items[items.length - 1]?.kind === 'text' ? items[items.length - 1].text : '');
          if (!prevText.endsWith('\n')) {
            textAccumulator += '\n';
          }
        }
        for (const child of node.childNodes) {
          processNode(child);
        }
        if (isBlock && node.nextSibling) {
          const curText = textAccumulator || (items[items.length - 1]?.kind === 'text' ? items[items.length - 1].text : '');
          if (!curText.endsWith('\n')) {
            textAccumulator += '\n';
          }
        }
      }
    }
  }

  for (const child of frag.childNodes) {
    processNode(child);
  }
  flushText();

  return { workRange, items, plainText, cutBlockIds };
}

function cleanupRemovedBlockIds(canvas, candidateIds) {
  if (!candidateIds || candidateIds.length === 0) return;
  const remainingIds = new Set();
  canvas.querySelectorAll('.editor-pill').forEach(pill => {
    const id = pill.getAttribute('data-block-id');
    if (id) remainingIds.add(id);
  });

  candidateIds.forEach(id => {
    if (!remainingIds.has(id)) {
      delete templateBlocksMap[id];
      if (selectedBlockId === id) {
        unselectPills();
      }
    }
  });
}

function parsePlainTextWithPlaceholders(text) {
  const normalized = String(text || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  const regex = /\{([^{}\r\n]+)\}/g;
  const items = [];
  let hasBlocks = false;
  let lastIndex = 0;
  let match;

  function pushText(str) {
    if (!str) return;
    if (items.length > 0 && items[items.length - 1].kind === 'text') {
      items[items.length - 1].text += str;
    } else {
      items.push({ kind: 'text', text: str });
    }
  }

  while ((match = regex.exec(normalized)) !== null) {
    if (match.index > lastIndex) {
      pushText(normalized.slice(lastIndex, match.index));
    }
    const varId = match[1];
    const found = findBlockDefinitionById(varId);
    if (found) {
      hasBlocks = true;
      items.push({ kind: 'block', block: JSON.parse(JSON.stringify(found)) });
    } else {
      pushText(match[0]);
    }
    lastIndex = regex.lastIndex;
  }

  if (lastIndex < normalized.length) {
    pushText(normalized.slice(lastIndex));
  }

  return { items, hasBlocks };
}

function insertFragmentIntoCanvas(resolvedItems) {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  canvas.focus();

  let range = getActiveCanvasRange();
  if (!range) {
    range = document.createRange();
    range.selectNodeContents(canvas);
    range.collapse(false);
  }

  let container = range.commonAncestorContainer;
  if (container.nodeType === Node.TEXT_NODE) container = container.parentElement;
  const insidePill = container && container.closest ? container.closest('.editor-pill') : null;
  if (insidePill && canvas.contains(insidePill)) {
    range = document.createRange();
    range.setStartAfter(insidePill);
    range.collapse(true);
  }

  if (!range.collapsed) {
    const selectedFrag = range.cloneContents();
    const removedIds = [];
    selectedFrag.querySelectorAll?.('.editor-pill').forEach(p => {
      const id = p.getAttribute('data-block-id');
      if (id) removedIds.push(id);
    });
    range.deleteContents();
    cleanupRemovedBlockIds(canvas, removedIds);
  }

  const docFrag = document.createDocumentFragment();
  let lastInsertedNode = null;

  (resolvedItems || []).forEach(item => {
    if (!item) return;
    if (item.kind === 'text' && item.text) {
      const normalized = String(item.text).replace(/\r\n/g, '\n').replace(/\r/g, '\n');
      const textNode = document.createTextNode(normalized);
      docFrag.appendChild(textNode);
      lastInsertedNode = textNode;
    } else if (item.kind === 'block' && item.block) {
      const pill = createPillElement(item.block);
      docFrag.appendChild(pill);
      lastInsertedNode = pill;
    }
  });

  if (lastInsertedNode) {
    range.insertNode(docFrag);
    const afterRange = document.createRange();
    afterRange.setStartAfter(lastInsertedNode);
    afterRange.collapse(true);
    const sel = window.getSelection();
    if (sel) {
      sel.removeAllRanges();
      sel.addRange(afterRange);
    }
    savedRange = afterRange.cloneRange();
  }

  updateEditorCharCount();
  updateLivePreview();
  recordEditorHistory(true);
}

function updatePasteTagButtonState() {
  const btn = document.getElementById('btn-paste-tag');
  const div = document.getElementById('paste-tag-divider');
  if (btn) {
    btn.disabled = !copiedTagConfig;
    btn.style.display = copiedTagConfig ? 'inline-flex' : 'none';
  }
  if (div) {
    div.style.display = copiedTagConfig ? 'block' : 'none';
  }
}

function copyTagToClipboard(blockId) {
  const block = templateBlocksMap[blockId];
  if (!block) return;
  copiedTagConfig = JSON.parse(JSON.stringify(block));
  updatePasteTagButtonState();

  const payload = JSON.stringify({ __typeflow_tag__: true, block: copiedTagConfig });
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(payload).catch(() => {});
  }
  showToast('Тег скопирован', 'success');
}

function duplicateTagInCanvas(blockId) {
  const block = templateBlocksMap[blockId];
  const origPill = getPillElementById(blockId);
  if (!block || !origPill) return;

  const newBlock = cloneBlockWithNewId(block);
  templateBlocksMap[newBlock.id] = newBlock;
  const newPill = createPillElement(newBlock);
  const space = document.createTextNode(' ');
  origPill.after(space, newPill);

  selectPill(newBlock.id);
  notifyCanvasChanged();
  showToast('Тег продублирован', 'success');
}

function pasteCopiedTagToCanvas() {
  if (!copiedTagConfig) {
    showToast('Нет скопированного тега', 'info');
    return;
  }
  const resolved = resolveAndRegisterPastedItems([{ kind: 'block', block: copiedTagConfig }]);
  const blockItem = resolved.find(it => it.kind === 'block');
  if (blockItem) {
    insertBlockIntoCanvas(blockItem.block);
    showToast('Тег вставлен', 'success');
  }
}

function notifyCanvasChanged() {
  const canvas = document.getElementById('editor-canvas');
  if (canvas) {
    canvas.dispatchEvent(new Event('input', { bubbles: true }));
  } else {
    updateEditorCharCount();
    updateLivePreview();
  }
}

function getActiveCanvasRange() {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return null;
  const sel = window.getSelection();
  if (sel && sel.rangeCount > 0) {
    const r = sel.getRangeAt(0);
    if (canvas.contains(r.commonAncestorContainer)) {
      return r;
    }
  }
  if (savedRange && canvas.contains(savedRange.commonAncestorContainer)) {
    return savedRange;
  }
  return null;
}

function getNonPillTextNodesInCanvas(canvas, range = null) {
  const nodes = [];
  const walker = document.createTreeWalker(canvas, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      if (node.parentElement && node.parentElement.closest('.editor-pill')) {
        return NodeFilter.FILTER_REJECT;
      }
      if (range && !range.intersectsNode(node)) {
        return NodeFilter.FILTER_SKIP;
      }
      return NodeFilter.FILTER_ACCEPT;
    }
  });
  let n;
  while ((n = walker.nextNode())) {
    nodes.push(n);
  }
  return nodes;
}

function transformCaseText(text, mode, state) {
  if (mode === 'upper') return text.toLocaleUpperCase('ru-RU');
  if (mode === 'lower') return text.toLocaleLowerCase('ru-RU');
  if (mode === 'title') {
    return text.toLocaleLowerCase('ru-RU').replace(/(^|[\s\n.,;:!?()«»"'-])([a-zа-яё])/giu, (m, p1, p2) => {
      return p1 + p2.toLocaleUpperCase('ru-RU');
    });
  }
  if (mode === 'sentence') {
    const lower = text.toLocaleLowerCase('ru-RU');
    let out = '';
    for (let i = 0; i < lower.length; i++) {
      const ch = lower[i];
      if (state.atSentenceStart && /[a-zа-яё]/i.test(ch)) {
        out += ch.toLocaleUpperCase('ru-RU');
        state.atSentenceStart = false;
      } else {
        out += ch;
        if (/[.!?]|\n/.test(ch)) {
          state.atSentenceStart = true;
        } else if (/[a-zа-яё0-9]/i.test(ch)) {
          state.atSentenceStart = false;
        }
      }
    }
    return out;
  }
  return text;
}

function applyCaseToSelection(mode) {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  const range = getActiveCanvasRange();
  if (!range || range.collapsed) {
    showToast('Выделите текст для изменения регистра', 'info');
    return;
  }

  const textNodes = getNonPillTextNodesInCanvas(canvas, range);
  if (textNodes.length === 0) return;

  // Determine initial sentence state from text preceding selection start
  const sentenceState = { atSentenceStart: true };
  if (mode === 'sentence') {
    const firstNode = textNodes[0];
    const startOff = (firstNode === range.startContainer) ? range.startOffset : 0;
    const prefix = firstNode.nodeValue.slice(0, startOff).trimEnd();
    if (prefix.length > 0) {
      const lastCh = prefix[prefix.length - 1];
      sentenceState.atSentenceStart = /[.!?\n]/.test(lastCh);
    } else {
      // Check if previous sibling/text in same block has non-sentence-ending text
      const prevRange = document.createRange();
      prevRange.setStart(canvas, 0);
      prevRange.setEnd(firstNode, startOff);
      const prevText = prevRange.toString().trimEnd();
      if (prevText.length > 0) {
        const lastCh = prevText[prevText.length - 1];
        sentenceState.atSentenceStart = /[.!?\n]/.test(lastCh);
      }
    }
  }

  textNodes.forEach(node => {
    const val = node.nodeValue;
    const start = (node === range.startContainer) ? range.startOffset : 0;
    const end = (node === range.endContainer) ? range.endOffset : val.length;
    if (start >= end) return;
    const before = val.slice(0, start);
    const selected = val.slice(start, end);
    const after = val.slice(end);
    const transformed = transformCaseText(selected, mode, sentenceState);
    node.nodeValue = before + transformed + after;
  });

  // Restore selection
  const sel = window.getSelection();
  if (sel) {
    sel.removeAllRanges();
    sel.addRange(range);
  }
  saveCaretRange();
  notifyCanvasChanged();
}

function insertSymbolInCanvas(symbol) {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  canvas.focus();

  let range = getActiveCanvasRange();
  if (!range) {
    range = document.createRange();
    range.selectNodeContents(canvas);
    range.collapse(false);
  }

  // Ensure range is not inside a pill
  let container = range.commonAncestorContainer;
  if (container.nodeType === Node.TEXT_NODE) container = container.parentElement;
  const insidePill = container && container.closest ? container.closest('.editor-pill') : null;
  if (insidePill) {
    range = document.createRange();
    range.setStartAfter(insidePill);
    range.collapse(true);
  }

  const sel = window.getSelection();

  if (symbol === '«»') {
    if (!range.collapsed) {
      const endRange = range.cloneRange();
      endRange.collapse(false);
      const closeNode = document.createTextNode('»');
      endRange.insertNode(closeNode);

      const startRange = range.cloneRange();
      startRange.collapse(true);
      const openNode = document.createTextNode('«');
      startRange.insertNode(openNode);

      const afterRange = document.createRange();
      afterRange.setStartAfter(closeNode);
      afterRange.collapse(true);
      if (sel) {
        sel.removeAllRanges();
        sel.addRange(afterRange);
      }
      savedRange = afterRange.cloneRange();
      notifyCanvasChanged();
      return;
    } else {
      const node = document.createTextNode('«»');
      range.insertNode(node);
      const midRange = document.createRange();
      midRange.setStart(node, 1);
      midRange.setEnd(node, 1);
      if (sel) {
        sel.removeAllRanges();
        sel.addRange(midRange);
      }
      savedRange = midRange.cloneRange();
      notifyCanvasChanged();
      return;
    }
  }

  if (!range.collapsed) {
    // Only delete contents if no pills are inside the selection; otherwise collapse to end
    const frag = range.cloneContents();
    if (!frag.querySelector || !frag.querySelector('.editor-pill')) {
      range.deleteContents();
    } else {
      range.collapse(false);
    }
  }

  const symNode = document.createTextNode(symbol);
  range.insertNode(symNode);

  const afterRange = document.createRange();
  afterRange.setStartAfter(symNode);
  afterRange.collapse(true);
  if (sel) {
    sel.removeAllRanges();
    sel.addRange(afterRange);
  }
  savedRange = afterRange.cloneRange();
  notifyCanvasChanged();
}

function cleanTextWhitespace(str) {
  return str
    .replace(/\r\n/g, '\n')
    .replace(/[ \t]{2,}/g, ' ')
    .replace(/ +([,.:;!?])/g, '$1')
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n');
}

function cleanCanvasWhitespace() {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  const range = getActiveCanvasRange();
  const hasSelection = Boolean(range && !range.collapsed);

  if (hasSelection) {
    const textNodes = getNonPillTextNodesInCanvas(canvas, range);
    textNodes.forEach(node => {
      const val = node.nodeValue;
      const start = (node === range.startContainer) ? range.startOffset : 0;
      const end = (node === range.endContainer) ? range.endOffset : val.length;
      if (start >= end) return;
      const before = val.slice(0, start);
      const selected = val.slice(start, end);
      const after = val.slice(end);
      const cleaned = cleanTextWhitespace(selected);
      node.nodeValue = before + cleaned + after;
    });
  } else {
    const textNodes = getNonPillTextNodesInCanvas(canvas, null);
    textNodes.forEach(node => {
      node.nodeValue = cleanTextWhitespace(node.nodeValue);
    });
  }

  saveCaretRange();
  notifyCanvasChanged();
  showToast(hasSelection ? 'Лишние пробелы в выделении удалены' : 'Лишние пробелы и пустые строки очищены', 'success');
}

function generateTimestampTitle() {
  const now = new Date();
  const pad = (n) => String(n).padStart(2, '0');
  const datePart = `${pad(now.getDate())}.${pad(now.getMonth() + 1)}.${now.getFullYear()}`;
  const hm = `${datePart} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
  if (!templates.some(t => t.title === hm)) {
    return hm;
  }
  const hms = `${hm}:${pad(now.getSeconds())}`;
  if (!templates.some(t => t.title === hms)) {
    return hms;
  }
  let idx = 2;
  while (templates.some(t => t.title === `${hms} (${idx})`)) {
    idx++;
  }
  return `${hms} (${idx})`;
}

function extractFormulaVarIds(formula) {
  if (!formula) return [];
  const matches = String(formula).match(/\{?([a-zA-Z_][a-zA-Z0-9_]*)\}?/g) || [];
  const reserved = new Set(['min', 'max', 'abs', 'round', 'floor', 'ceil', 'sqrt', 'pow', 'log', 'log10', 'exp', 'sin', 'cos', 'tan']);
  const out = new Set();
  for (const raw of matches) {
    const clean = raw.replace(/^\{|\}$/g, '');
    if (reserved.has(clean.toLowerCase())) continue;
    const base = clean.replace(/_(raw|num)$/, '');
    out.add(clean);
    out.add(base);
  }
  return Array.from(out);
}

function getBlockDirectDeps(block, blocksMap) {
  const deps = new Set();
  if (!block) return deps;
  if (block.show_if && block.show_if.field_id && blocksMap[block.show_if.field_id]) {
    deps.add(block.show_if.field_id);
  }
  if (block.type === 'calc') {
    if (block.preset && CALC_PRESETS_CONFIG[block.preset]?.vars) {
      CALC_PRESETS_CONFIG[block.preset].vars.forEach(v => {
        if (blocksMap[v.id]) deps.add(v.id);
      });
    }
    if (block.formula) {
      extractFormulaVarIds(block.formula).forEach(v => {
        if (blocksMap[v]) deps.add(v);
      });
    }
  }
  deps.delete(block.id);
  return deps;
}

// Returns true if adding dependency (sourceId -> targetDepId) would create a cycle
function wouldCreateCycle(blocksMap, sourceId, targetDepId) {
  if (!sourceId || !targetDepId) return false;
  if (sourceId === targetDepId) return true;
  const visited = new Set();
  const stack = [targetDepId];
  while (stack.length > 0) {
    const cur = stack.pop();
    if (cur === sourceId) return true;
    if (visited.has(cur)) continue;
    visited.add(cur);
    const deps = getBlockDirectDeps(blocksMap[cur], blocksMap);
    deps.forEach(d => {
      if (!visited.has(d)) stack.push(d);
    });
  }
  return false;
}

function detectCycleInMap(blocksMap) {
  for (const id of Object.keys(blocksMap)) {
    const deps = getBlockDirectDeps(blocksMap[id], blocksMap);
    for (const d of deps) {
      if (wouldCreateCycle(blocksMap, id, d)) return true;
    }
  }
  return false;
}

// Icon helper for pills
function getPillIcon(type, block = null) {
  if (type === 'input') {
    if (block && block.auto_time_format) return window.icons?.clock || window.icons?.type || '';
    return window.icons?.type || '';
  }
  if (type === 'text') return window.icons?.fileText || window.icons?.type || '';
  if (type === 'time') return window.icons?.clock || '';
  if (type === 'radio') return window.icons?.checkCircle || '';
  if (type === 'calc') return window.icons?.calculator || '';
  if (type === 'date') return window.icons?.calendar || '';
  if (type === 'matrix_checkbox' || type === 'matrix_radio' || type === 'matrix') return window.icons?.grid || '';
  return window.icons?.hash || '';
}

// Save caret selection in editor canvas
function saveCaretRange() {
  const sel = window.getSelection();
  if (sel && sel.rangeCount > 0) {
    const range = sel.getRangeAt(0);
    const canvas = document.getElementById('editor-canvas');
    if (canvas && canvas.contains(range.commonAncestorContainer)) {
      savedRange = range.cloneRange();
    }
  }
}

function getPillConditionBadgeInfo(block) {
  if (!block || !block.show_if || !block.show_if.field_id) return null;
  const si = block.show_if;
  const parent = templateBlocksMap[si.field_id];
  if (!parent) {
    return {
      text: 'битое условие!',
      title: `Родительский блок "${si.field_id}" не найден`,
      broken: true
    };
  }
  const pName = (parent.label || parent.id).trim();
  const shortParent = pName.length > 14 ? pName.slice(0, 14) + '…' : pName;
  const op = String(si.operator || '').toLowerCase().trim();
  if (op === 'range') {
    const minStr = si.min !== undefined && si.min !== null ? si.min : '−∞';
    const maxStr = si.max !== undefined && si.max !== null ? si.max : '+∞';
    return {
      text: `${shortParent}: ${minStr}..${maxStr}`,
      title: `Показывать если «${pName}» в диапазоне [${minStr}; ${maxStr}]`,
      broken: false
    };
  }
  const valStr = si.equals !== undefined && si.equals !== null ? String(si.equals).trim() : '';
  if (valStr === '' && parent.type === 'radio') {
    return {
      text: `${shortParent}: ?`,
      title: `Не выбрано значение у «${pName}» — откройте инспектор`,
      broken: true
    };
  }
  const opMap = { eq: '=', gt: '>', lt: '<', gte: '≥', lte: '≤' };
  const opSym = opMap[op] || '=';
  const shortVal = valStr.length > 14 ? valStr.slice(0, 14) + '…' : valStr;
  return {
    text: `${shortParent} ${opSym} ${shortVal}`,
    title: `Показывать если «${pName}» ${opSym} «${valStr}»`,
    broken: false
  };
}

function updatePillVisual(blockId) {
  const pill = getPillElementById(blockId);
  const block = templateBlocksMap[blockId];
  if (!pill || !block) return;
  const labelEl = pill.querySelector('.pill-label');
  if (labelEl) labelEl.innerText = block.label || block.id;

  const existingCond = pill.querySelector('.pill-cond');
  const condInfo = getPillConditionBadgeInfo(block);
  if (condInfo) {
    const condEl = existingCond || document.createElement('span');
    condEl.className = `pill-cond${condInfo.broken ? ' pill-cond-broken' : ''}`;
    condEl.title = condInfo.title;
    condEl.innerText = condInfo.text;
    if (!existingCond && labelEl) {
      labelEl.after(condEl);
    }
  } else if (existingCond) {
    existingCond.remove();
  }
}

function refreshAllPillBadges() {
  Object.keys(templateBlocksMap).forEach(id => updatePillVisual(id));
}

function updateRelatedPillHighlights(activeId) {
  const activeBlock = activeId ? templateBlocksMap[activeId] : null;
  const parentId = activeBlock?.show_if?.field_id || null;
  document.querySelectorAll('.editor-pill').forEach(p => {
    const pid = p.getAttribute('data-block-id');
    p.classList.toggle('selected', Boolean(activeId && pid === activeId));
    const b = pid ? templateBlocksMap[pid] : null;
    const isChild = Boolean(activeId && b?.show_if?.field_id === activeId);
    const isParent = Boolean(parentId && pid === parentId);
    p.classList.toggle('pill-related-child', isChild);
    p.classList.toggle('pill-related-parent', isParent);
  });
}

// Create DOM element for a tag pill inside the canvas
function createPillElement(block) {
  const isTime = block.type === 'input' && block.auto_time_format;
  const span = document.createElement('span');
  span.className = `editor-pill pill-${block.type} ${isTime ? 'pill-time' : ''}`;
  span.setAttribute('contenteditable', 'false');
  span.setAttribute('data-block-id', block.id);
  if (selectedBlockId === block.id) {
    span.classList.add('selected');
  }

  const iconHtml = getPillIcon(block.type, block);
  const labelText = block.label || block.id;
  const condInfo = getPillConditionBadgeInfo(block);

  span.innerHTML = `
    <span class="pill-icon">${iconHtml}</span>
    <span class="pill-label">${escapeHtml(labelText)}</span>
    ${condInfo ? `<span class="pill-cond${condInfo.broken ? ' pill-cond-broken' : ''}" title="${escapeHtml(condInfo.title)}">${escapeHtml(condInfo.text)}</span>` : ''}
    <span class="pill-close" title="Удалить (или Delete)">×</span>
  `;

  // Select pill on click
  span.addEventListener('click', (e) => {
    if (e.target.classList.contains('pill-close')) return;
    e.stopPropagation();
    selectPill(block.id);
  });

  // Double click on matrix pill opens 2D matrix builder
  span.addEventListener('dblclick', (e) => {
    e.stopPropagation();
    if (block.type === 'matrix_checkbox' || block.type === 'matrix_radio') {
      openMatrixBuilderModal(block.id);
    }
  });

  // Remove pill on close button
  const closeBtn = span.querySelector('.pill-close');
  if (closeBtn) {
    closeBtn.addEventListener('click', (e) => {
      e.stopPropagation();
      deleteBlock(block.id);
    });
  }

  return span;
}

// Select pill and open inspector
function selectPill(blockId) {
  selectedBlockId = blockId;
  updateRelatedPillHighlights(blockId);
  openTagInspector(blockId);
}

// Deselect pills and close inspector
function unselectPills() {
  selectedBlockId = null;
  updateRelatedPillHighlights(null);
  closeTagInspector();
}

// Delete block from template and canvas
function deleteBlock(blockId) {
  const pill = getPillElementById(blockId);
  if (pill) pill.remove();
  delete templateBlocksMap[blockId];

  // Clean up orphaned show_if references in child blocks immediately
  let unlinkedCount = 0;
  Object.values(templateBlocksMap).forEach(other => {
    if (other && other.show_if && other.show_if.field_id === blockId) {
      other.show_if = null;
      updatePillVisual(other.id);
      unlinkedCount++;
    }
  });
  if (unlinkedCount > 0) {
    showToast(`Снято условие показа у зависимых блоков: ${unlinkedCount}`, 'info');
  }

  if (selectedBlockId === blockId) {
    unselectPills();
  } else if (selectedBlockId) {
    updateRelatedPillHighlights(selectedBlockId);
  }
  updateEditorCharCount();
  updateLivePreview();
  recordEditorHistory(true);
}

// Insert block into canvas at saved cursor position
function insertBlockIntoCanvas(newBlock) {
  window.insertBlockIntoCanvas = insertBlockIntoCanvas;
  templateBlocksMap[newBlock.id] = newBlock;
  const pill = createPillElement(newBlock);
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;

  canvas.focus();
  let inserted = false;
  if (savedRange && canvas.contains(savedRange.commonAncestorContainer)) {
    try {
      savedRange.deleteContents();
      savedRange.insertNode(pill);

      // Move caret after the inserted pill
      const space = document.createTextNode(' ');
      pill.after(space);

      const newRange = document.createRange();
      newRange.setStartAfter(space);
      newRange.setEndAfter(space);
      const sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(newRange);
      savedRange = newRange.cloneRange();
      inserted = true;
    } catch (err) {
      console.warn('Range insertion error:', err);
    }
  }

  if (!inserted) {
    canvas.appendChild(pill);
    const space = document.createTextNode(' ');
    canvas.appendChild(space);
  }

  selectPill(newBlock.id);
  updateEditorCharCount();
  updateLivePreview();
  recordEditorHistory(true);

  // Focus label in inspector
  const labelInput = document.getElementById('prop-label');
  if (labelInput) {
    labelInput.focus();
    labelInput.select();
  }
}

// Serialize editor canvas DOM and templateBlocksMap into a list of Block dictionaries
function serializeEditorToBlocks() {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return [];
  const blocks = [];
  let textAccumulator = '';

  function flushText() {
    if (textAccumulator.length > 0) {
      blocks.push({
        id: 'txt_' + Math.random().toString(36).substr(2, 6),
        type: 'text',
        content: textAccumulator
      });
      textAccumulator = '';
    }
  }

  function processNode(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      textAccumulator += node.nodeValue;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.classList && node.classList.contains('editor-pill')) {
        flushText();
        const blockId = node.getAttribute('data-block-id');
        if (blockId && templateBlocksMap[blockId]) {
          const bData = JSON.parse(JSON.stringify(templateBlocksMap[blockId]));
          bData.emit = true;
          blocks.push(bData);
        }
      } else if (node.tagName === 'BR') {
        textAccumulator += '\n';
      } else {
        const tag = node.tagName;
        const isBlock = ['DIV', 'P', 'LI'].includes(tag);
        if (isBlock && textAccumulator.length > 0 && !textAccumulator.endsWith('\n')) {
          textAccumulator += '\n';
        }
        let openTag = '';
        let closeTag = '';
        if (tag === 'B' || tag === 'STRONG') {
          openTag = '<b>';
          closeTag = '</b>';
        } else if (tag === 'I' || tag === 'EM') {
          openTag = '<i>';
          closeTag = '</i>';
        } else if (tag === 'U') {
          openTag = '<u>';
          closeTag = '</u>';
        } else if (tag === 'SPAN' && node.style) {
          const fw = node.style.fontWeight;
          if (fw === 'bold' || parseInt(fw, 10) >= 600) {
            openTag += '<b>';
            closeTag = '</b>' + closeTag;
          }
          if (node.style.fontStyle === 'italic') {
            openTag += '<i>';
            closeTag = '</i>' + closeTag;
          }
          if ((node.style.textDecoration || '').includes('underline')) {
            openTag += '<u>';
            closeTag = '</u>' + closeTag;
          }
        }
        textAccumulator += openTag;
        for (const child of node.childNodes) {
          processNode(child);
        }
        textAccumulator += closeTag;
        if (isBlock && !textAccumulator.endsWith('\n')) {
          textAccumulator += '\n';
        }
      }
    }
  }

  for (const child of canvas.childNodes) {
    processNode(child);
  }
  flushText();

  return blocks;
}

// Update character count display in canvas header
function updateEditorCharCount() {
  const canvas = document.getElementById('editor-canvas');
  const countEl = document.getElementById('editor-char-count');
  if (canvas && countEl) {
    countEl.innerText = `${canvas.innerText.length} симв.`;
  }
}

// Update live preview of final report text
let previewDebounceTimer = null;
let lastRenderedPreviewRaw = '';

function updateLivePreview() {
  window.updateLivePreview = updateLivePreview;
  if (!isLoadingTemplate) {
    scheduleAutoSave();
    if (!isRestoringHistory) {
      recordEditorHistory(false);
    }
  }
  clearTimeout(previewDebounceTimer);
  previewDebounceTimer = setTimeout(async () => {
    if (!window.pywebview || !window.pywebview.api) return;
    try {
      const blocks = serializeEditorToBlocks();

      // Synthesize sample default values for preview
      const sampleValues = {};
      blocks.forEach(b => {
        if (b.type === 'input') {
          if (b.auto_time_format) {
            sampleValues[b.id] = formatAutoTime(b.default) || '13:31';
          } else {
            sampleValues[b.id] = b.default || '...';
          }
        } else if (b.type === 'date') {
          sampleValues[b.id] = new Date().toLocaleDateString('ru-RU');
        } else if (b.type === 'radio') {
          sampleValues[b.id] = '';
        } else if (b.type === 'calc') {
          // If preset nascet, feed sample stenosis values if missing
          if (b.preset === 'nascet') {
            if (!sampleValues['d_stenosis']) sampleValues['d_stenosis'] = '2.0';
            if (!sampleValues['d_normal']) sampleValues['d_normal'] = '6.0';
          } else if (b.preset === 'ellipsoid_cm' || b.preset === 'ellipsoid_mm') {
            if (!sampleValues['a']) sampleValues['a'] = '4.5';
            if (!sampleValues['b']) sampleValues['b'] = '2.0';
            if (!sampleValues['c']) sampleValues['c'] = '1.8';
          } else if (b.preset === 'bmi') {
            if (!sampleValues['weight']) sampleValues['weight'] = '75';
            if (!sampleValues['height']) sampleValues['height'] = '178';
          } else if (b.formula) {
            extractFormulaVarIds(b.formula).forEach(v => {
              if (sampleValues[v] === undefined) sampleValues[v] = '10';
            });
          }
        }
      });

      const rendered = await window.pywebview.api.render_template_preview(blocks, sampleValues);
      lastRenderedPreviewRaw = rendered || '';
      const previewBox = document.getElementById('main-preview-text');
      const previewCount = document.getElementById('preview-chars-count');
      if (previewBox) previewBox.innerHTML = renderSafeRichHtml(rendered);
      if (previewCount) previewCount.innerText = `${stripRichTags(rendered).length} симв.`;
    } catch (err) {
      console.error('Live preview error:', err);
    }
  }, 120);
}

// Toggle Sidebar & Tag Inspector Panel
function setSidebarCollapsed(collapsed) {
  const sidebar = document.getElementById('app-sidebar');
  const btn = document.getElementById('btn-toggle-sidebar');
  if (sidebar) {
    sidebar.classList.toggle('collapsed', Boolean(collapsed));
  }
  if (btn) {
    btn.classList.toggle('active', !collapsed);
  }
}

function setInspectorCollapsed(collapsed) {
  const inspector = document.getElementById('editor-inspector-column');
  const resizer = document.getElementById('inspector-resizer');
  const isCol = Boolean(collapsed);
  if (inspector) {
    // Reset custom width so expanding always restores standard width
    inspector.style.width = '';
    inspector.classList.toggle('collapsed', isCol);
  }
  if (resizer) {
    resizer.style.display = isCol ? 'none' : 'block';
  }
}

function initInspectorResizer() {
  const resizer = document.getElementById('inspector-resizer');
  const inspector = document.getElementById('editor-inspector-column');
  if (!resizer || !inspector) return;

  let startX = 0;
  let startWidth = 340;
  let isDragging = false;

  resizer.addEventListener('mousedown', (e) => {
    if (e.button !== 0 || inspector.classList.contains('collapsed')) return;
    isDragging = true;
    startX = e.clientX;
    startWidth = inspector.getBoundingClientRect().width;
    inspector.classList.add('resizing');
    resizer.classList.add('resizing');
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'col-resize';
    e.preventDefault();
  });

  window.addEventListener('mousemove', (e) => {
    if (!isDragging) return;
    const dx = startX - e.clientX;
    const newWidth = Math.max(260, Math.min(700, Math.round(startWidth + dx)));
    inspector.style.width = `${newWidth}px`;
  });

  window.addEventListener('mouseup', () => {
    if (!isDragging) return;
    isDragging = false;
    inspector.classList.remove('resizing');
    resizer.classList.remove('resizing');
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
  });
}

function updateCanvasSelectionPillHighlight() {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  const pills = canvas.querySelectorAll('.editor-pill');
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0) {
    pills.forEach(p => p.classList.remove('pill-range-selected'));
    return;
  }
  const range = sel.getRangeAt(0);
  if (range.collapsed || !canvas.contains(range.commonAncestorContainer)) {
    pills.forEach(p => p.classList.remove('pill-range-selected'));
    return;
  }
  pills.forEach(p => {
    let inside = false;
    try {
      inside = range.intersectsNode(p);
    } catch (_) {
      inside = false;
    }
    p.classList.toggle('pill-range-selected', inside);
  });
}

// Open and populate Tag Inspector
function openTagInspector(blockId) {
  const block = templateBlocksMap[blockId];
  const emptyEl = document.getElementById('inspector-empty');
  const activeEl = document.getElementById('inspector-active');

  if (!block) {
    closeTagInspector();
    return;
  }

  // Automatically expand Tag Inspector when a tag is selected for editing
  setInspectorCollapsed(false);

  emptyEl.style.display = 'none';
  activeEl.style.display = 'flex';

  // Badge & Icon
  const isTime = block.type === 'input' && block.auto_time_format;
  const typeTextMap = {
    text: 'Условный фрагмент',
    input: isTime ? 'Время' : 'Текст / Число',
    radio: 'Выбор одного',
    matrix_checkbox: 'Матрица чекбоксов',
    matrix_radio: 'Матрица радио',
    matrix: 'Матрица',
    date: 'Дата исследования',
    calc: 'Калькулятор'
  };
  document.getElementById('inspector-type-text').innerText = typeTextMap[block.type] || block.type;
  document.getElementById('inspector-type-icon').innerHTML = getPillIcon(block.type, block);

  // Common properties
  document.getElementById('prop-label').value = block.label || '';
  document.getElementById('prop-id').value = block.id || '';
  document.getElementById('prop-required').checked = Boolean(block.required);
  document.getElementById('prop-prefix').value = block.prefix || '';
  document.getElementById('prop-suffix').value = block.suffix || '';

  // Keep relation and extra sections collapsed by default on tag selection
  const relDetails = document.getElementById('inspector-relation-details');
  if (relDetails) relDetails.open = false;
  const extraDetails = document.getElementById('inspector-extra-details');
  if (extraDetails) extraDetails.open = false;
  const relBadge = document.getElementById('inspector-relation-badge');
  if (relBadge) {
    relBadge.style.display = (block.show_if && block.show_if.field_id) ? 'inline-flex' : 'none';
  }

  // Conditional Visibility ("Показывать только если...")
  const parentSelect = document.getElementById('prop-show-if-parent');
  parentSelect.innerHTML = '';
  const defaultOpt = document.createElement('option');
  defaultOpt.value = '';
  defaultOpt.textContent = '(Всегда показывать)';
  parentSelect.appendChild(defaultOpt);

  const allowedParentTypes = ['radio', 'input', 'matrix_radio', 'calc'];
  const addedParentIds = new Set();
  Object.values(templateBlocksMap).forEach(other => {
    if (other && other.id !== block.id && allowedParentTypes.includes(other.type)) {
      const opt = document.createElement('option');
      opt.value = other.id;
      const createsCycle = wouldCreateCycle(templateBlocksMap, block.id, other.id);
      opt.textContent = `${other.label || other.id} [${other.id}]${createsCycle ? ' (цикл запрещён)' : ''}`;
      if (createsCycle) {
        opt.disabled = true;
      }
      parentSelect.appendChild(opt);
      addedParentIds.add(other.id);
    }
  });

  const showIf = block.show_if;
  const valGroup = document.getElementById('prop-show-if-val-group');
  const valContainer = document.getElementById('prop-show-if-val-container');

  let matchedParentId = '';
  if (showIf && showIf.field_id) {
    if (templateBlocksMap[showIf.field_id] && showIf.field_id !== block.id) {
      matchedParentId = showIf.field_id;
    } else {
      const trimmedFieldId = String(showIf.field_id).trim();
      const fallbackParent = Object.values(templateBlocksMap).find(
        other => other && other.id !== block.id && String(other.id).trim() === trimmedFieldId
      );
      if (fallbackParent) {
        matchedParentId = fallbackParent.id;
        showIf.field_id = matchedParentId;
      }
    }
  }

  if (matchedParentId) {
    if (!addedParentIds.has(matchedParentId)) {
      const parentObj = templateBlocksMap[matchedParentId];
      const extraOpt = document.createElement('option');
      extraOpt.value = matchedParentId;
      extraOpt.textContent = `${parentObj.label || matchedParentId} [${matchedParentId}]`;
      parentSelect.appendChild(extraOpt);
    }
    parentSelect.value = matchedParentId;
    valGroup.style.display = 'block';
    renderShowIfValueControl(matchedParentId, showIf);
  } else {
    if (showIf && showIf.field_id) {
      // Parent block does not exist in templateBlocksMap; clean up broken link safely
      block.show_if = null;
      const pill = getPillElementById(block.id);
      pill?.querySelector('.pill-cond')?.remove();
    }
    parentSelect.value = '';
    valGroup.style.display = 'none';
    valContainer.innerHTML = '';
  }

  // Type specific sections
  const snippetSec = document.getElementById('inspector-snippet-settings');
  if (snippetSec) snippetSec.style.display = block.type === 'text' ? 'block' : 'none';
  if (block.type === 'text') {
    const snippetEl = document.getElementById('prop-snippet-content');
    if (snippetEl) snippetEl.value = block.content || '';
  }
  document.getElementById('inspector-input-settings').style.display = block.type === 'input' ? 'block' : 'none';
  document.getElementById('inspector-radio-settings').style.display = block.type === 'radio' ? 'block' : 'none';
  document.getElementById('inspector-calc-settings').style.display = block.type === 'calc' ? 'block' : 'none';
  document.getElementById('inspector-date-settings').style.display = block.type === 'date' ? 'block' : 'none';
  document.getElementById('inspector-matrix-settings').style.display = (block.type === 'matrix_checkbox' || block.type === 'matrix_radio') ? 'block' : 'none';

  if (block.type === 'input') {
    document.getElementById('prop-input-type').value = block.input_type || 'text';
    document.getElementById('prop-input-autotime').checked = Boolean(block.auto_time_format);
    const hideEmitEl = document.getElementById('prop-input-hide-emit');
    if (hideEmitEl) hideEmitEl.checked = (block.emit === false);
  } else if (block.type === 'radio') {
    renderRadioOptionsTable(block.options || []);
  } else if (block.type === 'calc') {
    document.getElementById('prop-calc-preset').value = block.preset || '';
    document.getElementById('prop-calc-formula').value = block.formula || '';
    document.getElementById('prop-calc-precision').value = block.precision !== undefined ? block.precision : 1;
    document.getElementById('prop-calc-unit').value = block.unit || '';
    const calcFmtEl = document.getElementById('prop-calc-format');
    if (calcFmtEl) calcFmtEl.value = block.format || '';
    const calcHideEl = document.getElementById('prop-calc-hide-inputs');
    if (calcHideEl) calcHideEl.checked = Boolean(block.hide_inputs);
    updateCalcHelperBox(block);
  } else if (block.type === 'date') {
    const fmt = block.format || '%d.%m.%Y';
    document.getElementById('prop-date-format').value = fmt;
    const sel = document.getElementById('prop-date-format-select');
    const hasOpt = Array.from(sel.options).some(o => o.value === fmt);
    sel.value = hasOpt ? fmt : 'custom';
  } else if (block.type === 'matrix_checkbox' || block.type === 'matrix_radio') {
    const modeText = block.type === 'matrix_radio' ? 'Один вариант в строке (радио)' : 'Несколько вариантов в строке (чекбоксы)';
    const rowCount = (block.rows || []).length;
    const colCount = (block.cols || []).length;
    const modeEl = document.getElementById('matrix-info-mode');
    const dimsEl = document.getElementById('matrix-info-dims');
    if (modeEl) modeEl.innerText = modeText;
    if (dimsEl) dimsEl.innerText = `${rowCount} строк × ${colCount} столбцов`;
  }

  renderIcons();
}

// Close Tag Inspector and reset view
function closeTagInspector() {
  selectedBlockId = null;
  document.getElementById('inspector-active').style.display = 'none';
  document.getElementById('inspector-empty').style.display = 'flex';
}

// Render dynamic input or select for show_if condition
function renderShowIfValueControl(parentId, showIfOrValue) {
  const valContainer = document.getElementById('prop-show-if-val-container');
  if (!valContainer) return;
  valContainer.innerHTML = '';

  const parentBlock = templateBlocksMap[parentId];
  if (!parentBlock) {
    return;
  }

  const showIfObj = (showIfOrValue && typeof showIfOrValue === 'object' && !Array.isArray(showIfOrValue))
    ? showIfOrValue
    : { equals: showIfOrValue };
  const currentValue = showIfObj.equals;

  const isNumericParent = parentBlock.type === 'calc' || (parentBlock.type === 'input' && parentBlock.input_type === 'number');

  if (isNumericParent) {
    const currentOp = showIfObj.operator || 'eq';
    const opSelect = document.createElement('select');
    opSelect.id = 'prop-show-if-operator';
    opSelect.className = 'form-input';
    opSelect.style.height = '28px';
    opSelect.style.fontSize = '11.5px';
    opSelect.style.marginBottom = '6px';

    const ops = [
      { value: 'eq', label: 'Равно (=)' },
      { value: 'gt', label: 'Больше (>)' },
      { value: 'lt', label: 'Меньше (<)' },
      { value: 'gte', label: 'Больше или равно (>=)' },
      { value: 'lte', label: 'Меньше или равно (<=)' },
      { value: 'range', label: 'Диапазон (от X до Y)' }
    ];
    ops.forEach(o => {
      const optEl = document.createElement('option');
      optEl.value = o.value;
      optEl.textContent = o.label;
      if (o.value === currentOp) optEl.selected = true;
      opSelect.appendChild(optEl);
    });

    const inputsWrap = document.createElement('div');
    inputsWrap.id = 'prop-show-if-num-inputs';

    const renderNumInputs = (op) => {
      inputsWrap.innerHTML = '';
      const curShowIf = selectedBlockId && templateBlocksMap[selectedBlockId]?.show_if;
      if (op === 'range') {
        const row = document.createElement('div');
        row.style.display = 'grid';
        row.style.gridTemplateColumns = '1fr 1fr';
        row.style.gap = '6px';

        const minInput = document.createElement('input');
        minInput.type = 'number';
        minInput.step = 'any';
        minInput.id = 'prop-show-if-min';
        minInput.className = 'form-input';
        minInput.placeholder = 'От X';
        minInput.value = curShowIf?.min ?? showIfObj.min ?? '';
        minInput.addEventListener('input', (e) => {
          if (selectedBlockId && templateBlocksMap[selectedBlockId]?.show_if) {
            const v = e.target.value;
            templateBlocksMap[selectedBlockId].show_if.min = v === '' ? null : parseFloat(v);
            updateLivePreview();
          }
        });

        const maxInput = document.createElement('input');
        maxInput.type = 'number';
        maxInput.step = 'any';
        maxInput.id = 'prop-show-if-max';
        maxInput.className = 'form-input';
        maxInput.placeholder = 'До Y';
        maxInput.value = curShowIf?.max ?? showIfObj.max ?? '';
        maxInput.addEventListener('input', (e) => {
          if (selectedBlockId && templateBlocksMap[selectedBlockId]?.show_if) {
            const v = e.target.value;
            templateBlocksMap[selectedBlockId].show_if.max = v === '' ? null : parseFloat(v);
            updateLivePreview();
          }
        });

        row.appendChild(minInput);
        row.appendChild(maxInput);
        inputsWrap.appendChild(row);
      } else {
        const input = document.createElement('input');
        input.type = 'number';
        input.step = 'any';
        input.id = 'prop-show-if-equals';
        input.className = 'form-input';
        input.value = curShowIf?.equals ?? currentValue ?? '';
        input.placeholder = 'Числовое значение';
        input.autocomplete = 'off';
        input.addEventListener('input', (e) => {
          if (selectedBlockId && templateBlocksMap[selectedBlockId]?.show_if) {
            templateBlocksMap[selectedBlockId].show_if.equals = e.target.value;
            updateLivePreview();
          }
        });
        inputsWrap.appendChild(input);
      }
    };

    opSelect.addEventListener('change', (e) => {
      if (selectedBlockId && templateBlocksMap[selectedBlockId]?.show_if) {
        const si = templateBlocksMap[selectedBlockId].show_if;
        si.operator = e.target.value;
        if (e.target.value !== 'range') {
          delete si.min;
          delete si.max;
        }
        renderNumInputs(e.target.value);
        updateLivePreview();
      }
    });

    valContainer.appendChild(opSelect);
    valContainer.appendChild(inputsWrap);
    renderNumInputs(currentOp);
  } else if (parentBlock.type === 'radio' && parentBlock.options && parentBlock.options.length > 0) {
    const select = document.createElement('select');
    select.id = 'prop-show-if-equals';
    select.className = 'form-input';
    select.style.height = '28px';
    select.style.fontSize = '11.5px';

    const placeholderOpt = document.createElement('option');
    placeholderOpt.value = '';
    placeholderOpt.innerText = '— Выберите ответ —';
    select.appendChild(placeholderOpt);

    const targetTrimmed = String(currentValue ?? '').trim();
    let matchedAny = false;

    parentBlock.options.forEach(opt => {
      const optEl = document.createElement('option');
      optEl.value = opt.label;
      optEl.innerText = `${opt.label} (${opt.output})`;
      if (
        String(opt.label) === String(currentValue ?? '') ||
        String(opt.output) === String(currentValue ?? '') ||
        (targetTrimmed !== '' && (String(opt.label).trim() === targetTrimmed || String(opt.output).trim() === targetTrimmed))
      ) {
        optEl.selected = true;
        matchedAny = true;
      }
      select.appendChild(optEl);
    });

    if (!matchedAny && targetTrimmed !== '') {
      const fallbackOpt = document.createElement('option');
      fallbackOpt.value = String(currentValue);
      fallbackOpt.innerText = `${String(currentValue)} (не найдено!)`;
      fallbackOpt.selected = true;
      select.appendChild(fallbackOpt);
    } else if (!matchedAny) {
      placeholderOpt.selected = true;
    }

    select.addEventListener('change', (e) => {
      if (selectedBlockId && templateBlocksMap[selectedBlockId] && templateBlocksMap[selectedBlockId].show_if) {
        templateBlocksMap[selectedBlockId].show_if.equals = e.target.value;
        updatePillVisual(selectedBlockId);
        updateLivePreview();
        recordEditorHistory(true);
      }
    });

    valContainer.appendChild(select);
  } else {
    const input = document.createElement('input');
    input.type = 'text';
    input.id = 'prop-show-if-equals';
    input.className = 'form-input';
    input.value = currentValue ?? '';
    input.placeholder = 'Ожидаемое значение';
    input.autocomplete = 'off';

    input.addEventListener('input', (e) => {
      if (selectedBlockId && templateBlocksMap[selectedBlockId] && templateBlocksMap[selectedBlockId].show_if) {
        templateBlocksMap[selectedBlockId].show_if.equals = e.target.value;
        updateLivePreview();
      }
    });

    valContainer.appendChild(input);
  }
}

// Render Radio options table
let editingRadioOptionState = null;
const radioOutputHistory = { stack: [], index: -1 };

function updateRadioOutputUndoRedoButtons() {
  const undoBtn = document.getElementById('btn-radio-output-undo');
  const redoBtn = document.getElementById('btn-radio-output-redo');
  if (undoBtn) undoBtn.disabled = radioOutputHistory.index <= 0;
  if (redoBtn) redoBtn.disabled = radioOutputHistory.index < 0 || radioOutputHistory.index >= radioOutputHistory.stack.length - 1;
}

function resetRadioOutputHistory(initialValue) {
  const textarea = document.getElementById('radio-output-editor-textarea');
  radioOutputHistory.stack = [{
    value: initialValue || '',
    start: textarea ? textarea.selectionStart : 0,
    end: textarea ? textarea.selectionEnd : 0
  }];
  radioOutputHistory.index = 0;
  updateRadioOutputUndoRedoButtons();
}

function recordRadioOutputHistory() {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea) return;
  const entry = {
    value: textarea.value,
    start: textarea.selectionStart,
    end: textarea.selectionEnd
  };
  const current = radioOutputHistory.stack[radioOutputHistory.index];
  if (current && current.value === entry.value) return;
  if (radioOutputHistory.index < radioOutputHistory.stack.length - 1) {
    radioOutputHistory.stack = radioOutputHistory.stack.slice(0, radioOutputHistory.index + 1);
  }
  radioOutputHistory.stack.push(entry);
  if (radioOutputHistory.stack.length > 100) {
    radioOutputHistory.stack.shift();
  }
  radioOutputHistory.index = radioOutputHistory.stack.length - 1;
  updateRadioOutputUndoRedoButtons();
}

function undoRadioOutput() {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea || radioOutputHistory.index <= 0) return;
  radioOutputHistory.index -= 1;
  const entry = radioOutputHistory.stack[radioOutputHistory.index];
  textarea.value = entry.value;
  textarea.focus();
  textarea.setSelectionRange(entry.start, entry.end);
  updateRadioOutputUndoRedoButtons();
}

function redoRadioOutput() {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea || radioOutputHistory.index >= radioOutputHistory.stack.length - 1) return;
  radioOutputHistory.index += 1;
  const entry = radioOutputHistory.stack[radioOutputHistory.index];
  textarea.value = entry.value;
  textarea.focus();
  textarea.setSelectionRange(entry.start, entry.end);
  updateRadioOutputUndoRedoButtons();
}

function applyCaseToRadioOutput(mode) {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea) return;
  const start = textarea.selectionStart;
  const end = textarea.selectionEnd;
  if (start === end) {
    showToast('Выделите текст для изменения регистра', 'info');
    return;
  }
  const val = textarea.value;
  const prefix = val.slice(0, start).trimEnd();
  const lastCh = prefix.length > 0 ? prefix[prefix.length - 1] : '';
  const sentenceState = {
    atSentenceStart: prefix.length === 0 || /[.!?\n]/.test(lastCh)
  };
  const selected = val.slice(start, end);
  const transformed = transformCaseText(selected, mode, sentenceState);
  textarea.value = val.slice(0, start) + transformed + val.slice(end);
  textarea.focus();
  textarea.setSelectionRange(start, start + transformed.length);
  recordRadioOutputHistory();
}

function insertSymbolInRadioOutput(symbol) {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea) return;
  textarea.focus();
  const start = textarea.selectionStart;
  const end = textarea.selectionEnd;
  const val = textarea.value;

  if (symbol === '«»') {
    if (start !== end) {
      const wrapped = `«${val.slice(start, end)}»`;
      textarea.value = val.slice(0, start) + wrapped + val.slice(end);
      textarea.setSelectionRange(start + wrapped.length, start + wrapped.length);
    } else {
      textarea.value = val.slice(0, start) + '«»' + val.slice(end);
      textarea.setSelectionRange(start + 1, start + 1);
    }
  } else {
    textarea.value = val.slice(0, start) + symbol + val.slice(end);
    const pos = start + symbol.length;
    textarea.setSelectionRange(pos, pos);
  }
  recordRadioOutputHistory();
}

function cleanRadioOutputWhitespace() {
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (!textarea) return;
  const start = textarea.selectionStart;
  const end = textarea.selectionEnd;
  const hasSelection = start !== end;
  const val = textarea.value;

  if (hasSelection) {
    const cleaned = cleanTextWhitespace(val.slice(start, end));
    textarea.value = val.slice(0, start) + cleaned + val.slice(end);
    textarea.focus();
    textarea.setSelectionRange(start, start + cleaned.length);
  } else {
    textarea.value = cleanTextWhitespace(val);
    textarea.focus();
  }
  recordRadioOutputHistory();
  showToast(hasSelection ? 'Лишние пробелы в выделении удалены' : 'Лишние пробелы и пустые строки очищены', 'success');
}

function openLargeTextEditorModal({ title, value, onSave }) {
  editingRadioOptionState = { customOnSave: onSave };
  const titleEl = document.getElementById('radio-output-editor-title');
  if (titleEl) {
    titleEl.textContent = title || 'Текст в протокол';
  }
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (textarea) {
    textarea.value = value || '';
  }
  resetRadioOutputHistory(value || '');

  const card = document.getElementById('modal-radio-output-card');
  const workspace = document.querySelector('.editor-main-grid');
  if (card && workspace) {
    const rect = workspace.getBoundingClientRect();
    if (rect.width > 300 && rect.height > 200) {
      card.style.width = `${Math.round(rect.width)}px`;
      card.style.height = `${Math.round(rect.height)}px`;
    }
  }

  openModal('modal-radio-output-editor');
  const modalEl = document.getElementById('modal-radio-output-editor');
  if (modalEl) modalEl.style.zIndex = '9999';
  setTimeout(() => textarea?.focus(), 30);
}

function openRadioOutputEditor(blockId, optIdx, fromGraph = false) {
  let opt = null;
  if (fromGraph && graphState.draftOptions && graphState.draftOptions[optIdx]) {
    opt = graphState.draftOptions[optIdx];
  } else {
    const block = templateBlocksMap[blockId];
    if (!block || !block.options || !block.options[optIdx]) return;
    opt = block.options[optIdx];
  }
  editingRadioOptionState = { blockId, optIdx, fromGraph };

  const titleEl = document.getElementById('radio-output-editor-title');
  if (titleEl) {
    titleEl.textContent = `Текст в протокол — «${opt.label || 'Вариант'}»`;
  }
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (textarea) {
    textarea.value = opt.output || '';
  }
  resetRadioOutputHistory(opt.output || '');

  const card = document.getElementById('modal-radio-output-card');
  const workspace = document.querySelector('.editor-main-grid');
  if (card && workspace) {
    const rect = workspace.getBoundingClientRect();
    if (rect.width > 300 && rect.height > 200) {
      card.style.width = `${Math.round(rect.width)}px`;
      card.style.height = `${Math.round(rect.height)}px`;
    }
  }

  openModal('modal-radio-output-editor');
  const modalEl = document.getElementById('modal-radio-output-editor');
  if (modalEl) modalEl.style.zIndex = '9999';
  setTimeout(() => textarea?.focus(), 30);
}

function saveRadioOutputEditor() {
  if (!editingRadioOptionState) return;
  const { blockId, optIdx, fromGraph, customOnSave } = editingRadioOptionState;
  const textarea = document.getElementById('radio-output-editor-textarea');
  if (textarea) {
    if (typeof customOnSave === 'function') {
      customOnSave(textarea.value);
    } else if (fromGraph && graphState.draftOptions && graphState.draftOptions[optIdx]) {
      graphState.draftOptions[optIdx].output = textarea.value;
      renderGraphNodeRadioTable();
    } else {
      const block = templateBlocksMap[blockId];
      if (block && block.options && block.options[optIdx]) {
        block.options[optIdx].output = textarea.value;
        if (selectedBlockId === blockId) {
          renderRadioOptionsTable(block.options);
        }
        updateLivePreview();
      }
    }
  }
  editingRadioOptionState = null;
  closeModal('modal-radio-output-editor');
}

function renderRadioOptionsTable(options) {
  const tbody = document.getElementById('prop-radio-options-tbody');
  if (!tbody) return;
  tbody.innerHTML = '';

  options.forEach((opt, idx) => {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td><input type="text" class="opt-label" value="${escapeHtml(opt.label)}" placeholder="Кнопка" autocomplete="off"></td>
      <td>
        <div style="display: flex; align-items: center; gap: 4px;">
          <input type="text" class="opt-output-inline" value="${escapeHtml(opt.output || '')}" placeholder="Текст в протокол" autocomplete="off" style="flex:1;min-width:0;height:26px;font-size:11.5px;padding:0 6px;">
          <button type="button" class="btn btn-secondary btn-sm opt-output-btn" style="height:26px;padding:0 6px;flex-shrink:0;" title="Открыть большой многострочный редактор">⤢</button>
        </div>
      </td>
      <td style="text-align: center;">
        <div class="radio-opt-actions">
          <button type="button" class="btn-opt-mini btn-opt-up" title="Вверх" ${idx === 0 ? 'disabled style="opacity:0.3;"' : ''}>↑</button>
          <button type="button" class="btn-opt-mini btn-opt-down" title="Вниз" ${idx === options.length - 1 ? 'disabled style="opacity:0.3;"' : ''}>↓</button>
          <button type="button" class="btn-remove-opt" data-opt-idx="${idx}" title="Удалить вариант">×</button>
        </div>
      </td>
    `;

    const labelInput = tr.querySelector('.opt-label');
    const outputInline = tr.querySelector('.opt-output-inline');
    const outputBtn = tr.querySelector('.opt-output-btn');
    const upBtn = tr.querySelector('.btn-opt-up');
    const downBtn = tr.querySelector('.btn-opt-down');
    const removeBtn = tr.querySelector('.btn-remove-opt');

    if (outputInline) {
      outputInline.addEventListener('input', (e) => {
        if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
          templateBlocksMap[selectedBlockId].options[idx].output = e.target.value;
          updateLivePreview();
        }
      });
    }

    labelInput.addEventListener('input', (e) => {
      if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
      const blk = templateBlocksMap[selectedBlockId];
      const oldLabel = blk.options[idx].label;
      const newLabel = e.target.value;
      blk.options[idx].label = newLabel;

      // Sync show_if.equals in all child blocks referencing this radio option
      Object.values(templateBlocksMap).forEach(other => {
        if (other && other.show_if && other.show_if.field_id === selectedBlockId && String(other.show_if.equals ?? '') === String(oldLabel)) {
          other.show_if.equals = newLabel;
          updatePillVisual(other.id);
        }
      });
      updateLivePreview();
    });

    outputBtn.addEventListener('click', (e) => {
      e.preventDefault();
      if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
        openRadioOutputEditor(selectedBlockId, idx);
      }
    });

    upBtn.addEventListener('click', (e) => {
      e.preventDefault();
      if (idx === 0 || !selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
      const opts = templateBlocksMap[selectedBlockId].options;
      [opts[idx - 1], opts[idx]] = [opts[idx], opts[idx - 1]];
      renderRadioOptionsTable(opts);
      updateLivePreview();
      recordEditorHistory(true);
    });

    downBtn.addEventListener('click', (e) => {
      e.preventDefault();
      if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
      const opts = templateBlocksMap[selectedBlockId].options;
      if (idx >= opts.length - 1) return;
      [opts[idx], opts[idx + 1]] = [opts[idx + 1], opts[idx]];
      renderRadioOptionsTable(opts);
      updateLivePreview();
      recordEditorHistory(true);
    });

    removeBtn.addEventListener('click', (e) => {
      e.preventDefault();
      if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
      const blk = templateBlocksMap[selectedBlockId];
      const removedLabel = blk.options[idx].label;
      const dependentChildren = Object.values(templateBlocksMap).filter(
        other => other && other.show_if && other.show_if.field_id === selectedBlockId && String(other.show_if.equals ?? '') === String(removedLabel)
      );
      if (dependentChildren.length > 0) {
        if (!confirm(`На вариант «${removedLabel}» завязаны зависимые блоки (${dependentChildren.length} шт.). Удалить вариант и сбросить их условие?`)) {
          return;
        }
        dependentChildren.forEach(ch => {
          ch.show_if.equals = '';
          updatePillVisual(ch.id);
        });
      }
      blk.options.splice(idx, 1);
      renderRadioOptionsTable(blk.options);
      updateLivePreview();
      recordEditorHistory(true);
    });

    tbody.appendChild(tr);
  });
}

function getAvailableCalcTagVars(excludeBlockId = null) {
  const blocks = serializeEditorToBlocks();
  const vars = [];
  blocks.forEach(b => {
    if (!b || !b.id || b.id === excludeBlockId) return;
    const title = b.label || b.id;
    if (b.type === 'matrix_checkbox' || b.type === 'matrix_radio') {
      vars.push({ id: `${b.id}_count`, label: `${title}: отмечено ячеек`, short: 'ячеек', group: title });
      vars.push({ id: `${b.id}_rows_count`, label: `${title}: отмечено строк`, short: 'строк', group: title });
      vars.push({ id: `${b.id}_sum`, label: `${title}: сумма чисел`, short: 'сумма', group: title });
      (b.cols || []).forEach((col, idx) => {
        vars.push({ id: `${b.id}_col_${idx + 1}_count`, label: `${title}: столбец «${col}»`, short: `ст.${idx + 1}: ${col}`, group: title });
      });
    } else if (b.type === 'input') {
      vars.push({ id: b.id, label: `${title}: значение поля`, short: title, group: title });
    } else if (b.type === 'radio') {
      vars.push({ id: `${b.id}_num`, label: `${title}: числовое значение`, short: 'число', group: title });
      vars.push({ id: `${b.id}_count`, label: `${title}: выбрано (0/1)`, short: '0/1', group: title });
    } else if (b.type === 'calc') {
      vars.push({ id: b.id, label: `${title}: результат расчёта`, short: 'итог', group: title });
    }
  });
  return vars;
}

function insertTextAtCursor(inputEl, text) {
  if (!inputEl) return;
  const start = inputEl.selectionStart ?? inputEl.value.length;
  const end = inputEl.selectionEnd ?? inputEl.value.length;
  const val = inputEl.value;
  inputEl.value = val.slice(0, start) + text + val.slice(end);
  const newPos = start + text.length;
  inputEl.focus();
  if (typeof inputEl.setSelectionRange === 'function') {
    inputEl.setSelectionRange(newPos, newPos);
  }
  inputEl.dispatchEvent(new Event('input', { bubbles: true }));
}

function renderCalcTagVarsPicker(containerEl, targetInputEl, excludeBlockId = null, onBeforeInsert = null) {
  if (!containerEl) return;
  const vars = getAvailableCalcTagVars(excludeBlockId);
  if (vars.length === 0) {
    containerEl.innerHTML = '';
    return;
  }

  const groups = new Map();
  vars.forEach(v => {
    if (!groups.has(v.group)) groups.set(v.group, []);
    groups.get(v.group).push(v);
  });

  let html = `<div style="margin-top: 8px; padding: 8px 10px; border: 1px solid var(--border-subtle); border-radius: var(--radius-sm); background: var(--bg-surface-2);">
    <div style="font-size: 11px; font-weight: 600; color: var(--text-secondary); margin-bottom: 6px;">Переменные из тегов шаблона (нажмите для вставки в формулу):</div>
    <div style="display: flex; flex-direction: column; gap: 6px; max-height: 165px; overflow-y: auto;">`;

  groups.forEach((items, groupName) => {
    html += `<div style="display: grid; grid-template-columns: 140px 1fr; gap: 8px; align-items: start; padding: 4px 0; border-bottom: 1px dashed var(--border-subtle);">
      <div style="font-size: 11px; font-weight: 500; color: var(--text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding-top: 2px;" title="${escapeHtml(groupName)}">${escapeHtml(groupName)}</div>
      <div style="display: flex; flex-wrap: wrap; gap: 4px;">`;
    items.forEach(v => {
      html += `<button type="button" class="btn btn-secondary btn-sm calc-tag-var-chip" data-var-id="${escapeHtml(v.id)}" title="${escapeHtml(v.label)} (${escapeHtml(v.id)})" style="padding: 2px 7px; font-size: 10.5px; height: auto; line-height: 1.4; font-family: var(--font-mono);">${escapeHtml(v.id)} <span style="font-family: var(--font-sans); opacity: 0.72;">— ${escapeHtml(v.short)}</span></button>`;
    });
    html += `</div></div>`;
  });

  html += `</div></div>`;
  containerEl.innerHTML = html;

  containerEl.querySelectorAll('.calc-tag-var-chip').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      const varId = btn.getAttribute('data-var-id');
      if (!varId) return;
      if (typeof onBeforeInsert === 'function') {
        onBeforeInsert();
      }
      insertTextAtCursor(targetInputEl, varId);
    });
  });
}

// Update helper box for Calculator presets
function updateCalcHelperBox(block) {
  const box = document.getElementById('prop-calc-helper-box');
  if (!box) return;

  const preset = block.preset || '';
  if (preset === 'nascet') {
    const hasSten = 'd_stenosis' in templateBlocksMap;
    const hasNorm = 'd_normal' in templateBlocksMap;
    let helpHtml = `<strong>NASCET (стеноз %)</strong>: <code>((D - d) / D) * 100</code>.<br>Переменные: <code>d_stenosis</code> (остаточный просвет), <code>d_normal</code> (нормальный просвет).`;
    if (!hasSten || !hasNorm) {
      helpHtml += `<br><button id="btn-helper-insert-nascet-vars" class="btn btn-secondary btn-sm" style="margin-top: 6px; font-size: 11px;">+ Вставить поля d_stenosis и d_normal</button>`;
    }
    box.innerHTML = helpHtml;

    document.getElementById('btn-helper-insert-nascet-vars')?.addEventListener('click', () => {
      if (!('d_stenosis' in templateBlocksMap)) {
        insertBlockIntoCanvas({
          id: 'd_stenosis',
          type: 'input',
          input_type: 'number',
          label: 'Остаточный просвет d',
          default: '2.0',
          suffix: ' мм',
          required: true,
          emit: true
        });
      }
      if (!('d_normal' in templateBlocksMap)) {
        insertBlockIntoCanvas({
          id: 'd_normal',
          type: 'input',
          input_type: 'number',
          label: 'Нормальный просвет D',
          default: '6.0',
          suffix: ' мм',
          required: true,
          emit: true
        });
      }
      showToast('Входные переменные для NASCET вставлены в протокол', 'success');
      selectPill(block.id);
    });
  } else if (preset === 'ellipsoid_cm' || preset === 'ellipsoid_mm') {
    const unitIn = preset === 'ellipsoid_mm' ? 'мм' : 'см';
    box.innerHTML = `<strong>Объём эллипсоида</strong>: <code>(pi / 6) * a * b * c</code>.<br>Переменные: <code>a</code>, <code>b</code>, <code>c</code> (${unitIn}).`;
  } else if (preset === 'bmi') {
    box.innerHTML = `<strong>ИМТ (BMI)</strong>: <code>вес / (рост в м)²</code>.<br>Переменные: <code>weight</code> (кг) и <code>height</code> (см).`;
  } else if (preset === 'adrenal_apw') {
    box.innerHTML = `<strong>КТ Абсолютное вымывание (APW %)</strong>: <code>((E - D) / (E - U)) * 100</code>.<br>Переменные: <code>enhanced</code>, <code>delayed</code>, <code>unenhanced</code>.`;
  } else if (preset === 'adrenal_rpw') {
    box.innerHTML = `<strong>КТ Относительное вымывание (RPW %)</strong>: <code>((E - D) / E) * 100</code>.<br>Переменные: <code>enhanced</code>, <code>delayed</code>.`;
  } else {
    box.innerHTML = `<div>Формула расчёта (разрешены: <code>+ - * / round min max abs sqrt pi</code>). Переменные подставляются по их ID из шаблона.</div><div id="prop-calc-tag-vars"></div>`;
    const pickerContainer = document.getElementById('prop-calc-tag-vars');
    const formulaInput = document.getElementById('prop-calc-formula');
    renderCalcTagVarsPicker(pickerContainer, formulaInput, block.id);
  }
}

// Auto-Save Management (on template switch, minimize/hide, or manual save) & Undo/Redo History Stack
let autoSaveTimer = null;
let hasUnsavedChanges = false;
let isLoadingTemplate = false;

const EDITOR_HISTORY_LIMIT = 80;
let editorUndoStack = [];
let editorRedoStack = [];
let editorLastSnapshotStr = '';
let editorHistoryTimer = null;
let isRestoringHistory = false;

function getCanvasCaretOffset() {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return -1;
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0) return -1;
  const range = sel.getRangeAt(0);
  if (!canvas.contains(range.startContainer)) return -1;

  let offset = 0;
  let found = false;
  function walk(node) {
    if (found) return;
    if (node === range.startContainer) {
      if (node.nodeType === Node.TEXT_NODE) {
        offset += range.startOffset;
      } else {
        for (let i = 0; i < range.startOffset && i < node.childNodes.length; i++) {
          countNode(node.childNodes[i]);
        }
      }
      found = true;
      return;
    }
    if (node.nodeType === Node.TEXT_NODE) {
      offset += node.nodeValue.length;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.classList && node.classList.contains('editor-pill')) {
        offset += 1;
        return;
      }
      if (node.tagName === 'BR') {
        offset += 1;
        return;
      }
      for (const child of node.childNodes) {
        walk(child);
        if (found) return;
      }
    }
  }
  function countNode(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      offset += node.nodeValue.length;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if ((node.classList && node.classList.contains('editor-pill')) || node.tagName === 'BR') {
        offset += 1;
      } else {
        for (const child of node.childNodes) countNode(child);
      }
    }
  }
  walk(canvas);
  return found ? offset : -1;
}

function setCanvasCaretOffset(targetOffset) {
  const canvas = document.getElementById('editor-canvas');
  if (!canvas || targetOffset < 0) return;

  let remaining = targetOffset;
  let placed = false;
  const sel = window.getSelection();
  const range = document.createRange();

  function walk(node) {
    if (placed) return;
    if (node.nodeType === Node.TEXT_NODE) {
      const len = node.nodeValue.length;
      if (remaining <= len) {
        range.setStart(node, remaining);
        range.collapse(true);
        placed = true;
        return;
      }
      remaining -= len;
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.classList && node.classList.contains('editor-pill')) {
        if (remaining === 0) {
          range.setStartBefore(node);
          range.collapse(true);
          placed = true;
          return;
        }
        remaining -= 1;
        if (remaining === 0) {
          range.setStartAfter(node);
          range.collapse(true);
          placed = true;
          return;
        }
        return;
      }
      if (node.tagName === 'BR') {
        if (remaining === 0) {
          range.setStartBefore(node);
          range.collapse(true);
          placed = true;
          return;
        }
        remaining -= 1;
        if (remaining === 0) {
          range.setStartAfter(node);
          range.collapse(true);
          placed = true;
          return;
        }
        return;
      }
      for (const child of node.childNodes) {
        walk(child);
        if (placed) return;
      }
    }
  }

  canvas.focus();
  walk(canvas);
  if (!placed) {
    range.selectNodeContents(canvas);
    range.collapse(false);
  }
  sel.removeAllRanges();
  sel.addRange(range);
  savedRange = range.cloneRange();
}

function captureEditorSnapshot() {
  const title = document.getElementById('tpl-title-input')?.value || '';
  const trigger = document.getElementById('tpl-trigger-input')?.value || '';
  const trigger_key = document.getElementById('tpl-trigger-key-select')?.value || 'space';
  const folder_id = document.getElementById('tpl-folder-select')?.value || '';
  const blocks = serializeEditorToBlocks();
  const canvas = document.getElementById('editor-canvas');
  const wasCanvasFocused = Boolean(canvas && (document.activeElement === canvas || canvas.contains(document.activeElement)));
  const caretOffset = wasCanvasFocused ? getCanvasCaretOffset() : -1;
  return {
    title,
    trigger,
    trigger_key,
    folder_id,
    blocks,
    selectedBlockId,
    caretOffset,
    wasCanvasFocused
  };
}

function updateHistoryButtons() {
  const undoBtn = document.getElementById('btn-editor-undo');
  const redoBtn = document.getElementById('btn-editor-redo');
  if (undoBtn) undoBtn.disabled = editorUndoStack.length === 0;
  if (redoBtn) redoBtn.disabled = editorRedoStack.length === 0;
}

function resetEditorHistory() {
  if (editorHistoryTimer) {
    clearTimeout(editorHistoryTimer);
    editorHistoryTimer = null;
  }
  editorUndoStack = [];
  editorRedoStack = [];
  editorLastSnapshotStr = JSON.stringify(captureEditorSnapshot());
  updateHistoryButtons();
}

function commitEditorHistorySnapshot() {
  if (isLoadingTemplate || isRestoringHistory || !selectedTemplateId) return;
  const snap = captureEditorSnapshot();
  const snapStr = JSON.stringify(snap);
  // Compare semantic state (ignoring caret-only movement)
  const prevObj = editorLastSnapshotStr ? JSON.parse(editorLastSnapshotStr) : null;
  const isSameContent = prevObj &&
    prevObj.title === snap.title &&
    prevObj.trigger === snap.trigger &&
    prevObj.trigger_key === snap.trigger_key &&
    prevObj.folder_id === snap.folder_id &&
    JSON.stringify(prevObj.blocks) === JSON.stringify(snap.blocks);
  if (isSameContent) {
    editorLastSnapshotStr = snapStr;
    return;
  }

  if (editorLastSnapshotStr) {
    editorUndoStack.push(editorLastSnapshotStr);
    if (editorUndoStack.length > EDITOR_HISTORY_LIMIT) {
      editorUndoStack.shift();
    }
  }
  editorLastSnapshotStr = snapStr;
  editorRedoStack = [];
  updateHistoryButtons();
}

function recordEditorHistory(immediate = false) {
  if (isLoadingTemplate || isRestoringHistory || !selectedTemplateId) return;
  if (editorHistoryTimer) {
    clearTimeout(editorHistoryTimer);
    editorHistoryTimer = null;
  }
  if (immediate) {
    commitEditorHistorySnapshot();
  } else {
    editorHistoryTimer = setTimeout(() => {
      editorHistoryTimer = null;
      commitEditorHistorySnapshot();
    }, 250);
  }
}

function applyEditorSnapshot(snapStr) {
  if (!snapStr) return;
  if (editorHistoryTimer) {
    clearTimeout(editorHistoryTimer);
    editorHistoryTimer = null;
  }
  const snap = JSON.parse(snapStr);
  isRestoringHistory = true;
  try {
    const titleEl = document.getElementById('tpl-title-input');
    if (titleEl) titleEl.value = snap.title || '';
    const trigEl = document.getElementById('tpl-trigger-input');
    if (trigEl) {
      trigEl.value = snap.trigger || '';
      updateTriggerConflictWarning(snap.trigger || '');
    }
    const keyEl = document.getElementById('tpl-trigger-key-select');
    if (keyEl) keyEl.value = snap.trigger_key || 'space';
    const folderEl = document.getElementById('tpl-folder-select');
    if (folderEl) folderEl.value = snap.folder_id || '';

    renderCanvasFromBlocks(snap.blocks || []);

    if (snap.selectedBlockId && templateBlocksMap[snap.selectedBlockId]) {
      selectPill(snap.selectedBlockId);
    } else {
      unselectPills();
    }

    if (snap.wasCanvasFocused && snap.caretOffset >= 0) {
      setCanvasCaretOffset(snap.caretOffset);
    }

    updateEditorCharCount();
    renderIcons();
    scheduleAutoSave();
    updateLivePreview();
  } finally {
    // Release isRestoringHistory after any synchronous DOM microtasks settle
    setTimeout(() => {
      isRestoringHistory = false;
    }, 0);
  }
}

function undoTemplateEdit() {
  if (editorHistoryTimer) {
    clearTimeout(editorHistoryTimer);
    editorHistoryTimer = null;
    commitEditorHistorySnapshot();
  }
  if (editorUndoStack.length === 0) return;
  const prevStr = editorUndoStack.pop();
  if (editorLastSnapshotStr) {
    editorRedoStack.push(editorLastSnapshotStr);
  }
  editorLastSnapshotStr = prevStr;
  applyEditorSnapshot(prevStr);
  updateHistoryButtons();
}

function redoTemplateEdit() {
  if (editorHistoryTimer) {
    clearTimeout(editorHistoryTimer);
    editorHistoryTimer = null;
  }
  if (editorRedoStack.length === 0) return;
  const nextStr = editorRedoStack.pop();
  if (editorLastSnapshotStr) {
    editorUndoStack.push(editorLastSnapshotStr);
  }
  editorLastSnapshotStr = nextStr;
  applyEditorSnapshot(nextStr);
  updateHistoryButtons();
}

function ensureEditableTextNodesBetweenPills(canvas) {
  if (!canvas) return;
  const children = Array.from(canvas.childNodes);
  for (let i = 0; i < children.length; i++) {
    const cur = children[i];
    if (cur.nodeType === Node.ELEMENT_NODE && cur.classList.contains('editor-pill')) {
      const prev = cur.previousSibling;
      if (!prev || prev.nodeType !== Node.TEXT_NODE) {
        canvas.insertBefore(document.createTextNode(''), cur);
      }
      const next = cur.nextSibling;
      if (!next || next.nodeType !== Node.TEXT_NODE) {
        canvas.insertBefore(document.createTextNode(''), next);
      }
    }
  }
}

function renderCanvasFromBlocks(blocks) {
  templateBlocksMap = {};
  (blocks || []).forEach(b => {
    const isConditionalSnippet = b.type === 'text' && ((b.show_if && b.show_if.field_id) || b.label);
    if (b.type !== 'text' || isConditionalSnippet) {
      templateBlocksMap[b.id] = JSON.parse(JSON.stringify(b));
    }
  });

  const canvas = document.getElementById('editor-canvas');
  if (!canvas) return;
  canvas.innerHTML = '';

  (blocks || []).forEach(b => {
    const isConditionalSnippet = b.type === 'text' && ((b.show_if && b.show_if.field_id) || b.label);
    if (b.type === 'text' && !isConditionalSnippet) {
      const content = b.content || '';
      const parts = content.split(/(\{([a-zA-Z0-9_]+)\})/g);
      for (let i = 0; i < parts.length; i++) {
        const part = parts[i];
        if (!part) continue;
        if (part.startsWith('{') && part.endsWith('}')) {
          const varId = part.slice(1, -1);
          if (templateBlocksMap[varId]) {
            canvas.appendChild(createPillElement(templateBlocksMap[varId]));
            continue;
          }
        }
        const span = document.createElement('span');
        span.innerHTML = renderSafeRichHtml(part);
        while (span.firstChild) {
          canvas.appendChild(span.firstChild);
        }
      }
    } else {
      canvas.appendChild(createPillElement(b));
    }
  });
  ensureEditableTextNodesBetweenPills(canvas);
}

function scheduleAutoSave() {
  if (isLoadingTemplate || !selectedTemplateId || !currentTemplate) return;
  hasUnsavedChanges = true;

  const statusEl = document.getElementById('autosave-status');
  if (statusEl) {
    statusEl.textContent = 'Есть изменения';
    statusEl.style.color = 'var(--text-muted)';
  }
}

async function performSave(isManual = false) {
  if (autoSaveTimer) {
    clearTimeout(autoSaveTimer);
    autoSaveTimer = null;
  }
  if (!selectedTemplateId || !currentTemplate) return;

  const statusEl = document.getElementById('autosave-status');
  if (statusEl) {
    statusEl.textContent = 'Сохранение...';
    statusEl.style.color = 'var(--accent-primary)';
  }

  const titleInput = document.getElementById('tpl-title-input');
  const title = titleInput ? titleInput.value.trim() : '';
  if (!title) {
    if (isManual) showToast('Введите название протокола', 'error');
    if (statusEl) statusEl.textContent = '';
    return;
  }
  const trigger = document.getElementById('tpl-trigger-input')?.value.trim() || '';
  const tKeyEl = document.getElementById('tpl-trigger-key-select');
  const trigger_key = tKeyEl ? tKeyEl.value : 'space';
  const folder_id = document.getElementById('tpl-folder-select')?.value || null;
  const blocks = serializeEditorToBlocks();

  const payload = {
    id: selectedTemplateId,
    title,
    trigger,
    trigger_key,
    folder_id,
    blocks,
    updated_at: new Date().toISOString()
  };

  if (window.pywebview && window.pywebview.api) {
    try {
      const saved = await window.pywebview.api.save_template(payload);
      hasUnsavedChanges = false;
      currentTemplate = saved;
      const breadcrumbEl = document.getElementById('tpl-breadcrumb-id');
      if (breadcrumbEl) breadcrumbEl.innerText = saved.file_name || saved.id;
      const idx = templates.findIndex(t => t.id === saved.id);
      if (idx !== -1) templates[idx] = saved;
      renderTree(document.getElementById('tree-search-input')?.value || '');

      if (statusEl) {
        statusEl.textContent = 'Сохранено ✓';
        statusEl.style.color = 'var(--status-active-text)';
        setTimeout(() => {
          if (statusEl.textContent === 'Сохранено ✓') {
            statusEl.textContent = '';
          }
        }, 2000);
      }

      if (isManual) {
        showToast(`Шаблон «${title}» успешно сохранен`, 'success');
      }
    } catch (err) {
      console.error('Error saving template:', err);
      if (statusEl) {
        statusEl.textContent = 'Ошибка';
        statusEl.style.color = 'var(--status-danger-text)';
      }
      if (isManual) {
        showToast('Ошибка при сохранении шаблона', 'error');
      }
    }
  }
}

// Select Template and load into Visual Editor
async function selectTemplate(templateId) {
  if (hasUnsavedChanges) {
    await performSave(false);
  }
  hasUnsavedChanges = false;
  isLoadingTemplate = true;
  selectedTemplateId = templateId;
  const template = templates.find(t => t.id === templateId);
  currentTemplate = template;

  // Update tree highlight
  document.querySelectorAll('.tree-template').forEach(el => {
    if (el.getAttribute('data-template-id') === templateId) {
      el.classList.add('selected');
    } else {
      el.classList.remove('selected');
    }
  });

  const emptyView = document.getElementById('content-empty');
  const selectedView = document.getElementById('content-selected');

  if (!template) {
    emptyView.style.display = 'flex';
    selectedView.style.display = 'none';
    isLoadingTemplate = false;
    return;
  }

  emptyView.style.display = 'none';
  selectedView.style.display = 'flex';

  // Folder select dropdown in header
  const folderSelect = document.getElementById('tpl-folder-select');
  folderSelect.innerHTML = `<option value="">(Без папки)</option>`;
  folders.forEach(f => {
    folderSelect.innerHTML += `<option value="${f.id}">${escapeHtml(f.name)}</option>`;
  });
  folderSelect.value = template.folder_id || '';

  // Breadcrumbs & Title & Trigger
  const breadcrumbEl = document.getElementById('tpl-breadcrumb-id');
  if (breadcrumbEl) breadcrumbEl.innerText = template.file_name || template.id;
  if (folderSelect) folderSelect.title = `Папка шаблона (${template.file_name || template.id})`;
  document.getElementById('tpl-title-input').value = template.title || '';
  document.getElementById('tpl-trigger-input').value = template.trigger || '';
  updateTriggerConflictWarning(template.trigger || '');
  const triggerKeySelect = document.getElementById('tpl-trigger-key-select');
  if (triggerKeySelect) {
    triggerKeySelect.value = (!template.trigger_key || template.trigger_key === 'default') ? 'space' : template.trigger_key;
  }

  // Populate templateBlocksMap
  templateBlocksMap = {};
  (template.blocks || []).forEach(b => {
    const isConditionalSnippet = b.type === 'text' && ((b.show_if && b.show_if.field_id) || b.label);
    if (b.type !== 'text' || isConditionalSnippet) {
      templateBlocksMap[b.id] = JSON.parse(JSON.stringify(b));
    }
  });

  // Populate Editor Canvas
  const canvas = document.getElementById('editor-canvas');
  canvas.innerHTML = '';

  const blocks = template.blocks || [];
  blocks.forEach(b => {
    const isConditionalSnippet = b.type === 'text' && ((b.show_if && b.show_if.field_id) || b.label);
    if (b.type === 'text' && !isConditionalSnippet) {
      const content = b.content || '';
      // Check for {variable} placeholders matching our blocks
      const parts = content.split(/(\{([a-zA-Z0-9_]+)\})/g);
      for (let i = 0; i < parts.length; i++) {
        const part = parts[i];
        if (!part) continue;
        if (part.startsWith('{') && part.endsWith('}')) {
          const varId = part.slice(1, -1);
          if (templateBlocksMap[varId]) {
            canvas.appendChild(createPillElement(templateBlocksMap[varId]));
            continue;
          }
        }
        const span = document.createElement('span');
        span.innerHTML = renderSafeRichHtml(part);
        while (span.firstChild) {
          canvas.appendChild(span.firstChild);
        }
      }
    } else {
      canvas.appendChild(createPillElement(b));
    }
  });

  // Reset Inspector
  closeTagInspector();
  updateEditorCharCount();
  updateLivePreview();
  renderIcons();
  isLoadingTemplate = false;
  resetEditorHistory();
}

// Manual Save via button or Ctrl+S
async function saveCurrentTemplate() {
  await performSave(true);
}

// Delete Current Template via Python API
async function deleteCurrentTemplate() {
  if (!selectedTemplateId || !currentTemplate) return;
  if (!confirm(`Переместить шаблон «${currentTemplate.title}» в корзину?`)) return;

  if (window.pywebview && window.pywebview.api) {
    try {
      await window.pywebview.api.delete_template(selectedTemplateId);
      showToast(`Шаблон «${currentTemplate.title}» удален`);
      selectedTemplateId = null;
      currentTemplate = null;
      await loadData();
    } catch (err) {
      console.error('Error deleting template:', err);
      showToast('Ошибка при удалении шаблона', 'error');
    }
  }
}

// Trigger Form / Run
async function runSelectedTemplate() {
  if (!selectedTemplateId) return;
  // Automatically save before launching form to ensure latest changes are used
  await saveCurrentTemplate();
  if (window.pywebview && window.pywebview.api) {
    await window.pywebview.api.open_trigger_form(selectedTemplateId);
  }
}

// Copy preview text
async function copySelectedPreview() {
  const text = lastRenderedPreviewRaw || document.getElementById('main-preview-text').innerText;
  if (!text) return;
  if (window.pywebview && window.pywebview.api) {
    await window.pywebview.api.copy_to_clipboard(text);
    showToast('Текст скопирован в буфер обмена', 'success');
  }
}

// Modals handling
function openModal(modalId) {
  const el = document.getElementById(modalId);
  if (el) {
    const card = el.querySelector('.modal-card');
    if (card) {
      card.dataset.dragX = '0';
      card.dataset.dragY = '0';
      card.style.transform = '';
    }
    el.classList.add('open');
  }
}
window.openModal = openModal;

function closeModal(modalId) {
  const el = document.getElementById(modalId);
  if (el) {
    el.classList.remove('open');
    const card = el.querySelector('.modal-card');
    if (card) {
      card.dataset.dragX = '0';
      card.dataset.dragY = '0';
      card.style.transform = '';
    }
  }
}
window.closeModal = closeModal;

function updateTriggerConflictWarning(triggerVal) {
  const warnEl = document.getElementById('tpl-trigger-warning');
  if (!warnEl) return;
  const clean = (triggerVal || '').trim();
  if (!clean) {
    warnEl.style.display = 'none';
    warnEl.textContent = '';
    return;
  }
  const dupes = templates.filter(t => t.id !== selectedTemplateId && (t.trigger || '').trim() === clean);
  if (dupes.length > 0) {
    warnEl.textContent = `Дубликат триггера: «${dupes[0].title || dupes[0].id}»`;
    warnEl.style.display = 'inline-block';
  } else {
    warnEl.style.display = 'none';
    warnEl.textContent = '';
  }
}

// Enable Drag & Drop on all in-app modal headers
(function initModalDragging() {
  let dragState = null;

  document.addEventListener('mousedown', (e) => {
    if (e.button !== 0) return;
    const header = e.target.closest('.modal-header');
    if (!header) return;
    if (e.target.closest('button, input, select, textarea, a, .modal-close')) return;

    const card = header.closest('.modal-card');
    if (!card) return;

    const startX = e.clientX;
    const startY = e.clientY;
    const origX = parseFloat(card.dataset.dragX || '0') || 0;
    const origY = parseFloat(card.dataset.dragY || '0') || 0;

    dragState = { card, startX, startY, origX, origY };
    card.style.transition = 'none';
    e.preventDefault();
  });

  document.addEventListener('mousemove', (e) => {
    if (!dragState) return;
    const dx = e.clientX - dragState.startX;
    const dy = e.clientY - dragState.startY;
    const nextX = dragState.origX + dx;
    const nextY = dragState.origY + dy;
    dragState.card.dataset.dragX = String(nextX);
    dragState.card.dataset.dragY = String(nextY);
    dragState.card.style.transform = `translate(${nextX}px, ${nextY}px)`;
  });

  document.addEventListener('mouseup', () => {
    if (!dragState) return;
    dragState.card.style.transition = '';
    dragState = null;
  });
})();

// Statistics Modal populate
async function openStatsModal() {
  if (window.pywebview && window.pywebview.api) {
    const stats = await window.pywebview.api.get_stats();
    const total = stats.total_inserts || 0;
    document.getElementById('stat-total-inserts').innerText = total;

    // Estimate: ~180 characters per expansion average, typing speed 200 cpm
    const savedChars = total * 185;
    document.getElementById('stat-saved-chars').innerText = savedChars.toLocaleString();
    const savedMinutes = Math.round(savedChars / 200);
    document.getElementById('stat-saved-time').innerText = savedMinutes > 60 ? `${(savedMinutes/60).toFixed(1)} ч` : `${savedMinutes} мин`;

    const tbody = document.getElementById('stats-templates-tbody');
    tbody.innerHTML = '';
    const usage = stats.templates_usage || {};
    const sorted = Object.entries(usage).sort((a, b) => b[1] - a[1]);

    if (sorted.length === 0) {
      tbody.innerHTML = `<tr><td colspan="4" style="text-align: center; color: var(--text-muted); padding: 16px;">Шаблоны пока не использовались</td></tr>`;
    } else {
      sorted.forEach(([tId, count], idx) => {
        const t = templates.find(tpl => tpl.id === tId);
        const tr = document.createElement('tr');
        tr.innerHTML = `
          <td style="color: var(--text-muted); font-family: var(--font-mono);">${idx + 1}</td>
          <td style="font-weight: 500;">${escapeHtml(t ? t.title : tId)}</td>
          <td><span class="trigger-badge">${escapeHtml(t ? t.trigger : '')}</span></td>
          <td style="text-align: right; font-family: var(--font-mono); font-weight: 600;">${count}</td>
        `;
        tbody.appendChild(tr);
      });
    }
  }
  openModal('modal-stats');
}

// Settings Modal (delegates to settings_trash.js)
function openSettingsModal() {
  return window.TypeFlowSettings.openSettingsModal();
}

function saveSettingsFromModal() {
  return window.TypeFlowSettings.saveSettingsFromModal();
}

window.refreshAllData = async function() {
  if (!window.pywebview?.api) return;
  const [fList, tList] = await Promise.all([
    window.pywebview.api.get_folders(),
    window.pywebview.api.get_templates()
  ]);
  folders = fList || [];
  templates = tList || [];
  renderTree();
};

// Backup Export / Import Modal
async function openBackupModal() {
  if (window.pywebview && window.pywebview.api) {
    const jsonStr = await window.pywebview.api.export_data();
    document.getElementById('backup-json-textarea').value = jsonStr;
  }
  openModal('modal-backup');
}

// PhraseExpress Import Modal
function openPhraseImportModal() {
  const titleInput = document.getElementById('phrase-import-title');
  const triggerInput = document.getElementById('phrase-import-trigger');
  const textInput = document.getElementById('phrase-import-text');
  const statusEl = document.getElementById('phrase-file-status');
  const folderSelect = document.getElementById('phrase-import-folder');

  if (titleInput) titleInput.value = '';
  if (triggerInput) triggerInput.value = '';
  if (textInput) textInput.value = '';
  if (statusEl) statusEl.innerText = '';

  if (folderSelect) {
    folderSelect.innerHTML = '';
    (allFolders || []).forEach(f => {
      const opt = document.createElement('option');
      opt.value = f.id;
      opt.innerText = f.name;
      folderSelect.appendChild(opt);
    });
  }

  openModal('modal-phrase-import');
}

async function handleChoosePhraseFile() {
  if (window.pywebview && window.pywebview.api && window.pywebview.api.open_phrase_file_dialog) {
    try {
      const res = await window.pywebview.api.open_phrase_file_dialog();
      if (res && res.content) {
        setPhraseImportFileContent(res.filename, res.content);
        return;
      }
    } catch (e) {
      console.debug('Native dialog error or cancelled:', e);
    }
  }

  // Fallback to standard input[type=file]
  const fileInput = document.getElementById('phrase-file-input');
  if (fileInput) {
    fileInput.value = '';
    fileInput.click();
  }
}

function handlePhraseFileInputChange(e) {
  const file = e.target.files && e.target.files[0];
  if (!file) return;

  const reader = new FileReader();
  reader.onload = (event) => {
    const content = event.target.result;
    setPhraseImportFileContent(file.name, content);
  };
  reader.readAsText(file, 'UTF-8');
}

function setPhraseImportFileContent(filename, content) {
  const textInput = document.getElementById('phrase-import-text');
  const titleInput = document.getElementById('phrase-import-title');
  const triggerInput = document.getElementById('phrase-import-trigger');
  const statusEl = document.getElementById('phrase-file-status');

  if (textInput) textInput.value = content;
  if (statusEl) statusEl.innerText = `Файл: ${filename} (${content.length} симв.)`;

  const baseName = filename.replace(/\.[^/.]+$/, '');
  if (titleInput && !titleInput.value.trim()) {
    titleInput.value = baseName;
  }
  if (triggerInput && !triggerInput.value.trim()) {
    triggerInput.value = baseName.toLowerCase().replace(/[^a-zа-я0-9]/gi, '');
  }
}

async function submitPhraseImport() {
  const content = document.getElementById('phrase-import-text')?.value || '';
  if (!content.trim()) {
    showToast('Пожалуйста, выберите файл или вставьте текст PhraseExpress', 'error');
    return;
  }

  let title = document.getElementById('phrase-import-title')?.value.trim();
  const trigger = document.getElementById('phrase-import-trigger')?.value.trim() || '';
  const folderId = document.getElementById('phrase-import-folder')?.value || null;

  if (!title) {
    title = 'Импортированный шаблон';
  }

  if (window.pywebview && window.pywebview.api) {
    const res = await window.pywebview.api.import_phrase_express_data(content, title, trigger, folderId);
    if (res && res.id) {
      closeModal('modal-phrase-import');
      showToast(`Шаблон «${res.title || title}» успешно импортирован!`, 'success');
      await loadData();
      selectTemplate(res.id);
    } else {
      showToast('Ошибка при конвертации синтаксиса PhraseExpress', 'error');
    }
  }
}

// Utilities (escapeHtml provided by utils.js)

// ============================================================================
// Calculator Builder Modal Logic
// ============================================================================
let editingCalcBlockId = null;

async function openCalcBuilderModal(blockId = null) {
  editingCalcBlockId = blockId;
  const presetSel = document.getElementById('calc-builder-preset');
  await window.TypeFlowPresets?.refreshCalcPresetsSelect(presetSel);
  const labelInput = document.getElementById('calc-builder-label');
  const idInput = document.getElementById('calc-builder-id');
  const formulaInput = document.getElementById('calc-builder-formula');
  const unitInput = document.getElementById('calc-builder-unit');
  const precInput = document.getElementById('calc-builder-precision');
  const prefixInput = document.getElementById('calc-builder-prefix');
  const suffixInput = document.getElementById('calc-builder-suffix');
  const formatInput = document.getElementById('calc-builder-format');

  if (blockId && templateBlocksMap[blockId]) {
    const b = templateBlocksMap[blockId];
    if (presetSel) presetSel.value = b.preset || 'custom';
    if (labelInput) labelInput.value = b.label || '';
    if (idInput) idInput.value = b.id || '';
    if (formulaInput) formulaInput.value = b.formula || '';
    if (unitInput) unitInput.value = b.unit || '';
    if (precInput) precInput.value = b.precision !== undefined ? b.precision : 1;
    if (prefixInput) prefixInput.value = b.prefix || '';
    if (suffixInput) suffixInput.value = b.suffix || '';
    if (formatInput) formatInput.value = b.format || '';
  } else {
    // Default preset
    if (presetSel) presetSel.value = 'nascet';
    const cfg = CALC_PRESETS_CONFIG['nascet'];
    if (labelInput) labelInput.value = cfg.label;
    if (idInput) idInput.value = generateBlockId('calc');
    if (formulaInput) formulaInput.value = cfg.formula;
    if (unitInput) unitInput.value = cfg.unit;
    if (precInput) precInput.value = cfg.precision;
    if (prefixInput) prefixInput.value = '';
    if (suffixInput) suffixInput.value = '';
    if (formatInput) formatInput.value = '';
  }

  const hideVarsEl = document.getElementById('calc-builder-hide-vars');
  if (hideVarsEl) {
    if (blockId && templateBlocksMap[blockId]) {
      const b = templateBlocksMap[blockId];
      const cfg = CALC_PRESETS_CONFIG[b.preset || 'custom'];
      const vars = (cfg && cfg.vars) || [];
      hideVarsEl.checked = Boolean(b.hide_inputs) || (vars.length > 0 && vars.some(v => templateBlocksMap[v.id]?.emit === false));
    } else {
      hideVarsEl.checked = false;
    }
  }

  onCalcBuilderPresetChange();
  openModal('modal-calc-builder');
  setTimeout(() => labelInput?.focus(), 50);
}

function onCalcBuilderPresetChange() {
  const presetSel = document.getElementById('calc-builder-preset');
  const presetKey = presetSel ? presetSel.value : 'custom';
  const savedCustom = window.TypeFlowPresets?.getCalcPreset(presetKey);
  const cfg = savedCustom ? {
    label: savedCustom.label,
    formula: savedCustom.formula,
    precision: savedCustom.precision,
    unit: savedCustom.unit,
    helper: 'Сохранённый пользовательский пресет',
    vars: []
  } : (CALC_PRESETS_CONFIG[presetKey] || CALC_PRESETS_CONFIG['custom']);

  const labelInput = document.getElementById('calc-builder-label');
  const formulaInput = document.getElementById('calc-builder-formula');
  const unitInput = document.getElementById('calc-builder-unit');
  const precInput = document.getElementById('calc-builder-precision');
  const prefixInput = document.getElementById('calc-builder-prefix');
  const suffixInput = document.getElementById('calc-builder-suffix');
  const formatInput = document.getElementById('calc-builder-format');
  const helperText = document.getElementById('calc-builder-helper-text');

  if (savedCustom) {
    if (labelInput) labelInput.value = savedCustom.label || '';
    if (formulaInput) formulaInput.value = savedCustom.formula || '';
    if (unitInput) unitInput.value = savedCustom.unit || '';
    if (precInput) precInput.value = savedCustom.precision ?? 1;
    if (prefixInput) prefixInput.value = savedCustom.prefix || '';
    if (suffixInput) suffixInput.value = savedCustom.suffix || '';
    if (formatInput) formatInput.value = savedCustom.format || '';
  } else if (presetKey !== 'custom') {
    if (!editingCalcBlockId) {
      if (labelInput) labelInput.value = cfg.label;
      if (unitInput) unitInput.value = cfg.unit;
      if (precInput) precInput.value = cfg.precision;
    }
    if (formulaInput) formulaInput.value = cfg.formula;
  }
  if (helperText) helperText.innerHTML = cfg.helper || '';
  window.TypeFlowPresets?.updateCalcDeleteBtn();

  const tagVarsContainer = document.getElementById('calc-builder-tag-vars');
  renderCalcTagVarsPicker(tagVarsContainer, formulaInput, editingCalcBlockId, () => {
    if (presetSel && presetSel.value !== 'custom') {
      presetSel.value = 'custom';
      onCalcBuilderPresetChange();
    }
  });

  if (presetKey === 'custom' || savedCustom) {
    const customVars = extractCustomFormulaVarsForTest(formulaInput ? formulaInput.value : '');
    renderCalcTestVariables(customVars);
  } else {
    renderCalcTestVariables(cfg.vars || []);
  }
  updateCalcBuilderTest();
}

function extractCustomFormulaVarsForTest(formula) {
  if (!formula) return [];
  const reserved = new Set(['round', 'min', 'max', 'abs', 'sqrt', 'pi']);
  const seen = new Set();
  const vars = [];
  const tagVarMap = new Map(getAvailableCalcTagVars(editingCalcBlockId).map(v => [v.id, v]));
  const matches = formula.match(/\{?([a-zA-Z_][a-zA-Z0-9_]*)\}?/g) || [];
  matches.forEach(m => {
    const id = m.replace(/[{}]/g, '');
    if (!reserved.has(id.toLowerCase()) && !seen.has(id)) {
      seen.add(id);
      const tagVar = tagVarMap.get(id);
      vars.push({ id, label: tagVar ? tagVar.label : id, default: '1' });
    }
  });
  return vars;
}

function renderCalcTestVariables(vars) {
  const container = document.getElementById('calc-test-vars-container');
  if (!container) return;
  container.innerHTML = '';

  if (!vars || vars.length === 0) {
    container.innerHTML = `<span style="font-size: 11px; color: var(--text-muted);">Переменные не требуются</span>`;
    return;
  }

  vars.forEach(v => {
    const item = document.createElement('div');
    item.className = 'form-group';
    item.style.marginBottom = '0';
    item.innerHTML = `
      <label class="form-label" style="font-size: 10.5px;">${escapeHtml(v.label)} [${v.id}]:</label>
      <input type="number" step="any" class="form-input calc-test-var-input" data-var-id="${v.id}" value="${v.default || 1}" style="height: 26px; font-size: 11px;">
    `;
    item.querySelector('input').addEventListener('input', updateCalcBuilderTest);
    container.appendChild(item);
  });
}

let calcTestDebounce = null;
function updateCalcBuilderTest() {
  clearTimeout(calcTestDebounce);
  calcTestDebounce = setTimeout(async () => {
    if (!window.pywebview || !window.pywebview.api) return;

    const presetSel = document.getElementById('calc-builder-preset');
    const formulaInput = document.getElementById('calc-builder-formula');
    const precInput = document.getElementById('calc-builder-precision');
    const unitInput = document.getElementById('calc-builder-unit');
    const resultDisplay = document.getElementById('calc-test-result-display');
    const statusEl = document.getElementById('calc-test-status');

    const presetKey = presetSel ? presetSel.value : 'custom';
    const formula = formulaInput ? formulaInput.value.trim() : '';
    const precision = parseInt(precInput?.value, 10) || 1;
    const unit = unitInput ? unitInput.value : '';

    const testValues = {};
    document.querySelectorAll('.calc-test-var-input').forEach(inp => {
      const vId = inp.getAttribute('data-var-id');
      testValues[vId] = inp.value;
    });

    const target = presetKey !== 'custom' ? presetKey : formula;
    if (!target) {
      if (resultDisplay) resultDisplay.innerText = '0.0' + unit;
      if (statusEl) statusEl.innerText = 'Формула не задана';
      return;
    }

    try {
      const res = await window.pywebview.api.calculate_field(target, testValues, precision);
      if (resultDisplay) resultDisplay.innerText = `${res.formatted}${unit}`;
      if (statusEl) {
        statusEl.innerText = 'Расчёт успешен';
        statusEl.style.color = 'var(--status-active-text)';
      }
    } catch (err) {
      if (statusEl) {
        statusEl.innerText = 'Ошибка в формуле';
        statusEl.style.color = 'var(--status-danger-text)';
      }
      if (resultDisplay) resultDisplay.innerText = '—' + unit;
    }
  }, 100);
}

function submitCalcBuilder() {
  const label = document.getElementById('calc-builder-label')?.value.trim() || 'Калькулятор';
  let id = document.getElementById('calc-builder-id')?.value.trim() || generateBlockId('calc');
  id = id.replace(/[^a-zA-Z0-9_]/g, '_');
  const presetKey = document.getElementById('calc-builder-preset')?.value || 'custom';
  const formula = document.getElementById('calc-builder-formula')?.value.trim() || '';
  const precision = parseInt(document.getElementById('calc-builder-precision')?.value, 10) || 1;
  const unit = document.getElementById('calc-builder-unit')?.value || '';
  const prefix = document.getElementById('calc-builder-prefix')?.value || '';
  const suffix = document.getElementById('calc-builder-suffix')?.value || '';
  const format = document.getElementById('calc-builder-format')?.value || '';
  const autoInsertVars = document.getElementById('calc-builder-auto-insert-vars')?.checked;
  const hideVars = Boolean(document.getElementById('calc-builder-hide-vars')?.checked);

  const isCustomOrSaved = presetKey === 'custom' || Boolean(window.TypeFlowPresets?.getCalcPreset(presetKey));
  const newBlock = {
    id,
    type: 'calc',
    label,
    preset: isCustomOrSaved ? null : presetKey,
    formula: isCustomOrSaved ? formula : '',
    precision,
    unit,
    prefix,
    suffix,
    format,
    hide_inputs: hideVars,
    show_if: null,
    emit: true
  };

  // If auto insert variables is checked
  if (autoInsertVars) {
    const cfg = CALC_PRESETS_CONFIG[presetKey];
    if (cfg && cfg.vars) {
      cfg.vars.forEach(v => {
        if (!(v.id in templateBlocksMap)) {
          insertBlockIntoCanvas({
            id: v.id,
            type: 'input',
            input_type: 'number',
            label: v.label,
            default: v.default || '',
            suffix: v.unit ? ' ' + v.unit : '',
            required: true,
            emit: !hideVars
          });
        } else if (templateBlocksMap[v.id]) {
          templateBlocksMap[v.id].emit = !hideVars;
        }
      });
    }
  }

  if (editingCalcBlockId && templateBlocksMap[editingCalcBlockId]) {
    newBlock.show_if = templateBlocksMap[editingCalcBlockId].show_if || null;
    // Check for cyclic dependency before applying
    const testMap = { ...templateBlocksMap, [id]: newBlock };
    if (id !== editingCalcBlockId) delete testMap[editingCalcBlockId];
    if (detectCycleInMap(testMap)) {
      showToast('Нельзя сохранить: формула создаёт циклическую зависимость с условием блока', 'error');
      return;
    }
    if (id !== editingCalcBlockId) {
      delete templateBlocksMap[editingCalcBlockId];
      Object.values(templateBlocksMap).forEach(other => {
        if (other && other.show_if && other.show_if.field_id === editingCalcBlockId) {
          other.show_if.field_id = id;
        }
      });
    }
    templateBlocksMap[id] = newBlock;
    const pill = getPillElementById(editingCalcBlockId);
    if (pill) {
      pill.setAttribute('data-block-id', id);
      const labelSpan = pill.querySelector('.pill-label');
      if (labelSpan) labelSpan.innerText = label;
    }
    selectedBlockId = id;
    openTagInspector(id);
  } else {
    insertBlockIntoCanvas(newBlock);
  }

  closeModal('modal-calc-builder');
  updateLivePreview();
  showToast(`Калькулятор «${label}» сохранен в шаблоне`, 'success');
}

// ============================================================================
// Clinical Scales Modal Logic
// ============================================================================
let currentSelectedScaleId = 'lirads';


// =========================================================
// 2D MATRIX VISUAL BUILDER MODAL
// =========================================================
let matrixEditorState = null;

function formatSeparatorForDisplay(sep) {
  if (sep === undefined || sep === null) return '';
  if (sep === '\n') return '\\n';
  if (sep === ';\n') return ';\\n';
  return sep;
}

function parseSeparatorFromInput(val) {
  if (!val) return '';
  return val.replace(/\\n/g, '\n').replace(/\\t/g, '\t');
}

function openMatrixBuilderModal(blockId) {
  const block = templateBlocksMap[blockId];
  if (!block) return;

  const rawRows = Array.isArray(block.rows) && block.rows.length > 0 ? [...block.rows] : ['Строка 1'];
  const rawCols = Array.isArray(block.cols) && block.cols.length > 0 ? [...block.cols] : ['Столбец 1', 'Столбец 2'];
  const rawVals = (block.vals && typeof block.vals === 'object') ? JSON.parse(JSON.stringify(block.vals)) : {};
  const rawEmptyVals = (block.row_empty_vals && typeof block.row_empty_vals === 'object')
    ? JSON.parse(JSON.stringify(block.row_empty_vals))
    : (typeof block.row_empty_vals === 'string' ? { [rawRows[0]]: block.row_empty_vals } : {});

  matrixEditorState = {
    blockId: blockId,
    mode: (block.type === 'matrix_radio') ? 'matrix_radio' : 'matrix_checkbox',
    enum: (block.enum !== undefined && block.enum !== null) ? block.enum : ', ',
    row_enum: (block.row_enum !== undefined && block.row_enum !== null) ? block.row_enum : '\n',
    rows: rawRows,
    cols: rawCols,
    vals: rawVals,
    row_empty_vals: rawEmptyVals
  };

  const modeEl = document.getElementById('matrix-builder-mode');
  if (modeEl) modeEl.value = matrixEditorState.mode;

  const enumEl = document.getElementById('matrix-builder-enum');
  if (enumEl) enumEl.value = matrixEditorState.enum;

  const rowEnumEl = document.getElementById('matrix-builder-row-enum');
  if (rowEnumEl) rowEnumEl.value = formatSeparatorForDisplay(matrixEditorState.row_enum);

  renderMatrixBuilderTable();
  openModal('modal-matrix-builder');
  renderIcons();
}

function syncMatrixInputsToState() {
  if (!matrixEditorState) return;

  const modeEl = document.getElementById('matrix-builder-mode');
  if (modeEl) matrixEditorState.mode = modeEl.value;

  const enumEl = document.getElementById('matrix-builder-enum');
  if (enumEl) matrixEditorState.enum = enumEl.value;

  const rowEnumEl = document.getElementById('matrix-builder-row-enum');
  if (rowEnumEl) matrixEditorState.row_enum = parseSeparatorFromInput(rowEnumEl.value);

  // Read column names
  const colInputs = document.querySelectorAll('.matrix-builder-col-name');
  const newCols = [];
  colInputs.forEach((inp, idx) => {
    const val = (inp.value || '').trim() || `Столбец ${idx + 1}`;
    newCols.push(val);
  });
  if (newCols.length > 0) {
    matrixEditorState.cols = newCols;
  }

  // Read row names & empty values
  const rowInputs = document.querySelectorAll('.matrix-builder-row-name');
  const emptyInputs = document.querySelectorAll('.matrix-builder-empty-val');
  const newRows = [];
  const newRowEmptyVals = {};

  rowInputs.forEach((inp, rIdx) => {
    const rName = (inp.value || '').trim() || `Строка ${rIdx + 1}`;
    newRows.push(rName);
    const empInp = emptyInputs[rIdx];
    if (empInp) {
      newRowEmptyVals[rName] = empInp.value || '';
    } else {
      newRowEmptyVals[rName] = '';
    }
  });

  if (newRows.length > 0) {
    matrixEditorState.rows = newRows;
    matrixEditorState.row_empty_vals = newRowEmptyVals;
  }

  // Read cell values (row × col)
  const newVals = {};
  newRows.forEach((rName, rIdx) => {
    newVals[rName] = {};
    matrixEditorState.cols.forEach((cName, cIdx) => {
      const cellInp = document.querySelector(`.matrix-builder-cell-val[data-row-idx="${rIdx}"][data-col-idx="${cIdx}"]`);
      if (cellInp) {
        newVals[rName][cName] = cellInp.value || '';
      } else {
        newVals[rName][cName] = (matrixEditorState.vals && matrixEditorState.vals[rName] && matrixEditorState.vals[rName][cName]) || '';
      }
    });
  });
  matrixEditorState.vals = newVals;
}

function renderMatrixBuilderTable() {
  if (!matrixEditorState) return;

  const thead = document.getElementById('matrix-builder-thead');
  const tbody = document.getElementById('matrix-builder-tbody');
  const statsEl = document.getElementById('matrix-builder-stats');
  if (!thead || !tbody) return;

  // Header row
  let headerHtml = '<tr>';
  headerHtml += '<th class="col-sticky-1" style="width: 180px; min-width: 180px;">Название строки на форме</th>';
  headerHtml += '<th class="col-sticky-2" style="width: 220px; min-width: 220px;">Если в строке ничего не выбрано → в протокол</th>';

  matrixEditorState.cols.forEach((cName, cIdx) => {
    headerHtml += `
      <th class="matrix-data-col" style="min-width: 200px;">
        <div class="matrix-builder-col-header">
          <div class="col-title-row">
            <input type="text" class="form-input form-input-sm matrix-builder-col-name" data-col-idx="${cIdx}" value="${escapeHtml(cName)}" placeholder="Название столбца (кнопки)">
            <button type="button" class="matrix-builder-del-btn" data-del-col="${cIdx}" title="Удалить столбец">×</button>
          </div>
          <span style="font-size: 10px; color: var(--text-muted); font-weight: normal;">Текст кнопки на форме</span>
        </div>
      </th>
    `;
  });
  headerHtml += '</tr>';
  thead.innerHTML = headerHtml;

  // Body rows
  let bodyHtml = '';
  matrixEditorState.rows.forEach((rName, rIdx) => {
    const emptyVal = (matrixEditorState.row_empty_vals && matrixEditorState.row_empty_vals[rName]) || '';
    bodyHtml += '<tr>';
    bodyHtml += `
      <td class="col-sticky-1">
        <div style="display: flex; align-items: center; gap: 5px;">
          <button type="button" class="matrix-builder-del-btn" data-del-row="${rIdx}" title="Удалить строку">×</button>
          <input type="text" class="form-input form-input-sm matrix-builder-row-name" data-row-idx="${rIdx}" value="${escapeHtml(rName)}" placeholder="Название строки">
        </div>
      </td>
    `;
    bodyHtml += `
      <td class="col-sticky-2">
        <div style="display: flex; align-items: center; gap: 4px;">
          <input type="text" class="form-input form-input-sm matrix-builder-empty-val" data-row-idx="${rIdx}" value="${escapeHtml(emptyVal)}" placeholder="Напр. без особенностей">
          <button type="button" class="btn btn-secondary btn-sm matrix-expand-empty-btn" data-row-idx="${rIdx}" style="height: 26px; padding: 0 6px; flex-shrink: 0;" title="Открыть большой редактор текста">⤢</button>
        </div>
      </td>
    `;
    matrixEditorState.cols.forEach((cName, cIdx) => {
      const cellVal = (matrixEditorState.vals && matrixEditorState.vals[rName] && matrixEditorState.vals[rName][cName]) || '';
      bodyHtml += `
        <td class="matrix-data-cell">
          <div style="display: flex; align-items: center; gap: 4px;">
            <input type="text" class="form-input form-input-sm matrix-builder-cell-val" data-row-idx="${rIdx}" data-col-idx="${cIdx}" value="${escapeHtml(cellVal)}" placeholder="Текст в протокол">
            <button type="button" class="btn btn-secondary btn-sm matrix-expand-cell-btn" data-row-idx="${rIdx}" data-col-idx="${cIdx}" style="height: 26px; padding: 0 6px; flex-shrink: 0;" title="Открыть большой редактор текста">⤢</button>
          </div>
        </td>
      `;
    });
    bodyHtml += '</tr>';
  });
  tbody.innerHTML = bodyHtml;

  if (statsEl) {
    statsEl.innerText = `${matrixEditorState.rows.length} строк × ${matrixEditorState.cols.length} столбцов`;
  }

  // Attach delete listeners
  thead.querySelectorAll('.matrix-builder-del-btn[data-del-col]').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const colIdx = parseInt(btn.getAttribute('data-del-col'), 10);
      if (matrixEditorState.cols.length <= 1) {
        showToast('В таблице должен оставаться хотя бы один столбец', 'info');
        return;
      }
      syncMatrixInputsToState();
      matrixEditorState.cols.splice(colIdx, 1);
      renderMatrixBuilderTable();
    });
  });

  tbody.querySelectorAll('.matrix-builder-del-btn[data-del-row]').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const rowIdx = parseInt(btn.getAttribute('data-del-row'), 10);
      if (matrixEditorState.rows.length <= 1) {
        showToast('В таблице должна оставаться хотя бы одна строка', 'info');
        return;
      }
      syncMatrixInputsToState();
      matrixEditorState.rows.splice(rowIdx, 1);
      renderMatrixBuilderTable();
    });
  });

  // Expand buttons for large multiline text editing in matrix cells
  tbody.querySelectorAll('.matrix-expand-empty-btn').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      syncMatrixInputsToState();
      const rIdx = parseInt(btn.getAttribute('data-row-idx'), 10);
      const rName = matrixEditorState.rows[rIdx];
      if (!rName) return;
      const curVal = (matrixEditorState.row_empty_vals && matrixEditorState.row_empty_vals[rName]) || '';
      openLargeTextEditorModal({
        title: `Если ничего не выбрано — «${rName}»`,
        value: curVal,
        onSave: (newVal) => {
          if (!matrixEditorState.row_empty_vals) matrixEditorState.row_empty_vals = {};
          matrixEditorState.row_empty_vals[rName] = newVal;
          renderMatrixBuilderTable();
        }
      });
    });
  });

  tbody.querySelectorAll('.matrix-expand-cell-btn').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      syncMatrixInputsToState();
      const rIdx = parseInt(btn.getAttribute('data-row-idx'), 10);
      const cIdx = parseInt(btn.getAttribute('data-col-idx'), 10);
      const rName = matrixEditorState.rows[rIdx];
      const cName = matrixEditorState.cols[cIdx];
      if (!rName || !cName) return;
      const curVal = (matrixEditorState.vals && matrixEditorState.vals[rName] && matrixEditorState.vals[rName][cName]) || '';
      openLargeTextEditorModal({
        title: `Текст в протокол — «${rName}» × «${cName}»`,
        value: curVal,
        onSave: (newVal) => {
          if (!matrixEditorState.vals) matrixEditorState.vals = {};
          if (!matrixEditorState.vals[rName]) matrixEditorState.vals[rName] = {};
          matrixEditorState.vals[rName][cName] = newVal;
          renderMatrixBuilderTable();
        }
      });
    });
  });
}

async function openScalesModal() {
  await window.TypeFlowPresets?.loadCustomScalePresets();
  selectScaleTab('lirads');
  openModal('modal-scales');
}

function selectScaleTab(scaleId) {
  currentSelectedScaleId = scaleId;

  if (window.TypeFlowPresets?.selectScale(scaleId)) {
    return;
  }

  document.querySelectorAll('#scales-tab-list .scale-tab-btn').forEach(btn => {
    if (btn.getAttribute('data-scale') === scaleId) {
      btn.classList.add('active');
    } else {
      btn.classList.remove('active');
    }
  });

  const scale = CLINICAL_SCALES[scaleId] || CLINICAL_SCALES['lirads'];
  document.getElementById('scale-view-title').innerText = scale.fullName;
  document.getElementById('scale-view-badge').innerText = scale.badge;
  document.getElementById('scale-view-description').innerText = scale.description;
  document.getElementById('scale-param-label').value = scale.label;
  document.getElementById('scale-param-prefix').value = scale.prefix;

  const customEditor = document.getElementById('scale-custom-editor');
  const actionTh = document.getElementById('scale-custom-action-th');
  if (scaleId === 'custom') {
    if (customEditor) customEditor.style.display = 'block';
    if (actionTh) actionTh.style.display = 'table-cell';
  } else {
    if (customEditor) customEditor.style.display = 'none';
    if (actionTh) actionTh.style.display = 'none';
  }

  renderScaleOptionsTable(scale);
  updateScalePreview();
}

function renderScaleOptionsTable(scale) {
  const tbody = document.getElementById('scale-options-tbody');
  if (!tbody) return;
  tbody.innerHTML = '';

  const isCustom = scale.id === 'custom';

  (scale.options || []).forEach((opt, idx) => {
    const tr = document.createElement('tr');
    if (isCustom) {
      tr.innerHTML = `
        <td><input type="text" class="opt-label form-input" value="${escapeHtml(opt.label)}" style="height: 26px; font-size: 11px;"></td>
        <td><input type="text" class="opt-output form-input" value="${escapeHtml(opt.output)}" style="height: 26px; font-size: 11px;"></td>
        <td style="text-align: center;"><button class="btn-remove-opt" data-opt-idx="${idx}" title="Удалить вариант">×</button></td>
      `;
      tr.querySelector('.opt-label').addEventListener('input', (e) => {
        scale.options[idx].label = e.target.value;
        updateScalePreview();
      });
      tr.querySelector('.opt-output').addEventListener('input', (e) => {
        scale.options[idx].output = e.target.value;
        updateScalePreview();
      });
      tr.querySelector('.btn-remove-opt').addEventListener('click', (e) => {
        e.preventDefault();
        scale.options.splice(idx, 1);
        renderScaleOptionsTable(scale);
        updateScalePreview();
      });
    } else {
      tr.innerHTML = `
        <td style="font-weight: 600; color: var(--text-primary); font-family: var(--font-mono); font-size: 11px;">${escapeHtml(opt.label)}</td>
        <td style="font-size: 11.5px; color: var(--text-secondary);">${escapeHtml(opt.output)}</td>
        <td style="display: none;"></td>
      `;
    }
    tbody.appendChild(tr);
  });
}

function updateScalePreview() {
  const prefix = document.getElementById('scale-param-prefix')?.value || '';
  const scale = CLINICAL_SCALES[currentSelectedScaleId];
  const firstOpt = scale && scale.options && scale.options[0] ? scale.options[0].output : '...';
  const previewEl = document.getElementById('scale-preview-output');
  if (previewEl) {
    previewEl.innerText = `${prefix}${firstOpt}`;
  }
}

function submitScaleInsert() {
  if (window.TypeFlowPresets?.isCriteriaMode()) {
    window.TypeFlowPresets.insertActiveCriteriaScale();
    return;
  }
  const scale = CLINICAL_SCALES[currentSelectedScaleId];
  if (!scale) return;

  const label = document.getElementById('scale-param-label')?.value.trim() || scale.label;
  const prefix = document.getElementById('scale-param-prefix')?.value || '';

  const options = (scale.options || []).map(opt => ({
    label: opt.label.trim(),
    output: opt.output.trim()
  })).filter(opt => opt.label && opt.output);

  if (options.length === 0) {
    showToast('Добавьте хотя бы один вариант в шкалу', 'error');
    return;
  }

  const blockId = generateBlockId(scale.id);
  const scaleBlock = {
    id: blockId,
    type: 'radio',
    label,
    prefix,
    suffix: '',
    default: '',
    options,
    required: false,
    emit: true
  };

  insertBlockIntoCanvas(scaleBlock);
  closeModal('modal-scales');
  updateLivePreview();
  showToast(`Шкала «${scale.title}» добавлена в шаблон`, 'success');
}

function openFolderTriggerKeyModal(folderId) {
  targetActionFolderId = folderId;
  const f = folders.find(x => x.id === folderId);
  const descEl = document.getElementById('folder-trigger-key-desc');
  if (descEl) {
    descEl.textContent = `Папка: «${f ? f.name : folderId}». Выбранная клавиша будет назначена самой папке и всем шаблонам внутри неё.`;
  }
  const sel = document.getElementById('folder-trigger-key-select');
  if (sel) {
    sel.value = (f && f.trigger_key && f.trigger_key !== 'default') ? f.trigger_key : 'space';
  }
  openModal('modal-folder-trigger-key');
}

function openNewTemplateModal(preselectedFolderId = null) {
  document.getElementById('new-tpl-title').value = '';
  document.getElementById('new-tpl-trigger').value = '';
  document.getElementById('new-tpl-text').value = '';

  const sel = document.getElementById('new-tpl-folder');
  sel.innerHTML = `<option value="">(Без папки)</option>`;
  folders.forEach(f => {
    sel.innerHTML += `<option value="${f.id}">${escapeHtml(f.name)}</option>`;
  });
  if (preselectedFolderId) {
    sel.value = preselectedFolderId;
  }
  openModal('modal-new-template');
}

// Horizontal resizer & collapse toggle for template preview card
function initPreviewResizer() {
  const resizer = document.getElementById('preview-resizer');
  const previewCard = document.getElementById('preview-card');
  const previewToggleBtn = document.getElementById('btn-toggle-preview');
  const previewToggleText = document.getElementById('preview-toggle-text');
  const previewToggleIcon = document.getElementById('preview-toggle-icon');
  const canvasColumn = document.querySelector('.editor-canvas-column');

  if (!resizer || !previewCard || !canvasColumn) return;

  // Restore saved height and collapsed state from localStorage
  let savedHeight = parseInt(localStorage.getItem('typeflow_preview_height') || '180', 10);
  if (isNaN(savedHeight) || savedHeight < 80) savedHeight = 180;
  let isCollapsed = localStorage.getItem('typeflow_preview_collapsed') === 'true';

  function applyPreviewState() {
    if (isCollapsed) {
      previewCard.classList.add('collapsed');
      resizer.style.display = 'none';
      if (previewToggleText) previewToggleText.innerText = 'Развернуть';
      if (previewToggleIcon) {
        previewToggleIcon.setAttribute('data-icon', 'chevronUp');
        renderIcons();
      }
    } else {
      previewCard.classList.remove('collapsed');
      resizer.style.display = 'flex';
      previewCard.style.height = savedHeight + 'px';
      if (previewToggleText) previewToggleText.innerText = 'Свернуть';
      if (previewToggleIcon) {
        previewToggleIcon.setAttribute('data-icon', 'chevronDown');
        renderIcons();
      }
    }
  }

  // Initial apply
  applyPreviewState();

  // Toggle button click
  if (previewToggleBtn) {
    previewToggleBtn.addEventListener('click', (e) => {
      e.stopPropagation();
      isCollapsed = !isCollapsed;
      localStorage.setItem('typeflow_preview_collapsed', isCollapsed ? 'true' : 'false');
      applyPreviewState();
    });
  }

  // Double click header to toggle
  const cardHeader = previewCard.querySelector('.preview-card-header');
  if (cardHeader) {
    cardHeader.addEventListener('dblclick', (e) => {
      if (e.target.closest('button')) return;
      isCollapsed = !isCollapsed;
      localStorage.setItem('typeflow_preview_collapsed', isCollapsed ? 'true' : 'false');
      applyPreviewState();
    });
  }

  // Dragging logic
  let isDragging = false;
  let startY = 0;
  let startHeight = 0;

  resizer.addEventListener('mousedown', (e) => {
    if (isCollapsed) return;
    isDragging = true;
    startY = e.clientY;
    startHeight = previewCard.getBoundingClientRect().height;
    document.body.style.cursor = 'row-resize';
    document.body.style.userSelect = 'none';
    resizer.classList.add('dragging');
    e.preventDefault();
  });

  window.addEventListener('mousemove', (e) => {
    if (!isDragging) return;
    const deltaY = startY - e.clientY; // drag up -> increase height, drag down -> decrease
    let newHeight = startHeight + deltaY;

    const columnRect = canvasColumn.getBoundingClientRect();
    const minHeight = 80; // minimum preview height
    const maxHeight = Math.max(minHeight, columnRect.height - 160); // preserve space for text editor

    if (newHeight < minHeight) newHeight = minHeight;
    if (newHeight > maxHeight) newHeight = maxHeight;

    savedHeight = Math.round(newHeight);
    previewCard.style.height = savedHeight + 'px';
  });

  window.addEventListener('mouseup', () => {
    if (isDragging) {
      isDragging = false;
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
      resizer.classList.remove('dragging');
      localStorage.setItem('typeflow_preview_height', savedHeight.toString());
    }
  });
}

// Event Listeners Setup (Idempotent: runs strictly once)
let isListenersInitialized = false;

function initListeners() {
  if (isListenersInitialized) return;
  isListenersInitialized = true;

  initPreviewResizer();
  initInspectorResizer();
  document.addEventListener('selectionchange', updateCanvasSelectionPillHighlight);

  // Brand icon
  const brandIconEl = document.getElementById('brand-icon');
  if (brandIconEl) brandIconEl.innerHTML = window.icons.brand || window.icons.command;

  // Search input
  const searchInput = document.getElementById('tree-search-input');
  if (searchInput) {
    searchInput.addEventListener('input', (e) => {
      renderTree(e.target.value);
    });
  }

  // Topbar actions
  document.getElementById('status-pill')?.addEventListener('click', togglePause);
  document.getElementById('btn-toggle-theme')?.addEventListener('click', toggleTheme);
  document.getElementById('btn-open-palette')?.addEventListener('click', () => {
    window.pywebview?.api?.open_palette();
  });
  document.getElementById('btn-open-folders')?.addEventListener('click', () => {
    window.pywebview?.api?.open_folders();
  });
  document.getElementById('btn-open-stats')?.addEventListener('click', openStatsModal);
  document.getElementById('btn-open-settings')?.addEventListener('click', openSettingsModal);
  document.getElementById('btn-export-backup')?.addEventListener('click', openBackupModal);
  document.getElementById('btn-import-phrase')?.addEventListener('click', openPhraseImportModal);
  document.getElementById('btn-phrase-choose-file')?.addEventListener('click', handleChoosePhraseFile);
  document.getElementById('phrase-file-input')?.addEventListener('change', handlePhraseFileInputChange);
  document.getElementById('btn-submit-phrase-import')?.addEventListener('click', submitPhraseImport);

  // Template metadata auto-save & history listeners
  document.getElementById('tpl-title-input')?.addEventListener('input', () => {
    scheduleAutoSave();
    recordEditorHistory(false);
  });
  document.getElementById('tpl-trigger-input')?.addEventListener('input', (e) => {
    updateTriggerConflictWarning(e.target.value);
    scheduleAutoSave();
    recordEditorHistory(false);
  });
  document.getElementById('tpl-trigger-key-select')?.addEventListener('change', () => {
    scheduleAutoSave();
    recordEditorHistory(true);
  });
  document.getElementById('tpl-folder-select')?.addEventListener('change', () => {
    scheduleAutoSave();
    recordEditorHistory(true);
  });

  // Template actions in header
  document.getElementById('btn-save-template')?.addEventListener('click', saveCurrentTemplate);
  document.getElementById('btn-delete-template')?.addEventListener('click', deleteCurrentTemplate);
  document.getElementById('btn-run-template')?.addEventListener('click', runSelectedTemplate);
  document.getElementById('btn-copy-template')?.addEventListener('click', copySelectedPreview);

  // 1-Click insertion buttons (strictly 1 block per click)
  document.getElementById('btn-add-input')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('inp'),
      type: 'input',
      input_type: 'text',
      label: 'Текстовое поле',
      default: '',
      required: false,
      prefix: '',
      suffix: '',
      auto_time_format: false,
      show_if: null,
      emit: true
    });
  });

  document.getElementById('btn-add-radio')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('rad'),
      type: 'radio',
      label: 'Выбор варианта',
      default: '',
      options: [
        { label: 'Норма', output: 'в пределах возрастной нормы' },
        { label: 'Патология', output: 'выявлены патологические изменения' }
      ],
      required: false,
      prefix: '',
      suffix: '',
      show_if: null,
      emit: true
    });
  });

  document.getElementById('btn-add-matrix')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('mat'),
      type: 'matrix_checkbox',
      label: 'Матрица оценки',
      rows: ['Правая сторона', 'Левая сторона'],
      cols: ['Норма', 'Стеноз <50%', 'Стеноз >50%'],
      vals: {},
      row_format: '{row}: {values}',
      enum: ', ',
      row_enum: ';\n',
      show_if: null,
      emit: true
    });
  });

  document.getElementById('btn-add-date')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('date'),
      type: 'date',
      label: 'Дата исследования',
      format: '%d.%m.%Y',
      show_if: null,
      emit: true
    });
  });

  document.getElementById('btn-add-time')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('time'),
      type: 'input',
      input_type: 'text',
      label: 'Время',
      default: '',
      required: false,
      prefix: '',
      suffix: '',
      auto_time_format: true,
      show_if: null,
      emit: true
    });
  });

  document.getElementById('btn-add-calc')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    openCalcBuilderModal();
  });

  document.getElementById('btn-inspector-open-calc-builder')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (selectedBlockId) {
      openCalcBuilderModal(selectedBlockId);
    } else {
      openCalcBuilderModal();
    }
  });

  document.getElementById('btn-add-scale')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    openScalesModal();
  });

  document.getElementById('btn-add-snippet')?.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    insertBlockIntoCanvas({
      id: generateBlockId('snip'),
      type: 'text',
      label: 'Условный фрагмент',
      content: 'Текст фрагмента',
      show_if: null,
      emit: true
    });
  });

  document.getElementById('prop-snippet-content')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId] && templateBlocksMap[selectedBlockId].type === 'text') {
      templateBlocksMap[selectedBlockId].content = e.target.value;
      updateLivePreview();
    }
  });
  document.getElementById('btn-snippet-large-editor')?.addEventListener('click', () => {
    if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
    const b = templateBlocksMap[selectedBlockId];
    const ta = document.getElementById('prop-snippet-content');
    openLargeTextEditorModal({
      title: `Текст фрагмента — «${b.label || b.id}»`,
      value: ta ? ta.value : (b.content || ''),
      onSave: (newVal) => {
        b.content = newVal;
        if (ta) ta.value = newVal;
        updateLivePreview();
        recordEditorHistory(true);
      }
    });
  });

  // Calculator builder events
  document.getElementById('calc-builder-preset')?.addEventListener('change', onCalcBuilderPresetChange);
  document.getElementById('calc-builder-formula')?.addEventListener('input', () => {
    const presetSel = document.getElementById('calc-builder-preset');
    if (presetSel && presetSel.value === 'custom') {
      const formulaVal = document.getElementById('calc-builder-formula')?.value || '';
      renderCalcTestVariables(extractCustomFormulaVarsForTest(formulaVal));
    }
    updateCalcBuilderTest();
  });
  document.getElementById('calc-builder-precision')?.addEventListener('input', updateCalcBuilderTest);
  document.getElementById('btn-submit-calc-builder')?.addEventListener('click', submitCalcBuilder);

  // Scales events
  document.getElementById('scales-tab-list')?.addEventListener('click', (e) => {
    const btn = e.target.closest('.scale-tab-btn');
    if (!btn) return;
    const scaleId = btn.getAttribute('data-scale');
    if (scaleId) selectScaleTab(scaleId);
  });
  document.getElementById('scale-param-prefix')?.addEventListener('input', updateScalePreview);
  document.getElementById('btn-scale-add-custom-row')?.addEventListener('click', () => {
    const customScale = CLINICAL_SCALES['custom'];
    if (!customScale.options) customScale.options = [];
    customScale.options.push({ label: `Ступень ${customScale.options.length + 1}`, output: 'описание' });
    renderScaleOptionsTable(customScale);
    updateScalePreview();
  });
  document.getElementById('btn-submit-scale-insert')?.addEventListener('click', submitScaleInsert);

  // Context Menu delegation
  document.getElementById('tree-context-menu')?.addEventListener('click', async (e) => {
    const item = e.target.closest('.context-menu-item');
    if (!item) return;
    const action = item.getAttribute('data-action');
    const { type, id } = contextMenuTarget;
    hideContextMenu();

    if (action === 'cm-new-subfolder' && id) {
      openNewSubfolderModal(id);
    } else if (action === 'cm-new-template' && id) {
      openNewTemplateModal(id);
    } else if (action === 'cm-rename-folder' && id) {
      openRenameFolderModal(id);
    } else if (action === 'cm-folder-trigger-key' && id) {
      openFolderTriggerKeyModal(id);
    } else if (action === 'cm-toggle-collapsed-default' && id) {
      const f = folders.find(fold => fold.id === id);
      if (f && window.pywebview && window.pywebview.api) {
        const nextVal = !f.collapsed_by_default;
        try {
          await window.pywebview.api.set_folder_collapsed_by_default(id, nextVal);
          f.collapsed_by_default = nextVal;
          if (nextVal) {
            folderCollapsedState[id] = true;
          }
          renderTree(document.getElementById('tree-search-input')?.value || '');
          showToast(nextVal ? 'Папка будет сворачиваться при каждом запуске' : 'Сворачивание при запуске отключено', 'success');
        } catch (err) {
          showToast('Не удалось обновить настройку папки', 'error');
        }
      }
    } else if (action === 'cm-delete-folder' && id) {
      openDeleteFolderModal(id);
    } else if (action === 'cm-rename-template' && id) {
      openRenameTemplateModal(id);
    } else if (action === 'cm-duplicate-template' && id) {
      await duplicateTemplateAction(id);
    } else if (action === 'cm-move-template' && id) {
      openMoveTemplateModal(id);
    } else if (action === 'cm-delete-template' && id) {
      await deleteTemplateAction(id);
    }
  });

  document.getElementById('btn-save-radio-output')?.addEventListener('click', saveRadioOutputEditor);
  const radioOutTextarea = document.getElementById('radio-output-editor-textarea');
  radioOutTextarea?.addEventListener('input', recordRadioOutputHistory);
  radioOutTextarea?.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault();
      saveRadioOutputEditor();
      return;
    }
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const k = e.key.toLowerCase();
      if (k === 'z' && !e.shiftKey) {
        e.preventDefault();
        undoRadioOutput();
      } else if (k === 'y' || (k === 'z' && e.shiftKey)) {
        e.preventDefault();
        redoRadioOutput();
      }
    }
  });

  const radioToolbar = document.getElementById('radio-output-text-toolbar');
  if (radioToolbar) {
    radioToolbar.addEventListener('mousedown', (e) => {
      if (e.target.closest('button')) {
        e.preventDefault(); // Keep textarea selection & focus intact
      }
    });
    document.getElementById('btn-radio-output-undo')?.addEventListener('click', undoRadioOutput);
    document.getElementById('btn-radio-output-redo')?.addEventListener('click', redoRadioOutput);
    radioToolbar.querySelectorAll('.btn-toolbar-fmt[data-rich-tag]').forEach(btn => {
      btn.addEventListener('click', () => {
        const tag = btn.getAttribute('data-rich-tag');
        const ta = document.getElementById('radio-output-editor-textarea');
        if (!ta || !tag) return;
        const start = ta.selectionStart;
        const end = ta.selectionEnd;
        const val = ta.value;
        if (start === end) {
          const ins = `<${tag}></${tag}>`;
          ta.value = val.slice(0, start) + ins + val.slice(end);
          ta.focus();
          ta.setSelectionRange(start + tag.length + 2, start + tag.length + 2);
        } else {
          const sel = val.slice(start, end);
          const openT = `<${tag}>`;
          const closeT = `</${tag}>`;
          let replacement;
          if (sel.startsWith(openT) && sel.endsWith(closeT) && sel.length >= openT.length + closeT.length) {
            replacement = sel.slice(openT.length, sel.length - closeT.length);
          } else {
            replacement = `${openT}${sel}${closeT}`;
          }
          ta.value = val.slice(0, start) + replacement + val.slice(end);
          ta.focus();
          ta.setSelectionRange(start, start + replacement.length);
        }
        recordRadioOutputHistory();
      });
    });
    radioToolbar.querySelectorAll('.btn-toolbar-fmt[data-case]').forEach(btn => {
      btn.addEventListener('click', () => applyCaseToRadioOutput(btn.getAttribute('data-case')));
    });
    radioToolbar.querySelectorAll('.btn-toolbar-sym[data-symbol]').forEach(btn => {
      btn.addEventListener('click', () => {
        insertSymbolInRadioOutput(btn.getAttribute('data-symbol'));
        const pop = document.getElementById('radio-symbols-popover');
        if (pop) pop.style.display = 'none';
      });
    });
    const radioSymBtn = document.getElementById('btn-radio-symbols-dropdown');
    const radioSymPop = document.getElementById('radio-symbols-popover');
    if (radioSymBtn && radioSymPop) {
      radioSymBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        radioSymPop.style.display = radioSymPop.style.display === 'none' ? 'grid' : 'none';
      });
      document.addEventListener('click', (e) => {
        if (!e.target.closest('#radio-output-text-toolbar .toolbar-dropdown-wrap')) {
          radioSymPop.style.display = 'none';
        }
      });
    }
    document.getElementById('btn-radio-clean-whitespace')?.addEventListener('click', cleanRadioOutputWhitespace);
  }

  // Folder trigger key modal
  document.getElementById('btn-submit-folder-trigger-key')?.addEventListener('click', async () => {
    if (!targetActionFolderId || !window.pywebview?.api) return;
    const key = document.getElementById('folder-trigger-key-select')?.value || 'space';
    try {
      const count = await window.pywebview.api.set_folder_trigger_key(targetActionFolderId, key);
      closeModal('modal-folder-trigger-key');
      showToast(`Клавиша триггера применена к шаблонам: ${count ?? 0}`, 'success');
      await loadData();
      if (selectedTemplateId) selectTemplate(selectedTemplateId);
    } catch (err) {
      showToast('Ошибка при обновлении папки', 'error');
    }
  });

  // Sidebar Modals submits
  document.getElementById('btn-submit-delete-folder')?.addEventListener('click', async () => {
    if (!targetActionFolderId) return;
    const choice = document.querySelector('input[name="delete_folder_action"]:checked')?.value || 'keep';
    if (window.pywebview && window.pywebview.api) {
      try {
        await window.pywebview.api.delete_folder_advanced(targetActionFolderId, choice === 'trash', null);
        closeModal('modal-delete-folder');
        showToast('Папка удалена', 'info');
        await loadData();
      } catch (err) {
        console.error('Error deleting folder:', err);
        showToast('Ошибка при удалении папки', 'error');
      }
    }
  });

  document.getElementById('btn-submit-rename-folder')?.addEventListener('click', async () => {
    if (!targetActionFolderId) return;
    const newName = document.getElementById('rename-folder-input')?.value.trim();
    if (!newName) return;
    if (window.pywebview && window.pywebview.api) {
      try {
        await window.pywebview.api.rename_folder(targetActionFolderId, newName);
        closeModal('modal-rename-folder');
        showToast(`Папка переименована в «${newName}»`, 'success');
        await loadData();
      } catch (err) {
        console.error('Error renaming folder:', err);
        showToast('Ошибка при переименовании папки', 'error');
      }
    }
  });

  document.getElementById('btn-submit-rename-template')?.addEventListener('click', async () => {
    if (!targetActionTemplateId) return;
    const newTitle = document.getElementById('rename-template-input')?.value.trim();
    if (!newTitle) return;
    if (window.pywebview && window.pywebview.api) {
      try {
        await window.pywebview.api.rename_template(targetActionTemplateId, newTitle);
        closeModal('modal-rename-template');
        showToast(`Шаблон переименован: «${newTitle}»`, 'success');
        await loadData();
        selectTemplate(targetActionTemplateId);
      } catch (err) {
        console.error('Error renaming template:', err);
        showToast('Ошибка при переименовании шаблона', 'error');
      }
    }
  });

  document.getElementById('btn-submit-move-template')?.addEventListener('click', async () => {
    if (!targetActionTemplateId) return;
    const newFolderId = document.getElementById('move-template-folder-select')?.value || null;
    if (window.pywebview && window.pywebview.api) {
      try {
        await window.pywebview.api.move_template(targetActionTemplateId, newFolderId);
        closeModal('modal-move-template');
        showToast('Шаблон перемещен в выбранную папку', 'success');
        await loadData();
        selectTemplate(targetActionTemplateId);
      } catch (err) {
        console.error('Error moving template:', err);
        showToast('Ошибка при перемещении шаблона', 'error');
      }
    }
  });

  document.getElementById('btn-submit-new-subfolder')?.addEventListener('click', async () => {
    const name = document.getElementById('new-subfolder-name')?.value.trim();
    if (!name) return;
    if (window.pywebview && window.pywebview.api) {
      try {
        await window.pywebview.api.save_folder({ name, parent_id: targetActionFolderId, enabled: true });
        closeModal('modal-new-subfolder');
        showToast(`Подпапка «${name}» создана`, 'success');
        await loadData();
      } catch (err) {
        console.error('Error creating subfolder:', err);
        showToast('Ошибка при создании подпапки', 'error');
      }
    }
  });

  // Global document click closes context menu
  document.addEventListener('click', (e) => {
    if (!e.target.closest('#tree-context-menu')) {
      hideContextMenu();
    }
  });

  // Editor canvas events
  const canvas = document.getElementById('editor-canvas');
  if (canvas) {
    function findAdjacentPillBeforeCaret(root, range) {
      if (!range || !range.collapsed) return null;
      let node = range.startContainer;
      let offset = range.startOffset;

      // If inside a text node with chars before caret, Backspace deletes a char, not a pill
      if (node.nodeType === Node.TEXT_NODE && offset > 0) {
        return null;
      }

      // Walk backwards from (node, offset) within the SAME line/block, skipping empty text nodes
      const isBlockEl = (el) => el && el.nodeType === Node.ELEMENT_NODE && ['DIV', 'P', 'LI'].includes(el.tagName);
      let cur = null;
      if (node.nodeType === Node.ELEMENT_NODE && offset > 0) {
        cur = node.childNodes[offset - 1];
      } else {
        let walker = node;
        while (walker && walker !== root && !walker.previousSibling) {
          if (isBlockEl(walker)) return null; // at start of a new line/div — allow Backspace to merge lines!
          walker = walker.parentNode;
        }
        if (walker && walker !== root && !isBlockEl(walker)) {
          cur = walker.previousSibling;
        }
      }

      while (cur) {
        if (cur.nodeType === Node.TEXT_NODE) {
          if (cur.nodeValue.length > 0) {
            return null; // real text (including \n or spaces) before caret
          }
          // skip empty text node
        } else if (cur.nodeType === Node.ELEMENT_NODE) {
          if (cur.classList && cur.classList.contains('editor-pill')) {
            return cur;
          }
          return null; // <br>, <div>, etc. — allow Backspace to delete/merge
        }
        if (cur.previousSibling) {
          cur = cur.previousSibling;
        } else {
          let p = cur.parentNode;
          while (p && p !== root && !p.previousSibling) {
            if (isBlockEl(p)) return null;
            p = p.parentNode;
          }
          cur = (p && p !== root && !isBlockEl(p)) ? p.previousSibling : null;
        }
      }
      return null;
    }

    function findAdjacentPillAfterCaret(root, range) {
      if (!range || !range.collapsed) return null;
      let node = range.startContainer;
      let offset = range.startOffset;

      if (node.nodeType === Node.TEXT_NODE && offset < node.nodeValue.length) {
        return null;
      }

      let cur = null;
      if (node.nodeType === Node.ELEMENT_NODE && offset < node.childNodes.length) {
        cur = node.childNodes[offset];
      } else {
        let walker = node;
        while (walker && walker !== root && !walker.nextSibling) {
          walker = walker.parentNode;
        }
        if (walker && walker !== root) {
          cur = walker.nextSibling;
        }
      }

      while (cur) {
        if (cur.nodeType === Node.TEXT_NODE) {
          if (cur.nodeValue.length > 0) {
            return null;
          }
        } else if (cur.nodeType === Node.ELEMENT_NODE) {
          if (cur.classList && cur.classList.contains('editor-pill')) {
            return cur;
          }
          return null;
        }
        if (cur.nextSibling) {
          cur = cur.nextSibling;
        } else {
          let p = cur.parentNode;
          while (p && p !== root && !p.nextSibling) {
            p = p.parentNode;
          }
          cur = (p && p !== root) ? p.nextSibling : null;
        }
      }
      return null;
    }

    function rangeTouchesPill(root, r) {
      if (!r || r.collapsed) return false;
      const pills = root.querySelectorAll('.editor-pill');
      for (const p of pills) {
        try {
          if (r.intersectsNode(p)) return true;
        } catch (_) {}
      }
      return false;
    }

    canvas.addEventListener('mouseup', saveCaretRange);
    canvas.addEventListener('beforeinput', (e) => {
      if (!e.inputType) return;
      if (e.inputType === 'deleteContentBackward' || e.inputType === 'deleteWordBackward' || e.inputType === 'deleteSoftLineBackward') {
        const targetRanges = e.getTargetRanges ? e.getTargetRanges() : [];
        if (targetRanges.length > 0) {
          for (const tr of targetRanges) {
            const r = document.createRange();
            r.setStart(tr.startContainer, tr.startOffset);
            r.setEnd(tr.endContainer, tr.endOffset);
            if (rangeTouchesPill(canvas, r)) {
              e.preventDefault();
              return;
            }
          }
          return;
        }
        const sel = window.getSelection();
        if (sel && sel.rangeCount > 0) {
          const curRange = sel.getRangeAt(0);
          if (rangeTouchesPill(canvas, curRange) || findAdjacentPillBeforeCaret(canvas, curRange)) {
            e.preventDefault();
          }
        }
      }
    });
    canvas.addEventListener('keydown', (e) => {
      // Never delete pills with Backspace (including Ctrl+Backspace) — let user cleanly edit spaces/text around pills
      if (e.key === 'Backspace' && !e.altKey) {
        const sel = window.getSelection();
        if (sel && sel.rangeCount > 0) {
          const range = sel.getRangeAt(0);
          if (range.collapsed) {
            const prevPill = findAdjacentPillBeforeCaret(canvas, range);
            if (prevPill) {
              // Stop cleanly right after the pill without deleting it or jumping across lines
              e.preventDefault();
              return;
            }
          } else if (rangeTouchesPill(canvas, range)) {
            e.preventDefault();
            return;
          }
        }
      }

      if (e.ctrlKey || e.metaKey || e.altKey) return;

      // Allow Delete key to remove the pill immediately after the caret
      if (e.key === 'Delete') {
        const sel = window.getSelection();
        if (sel && sel.rangeCount > 0) {
          const range = sel.getRangeAt(0);
          if (range.collapsed) {
            const nextPill = findAdjacentPillAfterCaret(canvas, range);
            if (nextPill) {
              e.preventDefault();
              const bid = nextPill.getAttribute('data-block-id');
              if (bid) deleteBlock(bid);
              return;
            }
          }
        }
      }
    });
    canvas.addEventListener('keyup', () => {
      saveCaretRange();
    });
    canvas.addEventListener('input', () => {
      ensureEditableTextNodesBetweenPills(canvas);
      updateEditorCharCount();
      updateLivePreview();
    });
    canvas.addEventListener('click', (e) => {
      if (!e.target.closest('.editor-pill')) {
        unselectPills();
      }
      saveCaretRange();
    });
    canvas.addEventListener('copy', (e) => {
      const sel = window.getSelection();
      let payload = null;
      if (sel && sel.rangeCount > 0) {
        const range = sel.getRangeAt(0);
        if (canvas.contains(range.commonAncestorContainer) && !range.collapsed) {
          payload = extractSelectionFragment(canvas, range);
        }
      }
      if (!payload && selectedBlockId && templateBlocksMap[selectedBlockId]) {
        const block = JSON.parse(JSON.stringify(templateBlocksMap[selectedBlockId]));
        payload = {
          items: [{ kind: 'block', block }],
          plainText: `{${block.id}}`,
          cutBlockIds: [block.id]
        };
      }
      if (!payload || payload.items.length === 0) return;

      e.preventDefault();
      const fragJson = JSON.stringify({ version: 1, items: payload.items });
      lastCopiedFragment = {
        plainText: payload.plainText,
        items: JSON.parse(JSON.stringify(payload.items))
      };
      if (e.clipboardData) {
        e.clipboardData.setData('text/plain', payload.plainText);
        e.clipboardData.setData(TF_FRAGMENT_MIME, fragJson);
      }
    });

    canvas.addEventListener('cut', (e) => {
      const sel = window.getSelection();
      let payload = null;
      if (sel && sel.rangeCount > 0) {
        const range = sel.getRangeAt(0);
        if (canvas.contains(range.commonAncestorContainer) && !range.collapsed) {
          payload = extractSelectionFragment(canvas, range);
        }
      }
      if (!payload && selectedBlockId && templateBlocksMap[selectedBlockId]) {
        const block = JSON.parse(JSON.stringify(templateBlocksMap[selectedBlockId]));
        e.preventDefault();
        const fragJson = JSON.stringify({ version: 1, items: [{ kind: 'block', block }] });
        lastCopiedFragment = {
          plainText: `{${block.id}}`,
          items: [{ kind: 'block', block: JSON.parse(JSON.stringify(block)) }]
        };
        if (e.clipboardData) {
          e.clipboardData.setData('text/plain', `{${block.id}}`);
          e.clipboardData.setData(TF_FRAGMENT_MIME, fragJson);
        }
        deleteBlock(block.id);
        return;
      }
      if (!payload || payload.items.length === 0) return;

      e.preventDefault();
      const fragJson = JSON.stringify({ version: 1, items: payload.items });
      lastCopiedFragment = {
        plainText: payload.plainText,
        items: JSON.parse(JSON.stringify(payload.items))
      };
      if (e.clipboardData) {
        e.clipboardData.setData('text/plain', payload.plainText);
        e.clipboardData.setData(TF_FRAGMENT_MIME, fragJson);
      }

      payload.workRange.deleteContents();
      payload.workRange.collapse(true);
      if (sel) {
        sel.removeAllRanges();
        sel.addRange(payload.workRange);
      }
      savedRange = payload.workRange.cloneRange();

      cleanupRemovedBlockIds(canvas, payload.cutBlockIds);
      updateEditorCharCount();
      updateLivePreview();
    });

    canvas.addEventListener('paste', (e) => {
      e.preventDefault();
      const cb = e.clipboardData || window.clipboardData;
      const rawFrag = cb && cb.getData ? cb.getData(TF_FRAGMENT_MIME) : '';
      const plainText = cb && cb.getData ? cb.getData('text/plain') : '';

      // 1. Custom TypeFlow fragment MIME
      if (rawFrag) {
        try {
          const parsed = JSON.parse(rawFrag);
          if (parsed && Array.isArray(parsed.items)) {
            const resolved = resolveAndRegisterPastedItems(parsed.items);
            insertFragmentIntoCanvas(resolved);
            return;
          }
        } catch (err) {
          console.warn('Failed to parse TypeFlow fragment:', err);
        }
      }

      // 2. Single copied tag JSON payload (from Inspector Copy Tag button)
      if (plainText && plainText.trim().startsWith('{')) {
        try {
          const parsed = JSON.parse(plainText);
          if (parsed && parsed.__typeflow_tag__ === true && parsed.block) {
            const resolved = resolveAndRegisterPastedItems([{ kind: 'block', block: parsed.block }]);
            insertFragmentIntoCanvas(resolved);
            showToast('Тег вставлен', 'success');
            return;
          }
        } catch (_) {
          // Not a JSON tag payload, fall through
        }
      }

      // 3. In-memory fragment fallback if OS clipboard stripped custom MIME
      if (lastCopiedFragment && plainText && plainText === lastCopiedFragment.plainText) {
        const resolved = resolveAndRegisterPastedItems(lastCopiedFragment.items);
        insertFragmentIntoCanvas(resolved);
        return;
      }

      // 4. Plain text with {block_id} placeholders matching templateBlocksMap or templates
      if (plainText) {
        const parsedPlain = parsePlainTextWithPlaceholders(plainText);
        if (parsedPlain.hasBlocks) {
          const resolved = resolveAndRegisterPastedItems(parsedPlain.items);
          insertFragmentIntoCanvas(resolved);
          return;
        }
      }

      // 5. Pure plain text paste
      if (plainText) {
        insertFragmentIntoCanvas([{ kind: 'text', text: plainText }]);
      }
    });
  }

  // Text Formatting & Symbols Toolbar listeners
  const textToolbar = document.getElementById('editor-text-toolbar');
  if (textToolbar) {
    textToolbar.addEventListener('mousedown', (e) => {
      if (e.target.closest('button')) {
        e.preventDefault(); // Keep editor-canvas selection & focus intact
      }
    });

    textToolbar.querySelectorAll('.btn-toolbar-fmt[data-rich-cmd]').forEach(btn => {
      btn.addEventListener('click', () => {
        const cmd = btn.getAttribute('data-rich-cmd');
        const canvas = document.getElementById('editor-canvas');
        if (!canvas || !cmd) return;
        canvas.focus();
        document.execCommand(cmd, false, null);
        saveCaretRange();
        notifyCanvasChanged();
      });
    });

    textToolbar.querySelectorAll('.btn-toolbar-fmt[data-case]').forEach(btn => {
      btn.addEventListener('click', () => {
        applyCaseToSelection(btn.getAttribute('data-case'));
      });
    });

    textToolbar.querySelectorAll('.btn-toolbar-sym[data-symbol]').forEach(btn => {
      btn.addEventListener('click', () => {
        insertSymbolInCanvas(btn.getAttribute('data-symbol'));
        const popover = document.getElementById('symbols-popover');
        if (popover) popover.style.display = 'none';
      });
    });

    const symDropdownBtn = document.getElementById('btn-symbols-dropdown');
    const symPopover = document.getElementById('symbols-popover');
    if (symDropdownBtn && symPopover) {
      symDropdownBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        symPopover.style.display = symPopover.style.display === 'none' ? 'grid' : 'none';
      });
      document.addEventListener('click', (e) => {
        if (!e.target.closest('.toolbar-dropdown-wrap')) {
          symPopover.style.display = 'none';
        }
      });
    }

    document.getElementById('btn-clean-whitespace')?.addEventListener('click', cleanCanvasWhitespace);
    document.getElementById('btn-paste-tag')?.addEventListener('click', pasteCopiedTagToCanvas);
    document.getElementById('btn-open-tree-editor')?.addEventListener('click', openTreeEditorModal);
  }

const graphState = {
  zoom: 1,
  panX: 30,
  panY: 30,
  onlyCond: false,
  inited: false,
  editingBlockId: null,
  draftOptions: null
};

function applyGraphTransform() {
  const stage = document.getElementById('graph-stage');
  const zoomLbl = document.getElementById('graph-zoom-label');
  if (stage) {
    stage.style.transform = `translate(${graphState.panX}px, ${graphState.panY}px) scale(${graphState.zoom})`;
  }
  if (zoomLbl) {
    zoomLbl.textContent = `${Math.round(graphState.zoom * 100)}%`;
  }
}

function initGraphViewportListeners() {
  if (graphState.inited) return;
  graphState.inited = true;

  const viewport = document.getElementById('graph-viewport');
  let isPanning = false;
  let startX = 0;
  let startY = 0;
  let origPanX = 0;
  let origPanY = 0;

  if (viewport) {
    viewport.addEventListener('mousedown', (e) => {
      if (e.target.closest('.graph-node')) return;
      isPanning = true;
      startX = e.clientX;
      startY = e.clientY;
      origPanX = graphState.panX;
      origPanY = graphState.panY;
      viewport.classList.add('panning');
    });

    window.addEventListener('mousemove', (e) => {
      if (!isPanning) return;
      graphState.panX = origPanX + (e.clientX - startX);
      graphState.panY = origPanY + (e.clientY - startY);
      applyGraphTransform();
    });

    window.addEventListener('mouseup', () => {
      if (!isPanning) return;
      isPanning = false;
      viewport.classList.remove('panning');
    });

    viewport.addEventListener('wheel', (e) => {
      e.preventDefault();
      const rect = viewport.getBoundingClientRect();
      const mx = e.clientX - rect.left;
      const my = e.clientY - rect.top;
      const prevZoom = graphState.zoom;
      const factor = e.deltaY < 0 ? 1.12 : 0.89;
      const nextZoom = Math.max(0.25, Math.min(2.0, prevZoom * factor));
      graphState.panX = mx - ((mx - graphState.panX) * nextZoom) / prevZoom;
      graphState.panY = my - ((my - graphState.panY) * nextZoom) / prevZoom;
      graphState.zoom = nextZoom;
      applyGraphTransform();
    }, { passive: false });
  }

  document.getElementById('btn-graph-zoom-in')?.addEventListener('click', () => {
    graphState.zoom = Math.min(2.0, graphState.zoom * 1.15);
    applyGraphTransform();
  });
  document.getElementById('btn-graph-zoom-out')?.addEventListener('click', () => {
    graphState.zoom = Math.max(0.25, graphState.zoom * 0.85);
    applyGraphTransform();
  });
  document.getElementById('btn-graph-fit')?.addEventListener('click', fitGraphToViewport);
  document.getElementById('chk-graph-only-cond')?.addEventListener('change', (e) => {
    graphState.onlyCond = e.target.checked;
    renderTreeEditorModal(true);
  });

  // Separate Node Editor Modal listeners
  document.getElementById('gn-showif-parent')?.addEventListener('change', () => {
    renderGraphNodeShowIfVal('');
  });
  document.getElementById('btn-gn-add-opt')?.addEventListener('click', () => {
    if (!graphState.draftOptions) graphState.draftOptions = [];
    graphState.draftOptions.push({ label: `Вариант ${graphState.draftOptions.length + 1}`, output: '' });
    renderGraphNodeRadioTable();
  });
  document.getElementById('btn-gn-open-matrix')?.addEventListener('click', () => {
    if (graphState.editingBlockId) {
      openMatrixBuilderModal(graphState.editingBlockId);
    }
  });
  document.getElementById('btn-gn-open-calc')?.addEventListener('click', () => {
    if (graphState.editingBlockId) {
      openCalcBuilderModal(graphState.editingBlockId);
    }
  });
  document.getElementById('btn-gn-snippet-large-editor')?.addEventListener('click', () => {
    const ta = document.getElementById('gn-text-content');
    const lbl = document.getElementById('gn-label')?.value || graphState.editingBlockId || 'Сниппет';
    openLargeTextEditorModal({
      title: `Текст фрагмента — «${lbl}»`,
      value: ta ? ta.value : '',
      onSave: (newVal) => {
        if (ta) ta.value = newVal;
      }
    });
  });
  document.getElementById('btn-gn-save')?.addEventListener('click', saveGraphNodeEditor);
  document.getElementById('btn-gn-delete')?.addEventListener('click', () => {
    if (!graphState.editingBlockId) return;
    const bid = graphState.editingBlockId;
    closeModal('modal-graph-node-edit');
    deleteBlock(bid);
    renderTreeEditorModal(false);
  });
}

function fitGraphToViewport() {
  const viewport = document.getElementById('graph-viewport');
  const nodes = document.querySelectorAll('#graph-nodes-layer .graph-node');
  if (!viewport || nodes.length === 0) return;

  let maxX = 0;
  let maxY = 0;
  nodes.forEach(n => {
    const r = parseFloat(n.style.left || '0') + n.offsetWidth;
    const b = parseFloat(n.style.top || '0') + n.offsetHeight;
    if (r > maxX) maxX = r;
    if (b > maxY) maxY = b;
  });
  const vw = viewport.clientWidth || 900;
  const vh = viewport.clientHeight || 550;
  const pad = 40;
  const zx = (vw - pad * 2) / Math.max(1, maxX);
  const zy = (vh - pad * 2) / Math.max(1, maxY);
  graphState.zoom = Math.max(0.25, Math.min(1.05, Math.min(zx, zy)));
  graphState.panX = pad;
  graphState.panY = pad;
  applyGraphTransform();
}

function renderTreeEditorModal(autoFit = false) {
  initGraphViewportListeners();
  const nodesLayer = document.getElementById('graph-nodes-layer');
  const edgesSvg = document.getElementById('graph-edges-svg');
  if (!nodesLayer || !edgesSvg) return;

  nodesLayer.innerHTML = '';
  edgesSvg.innerHTML = '';

  const serialized = serializeEditorToBlocks();
  let allBlocks = serialized.filter(b => {
    if (!b || !b.id) return false;
    const isCondText = b.type === 'text' && ((b.show_if && b.show_if.field_id) || b.label);
    return b.type !== 'text' || isCondText;
  }).map(b => templateBlocksMap[b.id] || b);

  if (graphState.onlyCond) {
    const hasChild = new Set();
    allBlocks.forEach(b => {
      if (b.show_if && b.show_if.field_id) hasChild.add(b.show_if.field_id);
    });
    allBlocks = allBlocks.filter(b => (b.show_if && b.show_if.field_id) || hasChild.has(b.id));
  }

  if (allBlocks.length === 0) {
    nodesLayer.innerHTML = '<div style="padding: 40px; color: var(--text-muted); font-size: 13px;">Нет тегов для отображения.</div>';
    return;
  }

  const blockMap = {};
  allBlocks.forEach(b => { blockMap[b.id] = b; });
  const childrenMap = {};
  const roots = [];
  allBlocks.forEach(b => {
    const pid = b.show_if && b.show_if.field_id;
    if (pid && blockMap[pid] && pid !== b.id) {
      if (!childrenMap[pid]) childrenMap[pid] = [];
      childrenMap[pid].push(b);
    } else {
      roots.push(b);
    }
  });

  const NODE_W = 200;
  const NODE_H = 74;
  const GAP_X = 116;
  const GAP_Y = 18;
  const pos = {};
  const laidOut = new Set();

  function measureSubtreeHeight(id, seen = new Set()) {
    if (seen.has(id)) return NODE_H;
    seen.add(id);
    const kids = childrenMap[id] || [];
    if (kids.length === 0) return NODE_H;
    let sum = 0;
    kids.forEach((k, idx) => {
      sum += measureSubtreeHeight(k.id, seen);
      if (idx > 0) sum += GAP_Y;
    });
    return Math.max(NODE_H, sum);
  }

  function layoutSubtree(id, leftX, topY) {
    if (laidOut.has(id)) return;
    laidOut.add(id);
    const subH = measureSubtreeHeight(id);
    pos[id] = { x: leftX, y: topY + (subH - NODE_H) / 2 };
    const kids = childrenMap[id] || [];
    let curY = topY;
    kids.forEach(k => {
      const kh = measureSubtreeHeight(k.id);
      layoutSubtree(k.id, leftX + NODE_W + GAP_X, curY);
      curY += kh + GAP_Y;
    });
  }

  // Keep all root/independent tags on the left in exact protocol top-to-bottom order;
  // dependent tags branch out horizontally from left to right.
  let curRootY = 0;
  roots.forEach(r => {
    const h = measureSubtreeHeight(r.id);
    layoutSubtree(r.id, 0, curRootY);
    curRootY += h + GAP_Y;
  });

  // Safety fallback for any unvisited cyclic nodes
  allBlocks.forEach(b => {
    if (!laidOut.has(b.id)) {
      const h = measureSubtreeHeight(b.id);
      layoutSubtree(b.id, 0, curRootY);
      curRootY += h + GAP_Y;
    }
  });

  const typeMap = {
    input: 'Ввод',
    radio: 'Выбор',
    calc: 'Кальк.',
    date: 'Дата',
    matrix_checkbox: 'Матр.☑',
    matrix_radio: 'Матр.◉',
    text: 'Фрагм.'
  };

  let maxRight = 400;
  let maxBottom = 300;

  allBlocks.forEach(b => {
    const p = pos[b.id];
    if (!p) return;
    if (p.x + NODE_W + 40 > maxRight) maxRight = p.x + NODE_W + 40;
    if (p.y + NODE_H + 40 > maxBottom) maxBottom = p.y + NODE_H + 40;

    const condInfo = getPillConditionBadgeInfo(b);
    const isTime = b.type === 'input' && b.auto_time_format;
    const card = document.createElement('div');
    card.className = `graph-node type-${isTime ? 'time' : b.type}${condInfo && condInfo.broken ? ' is-broken' : ''}`;
    card.style.left = `${p.x}px`;
    card.style.top = `${p.y}px`;

    let metaText = '';
    if (b.type === 'radio') {
      metaText = `${(b.options || []).length} вар. • умолч: ${b.default || (b.options?.[0]?.label || '—')}`;
    } else if (condInfo) {
      metaText = condInfo.text;
    } else if (b.prefix || b.suffix) {
      metaText = `${b.prefix || ''}…${b.suffix || ''}`;
    } else {
      metaText = 'Кликните для правки';
    }

    card.innerHTML = `
      <div class="graph-node-head">
        <span class="graph-node-type">${escapeHtml(isTime ? 'Время' : (typeMap[b.type] || b.type))}</span>
        <span class="graph-node-id" title="${escapeHtml(b.id)}">${escapeHtml(b.id)}</span>
      </div>
      <div class="graph-node-title" title="${escapeHtml(b.label || b.id)}">${escapeHtml(b.label || b.id)}</div>
      <div class="graph-node-meta" title="${escapeHtml(metaText)}">${escapeHtml(metaText)}</div>
    `;

    card.addEventListener('click', (e) => {
      e.stopPropagation();
      openGraphNodeEditor(b.id);
    });
    nodesLayer.appendChild(card);
  });

  edgesSvg.setAttribute('width', String(maxRight));
  edgesSvg.setAttribute('height', String(maxBottom));

  allBlocks.forEach(b => {
    if (!b.show_if || !b.show_if.field_id) return;
    const pPos = pos[b.show_if.field_id];
    const cPos = pos[b.id];
    if (!pPos || !cPos) return;

    const x1 = pPos.x + NODE_W;
    const y1 = pPos.y + NODE_H / 2;
    const x2 = cPos.x;
    const y2 = cPos.y + NODE_H / 2;
    const midX = (x1 + x2) / 2;

    const condInfo = getPillConditionBadgeInfo(b);
    const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    path.setAttribute('d', `M ${x1} ${y1} C ${midX} ${y1}, ${midX} ${y2}, ${x2} ${y2}`);
    path.setAttribute('class', `graph-edge-path${condInfo && condInfo.broken ? ' is-broken' : ''}`);
    edgesSvg.appendChild(path);

    const lbl = document.createElement('div');
    lbl.className = `graph-edge-label${condInfo && condInfo.broken ? ' is-broken' : ''}`;
    lbl.style.left = `${midX}px`;
    lbl.style.top = `${(y1 + y2) / 2}px`;
    lbl.style.maxWidth = `${GAP_X - 18}px`;
    const eqText = b.show_if.operator === 'range'
      ? `${b.show_if.min ?? ''}..${b.show_if.max ?? ''}`
      : (b.show_if.equals !== undefined && String(b.show_if.equals).trim() !== '' ? String(b.show_if.equals) : 'укажите!');
    lbl.textContent = eqText;
    lbl.title = condInfo ? condInfo.title : eqText;
    nodesLayer.appendChild(lbl);
  });

  if (autoFit) {
    setTimeout(fitGraphToViewport, 20);
  } else {
    applyGraphTransform();
  }
}

function renderGraphNodeShowIfVal(initialEquals) {
  const wrap = document.getElementById('gn-showif-val-wrap');
  const parentSel = document.getElementById('gn-showif-parent');
  if (!wrap || !parentSel) return;
  wrap.innerHTML = '';

  const pid = parentSel.value;
  if (!pid) return;
  const pBlock = templateBlocksMap[pid];
  if (!pBlock) return;

  if (pBlock.type === 'radio' && Array.isArray(pBlock.options)) {
    const sel = document.createElement('select');
    sel.id = 'gn-showif-equals';
    sel.className = 'form-input';
    sel.style.fontSize = '12px';

    const ph = document.createElement('option');
    ph.value = '';
    ph.textContent = '— Выберите ответ —';
    sel.appendChild(ph);

    const cur = String(initialEquals ?? '').trim();
    let matched = false;
    pBlock.options.forEach(o => {
      const opt = document.createElement('option');
      opt.value = o.label;
      opt.textContent = o.label;
      if (String(o.label).trim() === cur) {
        opt.selected = true;
        matched = true;
      }
      sel.appendChild(opt);
    });
    if (!matched) ph.selected = true;
    wrap.appendChild(sel);
  } else {
    const inp = document.createElement('input');
    inp.type = 'text';
    inp.id = 'gn-showif-equals';
    inp.className = 'form-input';
    inp.placeholder = 'Ожидаемое значение';
    inp.value = initialEquals ?? '';
    wrap.appendChild(inp);
  }
}

function renderGraphNodeRadioTable() {
  const tbody = document.getElementById('gn-radio-tbody');
  if (!tbody) return;
  tbody.innerHTML = '';

  const opts = graphState.draftOptions || [];

  opts.forEach((opt, idx) => {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td><input type="text" class="form-input gn-opt-label" style="height:28px;font-size:11.5px;" value="${escapeHtml(opt.label)}" placeholder="Кнопка"></td>
      <td>
        <div style="display: flex; align-items: flex-start; gap: 4px;">
          <textarea class="form-input gn-opt-output" rows="2" style="font-size:11.5px;flex:1;min-width:0;resize:vertical;min-height:36px;padding:4px 6px;line-height:1.35;" placeholder="Текст в протокол">${escapeHtml(opt.output)}</textarea>
          <button type="button" class="btn btn-secondary btn-sm gn-opt-output-btn" style="height:28px;padding:0 8px;font-size:11px;flex-shrink:0;" title="Открыть большой многострочный редактор">⤢ Развернуть</button>
        </div>
      </td>
      <td style="text-align: center;">
        <div class="radio-opt-actions">
          <button type="button" class="btn-opt-mini gn-opt-up" title="Вверх" ${idx === 0 ? 'disabled style="opacity:0.3;"' : ''}>↑</button>
          <button type="button" class="btn-opt-mini gn-opt-down" title="Вниз" ${idx === opts.length - 1 ? 'disabled style="opacity:0.3;"' : ''}>↓</button>
          <button type="button" class="btn-remove-opt">×</button>
        </div>
      </td>
    `;
    tr.querySelector('.gn-opt-label').addEventListener('input', (e) => {
      opt.label = e.target.value;
    });
    tr.querySelector('.gn-opt-output').addEventListener('input', (e) => {
      opt.output = e.target.value;
    });
    tr.querySelector('.gn-opt-output-btn').addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      const ta = tr.querySelector('.gn-opt-output');
      const lblInput = tr.querySelector('.gn-opt-label');
      const optLabel = lblInput ? lblInput.value : (opt.label || 'Вариант');
      openLargeTextEditorModal({
        title: `Текст в протокол — «${optLabel || 'Вариант'}»`,
        value: ta ? ta.value : (opt.output || ''),
        onSave: (newVal) => {
          opt.output = newVal;
          if (ta) ta.value = newVal;
        }
      });
    });
    tr.querySelector('.gn-opt-up').addEventListener('click', () => {
      if (idx === 0) return;
      [opts[idx - 1], opts[idx]] = [opts[idx], opts[idx - 1]];
      renderGraphNodeRadioTable();
    });
    tr.querySelector('.gn-opt-down').addEventListener('click', () => {
      if (idx >= opts.length - 1) return;
      [opts[idx], opts[idx + 1]] = [opts[idx + 1], opts[idx]];
      renderGraphNodeRadioTable();
    });
    tr.querySelector('.btn-remove-opt').addEventListener('click', () => {
      opts.splice(idx, 1);
      renderGraphNodeRadioTable();
    });
    tbody.appendChild(tr);
  });
}

function openGraphNodeEditor(blockId) {
  const b = templateBlocksMap[blockId];
  if (!b) return;
  graphState.editingBlockId = blockId;

  document.getElementById('graph-node-modal-title').textContent = `Редактирование: ${b.label || b.id}`;
  document.getElementById('gn-label').value = b.label || '';
  document.getElementById('gn-id').value = b.id || '';
  document.getElementById('gn-prefix').value = b.prefix || '';
  document.getElementById('gn-suffix').value = b.suffix || '';
  const reqEl = document.getElementById('gn-required');
  if (reqEl) reqEl.checked = Boolean(b.required);

  const defGroup = document.getElementById('gn-default-group');
  const defInp = document.getElementById('gn-default');
  const radioSec = document.getElementById('gn-radio-section');
  const textSec = document.getElementById('gn-text-section');
  const inputSec = document.getElementById('gn-input-section');
  const dateSec = document.getElementById('gn-date-section');
  const calcSec = document.getElementById('gn-calc-section');
  const matrixSec = document.getElementById('gn-matrix-section');

  if (radioSec) radioSec.style.display = 'none';
  if (textSec) textSec.style.display = 'none';
  if (inputSec) inputSec.style.display = 'none';
  if (dateSec) dateSec.style.display = 'none';
  if (calcSec) calcSec.style.display = 'none';
  if (matrixSec) matrixSec.style.display = 'none';

  if (b.type === 'radio') {
    if (defGroup) defGroup.style.display = 'none';
    if (radioSec) radioSec.style.display = 'block';
    graphState.draftOptions = JSON.parse(JSON.stringify(b.options || []));
    renderGraphNodeRadioTable();
  } else {
    if (defGroup) defGroup.style.display = '';
    if (defInp) defInp.value = b.default ?? '';
    graphState.draftOptions = null;

    if (b.type === 'text') {
      if (textSec) textSec.style.display = 'block';
      document.getElementById('gn-text-content').value = b.content || '';
    } else if (b.type === 'input') {
      if (inputSec) inputSec.style.display = 'flex';
      document.getElementById('gn-input-type').value = b.input_type || 'text';
      document.getElementById('gn-input-autotime').checked = Boolean(b.auto_time_format);
      document.getElementById('gn-input-hide-emit').checked = (b.emit === false);
    } else if (b.type === 'date') {
      if (dateSec) dateSec.style.display = 'block';
      document.getElementById('gn-date-format').value = b.format || '%d.%m.%Y';
    } else if (b.type === 'calc') {
      if (calcSec) calcSec.style.display = 'flex';
      const sumEl = document.getElementById('gn-calc-summary');
      if (sumEl) sumEl.textContent = b.preset ? `Пресет: ${b.preset}` : (b.formula || 'Формула не задана');
    } else if (b.type === 'matrix_checkbox' || b.type === 'matrix_radio') {
      if (matrixSec) matrixSec.style.display = 'flex';
      const sumEl = document.getElementById('gn-matrix-summary');
      if (sumEl) {
        const rCnt = (b.rows || []).length;
        const cCnt = (b.cols || []).length;
        sumEl.textContent = `${b.type === 'matrix_radio' ? 'Радио-матрица' : 'Чекбокс-матрица'} • ${rCnt} стр. × ${cCnt} стлб.`;
      }
    }
  }

  const parentSel = document.getElementById('gn-showif-parent');
  parentSel.innerHTML = '<option value="">(Всегда показывать)</option>';
  const allowedParentTypes = ['radio', 'input', 'matrix_radio', 'calc'];
  Object.values(templateBlocksMap).forEach(other => {
    if (other && other.id !== b.id && allowedParentTypes.includes(other.type)) {
      const opt = document.createElement('option');
      opt.value = other.id;
      const cycle = wouldCreateCycle(templateBlocksMap, b.id, other.id);
      opt.textContent = `${other.label || other.id} [${other.id}]`;
      if (cycle) opt.disabled = true;
      if (b.show_if && b.show_if.field_id === other.id) opt.selected = true;
      parentSel.appendChild(opt);
    }
  });
  renderGraphNodeShowIfVal(b.show_if ? b.show_if.equals : '');
  openModal('modal-graph-node-edit');
}

function saveGraphNodeEditor() {
  const oldId = graphState.editingBlockId;
  const b = oldId ? templateBlocksMap[oldId] : null;
  if (!b) return;

  const newId = document.getElementById('gn-id').value.trim().replace(/[^a-zA-Z0-9_]/g, '_');
  if (!newId || (newId !== oldId && templateBlocksMap[newId])) {
    showToast('ID занят или некорректен', 'error');
    return;
  }

  b.label = document.getElementById('gn-label').value;
  b.prefix = document.getElementById('gn-prefix').value;
  b.suffix = document.getElementById('gn-suffix').value;
  b.required = Boolean(document.getElementById('gn-required')?.checked);

  if (b.type === 'radio') {
    const oldLabels = (b.options || []).map(o => o.label);
    const newOpts = graphState.draftOptions || [];
    // Sync child show_if.equals when radio labels are renamed in-place
    oldLabels.forEach((oldLbl, i) => {
      if (newOpts[i] && newOpts[i].label !== oldLbl) {
        Object.values(templateBlocksMap).forEach(other => {
          if (other && other.show_if && other.show_if.field_id === oldId && String(other.show_if.equals ?? '') === String(oldLbl)) {
            other.show_if.equals = newOpts[i].label;
          }
        });
      }
    });
    b.options = newOpts;
    b.default = '';
  } else {
    b.default = document.getElementById('gn-default').value;
    if (b.type === 'text') {
      b.content = document.getElementById('gn-text-content').value;
    } else if (b.type === 'input') {
      b.input_type = document.getElementById('gn-input-type').value || 'text';
      b.auto_time_format = Boolean(document.getElementById('gn-input-autotime').checked);
      b.emit = !document.getElementById('gn-input-hide-emit').checked;
    } else if (b.type === 'date') {
      b.format = document.getElementById('gn-date-format').value || '%d.%m.%Y';
    }
  }

  const pid = document.getElementById('gn-showif-parent').value;
  if (!pid) {
    b.show_if = null;
  } else {
    const eqEl = document.getElementById('gn-showif-equals');
    const eqVal = eqEl ? eqEl.value : '';
    const pBlock = templateBlocksMap[pid];
    const isNum = pBlock && (pBlock.type === 'calc' || (pBlock.type === 'input' && pBlock.input_type === 'number'));
    b.show_if = isNum ? { field_id: pid, operator: b.show_if?.operator || 'gte', equals: eqVal } : { field_id: pid, equals: eqVal };
  }

  if (newId !== oldId) {
    b.id = newId;
    delete templateBlocksMap[oldId];
    templateBlocksMap[newId] = b;
    const idWordRegex = new RegExp(`\\b${escapeRegExp(oldId)}\\b`, 'g');
    Object.values(templateBlocksMap).forEach(other => {
      if (other && other.show_if && other.show_if.field_id === oldId) other.show_if.field_id = newId;
      if (other && other.type === 'calc' && other.formula && /^[a-zA-Z0-9_]+$/.test(oldId)) {
        other.formula = other.formula.replace(idWordRegex, newId);
      }
    });
    const pill = getPillElementById(oldId);
    if (pill) pill.setAttribute('data-block-id', newId);
    if (selectedBlockId === oldId) selectedBlockId = newId;
  }

  closeModal('modal-graph-node-edit');
  refreshAllPillBadges();
  if (selectedBlockId === b.id) openTagInspector(b.id);
  updateLivePreview();
  recordEditorHistory(true);
  renderTreeEditorModal(false);
}

function openTreeEditorModal() {
  if (!selectedTemplateId) {
    showToast('Сначала выберите шаблон', 'info');
    return;
  }
  renderTreeEditorModal(true);
  openModal('modal-tree-editor');
}

  // Inspector general controls
  document.getElementById('prop-label')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      const val = e.target.value;
      templateBlocksMap[selectedBlockId].label = val;
      refreshAllPillBadges();
      updateLivePreview();
    }
  });

  document.getElementById('prop-id')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      const newId = e.target.value.trim().replace(/[^a-zA-Z0-9_]/g, '_');
      if (!newId || (newId !== selectedBlockId && templateBlocksMap[newId])) {
        e.target.value = selectedBlockId;
        showToast('Идентификатор занят или некорректен', 'error');
        return;
      }
      if (newId === selectedBlockId) {
        e.target.value = selectedBlockId;
        return;
      }
      const oldId = selectedBlockId;
      const bData = templateBlocksMap[oldId];
      bData.id = newId;
      delete templateBlocksMap[oldId];
      templateBlocksMap[newId] = bData;
      selectedBlockId = newId;

      // Update show_if.field_id and calc formulas referencing oldId
      const idWordRegex = new RegExp(`\\b${escapeRegExp(oldId)}\\b`, 'g');
      Object.values(templateBlocksMap).forEach(other => {
        if (other && other.show_if && other.show_if.field_id === oldId) {
          other.show_if.field_id = newId;
        }
        if (other && other.type === 'calc' && other.formula && /^[a-zA-Z0-9_]+$/.test(oldId)) {
          other.formula = other.formula.replace(idWordRegex, newId);
        }
      });

      const pill = getPillElementById(oldId);
      if (pill) {
        pill.setAttribute('data-block-id', newId);
      }
      refreshAllPillBadges();
      e.target.value = newId;
      updateLivePreview();
      recordEditorHistory(true);
    }
  });

  document.getElementById('prop-default')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].default = e.target.value;
      updateLivePreview();
    }
  });

  document.getElementById('prop-required')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].required = e.target.checked;
    }
  });

  document.getElementById('prop-prefix')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].prefix = e.target.value;
      updateLivePreview();
    }
  });

  document.getElementById('prop-suffix')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].suffix = e.target.value;
      updateLivePreview();
    }
  });

  // Conditional visibility (show_if parent selector)
  document.getElementById('prop-show-if-parent')?.addEventListener('change', (e) => {
    if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
    const b = templateBlocksMap[selectedBlockId];
    const parentId = e.target.value;
    const pill = getPillElementById(selectedBlockId);

    if (parentId) {
      if (wouldCreateCycle(templateBlocksMap, b.id, parentId)) {
        showToast('Нельзя выбрать: это создаст циклическую зависимость', 'error');
        e.target.value = b.show_if?.field_id || '';
        return;
      }
      const parentBlock = templateBlocksMap[parentId];
      const isNumParent = parentBlock && (parentBlock.type === 'calc' || (parentBlock.type === 'input' && parentBlock.input_type === 'number'));
      b.show_if = isNumParent
        ? { field_id: parentId, operator: 'gte', equals: '' }
        : { field_id: parentId, equals: '' };
      document.getElementById('prop-show-if-val-group').style.display = 'block';
      renderShowIfValueControl(parentId, b.show_if);
      updatePillVisual(selectedBlockId);
      updateRelatedPillHighlights(selectedBlockId);
    } else {
      b.show_if = null;
      document.getElementById('prop-show-if-val-group').style.display = 'none';
      document.getElementById('prop-show-if-val-container').innerHTML = '';
      updatePillVisual(selectedBlockId);
      updateRelatedPillHighlights(selectedBlockId);
    }
    const relBadge = document.getElementById('inspector-relation-badge');
    if (relBadge) {
      relBadge.style.display = (b.show_if && b.show_if.field_id) ? 'inline-flex' : 'none';
    }
    updateLivePreview();
    recordEditorHistory(true);
  });

  // Input specific controls
  document.getElementById('prop-input-type')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].input_type = e.target.value;
      updateLivePreview();
    }
  });

  document.getElementById('prop-input-autotime')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].auto_time_format = e.target.checked;
      updateLivePreview();
    }
  });

  document.getElementById('prop-input-hide-emit')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].emit = !e.target.checked;
      updateLivePreview();
    }
  });

  // Radio specific controls
  document.getElementById('btn-add-radio-opt')?.addEventListener('click', () => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      if (!templateBlocksMap[selectedBlockId].options) templateBlocksMap[selectedBlockId].options = [];
      templateBlocksMap[selectedBlockId].options.push({ label: 'Вариант', output: 'значение в протокол' });
      renderRadioOptionsTable(templateBlocksMap[selectedBlockId].options);
      updateLivePreview();
    }
  });

  // Calc specific controls
  document.getElementById('prop-calc-preset')?.addEventListener('change', (e) => {
    if (!selectedBlockId || !templateBlocksMap[selectedBlockId]) return;
    const b = templateBlocksMap[selectedBlockId];
    const preset = e.target.value;
    b.preset = preset || null;

    if (preset === 'nascet') {
      b.unit = '%';
      b.precision = 1;
      b.label = 'NASCET %';
    } else if (preset === 'ellipsoid_cm') {
      b.unit = ' см³';
      b.precision = 2;
      b.label = 'Объем (см³)';
    } else if (preset === 'ellipsoid_mm') {
      b.unit = ' см³';
      b.precision = 2;
      b.label = 'Объем (см³)';
    } else if (preset === 'bmi') {
      b.unit = ' кг/м²';
      b.precision = 1;
      b.label = 'ИМТ';
    } else if (preset === 'adrenal_apw') {
      b.unit = '%';
      b.precision = 1;
      b.label = 'APW %';
    } else if (preset === 'adrenal_rpw') {
      b.unit = '%';
      b.precision = 1;
      b.label = 'RPW %';
    }

    document.getElementById('prop-label').value = b.label;
    const pill = getPillElementById(selectedBlockId);
    if (pill) pill.querySelector('.pill-label').innerText = b.label;

    document.getElementById('prop-calc-unit').value = b.unit || '';
    document.getElementById('prop-calc-precision').value = b.precision !== undefined ? b.precision : 1;
    updateCalcHelperBox(b);
    updateLivePreview();
  });

  document.getElementById('prop-calc-formula')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      const prevFormula = templateBlocksMap[selectedBlockId].formula;
      templateBlocksMap[selectedBlockId].formula = e.target.value;
      if (detectCycleInMap(templateBlocksMap)) {
        templateBlocksMap[selectedBlockId].formula = prevFormula;
        e.target.value = prevFormula || '';
        showToast('Формула создаёт циклическую зависимость с условием блока', 'error');
        return;
      }
      updateLivePreview();
    }
  });

  document.getElementById('prop-calc-format')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].format = e.target.value;
      updateLivePreview();
    }
  });

  document.getElementById('prop-calc-hide-inputs')?.addEventListener('change', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].hide_inputs = e.target.checked;
      updateLivePreview();
    }
  });

  document.getElementById('prop-calc-precision')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].precision = parseInt(e.target.value, 10) || 0;
      updateLivePreview();
    }
  });

  document.getElementById('prop-calc-unit')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].unit = e.target.value;
      updateLivePreview();
    }
  });

  // Date specific controls
  document.getElementById('prop-date-format-select')?.addEventListener('change', (e) => {
    const fmt = e.target.value;
    if (fmt !== 'custom') {
      document.getElementById('prop-date-format').value = fmt;
      if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
        templateBlocksMap[selectedBlockId].format = fmt;
        updateLivePreview();
      }
    }
  });

  document.getElementById('prop-date-format')?.addEventListener('input', (e) => {
    if (selectedBlockId && templateBlocksMap[selectedBlockId]) {
      templateBlocksMap[selectedBlockId].format = e.target.value;
      updateLivePreview();
    }
  });

  // Matrix 2D Builder controls
  document.getElementById('btn-open-matrix-builder')?.addEventListener('click', () => {
    if (selectedBlockId) {
      openMatrixBuilderModal(selectedBlockId);
    }
  });

  document.getElementById('btn-matrix-add-row')?.addEventListener('click', () => {
    if (!matrixEditorState) return;
    syncMatrixInputsToState();
    matrixEditorState.rows.push(`Строка ${matrixEditorState.rows.length + 1}`);
    renderMatrixBuilderTable();
  });

  document.getElementById('btn-matrix-add-col')?.addEventListener('click', () => {
    if (!matrixEditorState) return;
    syncMatrixInputsToState();
    matrixEditorState.cols.push(`Столбец ${matrixEditorState.cols.length + 1}`);
    renderMatrixBuilderTable();
  });

  document.getElementById('btn-matrix-transpose')?.addEventListener('click', () => {
    if (!matrixEditorState) return;
    syncMatrixInputsToState();
    const oldRows = [...matrixEditorState.rows];
    const oldCols = [...matrixEditorState.cols];
    const oldVals = matrixEditorState.vals || {};
    const newVals = {};
    oldCols.forEach(c => {
      newVals[c] = {};
      oldRows.forEach(r => {
        if (oldVals[r] && oldVals[r][c] !== undefined) {
          newVals[c][r] = oldVals[r][c];
        }
      });
    });
    matrixEditorState.rows = oldCols;
    matrixEditorState.cols = oldRows;
    matrixEditorState.vals = newVals;
    matrixEditorState.row_empty_vals = {};
    renderMatrixBuilderTable();
    showToast('Строки и столбцы поменяны местами', 'success');
  });

  document.getElementById('btn-matrix-clear-vals')?.addEventListener('click', () => {
    if (!matrixEditorState) return;
    if (!confirm('Очистить текст во всех ячейках матрицы?')) return;
    syncMatrixInputsToState();
    matrixEditorState.vals = {};
    matrixEditorState.row_empty_vals = {};
    renderMatrixBuilderTable();
  });

  document.getElementById('btn-matrix-builder-save')?.addEventListener('click', () => {
    if (!matrixEditorState || !matrixEditorState.blockId) return;
    syncMatrixInputsToState();
    const block = templateBlocksMap[matrixEditorState.blockId];
    if (!block) return;

    block.type = matrixEditorState.mode;
    block.rows = matrixEditorState.rows;
    block.cols = matrixEditorState.cols;
    block.vals = matrixEditorState.vals;
    block.row_empty_vals = matrixEditorState.row_empty_vals;
    block.enum = matrixEditorState.enum || ', ';
    block.row_enum = matrixEditorState.row_enum || '\n';
    block.row_format = null;

    updateLivePreview();
    if (selectedBlockId === matrixEditorState.blockId) {
      openTagInspector(matrixEditorState.blockId);
    }
    if (document.getElementById('modal-tree-editor')?.classList.contains('open')) {
      const sumEl = document.getElementById('gn-matrix-summary');
      if (sumEl) {
        sumEl.textContent = `${block.type === 'matrix_radio' ? 'Радио-матрица' : 'Чекбокс-матрица'} • ${(block.rows || []).length} стр. × ${(block.cols || []).length} стлб.`;
      }
      renderTreeEditorModal(false);
    }
    closeModal('modal-matrix-builder');
    showToast('Матрица успешно обновлена', 'success');
  });

  // Inspector copy, duplicate & delete buttons
  document.getElementById('btn-inspector-copy-tag')?.addEventListener('click', () => {
    if (selectedBlockId) {
      copyTagToClipboard(selectedBlockId);
    }
  });

  document.getElementById('btn-inspector-duplicate-tag')?.addEventListener('click', () => {
    if (selectedBlockId) {
      duplicateTagInCanvas(selectedBlockId);
    }
  });

  document.getElementById('btn-inspector-delete-tag')?.addEventListener('click', () => {
    if (selectedBlockId) {
      deleteBlock(selectedBlockId);
    }
  });

  // Modal close buttons
  document.querySelectorAll('.btn-close-modal').forEach(btn => {
    btn.addEventListener('click', () => {
      const modalId = btn.getAttribute('data-modal');
      closeModal(modalId);
    });
  });

  // Settings save
  document.getElementById('btn-save-settings')?.addEventListener('click', saveSettingsFromModal);

  // Reset stats
  document.getElementById('btn-reset-stats')?.addEventListener('click', async () => {
    if (confirm('Сбросить накопленную статистику использования?')) {
      await window.pywebview?.api?.reset_stats();
      showToast('Статистика сброшена');
      openStatsModal();
    }
  });

  // New folder
  document.getElementById('btn-new-folder')?.addEventListener('click', () => {
    document.getElementById('new-folder-name').value = '';
    openModal('modal-new-folder');
  });

  document.getElementById('btn-submit-new-folder')?.addEventListener('click', async () => {
    const name = document.getElementById('new-folder-name').value.trim();
    if (!name) return;
    if (window.pywebview && window.pywebview.api) {
      await window.pywebview.api.save_folder({ name, enabled: true });
      closeModal('modal-new-folder');
      showToast(`Папка «${name}» создана`, 'success');
      await loadData();
    }
  });

  // New template modal
  document.getElementById('btn-new-template')?.addEventListener('click', () => {
    openNewTemplateModal();
  });

  document.getElementById('btn-submit-new-template')?.addEventListener('click', async () => {
    let title = document.getElementById('new-tpl-title').value.trim();
    if (!title) {
      title = generateTimestampTitle();
    }
    const folder_id = document.getElementById('new-tpl-folder').value || null;
    const trigger = document.getElementById('new-tpl-trigger').value.trim();
    const content = document.getElementById('new-tpl-text').value;

    const parentFolder = folders.find(f => f.id === folder_id);
    const inheritedKey = (parentFolder && parentFolder.trigger_key && parentFolder.trigger_key !== 'default')
      ? parentFolder.trigger_key
      : 'space';
    const newTemplate = {
      title,
      folder_id,
      trigger,
      trigger_key: inheritedKey,
      blocks: [
        { type: 'text', content: content || title }
      ]
    };

    if (window.pywebview && window.pywebview.api) {
      const saved = await window.pywebview.api.save_template(newTemplate);
      closeModal('modal-new-template');
      showToast(`Шаблон «${title}» создан`, 'success');
      await loadData();
      if (saved && saved.id) {
        selectTemplate(saved.id);
      }
    }
  });

  // Export / Import
  document.getElementById('btn-do-export')?.addEventListener('click', async () => {
    if (window.pywebview && window.pywebview.api) {
      const json = await window.pywebview.api.export_data();
      document.getElementById('backup-json-textarea').value = json;
      navigator.clipboard?.writeText(json);
      showToast('Конфигурация экспортирована и скопирована в буфер', 'success');
    }
  });

  document.getElementById('btn-do-import')?.addEventListener('click', async () => {
    const raw = document.getElementById('backup-json-textarea').value.trim();
    if (!raw) return;
    if (window.pywebview && window.pywebview.api) {
      const ok = await window.pywebview.api.import_data(raw);
      if (ok) {
        showToast('Конфигурация успешно импортирована', 'success');
        closeModal('modal-backup');
        await loadData();
      } else {
        showToast('Ошибка при импорте JSON', 'error');
      }
    }
  });

  // Sidebar collapse / expand toggle
  document.getElementById('btn-toggle-sidebar')?.addEventListener('click', () => {
    const sidebar = document.getElementById('app-sidebar');
    if (sidebar) {
      setSidebarCollapsed(!sidebar.classList.contains('collapsed'));
    }
  });

  // Expand All / Collapse All folders in tree
  document.getElementById('btn-expand-all-folders')?.addEventListener('click', () => {
    folders.forEach(f => {
      folderCollapsedState[f.id] = false;
    });
    const q = document.getElementById('tree-search-input')?.value || '';
    renderTree(q);
  });

  document.getElementById('btn-collapse-all-folders')?.addEventListener('click', () => {
    folders.forEach(f => {
      folderCollapsedState[f.id] = true;
    });
    const q = document.getElementById('tree-search-input')?.value || '';
    renderTree(q);
  });

  // Tag Inspector panel collapse / expand toggle
  document.getElementById('inspector-toggle-header')?.addEventListener('click', () => {
    const inspector = document.getElementById('editor-inspector-column');
    if (inspector) {
      setInspectorCollapsed(!inspector.classList.contains('collapsed'));
    }
  });

  document.getElementById('btn-editor-undo')?.addEventListener('click', (e) => {
    e.preventDefault();
    undoTemplateEdit();
  });
  document.getElementById('btn-editor-redo')?.addEventListener('click', (e) => {
    e.preventDefault();
    redoTemplateEdit();
  });

  // Global keydown in window (Ctrl+Z/Y for Undo/Redo, Ctrl+S for save, Ctrl+B for sidebar, Ctrl+I for inspector, Escape for close/deselect)
  window.addEventListener('keydown', (e) => {
    if (window.currentMode && window.currentMode !== 'main') return;
    const isAltGr = e.getModifierState && e.getModifierState('AltGraph');
    const modCtrl = (e.ctrlKey || e.metaKey) && !e.altKey && !isAltGr;
    const openModalEl = document.querySelector('.modal-overlay.open');

    const isTextInputFocused = document.activeElement &&
      (document.activeElement.tagName === 'INPUT' || document.activeElement.tagName === 'TEXTAREA' || document.activeElement.tagName === 'SELECT');
    const isCanvasFocused = document.activeElement && document.activeElement.id === 'editor-canvas';

    if (e.key === 'Delete' && !e.ctrlKey && !e.metaKey && !e.altKey && !openModalEl && !isTextInputFocused && !isCanvasFocused && selectedBlockId && templateBlocksMap[selectedBlockId]) {
      e.preventDefault();
      deleteBlock(selectedBlockId);
      return;
    }

    if (modCtrl && e.code === 'KeyZ' && !openModalEl && selectedTemplateId && !isTextInputFocused) {
      e.preventDefault();
      if (e.shiftKey) {
        redoTemplateEdit();
      } else {
        undoTemplateEdit();
      }
      return;
    }
    if (modCtrl && e.code === 'KeyY' && !e.shiftKey && !openModalEl && selectedTemplateId && !isTextInputFocused) {
      e.preventDefault();
      redoTemplateEdit();
      return;
    }
    if (modCtrl && (e.code === 'KeyS' || e.key === 's' || e.key === 'ы')) {
      e.preventDefault();
      saveCurrentTemplate();
    } else if (modCtrl && (e.code === 'KeyB' || e.key === 'b' || e.key === 'и')) {
      e.preventDefault();
      const sidebar = document.getElementById('app-sidebar');
      if (sidebar) setSidebarCollapsed(!sidebar.classList.contains('collapsed'));
    } else if (modCtrl && (e.code === 'KeyI' || e.key === 'i' || e.key === 'ш')) {
      e.preventDefault();
      const inspector = document.getElementById('editor-inspector-column');
      if (inspector) setInspectorCollapsed(!inspector.classList.contains('collapsed'));
    } else if (e.code === 'Escape' || e.key === 'Escape') {
      if (openModalEl) {
        openModalEl.classList.remove('open');
      } else if (selectedBlockId) {
        unselectPills();
      }
    }
  });
}

window.loadMainData = loadData;

  function handleFoldersUpdated(updatedFolders) {
    if (Array.isArray(updatedFolders) && updatedFolders.length > 0) {
      folders = updatedFolders;
      document.querySelectorAll('.folder-checkbox').forEach(cb => {
        const fid = cb.getAttribute('data-folder-id');
        const f = folders.find(x => x && x.id === fid);
        if (f) cb.checked = !!f.enabled;
      });
      const folderSelect = document.getElementById('tpl-folder-select');
      if (folderSelect && currentTemplate) {
        const currentVal = folderSelect.value;
        folderSelect.innerHTML = `<option value="">(Без папки)</option>`;
        folders.forEach(f => {
          folderSelect.innerHTML += `<option value="${f.id}">${escapeHtml(f.name)}</option>`;
        });
        folderSelect.value = currentVal;
      }
    }
  }

  async function handleTemplatesUpdated(newTemplate) {
    // Only reload data in the background; do not change currently selected template
    await loadData();
  }

  // Window ready entry
  window.addEventListener('pywebviewready', () => {
    renderIcons();
    initListeners();
    loadData();

    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('typeflow:folders_updated', handleFoldersUpdated);
      window.runtime.EventsOn('typeflow:templates_updated', handleTemplatesUpdated);
      window.runtime.EventsOn('typeflow:flush_save', () => {
        if (hasUnsavedChanges) performSave(false);
      });
    }
    window.addEventListener('typeflow:folders_updated', (e) => handleFoldersUpdated(e.detail));
    window.addEventListener('typeflow:templates_updated', (e) => handleTemplatesUpdated(e.detail));
    window.addEventListener('typeflow:flush_save', () => {
      if (hasUnsavedChanges) performSave(false);
    });
    document.addEventListener('visibilitychange', () => {
      if (document.hidden && hasUnsavedChanges) {
        performSave(false);
      }
    });
    window.addEventListener('blur', () => {
      if (hasUnsavedChanges) {
        performSave(false);
      }
    });
  });

  // Fallback for direct browser preview
  document.addEventListener('DOMContentLoaded', () => {
    renderIcons();
    initListeners();
  });
})();
