'use strict';

const api = window.launcher;
const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));

const state = {
  games: [],
  settings: { theme: 'blue', sort: 'recent', view: 'card' },
  tab: 'all',
  q: '',
  filter: 'all',
  assetCache: new Map(),
  dataDir: '',
  launching: new Set()
};

/* ============ 小工具 ============ */
const esc = (s) => String(s == null ? '' : s)
  .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  .replace(/"/g, '&quot;').replace(/'/g, '&#39;');

function fmtTime(ts) {
  if (!ts) return '—';
  const d = new Date(ts);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}/${p(d.getMonth() + 1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

/* 相对时间：3 天前 / 2 小时前 */
function fmtRel(ts) {
  if (!ts) return '—';
  const diff = Date.now() - ts;
  if (diff < 60e3) return '刚刚';
  const m = Math.floor(diff / 60e3);
  if (m < 60) return m + ' 分钟前';
  const h = Math.floor(m / 60);
  if (h < 24) return h + ' 小时前';
  const d = Math.floor(h / 24);
  if (d < 30) return d + ' 天前';
  if (d < 365) return Math.floor(d / 30) + ' 个月前';
  return Math.floor(d / 365) + ' 年前';
}

function toast(msg, type = '') {
  const el = document.createElement('div');
  el.className = 'toast ' + type;
  el.textContent = msg;
  $('#toastWrap').appendChild(el);
  setTimeout(() => {
    el.classList.add('out');
    setTimeout(() => el.remove(), 260);
  }, type === 'err' ? 3600 : 2200);
}

async function assetUrl(rel) {
  if (!rel) return null;
  if (state.assetCache.has(rel)) return state.assetCache.get(rel);
  const url = await api.assetUrl(rel);
  state.assetCache.set(rel, url);
  return url;
}

/* ============ 模态框 ============ */
let modalResolve = null;

function openModal({ title, bodyHTML, buttons, wide, mount }) {
  $('#modalTitle').textContent = title;
  $('#modalBody').innerHTML = bodyHTML;
  $('#modalBox').classList.toggle('wide', !!wide);
  const foot = $('#modalFoot');
  foot.innerHTML = '';
  buttons.forEach((b) => {
    const btn = document.createElement('button');
    btn.className = 'btn ' + (b.cls || '');
    btn.textContent = b.label;
    btn.dataset.bid = b.id || '';
    btn.addEventListener('click', async () => {
      if (b.onClick) {
        const keep = await b.onClick();
        if (keep === false) return;
      }
      closeModal(b.value === undefined ? b.id : b.value);
    });
    foot.appendChild(btn);
  });
  $('#modalMask').hidden = false;
  if (mount) { try { mount($('#modalBody'), $('#modalFoot')); } catch (_) {} }
  const first = $('#modalBody input:not([disabled]), #modalBody select');
  if (first) { first.focus(); if (first.select && first.type === 'text') first.select(); }
  return new Promise((res) => { modalResolve = res; });
}

function closeModal(val) {
  $('#modalMask').hidden = true;
  const r = modalResolve; modalResolve = null;
  if (r) r(val);
}

// 模态框内回车 = 点确认
$('#modalBody').addEventListener('keydown', (e) => {
  if (e.key === 'Enter') {
    const btn = $('#modalFoot .btn.primary') || $('#modalFoot .btn.danger');
    if (btn) btn.click();
  }
});

$('#modalX').addEventListener('click', () => closeModal(null));
$('#modalMask').addEventListener('mousedown', (e) => { if (e.target.id === 'modalMask') closeModal(null); });

function confirmBox(title, html, okLabel = '确定', danger = false) {
  return openModal({
    title, bodyHTML: html,
    buttons: [
      { id: 'cancel', label: '取消', cls: 'ghost', value: null },
      { id: 'ok', label: okLabel, cls: danger ? 'danger' : 'primary', value: 'ok' }
    ]
  }).then(v => v === 'ok');
}

function promptBox(title, fields, okLabel = '保存') {
  const html = fields.map(f => `
    <div style="margin-bottom:12px">
      <div style="font-size:11.5px;color:#9dc3dc;margin-bottom:5px">${esc(f.label)}</div>
      <input type="text" data-k="${esc(f.key)}" value="${esc(f.value || '')}" placeholder="${esc(f.placeholder || '')}" />
    </div>`).join('');
  return openModal({
    title, bodyHTML: html,
    buttons: [
      { id: 'cancel', label: '取消', cls: 'ghost', value: null },
      { id: 'ok', label: okLabel, cls: 'primary', value: 'ok' }
    ]
  }).then(v => {
    if (v !== 'ok') return null;
    const out = {};
    fields.forEach(f => { const el = $(`#modalBody input[data-k="${f.key}"]`); out[f.key] = el ? el.value.trim() : ''; });
    return out;
  });
}

/* ============ 渲染 ============ */
function visibleGames() {
  let list = state.games.slice();
  const tab = state.tab;
  const sorters = {
    recent: (a, b) => (b.lastLaunch || b.addedAt || 0) - (a.lastLaunch || a.addedAt || 0),
    added: (a, b) => (b.addedAt || 0) - (a.addedAt || 0),
    name: (a, b) => String(a.name || '').localeCompare(String(b.name || ''), 'zh-CN'),
    count: (a, b) => (b.launchCount || 0) - (a.launchCount || 0)
  };

  if (tab === 'recent') {
    list = list.filter(g => g.lastLaunch);
    list.sort((a, b) => (b.lastLaunch || 0) - (a.lastLaunch || 0));
  } else if (tab === 'fav') {
    list = list.filter(g => g.favorite);
    list.sort(sorters[state.settings.sort] || sorters.recent);
  } else {
    list.sort(sorters[state.settings.sort] || sorters.recent);
  }

  if (state.filter === 'exe') list = list.filter(g => g.kind === 'exe');
  else if (state.filter === 'recent') list = list.filter(g => g.lastLaunch && Date.now() - g.lastLaunch < 7 * 864e5);
  else if (state.filter === 'fav') list = list.filter(g => g.favorite);
  else if (state.filter === 'missing') list = list.filter(g => g.missing);

  const q = state.q.trim().toLowerCase();
  if (q) {
    list = list.filter(g => (
      (g.name || '') + ' ' + (g.alias || '') + ' ' + (g.note || '') + ' ' +
      (g.path || '') + ' ' + (g.tags || []).join(' ')
    ).toLowerCase().includes(q));
  }
  return list;
}

function cardHTML(g) {
  const tags = (g.tags || []).map(t => `
    <span class="tag" data-act="tag-find" data-tag="${esc(t)}" title="按「${esc(t)}」搜索"><b>${esc(t)}</b><span class="del" data-act="tag-del" data-id="${g.id}" data-tag="${esc(t)}" title="删除标签">✕</span></span>`).join('');
  const badge = g.missing
    ? '<span class="badge warn">失效</span>'
    : `<span class="badge">${esc(g.kind)}</span>`;
  const lastLine = g.lastLaunch
    ? `最后启动 <b title="${fmtTime(g.lastLaunch)}">${fmtRel(g.lastLaunch)}</b>`
    : '<b style="opacity:.6">还没启动过</b>';

  return `
  <article class="card ${g.missing ? 'missing' : ''}" data-id="${g.id}">
    <div class="cover" ${g.missing ? '' : `data-act="launch" data-id="${g.id}" title="点击启动"`}>
      <div class="cover-fill" data-cover="${g.id}">
        <img class="cover-icon" data-icon="${g.id}" alt="" hidden />
        <div class="cover-name">${esc(g.name)}</div>
      </div>
      ${g.missing ? '<div class="cover-miss">路径失效</div>' : '<div class="cover-play"><span>▶</span></div>'}
    </div>

    <div class="meta">
      <div class="name-line">
        <span class="name" title="${esc(g.name)}">${esc(g.name)}</span>
        ${badge}
        ${g.admin ? '<span class="badge admin" title="以管理员身份运行">ADMIN</span>' : ''}
        <button class="fav-btn ${g.favorite ? 'on' : ''}" data-act="fav" data-id="${g.id}" title="${g.favorite ? '取消收藏' : '加入收藏'}">${g.favorite ? '★' : '☆'}</button>
      </div>
      ${g.alias ? `<div class="alias" title="${esc(g.alias)}">译名：${esc(g.alias)}</div>` : ''}

      <div class="time-row">
        <span>${lastLine}</span>
        ${g.launchCount ? `<span>共 <b>${g.launchCount}</b> 次</span>` : ''}
        ${g.addedAt ? `<span>加入 <b title="${fmtTime(g.addedAt)}">${fmtRel(g.addedAt)}</b></span>` : ''}
      </div>

      <div class="tags-row">
        ${tags || '<span style="opacity:.55">无标签</span>'}
        <button class="tag-add" data-act="tag-add" data-id="${g.id}" title="添加标签">＋</button>
      </div>

      <input class="note" data-note="${g.id}" placeholder="写点备注，回车保存…" value="${esc(g.note)}" />

      <div class="actions">
        ${g.missing
          ? '<button class="btn primary" data-act="relink" data-id="' + g.id + '">重新定位…</button>'
          : '<button class="btn primary" data-act="launch" data-id="' + g.id + '">启动游戏</button>'}
        <button class="btn" data-act="edit" data-id="${g.id}">编辑信息</button>
        <button class="btn" data-act="info" data-id="${g.id}">信息</button>
        <button class="btn more" data-act="more" data-id="${g.id}" title="更多操作（封面 / 存档 / 打开位置 / 移除）">更多 ⋯</button>
      </div>
    </div>
  </article>`;
}

async function fillAssets(root) {
  for (const el of $$('[data-cover]', root)) {
    const id = el.getAttribute('data-cover');
    const g = state.games.find(x => x.id === id);
    if (!g) continue;
    if (g.cover) {
      const url = await assetUrl(g.cover);
      if (url) {
        el.innerHTML = `<img class="bg" src="${url}" alt="" />`;
        continue;
      }
    }
    const iconRel = g.icon;
    if (iconRel) {
      const url = await assetUrl(iconRel);
      const img = $('img[data-icon]', el);
      if (url && img) { img.src = url; img.hidden = false; }
    }
  }
}

/* 工具栏状态同步（排序 / 筛选 / 视图 / 失效角标） */
function syncToolbar() {
  const s = state.settings;
  $('#sort').value = s.sort || 'recent';
  $('#filter').value = state.filter;
  $$('#viewSwitch button').forEach(b => b.classList.toggle('on', b.dataset.view === (s.view || 'card')));
  const miss = state.games.filter(g => g.missing).length;
  const chip = $('#chipMissing');
  chip.hidden = !miss;
  chip.textContent = `${miss} 个失效`;
  chip.classList.toggle('on', state.filter === 'missing');
}

function render() {
  const list = visibleGames();
  const box = $('#list');
  const empty = $('#empty');
  const settings = $('#settings');

  const isSettings = state.tab === 'settings';
  settings.hidden = !isSettings;
  box.style.display = isSettings ? 'none' : '';
  $$('.tab').forEach(t => t.classList.toggle('active', t.dataset.tab === state.tab));
  box.classList.toggle('compact', (state.settings.view || 'card') === 'compact');
  syncToolbar();

  const shown = list.length;
  const total = state.games.length;
  $('#countPill').textContent = (state.tab === 'fav' || state.filter !== 'all' || state.q)
    ? `${shown} / ${total} 个游戏`
    : `${total} 个游戏`;

  if (isSettings) { empty.hidden = true; return; }

  box.innerHTML = list.map(cardHTML).join('');
  const noHit = !list.length;
  empty.hidden = !noHit;
  if (noHit) {
    const filtered = total > 0;
    $('#emptyTitle').textContent = filtered ? '没有匹配的游戏' : '把游戏拖进来就能新建';
    $('#emptyDesc').innerHTML = filtered
      ? '换个关键词，或者清除当前的搜索 / 筛选条件'
      : '支持 exe / lnk / bat / 游戏文件夹 / 任意文件<br />拖入整个目录时会自动寻找主程序与封面';
    $('#emptyPick').hidden = filtered;
    $('#emptyFolder').hidden = filtered;
    $('#emptyReset').hidden = !filtered;
  } else {
    fillAssets(box);
  }
}

/* ============ 列表事件 ============ */
$('#list').addEventListener('click', async (e) => {
  const el = e.target.closest('[data-act]');
  if (!el) return;
  const act = el.dataset.act;

  // 点标签 = 按标签搜索
  if (act === 'tag-find') {
    state.q = el.dataset.tag || '';
    $('#search').value = state.q;
    $('.search').classList.toggle('has-val', !!state.q);
    render();
    return;
  }

  const id = el.dataset.id;
  const g = state.games.find(x => x.id === id);
  if (!g) return;

  // 更多操作：直接复用右键菜单
  if (act === 'more') {
    const r = el.getBoundingClientRect();
    showCtxMenu(Math.min(r.left, window.innerWidth - 220), r.bottom + 4, g);
    return;
  }

  switch (act) {
    case 'launch': await doLaunch(g); break;
    case 'launchadmin': await doLaunch(g, true); break;
    case 'relink': await doRelink(g); break;
    case 'remove': await doRemove(g); break;
    case 'rename': await doEdit(g); break;
    case 'edit': await doEdit(g); break;
    case 'opensave': await doOpenSave(g); break;
    case 'copy-path': await copyPath(g); break;
    case 'info': doInfo(g); break;
    case 'autocover': await doAutoCover(g); break;
    case 'pickcover': await doPickCover(g); break;
    case 'clearcover': await doClearCover(g); break;
    case 'reveal': {
      const ok = await api.reveal(g.id);
      if (!ok) toast('路径不存在，无法打开位置', 'err');
      break;
    }
    case 'tag-add': await doAddTag(g); break;
    case 'tag-del': {
      e.stopPropagation();
      g.tags = (g.tags || []).filter(t => t !== el.dataset.tag);
      await api.update(g.id, { tags: g.tags });
      render();
      break;
    }
    case 'fav': {
      g.favorite = !g.favorite;
      await api.update(g.id, { favorite: g.favorite });
      render();
      break;
    }
  }
});

$('#list').addEventListener('contextmenu', (e) => {
  const card = e.target.closest('.card');
  if (!card) return;
  e.preventDefault();
  const g = state.games.find(x => x.id === card.dataset.id);
  if (g) showCtxMenu(e.clientX, e.clientY, g);
});

$('#list').addEventListener('dblclick', async (e) => {
  if (e.target.closest('[data-act]') || e.target.closest('input')) return;
  const card = e.target.closest('.card');
  if (!card) return;
  const g = state.games.find(x => x.id === card.dataset.id);
  if (g) await doLaunch(g);
});

// 备注：失焦 / 回车保存
$('#list').addEventListener('change', async (e) => {
  const inp = e.target.closest('[data-note]');
  if (!inp) return;
  const id = inp.dataset.note;
  const g = state.games.find(x => x.id === id);
  if (!g || g.note === inp.value) return;
  g.note = inp.value;
  await api.update(id, { note: g.note });
  toast('备注已保存', 'ok');
});
$('#list').addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && e.target.matches('[data-note]')) e.target.blur();
});

/* ============ 动作 ============ */
function setLaunching(g, on) {
  const card = $(`.card[data-id="${g.id}"]`);
  if (!card) return;
  card.classList.toggle('launching', on);
  const btn = $('.actions .btn.primary', card);
  if (btn) { btn.disabled = on; btn.textContent = on ? '启动中…' : '启动游戏'; }
}

async function doLaunch(g, forceAdmin) {
  if (g.missing) {
    const ok = await confirmBox('路径已失效',
      `<div><b>${esc(g.name)}</b> 的启动文件找不到了。</div>
       <div class="hint">可能是换了盘符、移动了目录，或游戏被卸载。要现在重新定位吗？</div>`, '重新定位', false);
    if (ok) await doRelink(g);
    return;
  }
  if (state.launching.has(g.id)) return;
  state.launching.add(g.id);
  setLaunching(g, true);

  const r = await api.launch(g.id, forceAdmin ? { admin: true } : undefined);
  // 视觉上停一下，避免闪一下什么都没看到
  await new Promise(res => setTimeout(res, 380));
  state.launching.delete(g.id);

  if (!r.ok) {
    setLaunching(g, false);
    toast('启动失败：' + r.msg, 'err');
    if (g.missing) render();
    return;
  }
  Object.assign(g, r.game);
  setLaunching(g, false);

  // 局部刷新时间行，不整页重绘（避免滚动位置跳动）
  const card = $(`.card[data-id="${g.id}"]`);
  const rows = card && $('.time-row', card);
  if (rows) {
    rows.innerHTML = `<span>最后启动 <b title="${fmtTime(g.lastLaunch)}">${fmtRel(g.lastLaunch)}</b></span>
      <span>共 <b>${g.launchCount}</b> 次</span>
      ${g.addedAt ? `<span>加入 <b title="${fmtTime(g.addedAt)}">${fmtRel(g.addedAt)}</b></span>` : ''}`;
  }
  toast('已启动：' + g.name, 'ok');
}

/* 失效条目重新定位 */
async function doRelink(g) {
  const r = await api.relink(g.id);
  if (!r || r.canceled) return;
  if (!r.ok) { toast(r.msg || '重新定位失败', 'err'); return; }
  Object.assign(g, r.game);
  state.assetCache.clear();
  render();
  toast('已重新定位：' + g.name, 'ok');
}

async function copyPath(g) {
  const p = g.path || g.dir || '';
  if (!p) { toast('这个条目没有路径', 'err'); return; }
  try {
    await navigator.clipboard.writeText(p);
    toast('路径已复制', 'ok');
  } catch (_) { toast('复制失败', 'err'); }
}

async function doRemove(g) {
  const ok = await confirmBox('从库中移除',
    `<div>确定把 <b>${esc(g.name)}</b> 从游戏库移除吗？</div>
     <div class="hint" style="color:#9dc3dc;font-size:11.5px;margin-top:8px">
       只会删除库中的记录与已缓存的封面/图标，<b>不会删除游戏本体文件</b>。
     </div>`, '移除', true);
  if (!ok) return;
  await api.remove(g.id, true);
  state.games = state.games.filter(x => x.id !== g.id);
  render();
  toast('已移除', 'ok');
}

async function doEdit(g) {
  const tagsStr = (g.tags || []).join('、');
  const html = `
    <div class="form-grid">
      <div class="form-row"><label>游戏名</label>
        <input type="text" id="f-name" value="${esc(g.name)}" /></div>
      <div class="form-row"><label>译名 / 副标题</label>
        <input type="text" id="f-alias" value="${esc(g.alias || '')}" placeholder="可空" /></div>
      <div class="form-row"><label>标签（用 、 逗号 或空格分隔）</label>
        <input type="text" id="f-tags" value="${esc(tagsStr)}" placeholder="RPG 汉化 已通关" /></div>
      <div class="form-row"><label>备注</label>
        <input type="text" id="f-note" value="${esc(g.note || '')}" /></div>
      <div class="form-row"><label>启动参数</label>
        <input type="text" id="f-args" value="${esc(g.args || '')}" placeholder="例如：-window -locale=zh_CN（支持引号）" /></div>
      <div class="form-row"><label>工作目录（留空 = 游戏所在目录）</label>
        <div class="inline">
          <input type="text" id="f-cwd" value="${esc(g.cwd || '')}" placeholder="${esc(g.dir || '')}" />
          <button class="btn" type="button" data-pick="cwd">选择…</button>
        </div></div>
      <div class="form-row"><label>存档目录</label>
        <div class="inline">
          <input type="text" id="f-save" value="${esc(g.saveDir || '')}" placeholder="留空则自动找 save / savedata / 存档" />
          <button class="btn" type="button" data-pick="save">选择…</button>
        </div></div>
      <label class="check-row"><input type="checkbox" id="f-admin" ${g.admin ? 'checked' : ''}/> 以管理员身份运行（每次启动弹 UAC）</label>
      <div class="form-hint">启动目标：${esc(g.path || g.dir || '—')}</div>
    </div>`;

  const v = await openModal({
    title: '编辑游戏信息',
    bodyHTML: html,
    wide: true,
    mount: (body) => {
      body.querySelectorAll('[data-pick]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const label = btn.dataset.pick === 'cwd' ? '选择工作目录' : '选择存档目录';
          const p = await api.pickFolder(label);
          if (p && p[0]) $('#f-' + (btn.dataset.pick === 'cwd' ? 'cwd' : 'save')).value = p[0];
        });
      });
    },
    buttons: [
      { id: 'cancel', label: '取消', cls: 'ghost', value: null },
      { id: 'ok', label: '保存', cls: 'primary', value: 'ok' }
    ]
  });
  if (v !== 'ok') return;

  const name = $('#f-name').value.trim();
  if (!name) { toast('游戏名不能为空', 'err'); return; }
  const tags = $('#f-tags').value.split(/[,，、\s]+/).map(s => s.trim()).filter(Boolean);
  const patch = {
    name,
    alias: $('#f-alias').value.trim(),
    tags: Array.from(new Set(tags)),
    note: $('#f-note').value,
    args: $('#f-args').value.trim(),
    cwd: $('#f-cwd').value.trim(),
    saveDir: $('#f-save').value.trim(),
    admin: $('#f-admin').checked
  };
  Object.assign(g, patch);
  await api.update(g.id, patch);
  render();
  toast('已保存', 'ok');
}

async function doOpenSave(g) {
  const r = await api.openSave(g.id);
  if (!r.ok) { toast(r.msg, 'err'); return; }
  toast('已打开存档目录', 'ok');
}

async function doInfo(g) {
  const rows = [
    ['游戏名', g.name],
    ['译名', g.alias || '—'],
    ['类型', g.kind],
    ['启动路径', g.path || '—'],
    ['工作目录', g.dir || '—'],
    ['添加时间', fmtTime(g.addedAt)],
    ['首次启动', fmtTime(g.firstLaunch)],
    ['最后启动', fmtTime(g.lastLaunch)],
    ['启动次数', String(g.launchCount || 0)],
    ['启动参数', g.args || '—'],
    ['运行方式', g.admin ? '管理员' : '普通'],
    ['工作目录', g.cwd || g.dir || '—'],
    ['存档目录', g.saveDir || '（未设置）'],
    ['标签', (g.tags || []).join('、') || '—'],
    ['备注', g.note || '—'],
    ['路径状态', g.missing ? '⚠ 文件不存在' : '✔ 正常']
  ];
  const html = rows.map(([k, v]) => `<div class="kv"><span>${esc(k)}</span><span>${esc(v)}</span></div>`).join('');
  await openModal({
    title: '游戏信息', bodyHTML: html,
    buttons: [
      { id: 'save', label: '打开存档目录', cls: '', value: 'save' },
      { id: 'edit', label: '编辑', cls: '', value: 'edit' },
      { id: 'close', label: '关闭', cls: 'primary', value: null }
    ]
  }).then(v => {
    if (v === 'save') doOpenSave(g);
    if (v === 'edit') doEdit(g);
  });
}

async function doAddTag(g) {
  const v = await promptBox('添加标签', [
    { key: 'tag', label: '标签内容', value: '', placeholder: '例如：RPG / 汉化 / 已通关' }
  ], '添加');
  if (!v || !v.tag) return;
  g.tags = Array.from(new Set([...(g.tags || []), v.tag]));
  await api.update(g.id, { tags: g.tags });
  render();
}

async function doAutoCover(g) {
  const rel = await api.autoCover(g.id);
  if (!rel) { toast('同目录下没找到可用图片，建议手动选择封面', 'err'); return; }
  g.cover = rel;
  state.assetCache.clear();
  render();
  toast('已匹配封面', 'ok');
}

async function doPickCover(g) {
  const rel = await api.pickCover(g.id);
  if (!rel) return;
  g.cover = rel;
  state.assetCache.clear();
  render();
  toast('封面已更新', 'ok');
}

async function doClearCover(g) {
  if (!g.cover) { toast('当前没有封面'); return; }
  await api.clearCover(g.id);
  g.cover = null;
  state.assetCache.clear();
  render();
  toast('封面已删除', 'ok');
}

/* ============ 右键菜单 ============ */
let ctxGame = null;
const ctxMenu = $('#ctxmenu');

function hideCtx() { ctxMenu.hidden = true; ctxGame = null; }

function showCtxMenu(x, y, g) {
  ctxGame = g;
  const items = [
    { act: 'launch', label: '启动游戏', dis: g.missing },
    { act: 'launchadmin', label: '以管理员身份启动', dis: g.kind !== 'exe' || g.missing },
    { act: 'relink', label: '重新定位启动文件…', hide: !g.missing },
    { sep: 1 },
    { act: 'edit', label: '编辑信息…' },
    { act: 'info', label: '查看信息' },
    { act: 'opensave', label: '打开存档目录', k: g.saveDir ? '已设置' : '未设置' },
    { act: 'reveal', label: '打开游戏位置', dis: g.missing },
    { act: 'copy-path', label: '复制启动路径' },
    { sep: 1 },
    { act: 'autocover', label: '自动搜索封面' },
    { act: 'pickcover', label: '选择封面图片' },
    { act: 'clearcover', label: '删除封面', dis: !g.cover },
    { sep: 1 },
    { act: 'fav', label: g.favorite ? '取消收藏' : '加入收藏' },
    { act: 'remove', label: '从库中移除', danger: 1 }
  ];
  ctxMenu.innerHTML = items.filter(it => !it.hide).map(it => it.sep ? '<div class="ctx-sep"></div>'
    : `<div class="ctx-item ${it.danger ? 'danger' : ''} ${it.dis ? 'disabled' : ''}" data-act="${it.act}">${it.label}${it.k ? `<span class="k">${it.k}</span>` : ''}</div>`).join('');
  ctxMenu.hidden = false;
  const r = ctxMenu.getBoundingClientRect();
  ctxMenu.style.left = Math.max(6, Math.min(x, window.innerWidth - r.width - 8)) + 'px';
  ctxMenu.style.top = Math.max(6, Math.min(y, window.innerHeight - r.height - 8)) + 'px';
}

ctxMenu.addEventListener('click', async (e) => {
  const it = e.target.closest('[data-act]');
  if (!it || !ctxGame) return;
  const act = it.dataset.act;
  const g = ctxGame;
  hideCtx();
  if (act === 'launch') return doLaunch(g);
  if (act === 'launchadmin') return doLaunch(g, true);
  if (act === 'relink') return doRelink(g);
  if (act === 'copy-path') return copyPath(g);
  if (act === 'edit') return doEdit(g);
  if (act === 'info') return doInfo(g);
  if (act === 'opensave') return doOpenSave(g);
  if (act === 'reveal') {
    const ok = await api.reveal(g.id);
    if (!ok) toast('路径不存在，无法打开位置', 'err');
    return;
  }
  if (act === 'autocover') return doAutoCover(g);
  if (act === 'pickcover') return doPickCover(g);
  if (act === 'clearcover') return doClearCover(g);
  if (act === 'fav') {
    g.favorite = !g.favorite;
    await api.update(g.id, { favorite: g.favorite });
    render();
    return;
  }
  if (act === 'remove') return doRemove(g);
});

document.addEventListener('mousedown', (e) => {
  if (!ctxMenu.hidden && !e.target.closest('#ctxmenu')) hideCtx();
});
window.addEventListener('blur', hideCtx);
window.addEventListener('resize', hideCtx);

/* ============ 扫描目录批量导入 ============ */
async function doScan() {
  const picked = await api.pickFolder('选择要扫描的根目录（例如 D:\\Games）');
  if (!picked || !picked[0]) return;
  const root = picked[0];
  toast('正在扫描，目录大可能要几秒…');

  const r = await api.scanDir(root, { depth: 4 });
  if (!r || r.error) { toast(r && r.error || '扫描失败', 'err'); return; }
  if (!r.candidates.length) { toast('这个目录下没找到像游戏的东西（含 exe 的文件夹）', 'err'); return; }

  const inLib = (c) => state.games.some(g =>
    ((g.dir || '').toLowerCase() === c.dir.toLowerCase()) ||
    ((g.path || '').toLowerCase() === (c.dir + '\\' + c.exe).toLowerCase())
  );

  const rows = r.candidates.map((c, i) => {
    const dup = inLib(c);
    return `<label class="scan-item">
      <input type="checkbox" data-i="${i}" ${dup ? 'disabled' : 'checked'} />
      <div class="si-main">
        <div class="si-name">${esc(c.name)}</div>
        <div class="si-path">${esc(c.dir)} · ${esc(c.exe)}${c.exeCount > 1 ? ` +${c.exeCount - 1}` : ''}</div>
      </div>
      ${dup ? '<span class="si-tag">已在库</span>' : ''}
    </label>`;
  }).join('');

  const tools = `<div class="scan-tools">
      <span>共 ${r.candidates.length} 个候选${r.truncated ? '（已截断，只显示前 400 个）' : ''}</span>
      <span class="sp"></span>
      <button class="btn" id="scanAll">全选</button>
      <button class="btn" id="scanNone">全不选</button>
    </div><div class="scan-list">${rows}</div>`;

  await openModal({
    title: '扫描结果 · ' + (r.root || root),
    bodyHTML: tools,
    wide: true,
    mount: (body) => {
      $('#scanAll').addEventListener('click', () => {
        body.querySelectorAll('.scan-list input:not([disabled])').forEach(c => { c.checked = true; });
      });
      $('#scanNone').addEventListener('click', () => {
        body.querySelectorAll('.scan-list input').forEach(c => { c.checked = false; });
      });
    },
    buttons: [
      { id: 'cancel', label: '取消', cls: 'ghost', value: null },
      {
        id: 'import', label: '导入选中', cls: 'primary', value: 'import',
        onClick: async (btn) => {
          const dirs = Array.from($('#modalBody').querySelectorAll('.scan-list input'))
            .filter(c => c.checked && !c.disabled)
            .map(c => r.candidates[Number(c.dataset.i)].dir);
          if (!dirs.length) { toast('一个都没勾选', 'err'); return false; }
          closeModal(null);
          await addPaths(dirs);
          return false; // 已经手动关了
        }
      }
    ]
  });
}

/* ============ 新增（拖拽 / 选择） ============ */
async function addPaths(paths) {
  if (!paths || !paths.length) return;
  toast(`正在解析 ${paths.length} 个目标…`);
  const r = await api.addPaths(paths);
  if (r.added.length) {
    for (const g of r.added) {
      if (!state.games.some(x => x.id === g.id)) state.games.push(g);
    }
    state.assetCache.clear();
    if (state.tab === 'settings') state.tab = 'all';
    render();
    toast(`已加入 ${r.added.length} 个游戏`, 'ok');
  }
  if (r.errors.length) {
    r.errors.forEach(m => toast(m, 'err'));
  }
  if (!r.added.length && !r.errors.length) toast('没有可添加的项目', 'err');
}

/* ============ 拖拽 ============ */
let dragDepth = 0;
const mask = $('#dropmask');

window.addEventListener('dragenter', (e) => {
  e.preventDefault();
  if (window.__NO_DND__) return; // WebView2 取不到拖入路径，不显示误导性遮罩
  dragDepth++;
  if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) mask.classList.add('on');
});
window.addEventListener('dragover', (e) => {
  e.preventDefault();
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
});
window.addEventListener('dragleave', (e) => {
  e.preventDefault();
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) mask.classList.remove('on');
});
window.addEventListener('drop', async (e) => {
  e.preventDefault();
  dragDepth = 0;
  mask.classList.remove('on');
  const files = Array.from(e.dataTransfer.files || []);
  const paths = files.map(f => api.pathForFile(f)).filter(p => !!p);
  if (!paths.length) {
    if (api.pastePaths) {
      toast('这个版本请用 ＋ 添加、扫描目录，或复制文件后按 Ctrl+V');
    } else {
      toast('没能读取到文件路径，请改用右上角 ＋ 选择文件', 'err');
    }
    return;
  }
  await addPaths(paths);
});

/* 外壳（Go + WebView2）通过 OLE 拖放拿到的路径，从这里进来 */
window.__dropPaths = (paths) => { if (paths && paths.length) addPaths(paths); };

/* ============ 工具栏 / 标签 / 设置 ============ */
$('#search').addEventListener('input', (e) => {
  state.q = e.target.value;
  $('.search').classList.toggle('has-val', !!state.q);
  render();
});
$('#searchClear').addEventListener('click', () => {
  $('#search').value = ''; state.q = '';
  $('.search').classList.remove('has-val');
  render();
});
$('#filter').addEventListener('change', (e) => { state.filter = e.target.value; render(); });
$('#sort').addEventListener('change', async (e) => {
  state.settings.sort = e.target.value;
  await api.saveSettings({ sort: state.settings.sort });
  render();
});
$$('#viewSwitch button').forEach(b => b.addEventListener('click', async () => {
  state.settings.view = b.dataset.view;
  await api.saveSettings({ view: state.settings.view });
  render();
}));
$('#chipMissing').addEventListener('click', () => {
  state.filter = state.filter === 'missing' ? 'all' : 'missing';
  render();
});
$('#emptyReset').addEventListener('click', () => {
  state.q = ''; $('#search').value = ''; $('.search').classList.remove('has-val');
  state.filter = 'all'; state.tab = 'all';
  render();
});

$('#btnScan').addEventListener('click', doScan);
$('#btnScanBig').addEventListener('click', doScan);

$('#btnAdd').addEventListener('click', async () => {
  const p = await api.pickFiles();
  if (p.length) await addPaths(p);
});
$('#btnRefresh').addEventListener('click', async () => { await reload(true); });

$('#emptyPick').addEventListener('click', async () => {
  const p = await api.pickFiles(); if (p.length) await addPaths(p);
});
$('#emptyFolder').addEventListener('click', async () => {
  const p = await api.pickFolder(); if (p.length) await addPaths(p);
});

$$('.tab').forEach(t => t.addEventListener('click', () => {
  state.tab = t.dataset.tab;
  render();
}));

$$('[data-theme-set]').forEach(b => b.addEventListener('click', async () => {
  const th = b.dataset.themeSet;
  document.body.dataset.theme = th;
  state.settings.theme = th;
  await api.saveSettings({ theme: th });
  $$('[data-theme-set]').forEach(x => x.classList.toggle('on', x === b));
}));

$('#btnOpenData').addEventListener('click', () => api.openDataDir());

$('#btnPruneMissing').addEventListener('click', async () => {
  const miss = state.games.filter(g => g.missing);
  if (!miss.length) { toast('没有失效条目'); return; }
  const ok = await confirmBox('清理失效条目', `<div>共 <b>${miss.length}</b> 个条目路径已失效，确认移除？</div>`, '清理', true);
  if (!ok) return;
  for (const g of miss) await api.remove(g.id, true);
  state.games = state.games.filter(g => !g.missing);
  render();
  toast(`已清理 ${miss.length} 个条目`, 'ok');
});

$('#btnClearAll').addEventListener('click', async () => {
  if (!state.games.length) { toast('游戏库已经是空的'); return; }
  const ok = await confirmBox('清空游戏库', `<div>确认移除全部 <b>${state.games.length}</b> 个条目？</div><div class="hint">只删除记录，不删游戏文件。</div>`, '全部清空', true);
  if (!ok) return;
  for (const g of state.games) await api.remove(g.id, true);
  state.games = [];
  render();
  toast('游戏库已清空', 'ok');
});

/* 窗口按钮 */
$('#btnMin').addEventListener('click', () => api.winMin());
$('#btnMax').addEventListener('click', () => api.winMax());
$('#btnClose').addEventListener('click', () => api.winClose());
// 无边框窗口：双击标题栏 = 最大化/还原
$('#titlebar').addEventListener('dblclick', (e) => {
  if (e.target.closest('.tb-right')) return;
  api.winMax();
});
// WebView2 版没有 -webkit-app-region，靠 mousedown 走系统移动循环
$('#titlebar').addEventListener('mousedown', (e) => {
  if (e.button !== 0 || e.target.closest('.tb-right')) return;
  if (typeof api.winDrag === 'function') api.winDrag();
});
$('#btnHelp').addEventListener('click', async () => {
  await openModal({
    title: '使用帮助',
    bodyHTML: `
      <div style="line-height:2">
        <b>新建：</b>把 exe / lnk / 游戏文件夹直接拖进窗口，松手即入库。<br />
        <b>批量：</b>点工具栏文件夹图标，选个根目录（如 D:\\Games）自动扫出所有游戏。<br />
        <b>启动：</b>点封面或“启动游戏”，也可双击卡片；点“更多 ⋯”或右键有全部操作。<br />
        <b>编辑：</b>可设启动参数、工作目录、存档目录、管理员运行；标签点一下即按标签搜索。<br />
        <b>封面：</b>优先使用同目录下的 cover/poster/封面 图片，也可手动选择。<br />
        <b>找不到路径：</b>卡片会标红“失效”，点“重新定位…”指向新的 exe 即可，不用重加。<br />
        <b>快捷键：</b>Ctrl+F 搜索，Ctrl+1~4 切标签，Esc 关弹窗。<br />
        <b>数据：</b>记录保存在本机 userData 目录的 launcher-data.json。
      </div>`,
    buttons: [
      { id: 'dir', label: '打开数据目录', cls: '', value: 'dir' },
      { id: 'close', label: '知道了', cls: 'primary', value: null }
    ]
  }).then(v => { if (v === 'dir') api.openDataDir(); });
});

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    if (!ctxMenu.hidden) hideCtx();
    else if (!$('#modalMask').hidden) closeModal(null);
    else if (state.q) { $('#searchClear').click(); }
    return;
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
    e.preventDefault();
    $('#search').focus();
    return;
  }
  // 复制文件后 Ctrl+V 入库（WebView2 外壳拿不到拖拽路径时的替代）
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'v' && typeof api.pastePaths === 'function') {
    const t = e.target;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA')) return;
    e.preventDefault();
    api.pastePaths().then((ps) => {
      if (ps && ps.length) addPaths(ps);
      else toast('剪贴板里没有可用的文件路径');
    });
    return;
  }
  // Ctrl + 1~4 切换标签
  if ((e.ctrlKey || e.metaKey) && /^[1-4]$/.test(e.key)) {
    e.preventDefault();
    const tabs = ['all', 'recent', 'fav', 'settings'];
    state.tab = tabs[Number(e.key) - 1];
    render();
  }
});

/* ============ 启动 ============ */
let aboutLoaded = false;
async function fillAbout() {
  if (aboutLoaded || !api.appInfo) return;
  aboutLoaded = true;
  try {
    const i = await api.appInfo();
    $('#aboutVal').innerHTML = `<div class="about">
      <div class="about-name">游戏库-私人游戏库 <span class="about-ver">v${esc(i.version)}</span></div>
      <div class="mini">${i.electron ? `Electron ${esc(i.electron)} · Chromium ${esc(i.chrome)} · Node ${esc(i.node)}` : esc(i.runtime || 'WebView2') + ' 内核'}</div>
      <div class="mini">数据目录：<code>${esc(i.dataDir)}</code></div>
      <div class="about-actions">
        <button class="btn" id="btnOpenLog">打开运行日志</button>
        <button class="btn" id="btnOpenData2">打开数据目录</button>
      </div>
    </div>`;
    $('#btnOpenLog').addEventListener('click', async () => {
      const ok = await api.openLog();
      if (!ok) toast('还没有日志文件（没出过错就不会写）');
    });
    $('#btnOpenData2').addEventListener('click', () => api.openDataDir());
  } catch (_) {}
}

async function reload(silent) {
  const d = await api.load();
  state.games = d.games;
  state.settings = Object.assign({ theme: 'blue', sort: 'recent', view: 'card' }, d.settings || {});
  state.dataDir = d.dataDir;
  document.body.dataset.theme = state.settings.theme || 'blue';
  $('#dataDirPath').textContent = d.dataDir;
  $$('[data-theme-set]').forEach(x => x.classList.toggle('on', x.dataset.themeSet === state.settings.theme));
  render();
  fillAbout();
  if (silent) toast('已刷新', 'ok');
}

reload(false);
api.onStoreChanged(() => reload(false));
