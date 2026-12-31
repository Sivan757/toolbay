package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

func originFromURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	if strings.TrimSpace(u.Host) == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + u.Host
}

func randomCSPNonce() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "tb-nonce-fallback"
	}
	return base64.RawStdEncoding.EncodeToString(buf)
}

func safeInlineJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	s := string(raw)
	s = strings.ReplaceAll(s, "<", `\u003c`)
	s = strings.ReplaceAll(s, ">", `\u003e`)
	s = strings.ReplaceAll(s, "&", `\u0026`)
	s = strings.ReplaceAll(s, "\u2028", `\u2028`)
	s = strings.ReplaceAll(s, "\u2029", `\u2029`)
	return s
}

func parseOneTapScopes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{"id", "profile"}
	}
	out := []string{"id"}
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "profile" {
			out = append(out, "profile")
			break
		}
	}
	return out
}

func registerOneTapPromptRoute(
	r *router.Router[*core.RequestEvent],
	svc *service.Service,
	cfg *config.Config,
) {
	r.GET("/oauth/sandbox-prompt", func(e *core.RequestEvent) error {
		hdr := e.Response.Header()
		hdr.Set("Cache-Control", "no-store")
		hdr.Set("Pragma", "no-cache")
		hdr.Set("X-Robots-Tag", "noindex, nofollow")
		hdr.Set("Cross-Origin-Resource-Policy", "cross-origin")
		hdr.Set("X-Content-Type-Options", "nosniff")

		q := e.Request.URL.Query()
		slug := strings.TrimSpace(q.Get("slug"))
		rawOrigin := strings.TrimSpace(q.Get("origin"))
		validatedOrigin := originFromURL(rawOrigin)

		denyFrame := func(status int, msg string) error {
			hdr.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none';")
			hdr.Set("X-Frame-Options", "DENY")
			hdr.Set("Content-Type", "text/plain; charset=utf-8")
			e.Response.WriteHeader(status)
			_, err := e.Response.Write([]byte(msg))
			return err
		}

		if slug == "" || validatedOrigin == "" {
			return denyFrame(http.StatusForbidden, "invalid sandbox prompt parameters")
		}
		toolRec, err := svc.FindToolRecordCached(slug)
		if err != nil || toolRec == nil {
			return denyFrame(http.StatusForbidden, "tool not found")
		}
		normSlug := toolRec.GetString("slug")
		if !isAllowedSandboxOrigin(validatedOrigin, normSlug, cfg) {
			return denyFrame(http.StatusForbidden, "origin not allowed")
		}

		mode := strings.ToLower(strings.TrimSpace(q.Get("mode")))
		if mode != "probe" && mode != "prompt" && mode != "login" {
			mode = "prompt"
		}
		promptMode := "auto"
		if strings.EqualFold(strings.TrimSpace(q.Get("prompt")), "consent") {
			promptMode = "consent"
		}
		autoSelect := strings.TrimSpace(q.Get("auto_select")) != "0"
		showSignedOut := strings.TrimSpace(q.Get("show_signed_out")) == "1" || mode == "login"
		toolName := strings.TrimSpace(toolRec.GetString("name"))
		if toolName == "" {
			toolName = strings.TrimSpace(q.Get("tool_name"))
		}
		if toolName == "" {
			toolName = normSlug
		}

		nonce := randomCSPNonce()
		csp := fmt.Sprintf(
			"default-src 'self'; script-src 'nonce-%s'; style-src 'unsafe-inline'; img-src 'self' https: data: blob:; connect-src 'self'; frame-ancestors %s; base-uri 'none'; object-src 'none';",
			nonce,
			validatedOrigin,
		)
		hdr.Set("Content-Security-Policy", csp)
		hdr.Set("Content-Type", "text/html; charset=utf-8")

		bootCfg := map[string]any{
			"slug":            normSlug,
			"toolName":        toolName,
			"origin":          validatedOrigin,
			"state":           strings.TrimSpace(q.Get("state")),
			"tx":              strings.TrimSpace(q.Get("tx")),
			"mode":            mode,
			"prompt":          promptMode,
			"autoSelect":      autoSelect,
			"showSignedOut":   showSignedOut,
			"requestedScopes": parseOneTapScopes(q.Get("scopes")),
		}

		html := renderOneTapPromptHTML(nonce, safeInlineJSON(bootCfg))
		e.Response.WriteHeader(http.StatusOK)
		_, writeErr := e.Response.Write([]byte(html))
		return writeErr
	})
}

func renderOneTapPromptHTML(nonce, bootJSON string) string {
	return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow">
<title>使用兔贝账号登录</title>
<style>
  :root{color-scheme:light;--bg:#FFFFFF;--canvas:#FAF8F5;--line:#E8E4DC;--ink:#171615;--ink2:#54514B;--muted:#7A756C;--accent:#2347E5;--ok:#10B981;--danger:#DC2626}
  *{box-sizing:border-box}
  html,body{margin:0;padding:0;background:transparent;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Hiragino Sans GB","Microsoft YaHei","Segoe UI",sans-serif;color:var(--ink);font-size:13px;line-height:1.45;overflow:hidden}
  .card{margin:0;background:var(--bg);border:1px solid var(--line);border-radius:16px;padding:14px 15px 13px}
  .hdr{display:flex;align-items:center;gap:9px;margin-bottom:10px}
  .logo{width:24px;height:24px;border-radius:7px;object-fit:cover;flex:0 0 auto;border:1px solid var(--line);background:var(--canvas)}
  .title-wrap{min-width:0;flex:1}
  .title{font-size:13.5px;font-weight:650;color:var(--ink);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;letter-spacing:-.01em}
  .sub{font-size:13px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;margin-top:1px}
  .close{width:26px;height:26px;border:none;border-radius:8px;background:transparent;color:var(--muted);cursor:pointer;display:inline-flex;align-items:center;justify-content:center;font-size:17px;line-height:1;flex:0 0 auto;padding:0}
  .close:hover{background:var(--canvas);color:var(--ink)}
  .user{display:flex;align-items:center;gap:10px;background:var(--canvas);border:1px solid var(--line);border-radius:12px;padding:9px 10px;margin-bottom:10px}
  .avatar{width:34px;height:34px;border-radius:10px;object-fit:cover;flex:0 0 auto;border:1px solid var(--line);background:#fff}
  .avatar-fallback{width:34px;height:34px;border-radius:10px;flex:0 0 auto;background:var(--ink);color:#fff;font-size:14px;font-weight:650;display:inline-flex;align-items:center;justify-content:center}
  .user-meta{min-width:0;flex:1}
  .user-name{font-size:13.5px;font-weight:600;color:var(--ink);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .user-sub{font-size:13px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .opts{display:flex;flex-direction:column;gap:7px;margin:0 0 11px;padding:0 1px}
  .opt{display:flex;align-items:flex-start;gap:8px;cursor:pointer;font-size:13px;color:var(--ink2);line-height:1.4;user-select:none}
  .opt input{margin:2px 0 0;width:15px;height:15px;accent-color:var(--ink);flex:0 0 auto;cursor:pointer}
  .opt small{display:block;color:var(--muted);font-size:13px;margin-top:1px}
  .btn{width:100%;border:1px solid transparent;border-radius:10px;padding:9px 12px;font-size:13.5px;font-weight:600;font-family:inherit;cursor:pointer;transition:opacity .15s ease,background .15s ease,border-color .15s ease;display:inline-flex;align-items:center;justify-content:center;gap:6px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
  .btn:disabled{opacity:.55;cursor:not-allowed}
  .btn-primary{background:var(--ink);color:#fff}
  .btn-primary:hover:not(:disabled){opacity:.9}
  .btn-secondary{background:var(--bg);border-color:var(--line);color:var(--ink)}
  .btn-secondary:hover:not(:disabled){background:var(--canvas)}
  .btn-row{display:flex;gap:8px;margin-top:8px}
  .btn-stack{display:flex;flex-direction:column;gap:8px;margin-top:10px}
  .desc{font-size:13px;color:var(--ink2);line-height:1.5;margin:0}
  .note{font-size:13px;color:var(--muted);text-align:center;margin:9px 0 0;line-height:1.35}
  .err{font-size:13px;color:var(--danger);background:#FEF2F2;border:1px solid #FECACA;border-radius:9px;padding:7px 9px;margin:0 0 9px}
  .wait-box{display:flex;align-items:center;gap:10px;background:var(--canvas);border:1px solid var(--line);border-radius:12px;padding:10px 11px;margin-bottom:10px}
  .spinner{width:16px;height:16px;border-radius:50%;border:2px solid var(--line);border-top-color:var(--accent);animation:tbspin .7s linear infinite;flex:0 0 auto}
  @keyframes tbspin{to{transform:rotate(360deg)}}
  .hidden{display:none!important}
</style>
</head>
<body>
<div id="root" class="card hidden"></div>
<script nonce="` + nonce + `">
(function(){
  var CFG = ` + bootJSON + `;
  var root = document.getElementById('root');
  var activeTx = CFG.tx || '';
  var currentJWT = '';
  var lastPopupURL = '';
  var lastProviderSlug = '';
  var bc = null;

  function safeReadJWT(){
    try{
      return localStorage.getItem('toolbay_auth_jwt') || localStorage.getItem('toolbay_superuser_jwt') || '';
    }catch(_){return '';}
  }
  function postParent(msg){
    try{
      if(window.parent && window.parent !== window){
        window.parent.postMessage(msg, CFG.origin);
      }
    }catch(_){}
  }
  function reportSize(){
    if(!root || root.classList.contains('hidden')) return;
    var h = Math.ceil(root.getBoundingClientRect().height);
    if(h > 0){
      postParent({type:'toolbay:onetap-resize',state:CFG.state,height:h});
    }
  }
  if(typeof ResizeObserver === 'function'){
    try{
      var ro = new ResizeObserver(reportSize);
      ro.observe(root);
    }catch(_){}
  }
  function hostLabel(origin){
    try{return new URL(origin).host || origin;}catch(_){return origin;}
  }
  function esc(s){
    return String(s == null ? '' : s).replace(/[&<>"']/g,function(c){
      return c==='&'?'&amp;':c==='<'?'&lt;':c==='>'?'&gt;':c==='"'?'&quot;':'&#39;';
    });
  }
  function setVisible(html){
    root.innerHTML = html;
    root.classList.remove('hidden');
    requestAnimationFrame(reportSize);
    setTimeout(reportSize, 60);
  }
  function isMobileLike(){
    var ua = '';
    try{ua = navigator.userAgent || '';}catch(_){}
    var sw = (window.screen && window.screen.width) || 1280;
    return sw <= 640 || /MicroMessenger|Mobile|Android|iPhone|iPad/i.test(ua);
  }
  function buildHeaderHTML(subText){
    return '<div class="hdr">' +
      '<img class="logo" src="/brand-logo.png" alt="兔贝">' +
      '<div class="title-wrap">' +
        '<div class="title">使用兔贝账号登录</div>' +
        '<div class="sub">' + esc(subText || (CFG.toolName + ' · ' + hostLabel(CFG.origin))) + '</div>' +
      '</div>' +
      '<button type="button" class="close" id="tb-close" aria-label="关闭">&times;</button>' +
    '</div>';
  }
  function bindClose(reason){
    var btn = document.getElementById('tb-close');
    if(btn){
      btn.addEventListener('click',function(){
        postParent({type:'toolbay:auth-denied',slug:CFG.slug,state:CFG.state,reason:reason||'dismissed'});
      });
    }
  }
  function scopesCovered(granted, req){
    var set = {};
    var g = Array.isArray(granted) ? granted : [];
    for(var i=0;i<g.length;i++) set[g[i]] = true;
    var r = Array.isArray(req) ? req : ['id'];
    for(var j=0;j<r.length;j++){
      if(!set[r[j]]) return false;
    }
    return true;
  }
  function initBroadcastChannel(){
    if(typeof BroadcastChannel !== 'function') return;
    try{
      bc = new BroadcastChannel('toolbay:sandbox-auth');
      bc.onmessage = function(ev){
        var d = ev && ev.data;
        if(!d || d.slug !== CFG.slug || d.state !== CFG.state) return;
        if(d.origin && d.origin !== CFG.origin) return;
        if(d.type === 'toolbay:auth-code' && d.code){
          postParent({type:'toolbay:auth-code',slug:CFG.slug,state:CFG.state,code:d.code,mode:'interactive'});
        }else if(d.type === 'toolbay:auth-denied'){
          postParent({type:'toolbay:auth-denied',slug:CFG.slug,state:CFG.state,reason:'cancelled'});
        }
      };
    }catch(_){}
  }
  window.addEventListener('message',function(ev){
    if(!ev || ev.origin !== CFG.origin || ev.source !== window.parent) return;
    var d = ev.data;
    if(!d || d.state !== CFG.state) return;
    if(d.type === 'toolbay:onetap-update-tx' && typeof d.tx === 'string' && d.tx){
      activeTx = d.tx;
    }
  });

  function renderConsent(info, errMsg){
    var u = (info && info.user) || {};
    var name = u.name || '兔贝用户';
    var handle = u.handle ? ('@' + u.handle) : '';
    var initial = (name || handle || '我').slice(0,1).toUpperCase();
    var avatarHTML = u.avatar
      ? '<img class="avatar" src="' + esc(u.avatar) + '" alt="">'
      : '<span class="avatar-fallback">' + esc(initial) + '</span>';
    var wantsProfile = Array.isArray(CFG.requestedScopes) && CFG.requestedScopes.indexOf('profile') !== -1;

    setVisible(
      buildHeaderHTML(CFG.toolName + ' · ' + hostLabel(CFG.origin)) +
      (errMsg ? '<div class="err">' + esc(errMsg) + '</div>' : '') +
      '<div class="user">' +
        avatarHTML +
        '<div class="user-meta">' +
          '<div class="user-name">' + esc(name) + '</div>' +
          (handle ? '<div class="user-sub">' + esc(handle) + '</div>' : '') +
        '</div>' +
      '</div>' +
      '<div class="opts">' +
        '<label class="opt">' +
          '<input type="checkbox" id="tb-share-profile"' + (wantsProfile ? ' checked' : '') + '>' +
          '<span>共享昵称与头像<small>关闭后仅提供匿名标识</small></span>' +
        '</label>' +
        '<label class="opt">' +
          '<input type="checkbox" id="tb-remember" checked>' +
          '<span>记住此次授权，下次自动登录</span>' +
        '</label>' +
      '</div>' +
      '<button type="button" class="btn btn-primary" id="tb-continue">以 ' + esc(name) + ' 继续</button>' +
      '<div class="btn-row">' +
        '<button type="button" class="btn btn-secondary" id="tb-switch-account">使用其他账号</button>' +
      '</div>' +
      '<p class="note">不会提供邮箱、密码或账号管理权限</p>'
    );
    var avImg = root.querySelector('img.avatar');
    if(avImg){
      avImg.addEventListener('error',function(){
        var fb = document.createElement('span');
        fb.className = 'avatar-fallback';
        fb.textContent = initial;
        avImg.replaceWith(fb);
      });
    }
    bindClose('dismissed');
    var switchBtn = document.getElementById('tb-switch-account');
    if(switchBtn){
      switchBtn.addEventListener('click',function(){
        startExternalLogin('', true);
      });
    }
    var continueBtn = document.getElementById('tb-continue');
    continueBtn.addEventListener('click',function(){
      var share = Boolean(document.getElementById('tb-share-profile').checked);
      var rem = Boolean(document.getElementById('tb-remember').checked);
      var scopes = share ? ['id','profile'] : ['id'];
      continueBtn.disabled = true;
      continueBtn.textContent = '正在登录...';
      fetch('/api/toolbay/oauth/sandbox-authorize',{
        method:'POST',
        headers:{
          'Content-Type':'application/json',
          'Authorization':'Bearer ' + currentJWT
        },
        body:JSON.stringify({
          slug:CFG.slug,
          origin:CFG.origin,
          scopes:scopes,
          remember:rem,
          silent:false
        })
      }).then(function(r){
        return r.json().then(function(d){return {ok:r.ok,data:d};});
      }).then(function(res){
        if(!res.ok || !res.data || !res.data.code){
          throw new Error((res.data && (res.data.error || res.data.message)) || '授权失败，请重试');
        }
        postParent({
          type:'toolbay:auth-code',
          slug:res.data.slug || CFG.slug,
          state:CFG.state,
          code:res.data.code,
          mode:'interactive',
          user:res.data.user || null
        });
      }).catch(function(err){
        renderConsent(info, (err && err.message) || '授权失败，请重试');
      });
    });
    postParent({
      type:'toolbay:onetap-status',
      state:CFG.state,
      status:'prompt_consent',
      height:Math.ceil(root.getBoundingClientRect().height)
    });
  }

  function buildAuthPageURL(providerSlug, switchAccount){
    var qs = 'slug=' + encodeURIComponent(CFG.slug) +
      '&origin=' + encodeURIComponent(CFG.origin) +
      '&state=' + encodeURIComponent(CFG.state);
    if(Array.isArray(CFG.requestedScopes) && CFG.requestedScopes.length > 0){
      qs += '&scopes=' + encodeURIComponent(CFG.requestedScopes.join(','));
    }
    if(CFG.prompt === 'consent'){
      qs += '&prompt=consent';
    }
    if(switchAccount){
      qs += '&switch_account=1';
    }
    if(activeTx){
      qs += '&tx=' + encodeURIComponent(activeTx);
    }
    var sandboxPath = '/oauth/sandbox?' + qs;
    if(providerSlug){
      return window.location.origin + '/api/toolbay/auth/oidc/' + encodeURIComponent(providerSlug) +
        '/start?return_to=' + encodeURIComponent(sandboxPath);
    }
    return window.location.origin + sandboxPath;
  }

  function openCenteredPopup(url){
    var w = 480, h = 640;
    var left = Math.max(0, Math.round((window.screenX || 0) + ((window.outerWidth || 1024) - w) / 2));
    var top = Math.max(0, Math.round((window.screenY || 0) + ((window.outerHeight || 768) - h) / 2));
    try{
      return window.open(url, 'toolbay_sandbox_auth', 'width=' + w + ',height=' + h + ',left=' + left + ',top=' + top + ',resizable=yes,scrollbars=yes');
    }catch(_){
      return null;
    }
  }

  function renderWaiting(){
    setVisible(
      buildHeaderHTML('正在等待完成登录') +
      '<div class="wait-box">' +
        '<span class="spinner"></span>' +
        '<div>' +
          '<div class="user-name">请在弹出的窗口中完成登录</div>' +
          '<div class="user-sub">完成后此页面会自动进入</div>' +
        '</div>' +
      '</div>' +
      '<div class="btn-row">' +
        '<button type="button" class="btn btn-secondary" id="tb-reopen">重新打开窗口</button>' +
        '<button type="button" class="btn btn-secondary" id="tb-cancel">取消</button>' +
      '</div>'
    );
    bindClose('cancelled');
    var reopen = document.getElementById('tb-reopen');
    if(reopen){
      reopen.addEventListener('click',function(){
        var p = openCenteredPopup(lastPopupURL || buildAuthPageURL(lastProviderSlug));
        if(!p || p.closed){
          postParent({type:'toolbay:onetap-redirect',state:CFG.state,providerSlug:lastProviderSlug,scopes:CFG.requestedScopes,prompt:CFG.prompt});
        }
      });
    }
    var cancel = document.getElementById('tb-cancel');
    if(cancel){
      cancel.addEventListener('click',function(){
        postParent({type:'toolbay:auth-denied',slug:CFG.slug,state:CFG.state,reason:'cancelled'});
      });
    }
    postParent({type:'toolbay:onetap-status',state:CFG.state,status:'waiting_popup',height:Math.ceil(root.getBoundingClientRect().height)});
  }

  function startExternalLogin(providerSlug, switchAccount){
    lastProviderSlug = providerSlug || '';
    if(isMobileLike()){
      postParent({type:'toolbay:onetap-redirect',state:CFG.state,providerSlug:lastProviderSlug,scopes:CFG.requestedScopes,prompt:CFG.prompt,switchAccount:Boolean(switchAccount)});
      return;
    }
    lastPopupURL = buildAuthPageURL(lastProviderSlug, switchAccount);
    var popup = openCenteredPopup(lastPopupURL);
    if(!popup || popup.closed || typeof popup.closed === 'undefined'){
      postParent({type:'toolbay:onetap-redirect',state:CFG.state,providerSlug:lastProviderSlug,scopes:CFG.requestedScopes,prompt:CFG.prompt,switchAccount:Boolean(switchAccount)});
      return;
    }
    renderWaiting();
    postParent({type:'toolbay:onetap-popup-started',state:CFG.state});
  }

  function handleSignedOut(){
    if(CFG.mode === 'probe' && !CFG.showSignedOut){
      postParent({type:'toolbay:onetap-status',state:CFG.state,status:'signed_out'});
      return;
    }
    fetch('/api/toolbay/public/config',{credentials:'same-origin'})
      .then(function(r){return r.ok ? r.json() : {};})
      .catch(function(){return {};})
      .then(function(pubCfg){
        var providers = (pubCfg && Array.isArray(pubCfg.oidc_providers)) ? pubCfg.oidc_providers : [];
        var pwEnabled = !(pubCfg && pubCfg.password_login_enabled === false);
        var buttonsHTML = '';
        for(var i=0;i<providers.length;i++){
          var p = providers[i];
          if(!p || !p.slug) continue;
          var cls = i === 0 ? 'btn btn-primary' : 'btn btn-secondary';
          buttonsHTML += '<button type="button" class="' + cls + '" data-provider="' + esc(p.slug) + '">使用 ' + esc(p.name || p.slug) + ' 登录</button>';
        }
        if(pwEnabled || providers.length === 0){
          var pwCls = providers.length === 0 ? 'btn btn-primary' : 'btn btn-secondary';
          buttonsHTML += '<button type="button" class="' + pwCls + '" data-provider="">使用账号密码登录</button>';
        }
        setVisible(
          buildHeaderHTML(CFG.toolName + ' · ' + hostLabel(CFG.origin)) +
          '<p class="desc">登录后即可在「' + esc(CFG.toolName) + '」中使用你的身份，不会提供邮箱或账号管理权限。</p>' +
          '<div class="btn-stack">' + buttonsHTML + '</div>'
        );
        bindClose('dismissed');
        var btns = root.querySelectorAll('button[data-provider]');
        for(var j=0;j<btns.length;j++){
          (function(btn){
            btn.addEventListener('click',function(){
              startExternalLogin(btn.getAttribute('data-provider') || '');
            });
          })(btns[j]);
        }
        postParent({
          type:'toolbay:onetap-status',
          state:CFG.state,
          status:'prompt_signin',
          height:Math.ceil(root.getBoundingClientRect().height)
        });
      });
  }

  initBroadcastChannel();
  currentJWT = safeReadJWT();
  if(!currentJWT){
    handleSignedOut();
    return;
  }

  fetch('/api/toolbay/oauth/sandbox-info?slug=' + encodeURIComponent(CFG.slug),{
    headers:{'Authorization':'Bearer ' + currentJWT}
  }).then(function(r){
    if(r.status === 401){
      handleSignedOut();
      return null;
    }
    if(r.status === 404 || r.status === 410){
      postParent({type:'toolbay:onetap-status',state:CFG.state,status:'unavailable'});
      return null;
    }
    if(!r.ok){
      throw new Error('info_failed');
    }
    return r.json();
  }).then(function(info){
    if(!info) return;
    if(CFG.autoSelect && CFG.prompt !== 'consent' && info.granted && scopesCovered(info.granted_scopes, CFG.requestedScopes)){
      postParent({type:'toolbay:onetap-status',state:CFG.state,status:'silent_authorizing'});
      fetch('/api/toolbay/oauth/sandbox-authorize',{
        method:'POST',
        headers:{
          'Content-Type':'application/json',
          'Authorization':'Bearer ' + currentJWT
        },
        body:JSON.stringify({
          slug:info.slug || CFG.slug,
          origin:CFG.origin,
          scopes:CFG.requestedScopes,
          remember:true,
          silent:true
        })
      }).then(function(ar){
        return ar.json().then(function(ad){return {ok:ar.ok,data:ad};});
      }).then(function(ares){
        if(!ares.ok || !ares.data || !ares.data.code){
          renderConsent(info, '');
          return;
        }
        postParent({
          type:'toolbay:auth-code',
          slug:ares.data.slug || CFG.slug,
          state:CFG.state,
          code:ares.data.code,
          mode:'silent',
          user:ares.data.user || null
        });
      }).catch(function(){
        renderConsent(info, '');
      });
      return;
    }
    renderConsent(info, '');
  }).catch(function(){
    handleSignedOut();
  });
})();
</script>
</body>
</html>`
}
