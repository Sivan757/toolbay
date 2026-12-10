(function (global) {
  var ctx = global.__TOOLBAY_CTX__ || {};
  var slug = ctx.slug || '';
  var apiBase = ctx.apiBase || ('/_data/' + encodeURIComponent(slug));
  var token = ctx.token || '';

  async function request(path, options) {
    var opts = options || {};
    var headers = Object.assign({}, opts.headers || {}, {
      'X-ToolBay-Token': token
    });
    if (opts.body !== undefined && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }
    var res = await fetch(apiBase + path, Object.assign({}, opts, { headers: headers }));
    if (!res.ok) {
      var errText = '';
      try {
        var errJson = await res.json();
        errText = errJson.error || errJson.message || res.statusText;
      } catch (_) {
        errText = res.statusText;
      }
      throw new Error('ToolBay SDK (' + res.status + '): ' + errText);
    }
    if (res.status === 204) return null;
    return res.json();
  }

  var ToolBay = {
    info: function () {
      return {
        slug: slug,
        toolName: ctx.toolName || slug,
        version: ctx.version || 0,
        readOnly: Boolean(ctx.readOnly),
        kvReadOnly: Boolean(ctx.kvReadOnly),
        tableAcl: ctx.tableAcl || {},
        preview: Boolean(ctx.preview),
        apiBase: apiBase,
        lifecycle: ctx.lifecycle || { status: 'active' }
      };
    },

    track: async function (eventName, props) {
      var payload = {
        event: String(eventName || '').trim(),
        version: ctx.version || 0
      };
      if (props && typeof props === 'object' && !Array.isArray(props)) {
        payload.props = props;
      }
      return request('/track', {
        method: 'POST',
        body: JSON.stringify(payload)
      });
    },

    feedback: async function (payload) {
      var body = Object.assign({ version: ctx.version || 0 }, payload || {});
      return request('/feedback', {
        method: 'POST',
        body: JSON.stringify(body)
      });
    },

    kv: {
      list: async function () {
        var res = await request('/kv');
        return res.items || [];
      },
      get: async function (key) {
        try {
          var res = await request('/kv/' + encodeURIComponent(key));
          return res.value;
        } catch (err) {
          if (String(err.message).indexOf('(404)') !== -1) {
            return null;
          }
          throw err;
        }
      },
      set: async function (key, value) {
        var res = await request('/kv/' + encodeURIComponent(key), {
          method: 'PUT',
          body: JSON.stringify({ value: value })
        });
        return res.value;
      },
      del: async function (key) {
        return request('/kv/' + encodeURIComponent(key), { method: 'DELETE' });
      }
    },

    table: function (tableName) {
      var encoded = encodeURIComponent(tableName);
      return {
        list: async function (limit) {
          var qs = limit ? ('?limit=' + encodeURIComponent(limit)) : '';
          var res = await request('/tables/' + encoded + qs);
          return res.items || [];
        },
        add: async function (data) {
          return request('/tables/' + encoded, {
            method: 'POST',
            body: JSON.stringify({ data: data })
          });
        },
        update: async function (id, patch) {
          return request('/tables/' + encoded + '/' + encodeURIComponent(id), {
            method: 'PATCH',
            body: JSON.stringify({ data: patch })
          });
        },
        remove: async function (id) {
          return request('/tables/' + encoded + '/' + encodeURIComponent(id), {
            method: 'DELETE'
          });
        },
        clear: async function () {
          return request('/tables/' + encoded, { method: 'DELETE' });
        },
        exportUrl: function (format) {
          var fmt = format === 'json' ? 'json' : 'csv';
          return apiBase + '/export/' + encoded + '?format=' + fmt + '&token=' + encodeURIComponent(token);
        }
      };
    }
  };

  global.ToolBay = ToolBay;

  function mountToolBayWidget() {
    if (!slug || ctx.preview || global.self !== global.top) {
      return;
    }
    var minimizeKey = 'tb_widget_minimized:' + slug;
    var oldDismissKey = 'tb_widget_dismissed:' + slug;
    var isMinimized = false;
    try {
      if (global.sessionStorage) {
        if (global.sessionStorage.getItem(oldDismissKey) !== null) {
          global.sessionStorage.removeItem(oldDismissKey);
        }
        isMinimized = global.sessionStorage.getItem(minimizeKey) === '1';
      }
    } catch (_) {}

    function init() {
      if (!global.document || !global.document.body) return;
      if (global.document.getElementById('toolbay-floating-root')) return;

      var host = global.document.createElement('div');
      host.id = 'toolbay-floating-root';
      var shadow = host.attachShadow ? host.attachShadow({ mode: 'open' }) : host;

      var style = global.document.createElement('style');
      style.textContent = [
        ':host{all:initial;position:fixed;right:14px;bottom:14px;z-index:2147483647;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;color:#111827}',
        '.pill{display:inline-flex;align-items:center;gap:6px;background:rgba(255,255,255,.94);backdrop-filter:blur(8px);border:1px solid #e2e8f0;border-radius:999px;padding:6px 10px 6px 12px;box-shadow:0 6px 20px rgba(15,23,42,.08);font-size:12px;color:#334155}',
        '.pill.hidden,.mini-handle.hidden{display:none}',
        '.mini-handle{width:30px;height:30px;border-radius:999px;border:1px solid #e2e8f0;background:rgba(255,255,255,.88);backdrop-filter:blur(8px);box-shadow:0 4px 14px rgba(15,23,42,.08);display:inline-flex;align-items:center;justify-content:center;cursor:pointer;opacity:.55;transition:opacity .15s ease,transform .15s ease}',
        '.mini-handle:hover{opacity:1;transform:scale(1.06)}',
        '.pill-btn{border:none;background:none;padding:0;margin:0;cursor:pointer;display:inline-flex;align-items:center;gap:6px;color:#0f172a;font-size:12px;font-weight:600;font-family:inherit}',
        '.dot{width:7px;height:7px;border-radius:50%;background:#10b981;display:inline-block}',
        '.sep{color:#cbd5e1}',
        '.fb-trigger{border:none;background:none;padding:0;margin:0;cursor:pointer;color:#475569;font-size:12px;font-family:inherit}',
        '.fb-trigger:hover{color:#0f172a}',
        '.close{border:none;background:none;padding:0 2px;margin:0;cursor:pointer;color:#94a3b8;font-size:14px;line-height:1}',
        '.close:hover{color:#334155}',
        '.panel{position:fixed;right:14px;bottom:52px;width:312px;max-width:calc(100vw - 28px);background:#ffffff;border:1px solid #e2e8f0;border-radius:14px;box-shadow:0 16px 40px rgba(15,23,42,.14);padding:14px;display:none}',
        '.panel.open{display:block}',
        '.hdr{display:flex;align-items:center;justify-content:space-between;margin-bottom:10px}',
        '.title{font-size:13px;font-weight:650;color:#0f172a;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:230px}',
        '.warn{background:#fffbeb;border:1px solid #fde68a;border-radius:9px;padding:8px 10px;font-size:11.5px;line-height:1.45;color:#92400e;margin-bottom:10px}',
        '.kinds{display:grid;grid-template-columns:repeat(4,1fr);gap:6px;margin-bottom:8px}',
        '.kind-btn{border:1px solid #e2e8f0;background:#f8fafc;border-radius:8px;padding:5px 0;font-size:11.5px;color:#475569;cursor:pointer;font-family:inherit}',
        '.kind-btn.active{background:#0f172a;border-color:#0f172a;color:#ffffff;font-weight:600}',
        '.stars{display:flex;align-items:center;gap:4px;margin-bottom:8px;font-size:12px;color:#64748b}',
        '.star{border:none;background:none;padding:0 2px;cursor:pointer;font-size:16px;color:#cbd5e1;line-height:1}',
        '.star.active{color:#f59e0b}',
        'textarea,input{width:100%;box-sizing:border-box;border:1px solid #e2e8f0;border-radius:8px;padding:7px 9px;font-size:12px;font-family:inherit;color:#0f172a;background:#f8fafc;outline:none}',
        'textarea:focus,input:focus{border-color:#0f172a;background:#ffffff}',
        'textarea{min-height:68px;resize:vertical;margin-bottom:7px}',
        'input{margin-bottom:9px}',
        '.submit{width:100%;height:34px;border:none;border-radius:8px;background:#0f172a;color:#ffffff;font-size:12.5px;font-weight:600;cursor:pointer;font-family:inherit}',
        '.submit:disabled{opacity:.6;cursor:not-allowed}',
        '.msg{margin-top:6px;font-size:11.5px;min-height:16px;color:#059669}',
        '.msg.err{color:#dc2626}',
        '.cta{margin-top:10px;padding-top:9px;border-top:1px solid #f1f5f9;font-size:11.5px;text-align:center}',
        '.cta a{color:#475569;text-decoration:none;font-weight:500}',
        '.cta a:hover{color:#0f172a;text-decoration:underline}'
      ].join('');
      shadow.appendChild(style);

      var panel = global.document.createElement('div');
      panel.className = 'panel';

      var hdr = global.document.createElement('div');
      hdr.className = 'hdr';
      var title = global.document.createElement('div');
      title.className = 'title';
      title.textContent = ctx.toolName || slug;
      var closePanelBtn = global.document.createElement('button');
      closePanelBtn.className = 'close';
      closePanelBtn.type = 'button';
      closePanelBtn.textContent = '×';
      closePanelBtn.title = '收起';
      hdr.appendChild(title);
      hdr.appendChild(closePanelBtn);
      panel.appendChild(hdr);

      var warn = global.document.createElement('div');
      warn.className = 'warn';
      warn.textContent = '此微应用由创作者托管于兔贝 ToolBay，请勿输入账号密码或支付信息。';
      panel.appendChild(warn);

      var selectedKind = 'idea';
      var selectedRating = 0;

      var kindsWrap = global.document.createElement('div');
      kindsWrap.className = 'kinds';
      var kindDefs = [
        { key: 'bug', label: '问题' },
        { key: 'idea', label: '建议' },
        { key: 'praise', label: '点赞' },
        { key: 'other', label: '其他' }
      ];
      var kindBtns = [];
      kindDefs.forEach(function (kd) {
        var b = global.document.createElement('button');
        b.type = 'button';
        b.className = 'kind-btn' + (kd.key === selectedKind ? ' active' : '');
        b.textContent = kd.label;
        b.addEventListener('click', function () {
          selectedKind = kd.key;
          kindBtns.forEach(function (btn, idx) {
            btn.className = 'kind-btn' + (kindDefs[idx].key === selectedKind ? ' active' : '');
          });
        });
        kindBtns.push(b);
        kindsWrap.appendChild(b);
      });
      panel.appendChild(kindsWrap);

      var starsWrap = global.document.createElement('div');
      starsWrap.className = 'stars';
      var starLabel = global.document.createElement('span');
      starLabel.textContent = '评分：';
      starsWrap.appendChild(starLabel);
      var starBtns = [];
      for (var sIdx = 1; sIdx <= 5; sIdx++) {
        (function (val) {
          var sb = global.document.createElement('button');
          sb.type = 'button';
          sb.className = 'star';
          sb.textContent = '★';
          sb.addEventListener('click', function () {
            selectedRating = selectedRating === val ? 0 : val;
            starBtns.forEach(function (btn, i) {
              btn.className = 'star' + (i + 1 <= selectedRating ? ' active' : '');
            });
          });
          starBtns.push(sb);
          starsWrap.appendChild(sb);
        })(sIdx);
      }
      panel.appendChild(starsWrap);

      var form = global.document.createElement('form');
      var contentInput = global.document.createElement('textarea');
      contentInput.placeholder = '向作者反馈使用体验或改进建议...';
      contentInput.maxLength = 2000;
      contentInput.required = true;
      var contactInput = global.document.createElement('input');
      contactInput.type = 'text';
      contactInput.placeholder = '联系方式（可选）';
      contactInput.maxLength = 160;
      var submitBtn = global.document.createElement('button');
      submitBtn.type = 'submit';
      submitBtn.className = 'submit';
      submitBtn.textContent = '提交反馈';
      var statusMsg = global.document.createElement('div');
      statusMsg.className = 'msg';

      form.appendChild(contentInput);
      form.appendChild(contactInput);
      form.appendChild(submitBtn);
      form.appendChild(statusMsg);
      panel.appendChild(form);

      if (ctx.studioUrl) {
        var cta = global.document.createElement('div');
        cta.className = 'cta';
        var ctaLink = global.document.createElement('a');
        ctaLink.href = ctx.studioUrl;
        ctaLink.target = '_blank';
        ctaLink.rel = 'noopener noreferrer';
        ctaLink.textContent = '由兔贝 ToolBay 托管 · 用 AI 免费做一个 →';
        cta.appendChild(ctaLink);
        panel.appendChild(cta);
      }

      var pill = global.document.createElement('div');
      pill.className = 'pill';
      var toggleBtn = global.document.createElement('button');
      toggleBtn.type = 'button';
      toggleBtn.className = 'pill-btn';
      var dot = global.document.createElement('span');
      dot.className = 'dot';
      var brandText = global.document.createElement('span');
      brandText.textContent = '兔贝';
      toggleBtn.appendChild(dot);
      toggleBtn.appendChild(brandText);

      var sep = global.document.createElement('span');
      sep.className = 'sep';
      sep.textContent = '·';

      var fbBtn = global.document.createElement('button');
      fbBtn.type = 'button';
      fbBtn.className = 'fb-trigger';
      fbBtn.textContent = '反馈';

      var dismissBtn = global.document.createElement('button');
      dismissBtn.type = 'button';
      dismissBtn.className = 'close';
      dismissBtn.textContent = '×';
      dismissBtn.title = '收起至角落';
      dismissBtn.setAttribute('aria-label', '收起反馈入口至角落');

      pill.appendChild(toggleBtn);
      pill.appendChild(sep);
      pill.appendChild(fbBtn);
      pill.appendChild(dismissBtn);

      var miniHandle = global.document.createElement('button');
      miniHandle.type = 'button';
      miniHandle.className = 'mini-handle';
      miniHandle.title = '打开 兔贝 ToolBay 反馈与安全提示';
      miniHandle.setAttribute('aria-label', '打开 兔贝 ToolBay 反馈');
      var miniDot = global.document.createElement('span');
      miniDot.className = 'dot';
      miniHandle.appendChild(miniDot);

      function applyMinimized(next) {
        isMinimized = Boolean(next);
        try {
          if (global.sessionStorage) {
            if (isMinimized) {
              global.sessionStorage.setItem(minimizeKey, '1');
            } else {
              global.sessionStorage.removeItem(minimizeKey);
            }
          }
        } catch (_) {}
        pill.className = isMinimized ? 'pill hidden' : 'pill';
        miniHandle.className = isMinimized ? 'mini-handle' : 'mini-handle hidden';
        if (isMinimized) {
          panel.classList.remove('open');
        }
      }

      applyMinimized(isMinimized);

      function togglePanel() {
        panel.classList.toggle('open');
      }
      toggleBtn.addEventListener('click', togglePanel);
      fbBtn.addEventListener('click', togglePanel);
      closePanelBtn.addEventListener('click', function () {
        panel.classList.remove('open');
      });
      dismissBtn.addEventListener('click', function () {
        applyMinimized(true);
      });
      miniHandle.addEventListener('click', function () {
        applyMinimized(false);
        panel.classList.add('open');
      });
      global.document.addEventListener('keydown', function (ev) {
        if (ev.key === 'Escape' && panel.classList.contains('open')) {
          panel.classList.remove('open');
        }
      });

      form.addEventListener('submit', async function (e) {
        e.preventDefault();
        statusMsg.className = 'msg';
        statusMsg.textContent = '';
        submitBtn.disabled = true;
        try {
          await ToolBay.feedback({
            kind: selectedKind,
            rating: selectedRating,
            content: contentInput.value,
            contact: contactInput.value
          });
          contentInput.value = '';
          selectedRating = 0;
          starBtns.forEach(function (btn) { btn.className = 'star'; });
          statusMsg.textContent = '感谢反馈，已发送给作者！';
        } catch (err) {
          statusMsg.className = 'msg err';
          statusMsg.textContent = (err && err.message) ? err.message : '提交失败，请重试';
        } finally {
          submitBtn.disabled = false;
        }
      });

      shadow.appendChild(panel);
      shadow.appendChild(pill);
      shadow.appendChild(miniHandle);
      global.document.body.appendChild(host);
    }

    if (global.document && global.document.readyState === 'loading') {
      global.document.addEventListener('DOMContentLoaded', init);
    } else {
      init();
    }
  }

  function formatSunsetLabel(sunsetAt) {
    if (!sunsetAt) {
      return '作者已开启下线冷静期（即将下线）';
    }
    var d = new Date(sunsetAt);
    if (isNaN(d.getTime())) {
      return '作者已开启下线冷静期（即将下线）';
    }
    var yyyy = d.getFullYear();
    var mm = String(d.getMonth() + 1).padStart(2, '0');
    var dd = String(d.getDate()).padStart(2, '0');
    var dateStr = yyyy + '-' + mm + '-' + dd;
    var diffMs = d.getTime() - Date.now();
    if (diffMs > 0) {
      var days = Math.max(1, Math.ceil(diffMs / 86400000));
      return '作者计划于 ' + dateStr + ' 下线此应用（剩余 ' + days + ' 天）';
    }
    return '作者计划于 ' + dateStr + ' 下线此应用（即将下线）';
  }

  function mountLifecycleBanner() {
    if (!slug || ctx.preview || global.self !== global.top) {
      return;
    }
    var lc = ctx.lifecycle;
    if (!lc || (lc.status !== 'archived' && lc.status !== 'sunsetting')) {
      return;
    }
    var dismissKey = 'tb_lifecycle_dismissed:' + slug + ':' + lc.status;
    try {
      if (global.sessionStorage && global.sessionStorage.getItem(dismissKey) === '1') {
        return;
      }
    } catch (_) {}

    function initBanner() {
      if (!global.document || !global.document.body) return;
      if (global.document.getElementById('toolbay-lifecycle-root')) return;

      var isSunsetting = lc.status === 'sunsetting';
      var host = global.document.createElement('div');
      host.id = 'toolbay-lifecycle-root';
      var shadow = host.attachShadow ? host.attachShadow({ mode: 'open' }) : host;

      var style = global.document.createElement('style');
      style.textContent = [
        ':host{all:initial;position:fixed;top:0;left:0;right:0;z-index:2147483646;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif}',
        '.bar{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px 12px;padding:8px 14px;font-size:12.5px;line-height:1.45;box-shadow:0 4px 14px rgba(15,23,42,.06);border-bottom:1px solid ' + (isSunsetting ? '#fde68a' : '#e2e8f0') + ';background:' + (isSunsetting ? '#fffbeb' : '#f1f5f9') + ';color:' + (isSunsetting ? '#92400e' : '#334155') + '}',
        '.msg{display:flex;flex-wrap:wrap;align-items:center;gap:6px;flex:1 1 260px;min-width:0}',
        '.text{font-weight:550}',
        '.note{opacity:.9;word-break:break-word}',
        '.acts{display:flex;flex-wrap:wrap;align-items:center;gap:6px}',
        '.btn{display:inline-flex;align-items:center;padding:3px 9px;border-radius:6px;font-size:12px;font-weight:600;text-decoration:none;border:1px solid ' + (isSunsetting ? '#fcd34d' : '#cbd5e1') + ';background:#ffffff;color:' + (isSunsetting ? '#92400e' : '#1e293b') + ';cursor:pointer}',
        '.btn:hover{filter:brightness(.97)}',
        '.close{border:none;background:none;padding:2px 6px;margin:0;cursor:pointer;font-size:15px;line-height:1;color:' + (isSunsetting ? '#b45309' : '#64748b') + '}',
        '.close:hover{opacity:.75}'
      ].join('');
      shadow.appendChild(style);

      var bar = global.document.createElement('div');
      bar.className = 'bar';

      var msgWrap = global.document.createElement('div');
      msgWrap.className = 'msg';
      var textEl = global.document.createElement('span');
      textEl.className = 'text';
      textEl.textContent = isSunsetting
        ? formatSunsetLabel(lc.sunsetAt)
        : '此应用已由作者归档为只读模式，内容与历史数据仍可查看与导出';
      msgWrap.appendChild(textEl);

      if (isSunsetting && lc.notice && String(lc.notice).trim()) {
        var noteEl = global.document.createElement('span');
        noteEl.className = 'note';
        noteEl.textContent = '· ' + String(lc.notice).trim();
        msgWrap.appendChild(noteEl);
      }

      var acts = global.document.createElement('div');
      acts.className = 'acts';

      if (isSunsetting && lc.redirectUrl && /^https?:\/\//i.test(String(lc.redirectUrl))) {
        var redirectLink = global.document.createElement('a');
        redirectLink.className = 'btn';
        redirectLink.href = String(lc.redirectUrl);
        redirectLink.target = '_blank';
        redirectLink.rel = 'noopener noreferrer';
        redirectLink.textContent = '前往迁移地址';
        acts.appendChild(redirectLink);
      }

      if (lc.backupUrl) {
        var backupLink = global.document.createElement('a');
        backupLink.className = 'btn';
        backupLink.href = String(lc.backupUrl);
        backupLink.download = slug + '-backup.json';
        backupLink.textContent = isSunsetting ? '导出数据 (JSON)' : '导出快照';
        acts.appendChild(backupLink);
      }

      if (lc.allowRemix && ctx.studioUrl) {
        var remixLink = global.document.createElement('a');
        remixLink.className = 'btn';
        remixLink.href = String(ctx.studioUrl).replace(/\/+$/, '') + '/?remix=' + encodeURIComponent(slug);
        remixLink.target = '_blank';
        remixLink.rel = 'noopener noreferrer';
        remixLink.textContent = isSunsetting ? '复刻到我的 兔贝' : '复刻源码';
        acts.appendChild(remixLink);
      }

      var closeBtn = global.document.createElement('button');
      closeBtn.type = 'button';
      closeBtn.className = 'close';
      closeBtn.textContent = '×';
      closeBtn.title = '关闭提示';
      closeBtn.setAttribute('aria-label', '关闭生命周期提示');
      closeBtn.addEventListener('click', function () {
        try {
          if (global.sessionStorage) {
            global.sessionStorage.setItem(dismissKey, '1');
          }
        } catch (_) {}
        if (host.parentNode) {
          host.parentNode.removeChild(host);
        }
      });
      acts.appendChild(closeBtn);

      bar.appendChild(msgWrap);
      bar.appendChild(acts);
      shadow.appendChild(bar);
      global.document.body.appendChild(host);
    }

    if (global.document && global.document.readyState === 'loading') {
      global.document.addEventListener('DOMContentLoaded', initBanner);
    } else {
      initBanner();
    }
  }

  mountLifecycleBanner();
  mountToolBayWidget();
})(window);
