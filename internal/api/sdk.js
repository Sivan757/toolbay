(function (global) {
  var ctx = global.__TOOLBAY_CTX__ || {};
  var slug = ctx.slug || '';
  var apiBase = ctx.apiBase || ('/api/v2/apps/' + encodeURIComponent(slug));
  var blobsBase = ctx.blobsBase || ('/_blobs/' + encodeURIComponent(slug));
  var proxyBase = ctx.proxyBase || ('/_proxy/' + encodeURIComponent(slug));
  var fnBase = ctx.fnBase || ('/_fn/' + encodeURIComponent(slug));
  var studioUrl = String(ctx.studioUrl || '').replace(/\/+$/, '');
  var token = ctx.token || '';

  function isFormDataBody(body) {
    return typeof global.FormData !== 'undefined' && body instanceof global.FormData;
  }

  async function request(path, options) {
    var opts = options || {};
    var headers = Object.assign({}, opts.headers || {}, {
      'X-ToolBay-Token': token
    });
    if (opts.body !== undefined && !isFormDataBody(opts.body) && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }
    var res = await fetch(apiBase + path, Object.assign({ credentials: 'same-origin' }, opts, { headers: headers }));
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

  var pendingHashExchange = null;
  (function initHashAuthExchange() {
    try {
      if (!global.location || !global.location.hash) return;
      var rawHash = global.location.hash.replace(/^#/, '');
      if (!rawHash || rawHash.indexOf('tb_auth_code=') === -1) return;
      var params = new URLSearchParams(rawHash);
      var code = params.get('tb_auth_code');
      if (!code) return;
      params.delete('tb_auth_code');
      var remaining = params.toString();
      var nextUrl = global.location.pathname + global.location.search + (remaining ? ('#' + remaining) : '');
      if (global.history && typeof global.history.replaceState === 'function') {
        global.history.replaceState(null, '', nextUrl);
      } else {
        global.location.hash = remaining;
      }
      pendingHashExchange = request('/auth/exchange', {
        method: 'POST',
        body: JSON.stringify({ code: code })
      }).catch(function () {
        return null;
      });
    } catch (_) {}
  })();

  function randomAuthNonce() {
    if (global.crypto && typeof global.crypto.getRandomValues === 'function') {
      var buf = new Uint8Array(16);
      global.crypto.getRandomValues(buf);
      var hex = '';
      for (var i = 0; i < buf.length; i++) {
        hex += buf[i].toString(16).padStart(2, '0');
      }
      return hex;
    }
    return Math.random().toString(36).slice(2) + Date.now().toString(36);
  }

  function resolveStudioOrigin() {
    if (!studioUrl) return '';
    try {
      return new URL(studioUrl, global.location ? global.location.origin : undefined).origin;
    } catch (_) {
      return studioUrl;
    }
  }

  function randomAuthSecret() {
    return randomAuthNonce() + randomAuthNonce();
  }

  var currentAuthUser = null;
  var authChangeListeners = [];
  var oneTapProbeDone = false;
  var pendingOneTapProbe = null;
  var activeOneTapSession = null;
  var oneTapToastTimer = null;
  var oneTapHostEl = null;
  var oneTapShadow = null;
  var oneTapCardWrap = null;
  var oneTapToastWrap = null;
  var oneTapStyleMounted = false;

  function authLogoutKey() {
    return 'tb_auth_logged_out:' + slug;
  }

  function authDismissKey() {
    return 'tb_onetap_dismissed:' + slug;
  }

  function getSessionFlag(key) {
    try {
      return Boolean(global.sessionStorage && global.sessionStorage.getItem(key) === '1');
    } catch (_) {
      return false;
    }
  }

  function setSessionFlag(key, val) {
    try {
      if (!global.sessionStorage) return;
      if (val) global.sessionStorage.setItem(key, '1');
      else global.sessionStorage.removeItem(key);
    } catch (_) {}
  }

  function notifyAuthChange(user) {
    currentAuthUser = user || null;
    for (var i = 0; i < authChangeListeners.length; i++) {
      try {
        authChangeListeners[i](currentAuthUser);
      } catch (_) {}
    }
    try {
      if (typeof global.dispatchEvent === 'function' && typeof global.CustomEvent === 'function') {
        global.dispatchEvent(new global.CustomEvent('toolbay:auth-change', { detail: { user: currentAuthUser } }));
      }
    } catch (_) {}
  }

  function canUseOneTap() {
    if (!studioUrl || ctx.preview || !global.document || !global.document.createElement) return false;
    if (global.self !== global.top) return false;
    if (global.crossOriginIsolated) return false;
    return true;
  }

  function normalizeAuthScopes(rawScopes) {
    if (!Array.isArray(rawScopes) || rawScopes.length === 0) return [];
    var valid = [];
    for (var i = 0; i < rawScopes.length; i++) {
      var sv = String(rawScopes[i] || '').trim().toLowerCase();
      if ((sv === 'id' || sv === 'profile') && valid.indexOf(sv) === -1) {
        valid.push(sv);
      }
    }
    if (valid.length > 0 && valid.indexOf('id') === -1) {
      valid.unshift('id');
    }
    return valid;
  }

  function buildSandboxAuthURL(opts, nonce, txId, includeReturnURL, providerSlug) {
    var o = (opts && typeof opts === 'object') ? opts : {};
    var currentOrigin = (global.location && global.location.origin) ? global.location.origin : '';
    var qs = 'slug=' + encodeURIComponent(slug) +
      '&origin=' + encodeURIComponent(currentOrigin) +
      '&state=' + encodeURIComponent(nonce);
    var validScopes = normalizeAuthScopes(o.scopes);
    if (validScopes.length > 0) {
      qs += '&scopes=' + encodeURIComponent(validScopes.join(','));
    }
    if (o.prompt === 'auto' || o.prompt === 'consent') {
      qs += '&prompt=' + encodeURIComponent(o.prompt);
    }
    if (o.switchAccount) {
      qs += '&switch_account=1';
    }
    if (txId) {
      qs += '&tx=' + encodeURIComponent(txId);
    }
    if (includeReturnURL && global.location && global.location.href) {
      qs += '&return_url=' + encodeURIComponent(global.location.href);
    }
    if (providerSlug) {
      var innerPath = '/oauth/sandbox?' + qs;
      return studioUrl + '/api/toolbay/auth/oidc/' + encodeURIComponent(providerSlug) +
        '/start?return_to=' + encodeURIComponent(innerPath);
    }
    return studioUrl + '/oauth/sandbox?' + qs;
  }

  function buildOneTapURL(opts, nonce, mode, txId, showSignedOut) {
    var o = (opts && typeof opts === 'object') ? opts : {};
    var currentOrigin = (global.location && global.location.origin) ? global.location.origin : '';
    var qs = 'slug=' + encodeURIComponent(slug) +
      '&origin=' + encodeURIComponent(currentOrigin) +
      '&state=' + encodeURIComponent(nonce) +
      '&mode=' + encodeURIComponent(mode || 'prompt');
    var validScopes = normalizeAuthScopes(o.scopes);
    if (validScopes.length > 0) {
      qs += '&scopes=' + encodeURIComponent(validScopes.join(','));
    }
    if (o.prompt === 'auto' || o.prompt === 'consent') {
      qs += '&prompt=' + encodeURIComponent(o.prompt);
    }
    if (o.switchAccount) {
      qs += '&switch_account=1';
    }
    if (o.autoSelect === false) {
      qs += '&auto_select=0';
    }
    if (showSignedOut) {
      qs += '&show_signed_out=1';
    }
    if (txId) {
      qs += '&tx=' + encodeURIComponent(txId);
    }
    if (ctx.toolName) {
      qs += '&tool_name=' + encodeURIComponent(ctx.toolName);
    }
    return studioUrl + '/oauth/sandbox-prompt?' + qs;
  }

  function ensureOneTapRoot() {
    if (!global.document || !global.document.body) return null;
    if (oneTapHostEl && oneTapHostEl.parentNode) return oneTapShadow;
    var existing = global.document.getElementById('toolbay-onetap-root');
    if (existing) {
      oneTapHostEl = existing;
      oneTapShadow = existing.shadowRoot || existing;
    } else {
      oneTapHostEl = global.document.createElement('div');
      oneTapHostEl.id = 'toolbay-onetap-root';
      oneTapShadow = oneTapHostEl.attachShadow ? oneTapHostEl.attachShadow({ mode: 'open' }) : oneTapHostEl;
      global.document.body.appendChild(oneTapHostEl);
    }
    if (!oneTapStyleMounted) {
      var style = global.document.createElement('style');
      style.textContent = [
        ':host{all:initial;position:fixed;top:16px;right:16px;z-index:2147483647;width:344px;max-width:calc(100vw - 24px);font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Hiragino Sans GB","Microsoft YaHei","Segoe UI",sans-serif;pointer-events:none}',
        '@media(max-width:480px){:host{top:12px;right:12px;left:12px;width:auto;max-width:none}}',
        '.ot-card{pointer-events:auto;width:100%;border-radius:16px;overflow:hidden;box-shadow:0 14px 36px rgba(23,22,21,.14),0 2px 8px rgba(23,22,21,.06);transform:translateY(-10px);opacity:0;transition:opacity .2s ease,transform .22s cubic-bezier(.16,1,.3,1)}',
        '.ot-card.visible{transform:translateY(0);opacity:1}',
        '.ot-card.hidden{position:fixed;top:-9999px;left:-9999px;width:344px;height:1px;opacity:0;pointer-events:none;visibility:hidden}',
        '.ot-frame{width:100%;height:190px;border:0;display:block;background:transparent}',
        '.ot-toast{pointer-events:auto;margin-top:8px;display:flex;align-items:center;gap:9px;background:rgba(255,255,255,.97);backdrop-filter:blur(10px);border:1px solid #E8E4DC;border-radius:14px;padding:9px 12px;box-shadow:0 10px 28px rgba(23,22,21,.10);color:#171615;font-size:13px;line-height:1.4;transform:translateY(-8px);opacity:0;transition:opacity .18s ease,transform .2s cubic-bezier(.16,1,.3,1)}',
        '.ot-toast.visible{transform:translateY(0);opacity:1}',
        '.ot-dot{width:8px;height:8px;border-radius:50%;background:#10B981;flex:0 0 auto}',
        '.ot-av{width:24px;height:24px;border-radius:8px;object-fit:cover;flex:0 0 auto;border:1px solid #E8E4DC;background:#FAF8F5}',
        '.ot-av-fb{width:24px;height:24px;border-radius:8px;background:#171615;color:#fff;font-size:12px;font-weight:650;display:inline-flex;align-items:center;justify-content:center;flex:0 0 auto}',
        '.ot-msg{min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:#171615}',
        '.ot-act{border:none;background:none;padding:2px 6px;margin:0;border-radius:6px;font-family:inherit;font-size:13px;font-weight:600;cursor:pointer;flex:0 0 auto;color:#2347E5}',
        '.ot-act:hover{background:#EEF2FF}',
        '.ot-act-muted{color:#54514B;font-weight:500}',
        '.ot-act-muted:hover{background:#F4F1EA;color:#171615}'
      ].join('');
      oneTapShadow.appendChild(style);
      oneTapCardWrap = global.document.createElement('div');
      oneTapCardWrap.className = 'ot-card hidden';
      oneTapShadow.appendChild(oneTapCardWrap);
      oneTapToastWrap = global.document.createElement('div');
      oneTapShadow.appendChild(oneTapToastWrap);
      oneTapStyleMounted = true;
    }
    return oneTapShadow;
  }

  function clearOneTapCard() {
    if (oneTapCardWrap) {
      oneTapCardWrap.className = 'ot-card hidden';
      oneTapCardWrap.innerHTML = '';
    }
  }

  function hideAuthStatusToast() {
    if (oneTapToastTimer !== null) {
      global.clearTimeout(oneTapToastTimer);
      oneTapToastTimer = null;
    }
    if (oneTapToastWrap) {
      oneTapToastWrap.innerHTML = '';
    }
  }

  function showAuthStatusToast(user, opts) {
    if (!canUseOneTap() || !user) return;
    if (!ensureOneTapRoot() || !oneTapToastWrap) return;
    var o = opts || {};
    hideAuthStatusToast();

    var isAnonUser = !user.name && !user.handle;
    var name = isAnonUser ? '匿名身份' : String(user.name || user.handle);
    var initial = isAnonUser ? '匿' : name.slice(0, 1).toUpperCase();
    var toast = global.document.createElement('div');
    toast.className = 'ot-toast';

    var dot = global.document.createElement('span');
    dot.className = 'ot-dot';
    toast.appendChild(dot);

    if (user.avatar) {
      var av = global.document.createElement('img');
      av.className = 'ot-av';
      av.src = user.avatar;
      av.alt = '';
      av.onerror = function () {
        var fb = global.document.createElement('span');
        fb.className = 'ot-av-fb';
        fb.textContent = initial;
        if (av.parentNode) av.parentNode.replaceChild(fb, av);
      };
      toast.appendChild(av);
    } else {
      var avFb = global.document.createElement('span');
      avFb.className = 'ot-av-fb';
      avFb.textContent = initial;
      toast.appendChild(avFb);
    }

    var toastMsg = global.document.createElement('span');
    toastMsg.className = 'ot-msg';
    toastMsg.textContent = isAnonUser ? '已使用匿名身份登录' : ('已使用 ' + name + ' 的兔贝账号登录');
    toast.appendChild(toastMsg);

    if (o.suggestReload) {
      var reloadBtn = global.document.createElement('button');
      reloadBtn.type = 'button';
      reloadBtn.className = 'ot-act';
      reloadBtn.textContent = '刷新页面';
      reloadBtn.addEventListener('click', function () {
        if (global.location && typeof global.location.reload === 'function') {
          global.location.reload();
        }
      });
      toast.appendChild(reloadBtn);
    }

    var logoutBtn = global.document.createElement('button');
    logoutBtn.type = 'button';
    logoutBtn.className = 'ot-act ot-act-muted';
    logoutBtn.textContent = '退出';
    logoutBtn.addEventListener('click', function () {
      hideAuthStatusToast();
      ToolBay.auth.logout().catch(function () {});
    });
    toast.appendChild(logoutBtn);

    oneTapToastWrap.appendChild(toast);
    var reveal = function () {
      toast.classList.add('visible');
    };
    if (typeof global.requestAnimationFrame === 'function') {
      global.requestAnimationFrame(reveal);
    } else {
      reveal();
    }
    var duration = o.suggestReload ? 6000 : 2800;
    oneTapToastTimer = global.setTimeout(function () {
      hideAuthStatusToast();
    }, duration);
  }

  function dismissActiveOneTap(markSessionDismissed) {
    if (markSessionDismissed) {
      setSessionFlag(authDismissKey(), true);
    }
    if (activeOneTapSession && typeof activeOneTapSession.cancel === 'function') {
      activeOneTapSession.cancel();
    } else {
      clearOneTapCard();
    }
    activeOneTapSession = null;
  }

  function registerAuthTx(txId, pollSecret) {
    return request('/auth/tx', {
      method: 'POST',
      body: JSON.stringify({ tx_id: txId, poll_secret: pollSecret })
    });
  }

  function pollAuthTx(txId, pollSecret) {
    return request('/auth/poll', {
      method: 'POST',
      body: JSON.stringify({ tx_id: txId, poll_secret: pollSecret })
    });
  }

  function openPopupLogin(opts) {
    var o = (opts && typeof opts === 'object') ? opts : {};
    var nonce = randomAuthNonce();
    var hasDOM = Boolean(global.document && global.document.createElement);
    var txId = hasDOM ? ('tx_' + randomAuthNonce()) : '';
    var pollSecret = hasDOM ? randomAuthSecret() : '';
    var authUrl = buildSandboxAuthURL(o, nonce, txId, false, '');

    var w = 480;
    var h = 640;
    var left = Math.max(0, Math.round(((global.screenX || 0) + ((global.outerWidth || 1024) - w) / 2)));
    var top = Math.max(0, Math.round(((global.screenY || 0) + ((global.outerHeight || 768) - h) / 2)));
    var popup = null;
    try {
      popup = global.open(authUrl, 'toolbay_sandbox_auth', 'width=' + w + ',height=' + h + ',left=' + left + ',top=' + top + ',resizable=yes,scrollbars=yes');
    } catch (_) {
      popup = null;
    }
    if (!popup || popup.closed || typeof popup.closed === 'undefined') {
      if (global.location) {
        global.location.href = buildSandboxAuthURL(o, nonce, '', true, '');
      }
      return new Promise(function () {});
    }

    var expectedOrigin = resolveStudioOrigin();
    return new Promise(function (resolve, reject) {
      var settled = false;
      var timeoutId = null;
      var pollId = null;
      var txPollId = null;
      var txActive = false;

      function cleanup() {
        global.removeEventListener('message', onMessage);
        if (timeoutId !== null) {
          global.clearTimeout(timeoutId);
          timeoutId = null;
        }
        if (pollId !== null) {
          global.clearInterval(pollId);
          pollId = null;
        }
        if (txPollId !== null) {
          global.clearInterval(txPollId);
          txPollId = null;
        }
      }

      function settleUser(user) {
        if (settled) return;
        settled = true;
        cleanup();
        try {
          if (popup && !popup.closed) popup.close();
        } catch (_) {}
        notifyAuthChange(user);
        resolve(user);
      }

      function settleError(err) {
        if (settled) return;
        settled = true;
        cleanup();
        try {
          if (popup && !popup.closed) popup.close();
        } catch (_) {}
        reject(err);
      }

      function onMessage(ev) {
        if (!ev || ev.origin !== expectedOrigin) return;
        var d = ev.data;
        if (!d || d.state !== nonce) return;
        if (d.type === 'toolbay:auth-denied') {
          settleError(new Error('ToolBay login cancelled'));
          return;
        }
        if (d.type !== 'toolbay:auth-code' || !d.code) return;
        request('/auth/exchange', {
          method: 'POST',
          body: JSON.stringify({ code: String(d.code) })
        }).then(function (res) {
          var user = (res && res.user) ? res.user : null;
          settleUser(user);
        }).catch(settleError);
      }

      global.addEventListener('message', onMessage);

      timeoutId = global.setTimeout(function () {
        settleError(new Error('ToolBay login timed out'));
      }, 180000);

      if (hasDOM && txId && pollSecret) {
        registerAuthTx(txId, pollSecret).then(function () {
          if (settled) return;
          txActive = true;
          // Stop relying on popup.closed once server-side tx handoff is active (COOP resilience).
          if (pollId !== null) {
            global.clearInterval(pollId);
            pollId = null;
          }
          txPollId = global.setInterval(function () {
            if (settled) return;
            pollAuthTx(txId, pollSecret).then(function (res) {
              if (settled || !res) return;
              if (res.status === 'approved') {
                settleUser(res.user || null);
              } else if (res.status === 'denied') {
                settleError(new Error('ToolBay login cancelled'));
              } else if (res.status === 'expired') {
                settleError(new Error('ToolBay login timed out'));
              }
            }).catch(function () {});
          }, 1200);
        }).catch(function () {
          txActive = false;
        });
      }

      pollId = global.setInterval(function () {
        if (txActive) return;
        try {
          if (popup && popup.closed && !settled) {
            settleError(new Error('ToolBay login cancelled'));
          }
        } catch (_) {}
      }, 500);
    });
  }

  function startOneTapFlow(mode, opts, config) {
    if (!ensureOneTapRoot() || !oneTapCardWrap) {
      if (mode === 'login') {
        return openPopupLogin(opts);
      }
      return Promise.resolve(null);
    }
    dismissActiveOneTap(false);

    var o = (opts && typeof opts === 'object') ? opts : {};
    var cfg = config || {};
    var nonce = randomAuthNonce();
    var expectedOrigin = resolveStudioOrigin();
    var isProbe = mode === 'probe';
    var showSignedOut = Boolean(cfg.showSignedOut);
    var rejectOnDeny = Boolean(cfg.rejectOnDeny);
    var hasConsumer = Boolean(cfg.hasConsumer);

    var txId = mode === 'login' ? ('tx_' + randomAuthNonce()) : '';
    var pollSecret = mode === 'login' ? randomAuthSecret() : '';
    var txReadyPromise = null;
    if (txId && pollSecret) {
      txReadyPromise = registerAuthTx(txId, pollSecret).catch(function () {
        txId = '';
        pollSecret = '';
        return null;
      });
    }

    var iframe = global.document.createElement('iframe');
    iframe.className = 'ot-frame';
    iframe.title = '使用兔贝账号登录';
    iframe.setAttribute('allow', 'clipboard-read; clipboard-write');
    iframe.src = buildOneTapURL(o, nonce, mode, txId, showSignedOut);

    oneTapCardWrap.className = 'ot-card hidden';
    oneTapCardWrap.innerHTML = '';
    oneTapCardWrap.appendChild(iframe);

    return new Promise(function (resolve, reject) {
      var settled = false;
      var cardRevealed = false;
      var bootTimer = null;
      var txPollId = null;
      var txTimeoutId = null;
      var bc = null;

      function stopTimers() {
        if (bootTimer !== null) {
          global.clearTimeout(bootTimer);
          bootTimer = null;
        }
        if (txPollId !== null) {
          global.clearInterval(txPollId);
          txPollId = null;
        }
        if (txTimeoutId !== null) {
          global.clearTimeout(txTimeoutId);
          txTimeoutId = null;
        }
      }

      function detach() {
        stopTimers();
        global.removeEventListener('message', onMessage);
        if (bc) {
          try { bc.close(); } catch (_) {}
          bc = null;
        }
        clearOneTapCard();
        if (activeOneTapSession && activeOneTapSession.nonce === nonce) {
          activeOneTapSession = null;
        }
      }

      function revealCard(height) {
        if (height && height > 40) {
          iframe.style.height = Math.min(480, Math.ceil(height)) + 'px';
        }
        if (!cardRevealed) {
          cardRevealed = true;
          oneTapCardWrap.className = 'ot-card';
          var show = function () {
            if (oneTapCardWrap && oneTapCardWrap.firstChild === iframe) {
              oneTapCardWrap.classList.add('visible');
            }
          };
          if (typeof global.requestAnimationFrame === 'function') {
            global.requestAnimationFrame(show);
          } else {
            show();
          }
        }
      }

      function settleResult(user) {
        if (settled) return;
        settled = true;
        resolve(user || null);
      }

      function settleFail(err) {
        if (settled) return;
        settled = true;
        if (rejectOnDeny) reject(err);
        else resolve(null);
      }

      function finishWithUser(user, toastOpts) {
        detach();
        setSessionFlag(authLogoutKey(), false);
        notifyAuthChange(user);
        showAuthStatusToast(user, toastOpts);
        settleResult(user);
      }

      function startTxPolling() {
        if (txPollId !== null || !txId || !pollSecret) return;
        var begin = function () {
          if (!txId || !pollSecret || txPollId !== null) return;
          txTimeoutId = global.setTimeout(function () {
            detach();
            settleFail(new Error('ToolBay login timed out'));
          }, 180000);
          txPollId = global.setInterval(function () {
            pollAuthTx(txId, pollSecret).then(function (res) {
              if (!res) return;
              if (res.status === 'approved') {
                finishWithUser(res.user || null, { suggestReload: false });
              } else if (res.status === 'denied') {
                detach();
                settleFail(new Error('ToolBay login cancelled'));
              } else if (res.status === 'expired') {
                detach();
                settleFail(new Error('ToolBay login timed out'));
              }
            }).catch(function () {});
          }, 1200);
        };
        if (txReadyPromise) {
          txReadyPromise.then(begin);
        } else {
          begin();
        }
      }

      function handleAuthCode(code, authMode) {
        if (!code) return;
        detach();
        request('/auth/exchange', {
          method: 'POST',
          body: JSON.stringify({ code: String(code) })
        }).then(function (res) {
          var user = (res && res.user) ? res.user : null;
          var passiveInteractive = isProbe && authMode !== 'silent' && authChangeListeners.length === 0 && !hasConsumer;
          setSessionFlag(authLogoutKey(), false);
          notifyAuthChange(user);
          showAuthStatusToast(user, { suggestReload: passiveInteractive });
          settleResult(user);
        }).catch(function (err) {
          settleFail(err);
        });
      }

      function onMessage(ev) {
        if (!ev || ev.origin !== expectedOrigin) return;
        var d = ev.data;
        if (!d || d.state !== nonce) return;
        if (d.type === 'toolbay:onetap-resize') {
          if (d.height && d.height > 40) {
            iframe.style.height = Math.min(480, Math.ceil(d.height)) + 'px';
          }
          return;
        }
        if (d.type === 'toolbay:onetap-status') {
          if (bootTimer !== null) {
            global.clearTimeout(bootTimer);
            bootTimer = null;
          }
          if (d.status === 'silent_authorizing') {
            bootTimer = global.setTimeout(function () {
              detach();
              settleResult(null);
            }, 5000);
            return;
          }
          if (d.status === 'signed_out' || d.status === 'unavailable') {
            detach();
            settleResult(null);
            return;
          }
          if (d.status === 'prompt_consent') {
            if (isProbe && getSessionFlag(authDismissKey())) {
              detach();
              settleResult(null);
              return;
            }
            revealCard(d.height);
            if (isProbe) {
              // Do not block initial getUser() rendering when waiting for interactive consent click.
              settleResult(null);
            }
            return;
          }
          if (d.status === 'prompt_signin' || d.status === 'waiting_popup') {
            revealCard(d.height);
            return;
          }
          return;
        }
        if (d.type === 'toolbay:onetap-popup-started') {
          startTxPolling();
          return;
        }
        if (d.type === 'toolbay:onetap-redirect') {
          detach();
          if (global.location) {
            global.location.href = buildSandboxAuthURL(
              { scopes: d.scopes || o.scopes, prompt: d.prompt || o.prompt, switchAccount: Boolean(d.switchAccount) },
              nonce,
              '',
              true,
              d.providerSlug || ''
            );
          }
          return;
        }
        if (d.type === 'toolbay:auth-denied') {
          if (d.reason === 'dismissed') {
            setSessionFlag(authDismissKey(), true);
          }
          detach();
          settleFail(new Error('ToolBay login cancelled'));
          return;
        }
        if (d.type === 'toolbay:auth-code' && d.code) {
          handleAuthCode(d.code, d.mode || 'interactive');
        }
      }

      activeOneTapSession = {
        nonce: nonce,
        cancel: function () {
          detach();
          settleFail(new Error('ToolBay login cancelled'));
        }
      };

      global.addEventListener('message', onMessage);

      bootTimer = global.setTimeout(function () {
        detach();
        if (mode === 'login') {
          openPopupLogin(o).then(settleResult).catch(settleFail);
        } else {
          settleResult(null);
        }
      }, isProbe ? 2000 : 3000);
    });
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
        blobsBase: blobsBase,
        proxyBase: proxyBase,
        fnBase: fnBase,
        proxyAllow: ctx.proxyAllow || [],
        pwa: ctx.pwa || null,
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
    },

    auth: {
      getUser: async function (opts) {
        if (pendingHashExchange) {
          var exRes = await pendingHashExchange;
          pendingHashExchange = null;
          if (exRes && exRes.user) {
            setSessionFlag(authLogoutKey(), false);
            notifyAuthChange(exRes.user);
            showAuthStatusToast(exRes.user, { suggestReload: false });
          }
        }
        var res = await request('/auth/me');
        var user = (res && res.user) ? res.user : null;
        if (user) {
          currentAuthUser = user;
          return user;
        }
        var o = (opts && typeof opts === 'object') ? opts : {};
        if (
          o.prompt !== false &&
          canUseOneTap() &&
          !getSessionFlag(authLogoutKey()) &&
          !oneTapProbeDone
        ) {
          if (!pendingOneTapProbe) {
            oneTapProbeDone = true;
            pendingOneTapProbe = startOneTapFlow('probe', o, {
              showSignedOut: false,
              rejectOnDeny: false,
              hasConsumer: false
            }).finally(function () {
              pendingOneTapProbe = null;
            });
          }
          var probed = await pendingOneTapProbe;
          if (probed) return probed;
        }
        return null;
      },
      prompt: async function (opts) {
        var o = (opts && typeof opts === 'object') ? opts : {};
        setSessionFlag(authLogoutKey(), false);
        if (o.force) {
          setSessionFlag(authDismissKey(), false);
        }
        if (o.prompt !== 'consent') {
          var me = await request('/auth/me').catch(function () { return null; });
          if (me && me.user) {
            currentAuthUser = me.user;
            return me.user;
          }
        }
        if (!canUseOneTap()) {
          return null;
        }
        return startOneTapFlow('prompt', o, {
          showSignedOut: Boolean(o.showWhenSignedOut),
          rejectOnDeny: false,
          hasConsumer: true
        });
      },
      login: function (opts) {
        if (!studioUrl) {
          return Promise.reject(new Error('ToolBay SDK: studioUrl is not configured for visitor login'));
        }
        var o = (opts && typeof opts === 'object') ? opts : {};
        setSessionFlag(authLogoutKey(), false);
        setSessionFlag(authDismissKey(), false);

        if (o.mode === 'redirect') {
          if (global.location) {
            global.location.href = buildSandboxAuthURL(o, randomAuthNonce(), '', true, '');
          }
          return new Promise(function () {});
        }
        if (o.mode === 'popup' || !canUseOneTap()) {
          return openPopupLogin(o);
        }
        var ensureUnauth = (o.prompt === 'consent')
          ? Promise.resolve(null)
          : (currentAuthUser
              ? Promise.resolve(currentAuthUser)
              : request('/auth/me').then(function (r) { return (r && r.user) ? r.user : null; }).catch(function () { return null; }));

        return ensureUnauth.then(function (existing) {
          if (existing) {
            currentAuthUser = existing;
            return existing;
          }
          return startOneTapFlow('login', o, {
            showSignedOut: true,
            rejectOnDeny: true,
            hasConsumer: true
          });
        });
      },
      dismissPrompt: function () {
        dismissActiveOneTap(true);
      },
      onChange: function (cb) {
        if (typeof cb !== 'function') return function () {};
        authChangeListeners.push(cb);
        return function () {
          var idx = authChangeListeners.indexOf(cb);
          if (idx !== -1) authChangeListeners.splice(idx, 1);
        };
      },
      logout: async function () {
        setSessionFlag(authLogoutKey(), true);
        dismissActiveOneTap(false);
        hideAuthStatusToast();
        var res = await request('/auth/logout', { method: 'POST' });
        notifyAuthChange(null);
        return res;
      }
    },

    blobs: {
      upload: async function (file, opts) {
        var o = opts || {};
        var fd = new global.FormData();
        fd.append('file', file);
        fd.append('package_id', o.packageId || o.package_id || '');
        fd.append('version', o.version || '');
        if (o.changelog !== undefined && o.changelog !== null) {
          fd.append('changelog', String(o.changelog));
        }
        if (o.description !== undefined && o.description !== null) {
          fd.append('description', String(o.description));
        }
        return request('/blobs', {
          method: 'POST',
          body: fd
        });
      },
      list: async function () {
        var res = await request('/blobs');
        return (res && res.items) ? res.items : [];
      },
      versions: async function (packageId) {
        var url = blobsBase + '/' + encodeURIComponent(packageId) + '/versions.json';
        var res = await fetch(url, { credentials: 'same-origin' });
        if (!res.ok) {
          throw new Error('ToolBay SDK (' + res.status + '): failed to load versions');
        }
        return res.json();
      },
      remove: async function (packageId, version) {
        return request('/blobs/' + encodeURIComponent(packageId) + '/' + encodeURIComponent(version), {
          method: 'DELETE'
        });
      }
    },

    proxy: {
      githubRepo: async function (owner, repo, subPath) {
        var target = proxyBase + '/github/repos/' + encodeURIComponent(owner) + '/' + encodeURIComponent(repo);
        if (subPath) {
          var segs = String(subPath).replace(/^\/+/, '').split('/').filter(Boolean);
          if (segs.length > 0) {
            target += '/' + segs.map(encodeURIComponent).join('/');
          }
        }
        var res = await fetch(target, { credentials: 'same-origin' });
        if (!res.ok) {
          var errMsg = res.statusText;
          try {
            var errJson = await res.json();
            errMsg = errJson.error || errJson.message || errMsg;
          } catch (_) {}
          throw new Error('ToolBay SDK (' + res.status + '): ' + errMsg);
        }
        return res.json();
      }
    },

    fn: {
      url: function (route, query) {
        var clean = String(route || '').trim();
        if (!clean) clean = '/';
        if (clean.charAt(0) !== '/') clean = '/' + clean;
        var target = fnBase + clean;
        if (query && typeof query === 'object') {
          var qs = new URLSearchParams();
          Object.keys(query).forEach(function (k) {
            if (query[k] !== undefined && query[k] !== null) {
              qs.set(k, String(query[k]));
            }
          });
          var qStr = qs.toString();
          if (qStr) target += (target.indexOf('?') === -1 ? '?' : '&') + qStr;
        }
        return target;
      },
      call: async function (route, opts) {
        var o = opts || {};
        var method = String(o.method || 'POST').toUpperCase();
        var headers = Object.assign({}, o.headers || {});
        if (token && !headers['X-ToolBay-Token']) {
          headers['X-ToolBay-Token'] = token;
        }
        var body;
        if (o.json !== undefined) {
          body = JSON.stringify(o.json);
          if (!headers['Content-Type'] && !headers['content-type']) {
            headers['Content-Type'] = 'application/json';
          }
        } else if (o.body !== undefined) {
          body = o.body;
        }
        var fetchOpts = {
          method: method,
          credentials: 'same-origin',
          headers: headers
        };
        if (o.signal) fetchOpts.signal = o.signal;
        if (body !== undefined && method !== 'GET' && method !== 'HEAD') {
          fetchOpts.body = body;
        }
        var res = await fetch(ToolBay.fn.url(route, o.query), fetchOpts);
        if (!res.ok) {
          var errMsg = res.statusText;
          try {
            var errJson = await res.json();
            errMsg = errJson.error || errJson.message || errMsg;
          } catch (_) {
            try {
              var errTxt = await res.text();
              if (errTxt) errMsg = errTxt.slice(0, 300);
            } catch (__) {}
          }
          throw new Error('ToolBay SDK (' + res.status + '): ' + errMsg);
        }
        if (res.status === 204) return null;
        var ct = String(res.headers.get('content-type') || '').toLowerCase();
        if (ct.indexOf('application/json') !== -1 || ct.indexOf('+json') !== -1) {
          return res.json();
        }
        return res.text();
      },
      stream: async function (route, opts) {
        var o = opts || {};
        var method = String(o.method || 'POST').toUpperCase();
        var headers = Object.assign({ Accept: 'text/event-stream, application/json' }, o.headers || {});
        if (token && !headers['X-ToolBay-Token']) {
          headers['X-ToolBay-Token'] = token;
        }
        var body;
        if (o.json !== undefined) {
          body = JSON.stringify(o.json);
          if (!headers['Content-Type'] && !headers['content-type']) {
            headers['Content-Type'] = 'application/json';
          }
        } else if (o.body !== undefined) {
          body = o.body;
        }
        var fetchOpts = {
          method: method,
          credentials: 'same-origin',
          headers: headers
        };
        if (o.signal) fetchOpts.signal = o.signal;
        if (body !== undefined && method !== 'GET' && method !== 'HEAD') {
          fetchOpts.body = body;
        }
        var res = await fetch(ToolBay.fn.url(route, o.query), fetchOpts);
        if (!res.ok) {
          var errMsg = res.statusText;
          try {
            var errJson = await res.json();
            errMsg = errJson.error || errJson.message || errMsg;
          } catch (_) {}
          throw new Error('ToolBay SDK (' + res.status + '): ' + errMsg);
        }

        function parseSSEBlock(block) {
          var lines = block.split(/\r?\n/);
          var evName = 'message';
          var evId = '';
          var dataLines = [];
          for (var i = 0; i < lines.length; i++) {
            var line = lines[i];
            if (!line || line.charAt(0) === ':') continue;
            var colon = line.indexOf(':');
            var field = colon === -1 ? line : line.slice(0, colon);
            var val = colon === -1 ? '' : line.slice(colon + 1);
            if (val.charAt(0) === ' ') val = val.slice(1);
            if (field === 'event') evName = val || 'message';
            else if (field === 'id') evId = val;
            else if (field === 'data') dataLines.push(val);
          }
          if (dataLines.length === 0) return null;
          return { event: evName, data: dataLines.join('\n'), id: evId };
        }

        var activeReader = null;
        function acquireReader() {
          if (!activeReader && res.body && typeof res.body.getReader === 'function') {
            activeReader = res.body.getReader();
          }
          return activeReader;
        }
        var decoder = typeof global.TextDecoder !== 'undefined' ? new global.TextDecoder('utf-8') : null;

        function createEventIterator() {
          var buf = '';
          var queue = [];
          var done = false;
          var rdr = acquireReader();
          return {
            next: async function () {
              while (queue.length === 0 && !done) {
                if (!rdr) {
                  done = true;
                  break;
                }
                var step = await rdr.read();
                if (step.done) {
                  done = true;
                  if (buf.trim()) {
                    var tailEv = parseSSEBlock(buf);
                    if (tailEv) queue.push(tailEv);
                  }
                  buf = '';
                  break;
                }
                var chunk = decoder ? decoder.decode(step.value, { stream: true }) : String(step.value || '');
                if (typeof o.onChunk === 'function') o.onChunk(chunk);
                buf += chunk;
                var sepIdx;
                while ((sepIdx = buf.search(/\r?\n\r?\n/)) !== -1) {
                  var block = buf.slice(0, sepIdx);
                  var sepLen = buf.slice(sepIdx).indexOf('\r\n\r\n') === 0 ? 4 : 2;
                  buf = buf.slice(sepIdx + sepLen);
                  var parsed = parseSSEBlock(block);
                  if (parsed) queue.push(parsed);
                }
              }
              if (queue.length > 0) {
                var item = queue.shift();
                if (typeof o.onEvent === 'function') o.onEvent(item);
                return { value: item, done: false };
              }
              if (typeof o.onDone === 'function') o.onDone();
              return { value: undefined, done: true };
            }
          };
        }

        var eventsIterable = function () {
          var iter = createEventIterator();
          if (typeof global.Symbol !== 'undefined' && global.Symbol.asyncIterator) {
            iter[global.Symbol.asyncIterator] = function () { return iter; };
          }
          return iter;
        };

        if (typeof o.onEvent === 'function' || typeof o.onChunk === 'function' || typeof o.onDone === 'function') {
          var pump = createEventIterator();
          while (true) {
            var n = await pump.next();
            if (n.done) break;
          }
        }

        var handle = {
          response: res,
          events: eventsIterable,
          text: function () { return res.text(); }
        };
        Object.defineProperty(handle, 'reader', {
          enumerable: true,
          get: function () { return acquireReader(); }
        });
        return handle;
      }
    },

    pwa: {
      isStandalone: function () {
        try {
          if (global.matchMedia && global.matchMedia('(display-mode: standalone)').matches) {
            return true;
          }
          if (global.navigator && global.navigator.standalone === true) {
            return true;
          }
        } catch (_) {}
        return false;
      },
      canInstall: function () {
        return Boolean(deferredInstallPrompt) && !ToolBay.pwa.isStandalone();
      },
      promptInstall: async function () {
        if (!deferredInstallPrompt || isInstallingPrompt) {
          return { outcome: 'unavailable' };
        }
        var ev = deferredInstallPrompt;
        isInstallingPrompt = true;
        try {
          await ev.prompt();
          var choice = await ev.userChoice;
          return { outcome: (choice && choice.outcome) || 'dismissed' };
        } catch (_) {
          return { outcome: 'unavailable' };
        } finally {
          deferredInstallPrompt = null;
          isInstallingPrompt = false;
          notifyInstallListeners();
        }
      },
      onInstallable: function (cb) {
        if (typeof cb !== 'function') return function () {};
        installListeners.push(cb);
        try {
          cb(ToolBay.pwa.canInstall());
        } catch (_) {}
        return function () {
          var idx = installListeners.indexOf(cb);
          if (idx !== -1) installListeners.splice(idx, 1);
        };
      }
    }
  };

  var deferredInstallPrompt = null;
  var isInstallingPrompt = false;
  var pwaAssetsWarmed = false;
  var installListeners = [];

  function warmMicroAppPWAAssets() {
    if (pwaAssetsWarmed || typeof global.fetch !== 'function' || !global.document) return;
    pwaAssetsWarmed = true;
    var runWarm = function () {
      try {
        var origin = global.location && global.location.origin;
        var seen = {};
        var queue = [];
        var addUrl = function (u) {
          if (!u) return;
          try {
            var resolved = new URL(u, global.location.href);
            if (origin && resolved.origin !== origin) return;
            if (!seen[resolved.href]) {
              seen[resolved.href] = true;
              queue.push(resolved.href);
            }
          } catch (_) {}
        };
        var links = global.document.querySelectorAll('link[rel~="icon"],link[rel~="apple-touch-icon"]');
        for (var i = 0; i < links.length; i++) {
          addUrl(links[i].getAttribute('href'));
        }
        var mEl = global.document.querySelector('link[rel~="manifest"]');
        var mHref = mEl && mEl.getAttribute('href');
        if (mHref) {
          var mUrl = new URL(mHref, global.location.href);
          if (!origin || mUrl.origin === origin) {
            global
              .fetch(mUrl.href, { credentials: 'same-origin' })
              .then(function (res) {
                return res && res.ok ? res.json() : null;
              })
              .then(function (doc) {
                if (doc && Array.isArray(doc.icons)) {
                  for (var j = 0; j < doc.icons.length; j++) {
                    var icon = doc.icons[j];
                    if (!icon || !icon.src) continue;
                    var sizes = String(icon.sizes || '');
                    if (/(?:^|\s)(?:512|1024)x\d+/i.test(sizes)) continue;
                    addUrl(icon.src);
                  }
                }
                for (var k = 0; k < queue.length; k++) {
                  global.fetch(queue[k], { credentials: 'same-origin' }).catch(function () {});
                }
              })
              .catch(function () {});
            return;
          }
        }
        for (var k = 0; k < queue.length; k++) {
          global.fetch(queue[k], { credentials: 'same-origin' }).catch(function () {});
        }
      } catch (_) {}
    };
    var scheduleWarm = function () {
      global.setTimeout(function () {
        if (typeof global.requestIdleCallback === 'function') {
          global.requestIdleCallback(runWarm, { timeout: 4000 });
        } else {
          runWarm();
        }
      }, 3000);
    };
    if (global.document && global.document.readyState === 'complete') {
      scheduleWarm();
    } else if (global.addEventListener) {
      global.addEventListener('load', scheduleWarm, { once: true });
    }
  }

  function notifyInstallListeners() {
    var ready = ToolBay.pwa.canInstall();
    for (var i = 0; i < installListeners.length; i++) {
      try {
        installListeners[i](ready);
      } catch (_) {}
    }
  }

  function initMicroAppPWA() {
    if (ctx.preview || global.self !== global.top) return;
    try {
      global.addEventListener('beforeinstallprompt', function (e) {
        e.preventDefault();
        deferredInstallPrompt = e;
        notifyInstallListeners();
        warmMicroAppPWAAssets();
      });
      global.addEventListener('appinstalled', function () {
        deferredInstallPrompt = null;
        isInstallingPrompt = false;
        notifyInstallListeners();
      });
    } catch (_) {}

    var pwa = ctx.pwa;
    if (!pwa || !pwa.enabled || !pwa.swUrl) return;
    if (!global.navigator || !('serviceWorker' in global.navigator)) return;
    var isLocal =
      global.location &&
      (global.location.hostname === 'localhost' || global.location.hostname === '127.0.0.1');
    if (!global.isSecureContext && !isLocal) return;

    function registerSW() {
      try {
        global.navigator.serviceWorker
          .register(pwa.swUrl, pwa.scope ? { scope: pwa.scope } : undefined)
          .catch(function () {});
      } catch (_) {}
    }
    if (global.document && global.document.readyState === 'complete') {
      registerSW();
    } else if (global.addEventListener) {
      global.addEventListener('load', registerSW, { once: true });
    }
  }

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
        '.install-btn{width:100%;height:32px;margin-top:8px;border:1px solid #e2e8f0;border-radius:8px;background:#faf8f5;color:#0f172a;font-size:12px;font-weight:600;cursor:pointer;font-family:inherit;display:none;align-items:center;justify-content:center;gap:6px}',
        '.install-btn.show{display:inline-flex}',
        '.install-btn:hover{background:#f3efe8;border-color:#cbd5e1}',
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

      var installBtn = global.document.createElement('button');
      installBtn.type = 'button';
      installBtn.className = 'install-btn';
      installBtn.textContent = '安装此微应用到桌面';
      installBtn.addEventListener('click', function () {
        installBtn.disabled = true;
        installBtn.textContent = '正在准备安装...';
        ToolBay.pwa
          .promptInstall()
          .then(function (res) {
            if (res && res.outcome === 'accepted') {
              statusMsg.className = 'msg ok';
              statusMsg.textContent = '已添加到桌面，可像原生应用一样打开。';
            }
          })
          .finally(function () {
            installBtn.disabled = false;
            installBtn.textContent = '安装此微应用到桌面';
          });
      });
      panel.appendChild(installBtn);
      ToolBay.pwa.onInstallable(function (ready) {
        installBtn.className = 'install-btn' + (ready ? ' show' : '');
      });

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

  function initThumbnailCaptureResponder() {
    if (!global.parent || global.parent === global || !global.addEventListener) {
      return;
    }
    var expectedOrigin = (function () {
      if (!studioUrl) return '';
      try {
        var parsed = new URL(studioUrl);
        if (
          (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') ||
          !parsed.origin ||
          parsed.origin === 'null'
        ) {
          return '';
        }
        return parsed.origin;
      } catch (_) {
        return '';
      }
    })();
    if (!expectedOrigin) {
      return;
    }

    var MAX_DATA_URL_LEN = 300000;
    var STRIP_SELECTOR = 'script,noscript,iframe,object,embed,link,meta,#toolbay-floating-root,#toolbay-lifecycle-root,#toolbay-onetap-root';
    var ROOT_STYLE_PROPS = [
      'backgroundColor',
      'color',
      'fontFamily',
      'fontSize',
      'fontWeight',
      'lineHeight',
      'letterSpacing',
      'textAlign',
      'direction'
    ];
    var EXTERNAL_URL_RE = /url\(\s*['"]?(?:https?:|\/\/)[^)]*\)/gi;
    var HAS_EXTERNAL_URL_RE = /url\(\s*['"]?(?:https?:|\/\/)/i;

    function clampNum(val, fallback, min, max) {
      var n = Number(val);
      if (!isFinite(n)) return fallback;
      return Math.max(min, Math.min(max, n));
    }

    function isSecurityErr(err) {
      if (!err) return false;
      if (err.name === 'SecurityError') return true;
      return /tainted|security/i.test(String(err.message || err));
    }

    function isTransparentColor(c) {
      if (!c) return true;
      var s = String(c).replace(/\s+/g, '').toLowerCase();
      return s === 'transparent' || s === 'rgba(0,0,0,0)';
    }

    function resolvePageBackground(doc) {
      try {
        if (global.getComputedStyle) {
          if (doc.body) {
            var bodyBg = global.getComputedStyle(doc.body).backgroundColor;
            if (!isTransparentColor(bodyBg)) return bodyBg;
          }
          if (doc.documentElement) {
            var htmlBg = global.getComputedStyle(doc.documentElement).backgroundColor;
            if (!isTransparentColor(htmlBg)) return htmlBg;
          }
        }
      } catch (_) {}
      return '#ffffff';
    }

    function checkCanvasPixels(doc, canvas) {
      var sample = doc.createElement('canvas');
      sample.width = 32;
      sample.height = 20;
      var sctx = sample.getContext('2d');
      if (!sctx) return 'unsupported';
      sctx.drawImage(canvas, 0, 0, 32, 20);
      var data = sctx.getImageData(0, 0, 32, 20).data;
      var opaque = 0;
      var diff = 0;
      var hasRef = false;
      var r0 = 0;
      var g0 = 0;
      var b0 = 0;
      for (var i = 0; i < data.length; i += 4) {
        if (data[i + 3] < 8) continue;
        opaque++;
        if (!hasRef) {
          r0 = data[i];
          g0 = data[i + 1];
          b0 = data[i + 2];
          hasRef = true;
          continue;
        }
        var d = Math.abs(data[i] - r0) + Math.abs(data[i + 1] - g0) + Math.abs(data[i + 2] - b0);
        if (d > 12) diff++;
      }
      if (opaque === 0 || diff < Math.max(3, Math.floor(opaque * 0.004))) {
        return 'empty';
      }
      return 'ok';
    }

    function encodeWithCap(canvas, quality) {
      var attempts = [
        { mime: 'image/webp', q: quality },
        { mime: 'image/webp', q: Math.max(0.35, quality - 0.15) },
        { mime: 'image/webp', q: 0.45 },
        { mime: 'image/jpeg', q: quality },
        { mime: 'image/jpeg', q: Math.max(0.35, quality - 0.18) },
        { mime: 'image/jpeg', q: 0.35 }
      ];
      for (var i = 0; i < attempts.length; i++) {
        var a = attempts[i];
        var out = '';
        try {
          out = canvas.toDataURL(a.mime, a.q);
        } catch (err) {
          if (isSecurityErr(err)) return { error: 'tainted' };
          continue;
        }
        var prefix = 'data:' + a.mime + ';';
        if (out && out.indexOf(prefix) === 0 && out.length <= MAX_DATA_URL_LEN) {
          return { mime: a.mime, dataUrl: out };
        }
      }
      return null;
    }

    function exportCanvasResult(doc, canvas, quality) {
      var encoded = encodeWithCap(canvas, quality);
      if (encoded && encoded.error) return { ok: false, reason: encoded.error };
      if (encoded) {
        return {
          ok: true,
          mime: encoded.mime,
          width: canvas.width,
          height: canvas.height,
          dataUrl: encoded.dataUrl
        };
      }
      var scaledW = Math.max(1, Math.round(canvas.width * 0.72));
      var scaledH = Math.max(1, Math.round(canvas.height * 0.72));
      var small = doc.createElement('canvas');
      small.width = scaledW;
      small.height = scaledH;
      var ctx2 = small.getContext('2d');
      if (!ctx2) return { ok: false, reason: 'error' };
      try {
        ctx2.drawImage(canvas, 0, 0, scaledW, scaledH);
      } catch (err) {
        return { ok: false, reason: isSecurityErr(err) ? 'tainted' : 'error' };
      }
      var retry = encodeWithCap(small, Math.min(quality, 0.7));
      if (retry && retry.error) return { ok: false, reason: retry.error };
      if (retry) {
        return {
          ok: true,
          mime: retry.mime,
          width: small.width,
          height: small.height,
          dataUrl: retry.dataUrl
        };
      }
      return { ok: false, reason: 'error' };
    }

    function collectSafeCSS(doc) {
      var parts = [];
      var sheets = doc.styleSheets;
      if (sheets) {
        for (var i = 0; i < sheets.length; i++) {
          try {
            var rules = sheets[i].cssRules;
            if (!rules) continue;
            for (var j = 0; j < rules.length; j++) {
              var text = rules[j].cssText || '';
              if (!text || /^\s*@import\b/i.test(text)) continue;
              parts.push(text.replace(EXTERNAL_URL_RE, 'none'));
            }
          } catch (_) {}
        }
      }
      if (parts.length === 0) {
        var styleEls = doc.querySelectorAll('style');
        for (var k = 0; k < styleEls.length; k++) {
          var raw = styleEls[k].textContent || '';
          if (raw) {
            parts.push(raw.replace(/@import[^;]*;/gi, '').replace(EXTERNAL_URL_RE, 'none'));
          }
        }
      }
      return parts.join('\n');
    }

    function buildClonedSVGDataUrl(doc, srcW, srcH, bgColor) {
      var svgNS = 'http://www.w3.org/2000/svg';
      var xhtmlNS = 'http://www.w3.org/1999/xhtml';
      var svg = doc.createElementNS(svgNS, 'svg');
      svg.setAttribute('xmlns', svgNS);
      svg.setAttribute('width', String(srcW));
      svg.setAttribute('height', String(srcH));
      svg.setAttribute('viewBox', '0 0 ' + srcW + ' ' + srcH);

      var fo = doc.createElementNS(svgNS, 'foreignObject');
      fo.setAttribute('x', '0');
      fo.setAttribute('y', '0');
      fo.setAttribute('width', String(srcW));
      fo.setAttribute('height', String(srcH));

      var cssText = collectSafeCSS(doc);
      var wrapper = doc.createElementNS(xhtmlNS, 'div');
      wrapper.setAttribute('xmlns', xhtmlNS);
      wrapper.style.margin = '0';
      wrapper.style.padding = '0';
      wrapper.style.width = srcW + 'px';
      wrapper.style.height = srcH + 'px';
      wrapper.style.overflow = 'hidden';
      wrapper.style.boxSizing = 'border-box';
      wrapper.style.backgroundColor = bgColor;

      if (cssText) {
        var styleNode = doc.createElementNS(xhtmlNS, 'style');
        styleNode.textContent = cssText;
        wrapper.appendChild(styleNode);
      }

      var bodyClone = doc.body.cloneNode(true);
      bodyClone.setAttribute('xmlns', xhtmlNS);
      bodyClone.style.margin = '0';
      bodyClone.style.width = srcW + 'px';
      bodyClone.style.height = srcH + 'px';
      bodyClone.style.overflow = 'hidden';
      bodyClone.style.boxSizing = 'border-box';
      if (global.getComputedStyle) {
        try {
          var bcs = global.getComputedStyle(doc.body);
          for (var p = 0; p < ROOT_STYLE_PROPS.length; p++) {
            var prop = ROOT_STYLE_PROPS[p];
            if (bcs[prop]) bodyClone.style[prop] = bcs[prop];
          }
          if (bcs.backgroundImage && bcs.backgroundImage !== 'none' && !HAS_EXTERNAL_URL_RE.test(bcs.backgroundImage)) {
            bodyClone.style.backgroundImage = bcs.backgroundImage;
          }
          if (isTransparentColor(bodyClone.style.backgroundColor)) {
            bodyClone.style.backgroundColor = bgColor;
          }
        } catch (_) {}
      }

      var stripped = bodyClone.querySelectorAll(STRIP_SELECTOR);
      for (var s = 0; s < stripped.length; s++) {
        if (stripped[s].parentNode) stripped[s].parentNode.removeChild(stripped[s]);
      }

      var origImgs = doc.body.querySelectorAll('img');
      var imgs = bodyClone.querySelectorAll('img');
      for (var m = 0; m < imgs.length; m++) {
        var imgEl = imgs[m];
        imgEl.removeAttribute('srcset');
        var srcAttr = imgEl.getAttribute('src') || '';
        if (srcAttr && srcAttr.indexOf('data:') !== 0) {
          var inlined = '';
          var oImg = origImgs[m];
          if (
            oImg &&
            oImg.complete &&
            oImg.naturalWidth > 0 &&
            oImg.naturalHeight > 0 &&
            oImg.naturalWidth <= 512 &&
            oImg.naturalHeight <= 512
          ) {
            try {
              var ic = doc.createElement('canvas');
              ic.width = oImg.naturalWidth;
              ic.height = oImg.naturalHeight;
              var ictx = ic.getContext('2d');
              if (ictx) {
                ictx.drawImage(oImg, 0, 0);
                var maybeData = ic.toDataURL('image/png');
                if (maybeData && maybeData.indexOf('data:image/png;') === 0 && maybeData.length <= 60000) {
                  inlined = maybeData;
                }
              }
            } catch (_) {
              inlined = '';
            }
          }
          if (inlined) {
            imgEl.setAttribute('src', inlined);
          } else {
            imgEl.removeAttribute('src');
            if (imgEl.style) imgEl.style.visibility = 'hidden';
          }
        }
      }

      var origInputs = doc.body.querySelectorAll('input,textarea,select');
      var cloneInputs = bodyClone.querySelectorAll('input,textarea,select');
      var syncCount = Math.min(origInputs.length, cloneInputs.length);
      for (var t = 0; t < syncCount; t++) {
        var oIn = origInputs[t];
        var cIn = cloneInputs[t];
        var tag = oIn.tagName ? oIn.tagName.toLowerCase() : '';
        if (tag === 'textarea') {
          cIn.textContent = oIn.value || '';
        } else if (tag === 'input') {
          var tp = (oIn.type || '').toLowerCase();
          if (tp === 'checkbox' || tp === 'radio') {
            if (oIn.checked) cIn.setAttribute('checked', 'checked');
            else cIn.removeAttribute('checked');
          } else if (tp !== 'password' && tp !== 'file') {
            cIn.setAttribute('value', oIn.value || '');
          }
        }
      }

      wrapper.appendChild(bodyClone);
      fo.appendChild(wrapper);
      svg.appendChild(fo);

      var serialized = new global.XMLSerializer().serializeToString(svg);
      return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(serialized);
    }

    function captureForeignObject(doc, srcW, srcH, outW, outH, bgColor) {
      return new Promise(function (resolve) {
        var settled = false;
        var timer = null;
        function finish(res) {
          if (settled) return;
          settled = true;
          if (timer !== null) {
            global.clearTimeout(timer);
            timer = null;
          }
          resolve(res);
        }

        var dataUrl;
        try {
          dataUrl = buildClonedSVGDataUrl(doc, srcW, srcH, bgColor);
        } catch (_) {
          finish({ status: 'error' });
          return;
        }

        var img = new global.Image();
        timer = global.setTimeout(function () {
          finish({ status: 'error' });
        }, 4000);

        img.onload = function () {
          var canvas = doc.createElement('canvas');
          canvas.width = outW;
          canvas.height = outH;
          var ctx2 = canvas.getContext('2d');
          if (!ctx2) {
            finish({ status: 'unsupported' });
            return;
          }
          try {
            ctx2.fillStyle = bgColor;
            ctx2.fillRect(0, 0, outW, outH);
            ctx2.drawImage(img, 0, 0, outW, outH);
            var check = checkCanvasPixels(doc, canvas);
            if (check !== 'ok') {
              finish({ status: check });
              return;
            }
            finish({ status: 'ok', canvas: canvas });
          } catch (err) {
            finish({ status: isSecurityErr(err) ? 'tainted' : 'error' });
          }
        };
        img.onerror = function () {
          finish({ status: 'error' });
        };
        img.src = dataUrl;
      });
    }

    function captureDominantCanvas(doc, srcW, srcH, outW, outH, bgColor) {
      var list = doc.querySelectorAll('canvas');
      var best = null;
      var bestRect = null;
      var bestArea = 0;
      var minArea = srcW * srcH * 0.25;
      for (var i = 0; i < list.length; i++) {
        var c = list[i];
        if (!c || c.width <= 0 || c.height <= 0 || typeof c.getBoundingClientRect !== 'function') continue;
        var r = c.getBoundingClientRect();
        var area = Math.max(0, r.width) * Math.max(0, r.height);
        if (r.width >= 100 && r.height >= 80 && area >= minArea && area > bestArea) {
          best = c;
          bestRect = r;
          bestArea = area;
        }
      }
      if (!best || !bestRect) {
        return { status: 'empty' };
      }
      var out = doc.createElement('canvas');
      out.width = outW;
      out.height = outH;
      var ctx2 = out.getContext('2d');
      if (!ctx2) return { status: 'unsupported' };
      try {
        ctx2.fillStyle = bgColor;
        ctx2.fillRect(0, 0, outW, outH);
        var scale = Math.min(outW / best.width, outH / best.height);
        var dw = Math.max(1, Math.round(best.width * scale));
        var dh = Math.max(1, Math.round(best.height * scale));
        var dx = Math.round((outW - dw) / 2);
        var dy = Math.round((outH - dh) / 2);
        ctx2.drawImage(best, dx, dy, dw, dh);
        var check = checkCanvasPixels(doc, out);
        if (check !== 'ok') {
          return { status: check };
        }
        return { status: 'ok', canvas: out };
      } catch (err) {
        return { status: isSecurityErr(err) ? 'tainted' : 'error' };
      }
    }

    global.addEventListener('message', function (ev) {
      if (!ev || ev.origin !== expectedOrigin || ev.source !== global.parent) return;
      var d = ev.data;
      if (!d || typeof d !== 'object' || d.type !== 'toolbay:capture-thumbnail') return;
      var reqId = d.requestId;
      if ((typeof reqId !== 'string' || !reqId) && (typeof reqId !== 'number' || !isFinite(reqId))) return;

      var replyPort = (ev.ports && ev.ports.length > 0 && ev.ports[0] && typeof ev.ports[0].postMessage === 'function')
        ? ev.ports[0]
        : null;

      function reply(payload) {
        try {
          payload.type = 'toolbay:capture-thumbnail-result';
          payload.requestId = reqId;
          if (replyPort) {
            replyPort.postMessage(payload);
            if (typeof replyPort.close === 'function') replyPort.close();
          } else {
            global.parent.postMessage(payload, expectedOrigin);
          }
        } catch (_) {}
      }

      var doc = global.document;
      if (
        !doc ||
        !doc.body ||
        !doc.documentElement ||
        typeof global.XMLSerializer !== 'function' ||
        typeof global.Image !== 'function'
      ) {
        reply({ ok: false, reason: 'unsupported' });
        return;
      }

      var maxW = clampNum(d.maxWidth, 960, 160, 1280);
      var maxH = clampNum(d.maxHeight, 600, 100, 960);
      var quality = clampNum(d.quality, 0.82, 0.3, 0.95);
      var rawW = global.innerWidth || doc.documentElement.clientWidth || 1280;
      var rawH = global.innerHeight || doc.documentElement.clientHeight || 800;
      var srcW = Math.round(clampNum(rawW, 1280, 320, 1920));
      var srcH = Math.round(clampNum(rawH, 800, 200, 1200));
      var scale = Math.min(1, maxW / srcW, maxH / srcH);
      var outW = Math.max(1, Math.round(srcW * scale));
      var outH = Math.max(1, Math.round(srcH * scale));
      var bgColor = resolvePageBackground(doc);

      captureForeignObject(doc, srcW, srcH, outW, outH, bgColor)
        .then(function (foRes) {
          var exportErrReason = '';
          if (foRes && foRes.status === 'ok') {
            var exported = exportCanvasResult(doc, foRes.canvas, quality);
            if (exported.ok) {
              reply(exported);
              return;
            }
            exportErrReason = exported.reason || 'error';
          }
          var fallback = captureDominantCanvas(doc, srcW, srcH, outW, outH, bgColor);
          if (fallback && fallback.status === 'ok') {
            var fbExported = exportCanvasResult(doc, fallback.canvas, quality);
            if (fbExported.ok) {
              reply(fbExported);
              return;
            }
            reply({ ok: false, reason: fbExported.reason || 'error' });
            return;
          }
          var foReason = exportErrReason || (foRes && foRes.status) || 'error';
          var fbReason = (fallback && fallback.status) || 'empty';
          var reason = 'empty';
          if (foReason === 'tainted' || fbReason === 'tainted') reason = 'tainted';
          else if (foReason === 'unsupported' || fbReason === 'unsupported') reason = 'unsupported';
          else if (foReason === 'error' || fbReason === 'error') reason = 'error';
          reply({ ok: false, reason: reason });
        })
        .catch(function () {
          reply({ ok: false, reason: 'error' });
        });
    });
  }

  initMicroAppPWA();
  initThumbnailCaptureResponder();
  mountLifecycleBanner();
  mountToolBayWidget();
})(window);
