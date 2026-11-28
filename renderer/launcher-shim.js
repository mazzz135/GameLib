/* WebView2 外壳的桥接层：把 window.launcherCall 包装成 Electron preload 同款 API */
(function () {
  if (window.launcher) return; // Electron 版已有 window.launcher，直接复用
  if (typeof window.launcherCall !== 'function') return;

  /* 单条 RPC：注入脚本有竞态，前几次可能同步抛错，重试到通为止 */
  const call = (method, ...args) => new Promise((resolve, reject) => {
    const payload = JSON.stringify(args);
    let tries = 0;
    const attempt = () => {
      tries++;
      let p;
      try {
        p = window.launcherCall(method, payload);
      } catch (e) {
        if (tries < 200) return setTimeout(attempt, 25);
        return reject(e);
      }
      Promise.resolve(p).then(
        (raw) => {
          if (raw === null || raw === undefined) return resolve(null);
          try { resolve(typeof raw === 'string' ? JSON.parse(raw) : raw); }
          catch (_) { resolve(raw); }
        },
        (err) => {
          if (tries < 5) return setTimeout(attempt, 60);
          reject(err);
        }
      );
    };
    attempt();
  });

  window.__NO_DND__ = true; // 先按“拖放不可用”处理，问过外壳再改

  const listeners = [];
  window.__storeChanged = () => {
    listeners.forEach((fn) => { try { fn(); } catch (_) {} });
  };

  /* 前端报错写进 launcher.log，出问题好查 */
  const report = (msg) => { try { call('log', String(msg)); } catch (_) {} };
  window.addEventListener('error', (e) => report('JS ERROR: ' + (e.message || '') + ' @' + (e.filename || '') + ':' + (e.lineno || 0)));
  window.addEventListener('unhandledrejection', (e) => report('JS REJECT: ' + (e.reason && (e.reason.stack || e.reason.message) || e.reason)));

  window.launcher = {
    /* 窗口 */
    winMin: () => call('win.min'),
    winMax: () => call('win.max'),
    winClose: () => call('win.close'),
    winDrag: () => call('win.drag'),

    /* 数据 */
    load: () => call('store.load'),
    save: (games) => call('store.save', games),
    saveSettings: (s) => call('store.settings', s),
    onStoreChanged: (cb) => { listeners.push(cb); },

    pathForFile: () => '',

    /* 条目 */
    addPaths: (paths) => call('game.add', paths),
    launch: (id, opts) => call('game.launch', id, opts || null),
    reveal: (id) => call('game.reveal', id),
    remove: (id, delCover) => call('game.remove', id, !!delCover),
    update: (id, patch) => call('game.update', id, patch),
    relink: (id) => call('game.relink', id),
    openSave: (id) => call('game.openSave', id),

    /* 封面 */
    pickCover: (id) => call('cover.pick', id),
    autoCover: (id) => call('cover.auto', id),
    clearCover: (id) => call('cover.clear', id),
    assetUrl: (rel) => call('asset.url', rel),

    /* 选择器 */
    pickFiles: () => call('dialog.pickFiles'),
    pickFolder: (title) => call('dialog.pickFolder', title || ''),

    /* 扫描 */
    scanDir: (root, opts) => call('scan.dir', root, opts || null),

    /* 杂项 */
    openDataDir: () => call('app.openDataDir'),
    openExternal: (url) => call('app.openExternal', url),
    appInfo: () => call('app.info'),
    openLog: () => call('app.openLog'),
    pastePaths: () => call('clipboard.paths')
  };

  /* 外壳挂好 OLE 拖放就能拖入，否则退回 ＋ / 扫描 / Ctrl+V */
  call('dnd.status')
    .then((ok) => { window.__NO_DND__ = !ok; })
    .catch(() => { window.__NO_DND__ = true; });

})();
