const API = '/api';
let currentScope = 'project';
let currentPage = 1;
let currentSearch = '';
let selectedTags = [];
let allTags = {};
let currentTotal = 0;
const PAGE_SIZE = 20;

let currentLang = localStorage.getItem('mem-lang') || 'zh';
let currentTheme = localStorage.getItem('mem-theme') || 'dark';
let editingId = null;

const $ = (s, p) => (p || document).querySelector(s);
const $$ = (s, p) => [...(p || document).querySelectorAll(s)];

const i18n = {
  en: window.__i18n_en,
  zh: window.__i18n_zh,
};

function t(key) {
  return i18n[currentLang][key] || i18n['en'][key] || key;
}

function applyTheme(theme) {
  document.documentElement.setAttribute('data-theme', theme);
  currentTheme = theme;
  localStorage.setItem('mem-theme', theme);
}

function toggleTheme() {
  applyTheme(currentTheme === 'dark' ? 'light' : 'dark');
  updateUIText();
}

function applyLang(lang) {
  currentLang = lang;
  localStorage.setItem('mem-lang', lang);
  updateLangButton();
  updateUIText();
}

function updateLangButton() {
  $$('.lang-option').forEach(el => {
    el.classList.toggle('active', el.dataset.lang === currentLang);
  });
}

function formatDate(iso) {
  const d = new Date(iso);
  const pad = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function escapeHtml(s) {
  const div = document.createElement('div');
  div.textContent = s;
  return div.innerHTML;
}

function showToast(msg, type = 'success') {
  const existing = $('.toast');
  if (existing) existing.remove();
  const toastEl = document.createElement('div');
  toastEl.className = `toast ${type}`;
  toastEl.textContent = msg;
  document.body.appendChild(toastEl);
  setTimeout(() => toastEl.remove(), 3000);
}

function buildTags(s) {
  if (!s) return [];
  return s.split(',').map(tag => tag.trim()).filter(Boolean);
}

function updateTags(memories) {
  const counts = {};
  for (const m of memories) {
    for (const tag of buildTags(m.tags)) {
      counts[tag] = (counts[tag] || 0) + 1;
    }
  }
  allTags = counts;
  renderTags();
}

function renderTags() {
  const list = $('#tagList');
  const entries = Object.entries(allTags).sort((a, b) => b[1] - a[1]);
  $('#tagCount').textContent = entries.length;
  if (!entries.length) {
    list.innerHTML = `<div class="tag-empty">${t('noTagsYet')}</div>`;
    return;
  }
  list.innerHTML = entries.map(([tag, count]) =>
    `<div class="tag-item${selectedTags.includes(tag) ? ' active' : ''}" data-tag="${escapeHtml(tag)}">
      <span class="tag-dot"></span>
      <span class="tag-name">${escapeHtml(tag)}</span>
      <span class="tag-num">${count}</span>
    </div>`
  ).join('');
  $$('.tag-item').forEach(el => {
    el.addEventListener('click', () => {
      const tag = el.dataset.tag;
      const idx = selectedTags.indexOf(tag);
      if (idx >= 0) selectedTags.splice(idx, 1);
      else selectedTags.push(tag);
      currentPage = 1;
      loadMemories();
    });
  });
}

async function loadMemories() {
  const list = $('#memoriesList');
  list.innerHTML = `<div class="loading-state"><div class="spinner"></div><span>${t('loading')}</span></div>`;

  const params = new URLSearchParams();
  params.set('scope', currentScope);
  params.set('limit', String(PAGE_SIZE));
  params.set('offset', String((currentPage - 1) * PAGE_SIZE));
  if (currentSearch) params.set('search', currentSearch);
  for (const tag of selectedTags) params.append('tags', tag);

  try {
    const res = await fetch(`${API}/memories?${params}`);
    const data = await res.json();
    const memories = data.data || [];
    currentTotal = data.total || 0;

    updateTags(memories);
    renderMemories(memories);
    renderPagination(currentTotal);
  } catch (e) {
    list.innerHTML = `<div class="empty-state">${t('failedLoad')}</div>`;
  }
}

function renderMemories(memories) {
  const list = $('#memoriesList');
  if (!memories.length) {
    list.innerHTML = `<div class="empty-state">
      <svg width="48" height="48" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="1.5">
        <rect x="8" y="6" width="32" height="36" rx="4"/>
        <path d="M16 18h16M16 26h16M16 34h10"/>
      </svg>
      <span>${t('noMemories')}</span>
    </div>`;
    return;
  }
  list.innerHTML = memories.map(m => {
    const tags = buildTags(m.tags);
    return `<div class="memory-card" data-id="${escapeHtml(m.id)}">
      <div class="memory-content">${escapeHtml(m.content)}</div>
      <div class="memory-meta">
        <div class="memory-tags">
          ${tags.map(tag => `<span class="memory-tag">${escapeHtml(tag)}</span>`).join('')}
        </div>
        <span class="memory-date">${formatDate(m.created_at)}</span>
      </div>
      <div class="memory-actions">
        <button class="btn btn-small btn-secondary export-btn" data-id="${escapeHtml(m.id)}">${t('export')}</button>
        <button class="btn btn-small btn-secondary edit-btn" data-id="${escapeHtml(m.id)}">${t('edit')}</button>
        <button class="btn btn-small btn-danger delete-btn" data-id="${escapeHtml(m.id)}">${t('delete')}</button>
      </div>
    </div>`;
  }).join('');

  $$('.export-btn').forEach(b => b.addEventListener('click', e => {
    e.stopPropagation();
    exportMemory(b.dataset.id);
  }));
  $$('.edit-btn').forEach(b => b.addEventListener('click', e => {
    e.stopPropagation();
    editMemory(b.dataset.id);
  }));
  $$('.delete-btn').forEach(b => b.addEventListener('click', e => {
    e.stopPropagation();
    deleteMemory(b.dataset.id);
  }));
}

function renderPagination(total) {
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const prev = $('#prevPage');
  const next = $('#nextPage');
  const info = $('#pageInfo');
  if (currentLang === 'zh') {
    info.textContent = `${t('page')}${currentPage} ${t('of')} ${totalPages}`;
  } else {
    info.textContent = `${t('page')} ${currentPage} ${t('of')} ${totalPages}`;
  }
  prev.disabled = currentPage <= 1;
  next.disabled = currentPage >= totalPages;
  prev.textContent = '';
  next.textContent = '';
  const prevSvg = `<svg width="12" height="12" viewBox="0 0 12 12" fill="none"><path d="M7.5 2.5L4 6l3.5 3.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  const nextSvg = `<svg width="12" height="12" viewBox="0 0 12 12" fill="none"><path d="M4.5 2.5L8 6l-3.5 3.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  prev.innerHTML = prevSvg + ' ' + t('previous');
  next.innerHTML = t('next') + ' ' + nextSvg;
}

async function exportMemory(id) {
  try {
    const res = await fetch(`${API}/export/${id}`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `memory-${id.substring(0, 8)}.md`;
    a.click();
    URL.revokeObjectURL(url);
    showToast(t('memoryExported'));
  } catch (e) {
    showToast(t('failedExport'), 'error');
  }
}

async function exportAll() {
  try {
    const res = await fetch(`${API}/export?scope=${currentScope}`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'memories-export.md';
    a.click();
    URL.revokeObjectURL(url);
    showToast(t('allExported'));
  } catch (e) {
    showToast(t('failedExport'), 'error');
  }
}

async function deleteMemory(id) {
  if (!confirm(t('deleteConfirm'))) return;
  try {
    await fetch(`${API}/memories/${id}`, { method: 'DELETE' });
    showToast(t('memoryDeleted'));
    loadMemories();
  } catch (e) {
    showToast(t('failedDelete'), 'error');
  }
}

function openModal(memory) {
  editingId = memory ? memory.id : null;
  $('#modalTitle').textContent = editingId ? t('editMemory') : t('newMemory');
  $('#memoryContent').value = memory ? memory.content : '';
  $('#memoryTags').value = memory ? memory.tags : '';
  $('#memoryScope').value = memory ? memory.scope : currentScope;
  $('#memoryModal').classList.add('open');
}

function closeModal() {
  editingId = null;
  $('#memoryModal').classList.remove('open');
}

async function editMemory(id) {
  try {
    const res = await fetch(`${API}/memories/${id}`);
    const m = await res.json();
    openModal(m);
  } catch (e) {
    showToast(t('failedSave'), 'error');
  }
}

async function saveMemory() {
  const content = $('#memoryContent').value.trim();
  const tagsStr = $('#memoryTags').value.trim();
  const scope = $('#memoryScope').value;
  if (!content) {
    showToast(t('contentRequired'), 'error');
    return;
  }
  const tags = tagsStr ? tagsStr.split(/[,，]/).map(tag => tag.trim()).filter(Boolean) : [];
  try {
    if (editingId) {
      await fetch(`${API}/memories/${editingId}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ content, tags, scope }),
      });
      showToast(t('memoryUpdated'));
    } else {
      await fetch(`${API}/memories`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ content, tags, scope }),
      });
      showToast(t('memorySaved'));
    }
    closeModal();
    loadMemories();
  } catch (e) {
    showToast(t('failedSave'), 'error');
  }
}

function updateUIText() {
  const label = $('.status-label');
  if (label) label.textContent = t('connected');
  $('#searchInput').placeholder = t('searchPlaceholder');
  $('#contentTitle').textContent = currentScope === 'project' ? t('projectMemories') : t('globalMemories');
  const tabSvg = { project: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 01-2 2H4a2 2 0 01-2-2V5a2 2 0 012-2h5l2 3h9a2 2 0 012 2z"/></svg>', global: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15.3 15.3 0 014 10 15.3 15.3 0 01-4 10 15.3 15.3 0 01-4-10 15.3 15.3 0 014-10z"/></svg>' };
  $$('.tab').forEach(tab => {
    const scope = tab.dataset.scope;
    tab.innerHTML = tabSvg[scope] + ' ' + t(scope);
  });
  const tagHeader = $('.tag-header span:first-child');
  if (tagHeader) tagHeader.textContent = t('tags');
  const tagEmpty = $('.tag-empty');
  if (tagEmpty) tagEmpty.textContent = t('noTagsYet');
  const exportBtn = $('#exportAllBtn');
  exportBtn.innerHTML = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2v-4M7 10l5 5 5-5M12 15V3"/></svg> ' + t('exportAll');
  if (editingId) {
    $('#modalTitle').textContent = t('editMemory');
  } else {
    $('#modalTitle').textContent = t('newMemory');
  }
  $('label[for="memoryContent"]').textContent = t('content');
  $('#memoryContent').placeholder = t('contentPlaceholder');
  $('label[for="memoryTags"]').textContent = t('tagsLabel');
  $('#memoryTags').placeholder = t('tagsPlaceholder');
  $('label[for="memoryScope"]').textContent = t('scope');
  $$('#memoryScope option')[0].textContent = t('project');
  $$('#memoryScope option')[1].textContent = t('global');
  $('#modalCancel').textContent = t('cancel');
  $('#modalSave').textContent = t('saveMemory');
  renderPagination(currentTotal);
}

$('#searchInput').addEventListener('input', () => {
  currentSearch = $('#searchInput').value.trim();
  currentPage = 1;
  loadMemories();
});

$$('.tab').forEach(tab => {
  tab.addEventListener('click', () => {
    $$('.tab').forEach(t => t.classList.remove('active'));
    tab.classList.add('active');
    currentScope = tab.dataset.scope;
    currentPage = 1;
    selectedTags = [];
    updateUIText();
    loadMemories();
  });
});

$('#newMemoryBtn').addEventListener('click', () => openModal(null));
$('#modalClose').addEventListener('click', closeModal);
$('#modalCancel').addEventListener('click', closeModal);
$('#modalSave').addEventListener('click', saveMemory);
$('#exportAllBtn').addEventListener('click', exportAll);
$('#themeToggle').addEventListener('click', toggleTheme);
$('#langToggle').addEventListener('click', () => {
  applyLang(currentLang === 'en' ? 'zh' : 'en');
});

$('#prevPage').addEventListener('click', () => {
  if (currentPage > 1) { currentPage--; loadMemories(); }
});
$('#nextPage').addEventListener('click', () => {
  currentPage++; loadMemories();
});

applyTheme(currentTheme);
applyLang(currentLang);
loadMemories();
