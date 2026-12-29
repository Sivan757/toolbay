package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/scanner"
)

func TestSDKCaptureScannerAndStaticGuards(t *testing.T) {
	rawSDK, err := os.ReadFile("sdk.js")
	if err != nil {
		t.Fatalf("read sdk.js: %v", err)
	}

	rawWarnings := scanner.ScanSecurityWarnings(map[string][]byte{"sdk.js": rawSDK})
	if len(rawWarnings) != 0 {
		t.Fatalf("expected 0 scanner warnings for raw sdk.js, got %+v", rawWarnings)
	}
	minWarnings := scanner.ScanSecurityWarnings(map[string][]byte{"toolbay.js": sdkJS})
	if len(minWarnings) != 0 {
		t.Fatalf("expected 0 scanner warnings for minified sdk.js, got %+v", minWarnings)
	}

	rawStr := string(rawSDK)
	for _, forbidden := range []string{
		"localStorage",
		"document.cookie",
		"eval(",
		"new Function",
		"window.top",
		"top.location",
		"parent.location",
		"postMessage(payload, '*')",
		"postMessage(payload,'*')",
		"alert(",
	} {
		if strings.Contains(rawStr, forbidden) {
			t.Fatalf("sdk.js must not contain %q", forbidden)
		}
	}

	minStr := string(sdkJS)
	for _, required := range []string{
		"toolbay:capture-thumbnail",
		"toolbay:capture-thumbnail-result",
		"foreignObject",
		"expectedOrigin",
	} {
		if !strings.Contains(minStr, required) {
			t.Fatalf("minified sdk.js missing %q", required)
		}
	}

	// Verify /_sdk/toolbay.js serves the capture responder.
	srv := NewSandboxServer(":0", nil, nil, "", "", nil)
	req := httptest.NewRequest(http.MethodGet, "/_sdk/toolbay.js?v="+sdkHash, nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "toolbay:capture-thumbnail-result") {
		t.Fatal("served /_sdk/toolbay.js missing toolbay:capture-thumbnail-result")
	}
}

func TestSDKCaptureRuntimeBehavior(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	tmpDir := t.TempDir()
	sdkPath := filepath.Join(tmpDir, "sdk.min.js")
	if err := os.WriteFile(sdkPath, sdkJS, 0o600); err != nil {
		t.Fatal(err)
	}

	harness := `
const fs = require('fs');
const vm = require('vm');
const sdkCode = fs.readFileSync(process.argv[2], 'utf8');

function makeNode(tag, opts = {}) {
  const attrs = Object.assign({}, opts.attrs || {});
  const children = [];
  const node = {
    tagName: tag.toUpperCase(),
    nodeName: tag.toUpperCase(),
    style: Object.assign({}, opts.style || {}),
    textContent: opts.textContent || '',
    value: opts.value || '',
    checked: Boolean(opts.checked),
    type: opts.type || '',
    width: opts.width || 0,
    height: opts.height || 0,
    parentNode: null,
    children,
    options: opts.options || [],
    selectedIndex: opts.selectedIndex || 0,
    setAttribute(k, v) { attrs[k] = String(v); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k) ? attrs[k] : null; },
    removeAttribute(k) { delete attrs[k]; },
    appendChild(child) {
      child.parentNode = node;
      children.push(child);
      return child;
    },
    removeChild(child) {
      const idx = children.indexOf(child);
      if (idx !== -1) {
        children.splice(idx, 1);
        child.parentNode = null;
      }
      return child;
    },
    getBoundingClientRect() {
      return opts.rect || { width: node.width, height: node.height };
    },
    cloneNode() {
      const copy = makeNode(tag, {
        attrs: Object.assign({}, attrs),
        style: Object.assign({}, node.style),
        textContent: node.textContent,
        value: node.value,
        checked: node.checked,
        type: node.type,
        width: node.width,
        height: node.height,
        options: (opts.options || []).map((o) => makeNode('option', { attrs: {} })),
        selectedIndex: node.selectedIndex,
      });
      copy._queryMap = opts.cloneQueryMap || {};
      copy.querySelectorAll = (sel) => copy._queryMap[sel] || [];
      return copy;
    },
    querySelectorAll(sel) {
      return (opts.queryMap && opts.queryMap[sel]) || [];
    },
    _attrs: attrs,
  };
  return node;
}

function runScenario(cfg) {
  return new Promise((resolve) => {
    const listeners = {};
    const sent = [];
    let lastSerialized = '';
    const parentObj = cfg.topLevel
      ? null
      : {
          postMessage(data, targetOrigin) {
            sent.push({ data, targetOrigin });
          },
        };

    const strippedNodes = cfg.strippedNodes || [];
    const imgNodes = cfg.imgNodes || [];
    const bodyCloneInputs = cfg.bodyCloneInputs || [];
    const bodyOrigInputs = cfg.bodyOrigInputs || [];
    const dominantCanvases = cfg.dominantCanvases || [];

    const bodyNode = makeNode('body', {
      style: { backgroundColor: cfg.bodyBg || 'rgb(250, 248, 245)' },
      queryMap: {
        'input,textarea,select': bodyOrigInputs,
      },
      cloneQueryMap: {
        'script,noscript,iframe,object,embed,link,meta,#toolbay-floating-root,#toolbay-lifecycle-root,#toolbay-onetap-root': strippedNodes,
        'img': imgNodes,
        'input,textarea,select': bodyCloneInputs,
      },
    });
    // Ensure stripped nodes have parentNode so removeChild works.
    for (const sn of strippedNodes) {
      sn.parentNode = makeNode('div');
      sn.parentNode.appendChild(sn);
    }

    const docEl = makeNode('html', { style: { backgroundColor: 'rgb(255, 255, 255)' } });
    docEl.clientWidth = cfg.innerWidth || 1280;
    docEl.clientHeight = cfg.innerHeight || 720;

    const toDataURLCalls = [];
    function makeCanvas() {
      const c = {
        width: 0,
        height: 0,
        getContext(kind) {
          if (kind !== '2d') return null;
          if (cfg.no2dContext) return null;
          return {
            fillStyle: '',
            fillRect() {},
            drawImage() {
              if (cfg.drawThrowsSecurity) {
                const e = new Error('Tainted canvases may not be exported');
                e.name = 'SecurityError';
                throw e;
              }
            },
            getImageData(_x, _y, w, h) {
              if (cfg.getImageDataThrowsSecurity) {
                const e = new Error('Tainted canvases may not be exported');
                e.name = 'SecurityError';
                throw e;
              }
              if (cfg.blankFirstGetImageData) {
                cfg._blankCount = (cfg._blankCount || 0) + 1;
              }
              const blankNow = cfg.blankPixels || (cfg.blankFirstGetImageData && cfg._blankCount === 1);
              const arr = new Uint8ClampedArray(w * h * 4);
              for (let i = 0; i < w * h; i++) {
                if (blankNow) {
                  arr[i * 4] = 255;
                  arr[i * 4 + 1] = 255;
                  arr[i * 4 + 2] = 255;
                  arr[i * 4 + 3] = 255;
                } else {
                  const v = i % 2 === 0 ? 250 : 35;
                  arr[i * 4] = v;
                  arr[i * 4 + 1] = i % 3 === 0 ? 71 : v;
                  arr[i * 4 + 2] = i % 5 === 0 ? 229 : v;
                  arr[i * 4 + 3] = 255;
                }
              }
              return { data: arr };
            },
          };
        },
        toDataURL(mime, q) {
          toDataURLCalls.push({ mime, q, w: c.width, h: c.height });
          if (cfg.toDataURLThrowsSecurity) {
            const e = new Error('Tainted canvases may not be exported');
            e.name = 'SecurityError';
            throw e;
          }
          if (cfg.webpUnsupported && mime === 'image/webp') {
            return 'data:image/png;base64,iVBORw0KGgo=';
          }
          if (cfg.oversizedUntilLowQuality && q > 0.5) {
            return 'data:' + mime + ';base64,' + 'A'.repeat(320000);
          }
          if (cfg.alwaysOversized) {
            return 'data:' + mime + ';base64,' + 'A'.repeat(320000);
          }
          return 'data:' + mime + ';base64,UklGRg==';
        },
      };
      return c;
    }

    let bgReadCount = 0;
    const win = {
      __TOOLBAY_CTX__: Object.assign(
        { slug: 'demo', toolName: 'Demo', studioUrl: 'https://studio.toolbay.test', preview: true },
        cfg.ctxOverride || {}
      ),
      URL,
      innerWidth: cfg.innerWidth || 1280,
      innerHeight: cfg.innerHeight || 720,
      location: { origin: 'https://demo.app.toolbay.test', href: 'https://demo.app.toolbay.test/', hash: '', pathname: '/', search: '', hostname: 'demo.app.toolbay.test' },
      addEventListener(type, fn) {
        listeners[type] = listeners[type] || [];
        listeners[type].push(fn);
      },
      removeEventListener(type, fn) {
        if (!listeners[type]) return;
        listeners[type] = listeners[type].filter((x) => x !== fn);
      },
      setTimeout,
      clearTimeout,
      getComputedStyle(el) {
        if (el === bodyNode) {
          bgReadCount++;
          return {
            backgroundColor: cfg.bodyBg || 'rgb(250, 248, 245)',
            backgroundImage: cfg.bodyBgImage || 'none',
            color: 'rgb(23, 22, 21)',
            fontFamily: 'system-ui',
            fontSize: '14px',
          };
        }
        return { backgroundColor: 'rgba(0, 0, 0, 0)' };
      },
      document: {
        readyState: 'complete',
        body: bodyNode,
        documentElement: docEl,
        styleSheets: cfg.styleSheets || [
          {
            cssRules: [
              { cssText: '@import url(https://cdn.evil.test/x.css);' },
              { cssText: '.hero { background: url(https://evil.test/a.png); color: #171615; }' },
            ],
          },
        ],
        createElement(tag) {
          if (tag === 'canvas') return makeCanvas();
          return makeNode(tag);
        },
        createElementNS(_ns, tag) {
          return makeNode(tag);
        },
        querySelectorAll(sel) {
          if (sel === 'canvas') return dominantCanvases;
          if (sel === 'style') return [];
          return [];
        },
        addEventListener() {},
        getElementById() { return null; },
      },
    };
    win.self = win;
    win.top = cfg.topLevel ? win : {};
    win.parent = cfg.topLevel ? win : parentObj;
    win.window = win;

    if (!cfg.noXMLSerializer) {
      win.XMLSerializer = function () {
        this.serializeToString = (node) => {
          function ser(n) {
            const attrs = Object.entries(n._attrs || {})
              .map(([k, v]) => ' ' + k + '="' + String(v).replace(/"/g, '&quot;') + '"')
              .join('');
            const inner = (n.children || []).map(ser).join('') + (n.textContent || '');
            return '<' + n.tagName.toLowerCase() + attrs + '>' + inner + '</' + n.tagName.toLowerCase() + '>';
          }
          lastSerialized = ser(node);
          return lastSerialized;
        };
      };
    }

    win.Image = function () {
      const img = {};
      Object.defineProperty(img, 'src', {
        set(val) {
          img._src = val;
          setTimeout(() => {
            if (cfg.imageError) {
              if (img.onerror) img.onerror(new Error('load failed'));
            } else {
              if (img.onload) img.onload();
            }
          }, 5);
        },
        get() { return img._src; },
      });
      return img;
    };

    const ctx = vm.createContext(win);
    vm.runInContext(sdkCode, ctx);

    const msgListeners = listeners.message || [];
    const dispatch = (ev) => {
      for (const fn of msgListeners) fn(ev);
    };

    if (cfg.run) {
      Promise.resolve(cfg.run({ win, parentObj, sent, msgListeners, dispatch, toDataURLCalls, getLastSerialized: () => lastSerialized, getBgReadCount: () => bgReadCount }))
        .then((extra) => resolve(Object.assign({ sent, msgListenerCount: msgListeners.length, lastSerialized, toDataURLCalls }, extra || {})));
    } else {
      resolve({ sent, msgListenerCount: msgListeners.length, lastSerialized, toDataURLCalls });
    }
  });
}

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  const results = {};

  // 1. Not inside iframe -> zero message listeners
  results.topLevel = await runScenario({ topLevel: true });

  // 2. Missing / invalid studioUrl -> fail closed (zero listeners)
  results.missingStudio = await runScenario({ ctxOverride: { studioUrl: '' } });
  results.invalidStudio = await runScenario({ ctxOverride: { studioUrl: 'not-a-valid-url' } });
  results.relativeStudio = await runScenario({ ctxOverride: { studioUrl: '/studio' } });
  results.jsSchemeStudio = await runScenario({ ctxOverride: { studioUrl: 'javascript:alert(1)' } });

  // 3. Security origin/source/type rejection
  results.rejected = await runScenario({
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://evil.example', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'r1' } });
      dispatch({ origin: 'https://studio.toolbay.test', source: {}, data: { type: 'toolbay:capture-thumbnail', requestId: 'r2' } });
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'other', requestId: 'r3' } });
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: '' } });
      await wait(25);
    },
  });

  // 4. Happy path foreignObject + stripping + CSS sanitization + clamping + input sync
  const scriptNode = makeNode('script');
  const widgetNode = makeNode('div', { attrs: { id: 'toolbay-floating-root' } });
  const extImg = makeNode('img', { attrs: { src: 'https://cdn.example/a.png', srcset: 'a.png 2x' } });
  const dataImg = makeNode('img', { attrs: { src: 'data:image/png;base64,abc' } });
  const origText = makeNode('input', { type: 'text', value: 'Hello' });
  const cloneText = makeNode('input', { type: 'text' });
  const origPass = makeNode('input', { type: 'password', value: 'secret' });
  const clonePass = makeNode('input', { type: 'password' });
  results.happy = await runScenario({
    innerWidth: 1600,
    innerHeight: 1000,
    strippedNodes: [scriptNode, widgetNode],
    imgNodes: [extImg, dataImg],
    bodyOrigInputs: [origText, origPass],
    bodyCloneInputs: [cloneText, clonePass],
    bodyBgImage: 'url(https://external.example/bg.png)',
    run: async ({ dispatch, parentObj }) => {
      dispatch({
        origin: 'https://studio.toolbay.test',
        source: parentObj,
        data: { type: 'toolbay:capture-thumbnail', requestId: 'ok-1', maxWidth: 960, maxHeight: 600, quality: 0.85 },
      });
      await wait(30);
      return {
        scriptRemoved: scriptNode.parentNode === null,
        widgetRemoved: widgetNode.parentNode === null,
        extImgSrc: extImg.getAttribute('src'),
        extImgSrcset: extImg.getAttribute('srcset'),
        dataImgSrc: dataImg.getAttribute('src'),
        syncedInputVal: cloneText.getAttribute('value'),
        syncedPassVal: clonePass.getAttribute('value'),
      };
    },
  });

  // 5. Repeat call with external backgroundImage verifies no sticky regex /g bug
  results.repeat = await runScenario({
    bodyBgImage: 'url(https://external.example/bg.png)',
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'rep-1' } });
      await wait(25);
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'rep-2' } });
      await wait(25);
    },
  });

  // 6. WebP unsupported -> JPEG fallback
  results.jpegFallback = await runScenario({
    webpUnsupported: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'jp-1' } });
      await wait(25);
    },
  });

  // 7. Oversized output -> quality step-down under 300KB cap
  results.sizeCap = await runScenario({
    oversizedUntilLowQuality: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'cap-1', quality: 0.9 } });
      await wait(25);
    },
  });

  // 8. Blank foreignObject + dominant canvas fallback succeeds
  const domCanvas = makeNode('canvas', { width: 800, height: 600, rect: { width: 800, height: 600 } });
  results.canvasFallbackOnBlank = await runScenario({
    blankFirstGetImageData: true,
    dominantCanvases: [domCanvas],
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'cv-0' } });
      await wait(25);
    },
  });
  results.canvasFallbackOnError = await runScenario({
    imageError: true,
    dominantCanvases: [domCanvas],
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'cv-1' } });
      await wait(25);
    },
  });

  // 9. Blank foreignObject with no canvas -> empty
  results.empty = await runScenario({
    blankPixels: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'em-1' } });
      await wait(25);
    },
  });

  // 10. Tainted canvas -> tainted
  results.tainted = await runScenario({
    getImageDataThrowsSecurity: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'tn-1' } });
      await wait(25);
    },
  });

  // 11. Image error with no canvas -> error (not empty)
  results.imgError = await runScenario({
    imageError: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'er-1' } });
      await wait(25);
    },
  });

  // 12. Unsupported (no XMLSerializer) -> unsupported
  results.unsupported = await runScenario({
    noXMLSerializer: true,
    run: async ({ dispatch, parentObj }) => {
      dispatch({ origin: 'https://studio.toolbay.test', source: parentObj, data: { type: 'toolbay:capture-thumbnail', requestId: 'un-1' } });
      await wait(25);
    },
  });

  // 13. Opaque-origin preview iframe replies via transferred MessagePort
  results.messagePort = await runScenario({
    run: async ({ dispatch, parentObj }) => {
      const portReplies = [];
      let portClosed = false;
      const port = {
        postMessage: (data) => portReplies.push(data),
        close: () => { portClosed = true; },
      };
      dispatch({
        origin: 'https://studio.toolbay.test',
        source: parentObj,
        ports: [port],
        data: { type: 'toolbay:capture-thumbnail', requestId: 'port-1' },
      });
      await wait(40);
      return { portReplies, portClosed };
    },
  });

  console.log(JSON.stringify(results));
})();
`
	harnessPath := filepath.Join(tmpDir, "harness.js")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command(nodeBin, harnessPath, sdkPath).CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}

	type sentMsg struct {
		Data         map[string]any `json:"data"`
		TargetOrigin string         `json:"targetOrigin"`
	}
	type scenRes struct {
		Sent             []sentMsg        `json:"sent"`
		PortReplies      []map[string]any `json:"portReplies"`
		PortClosed       bool             `json:"portClosed"`
		MsgListenerCount int              `json:"msgListenerCount"`
		LastSerialized   string    `json:"lastSerialized"`
		ScriptRemoved    bool      `json:"scriptRemoved"`
		WidgetRemoved    bool      `json:"widgetRemoved"`
		ExtImgSrc        *string   `json:"extImgSrc"`
		ExtImgSrcset     *string   `json:"extImgSrcset"`
		DataImgSrc       *string   `json:"dataImgSrc"`
		SyncedInputVal   *string   `json:"syncedInputVal"`
		SyncedPassVal    *string   `json:"syncedPassVal"`
	}
	var res map[string]scenRes
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal harness output: %v\nraw: %s", err, string(out))
	}

	for _, k := range []string{"topLevel", "missingStudio", "invalidStudio", "relativeStudio", "jsSchemeStudio"} {
		if res[k].MsgListenerCount != 0 {
			t.Fatalf("scenario %s expected 0 message listeners, got %d", k, res[k].MsgListenerCount)
		}
	}
	if len(res["rejected"].Sent) != 0 {
		t.Fatalf("expected 0 replies for rejected messages, got %+v", res["rejected"].Sent)
	}

	happy := res["happy"]
	if len(happy.Sent) != 1 {
		t.Fatalf("happy: expected 1 reply, got %+v", happy.Sent)
	}
	if happy.Sent[0].TargetOrigin != "https://studio.toolbay.test" {
		t.Fatalf("happy: expected strict targetOrigin, got %q", happy.Sent[0].TargetOrigin)
	}
	hd := happy.Sent[0].Data
	if hd["type"] != "toolbay:capture-thumbnail-result" || hd["requestId"] != "ok-1" || hd["ok"] != true || hd["mime"] != "image/webp" {
		t.Fatalf("happy: unexpected payload %+v", hd)
	}
	if hd["width"].(float64) != 960 || hd["height"].(float64) != 600 {
		t.Fatalf("happy: unexpected dimensions %v x %v", hd["width"], hd["height"])
	}
	if !strings.HasPrefix(hd["dataUrl"].(string), "data:image/webp;base64,") {
		t.Fatalf("happy: unexpected dataUrl %q", hd["dataUrl"])
	}
	if !happy.ScriptRemoved || !happy.WidgetRemoved {
		t.Fatalf("happy: expected script & widget stripped (script=%v widget=%v)", happy.ScriptRemoved, happy.WidgetRemoved)
	}
	if happy.ExtImgSrc != nil || happy.ExtImgSrcset != nil {
		t.Fatalf("happy: expected external img src/srcset stripped, got src=%v srcset=%v", happy.ExtImgSrc, happy.ExtImgSrcset)
	}
	if happy.DataImgSrc == nil || *happy.DataImgSrc != "data:image/png;base64,abc" {
		t.Fatalf("happy: expected data: img preserved, got %v", happy.DataImgSrc)
	}
	if happy.SyncedInputVal == nil || *happy.SyncedInputVal != "Hello" {
		t.Fatalf("happy: expected text input synced, got %v", happy.SyncedInputVal)
	}
	if happy.SyncedPassVal != nil {
		t.Fatalf("happy: password input value must NOT be synced, got %v", *happy.SyncedPassVal)
	}
	if strings.Contains(happy.LastSerialized, "evil.test") || strings.Contains(happy.LastSerialized, "@import") {
		t.Fatalf("happy: expected external CSS URLs & @import stripped, got %s", happy.LastSerialized)
	}

	repeat := res["repeat"]
	if len(repeat.Sent) != 2 || repeat.Sent[0].Data["ok"] != true || repeat.Sent[1].Data["ok"] != true {
		t.Fatalf("repeat: expected 2 successful replies, got %+v", repeat.Sent)
	}
	if strings.Contains(repeat.LastSerialized, "external.example") {
		t.Fatalf("repeat: external backgroundImage leaked on repeated call: %s", repeat.LastSerialized)
	}

	jp := res["jpegFallback"]
	if len(jp.Sent) != 1 || jp.Sent[0].Data["ok"] != true || jp.Sent[0].Data["mime"] != "image/jpeg" {
		t.Fatalf("jpegFallback: unexpected reply %+v", jp.Sent)
	}

	capRes := res["sizeCap"]
	if len(capRes.Sent) != 1 || capRes.Sent[0].Data["ok"] != true {
		t.Fatalf("sizeCap: unexpected reply %+v", capRes.Sent)
	}
	if len(capRes.Sent[0].Data["dataUrl"].(string)) > 300000 {
		t.Fatalf("sizeCap: dataUrl exceeded 300000 bytes: %d", len(capRes.Sent[0].Data["dataUrl"].(string)))
	}

	cvBlank := res["canvasFallbackOnBlank"]
	if len(cvBlank.Sent) != 1 || cvBlank.Sent[0].Data["ok"] != true || cvBlank.Sent[0].TargetOrigin != "https://studio.toolbay.test" {
		t.Fatalf("canvasFallbackOnBlank: unexpected reply %+v", cvBlank.Sent)
	}

	cv := res["canvasFallbackOnError"]
	if len(cv.Sent) != 1 || cv.Sent[0].Data["ok"] != true || cv.Sent[0].TargetOrigin != "https://studio.toolbay.test" {
		t.Fatalf("canvasFallbackOnError: unexpected reply %+v", cv.Sent)
	}

	checkErrReason := func(key, wantReason string) {
		got := res[key].Sent
		if len(got) != 1 || got[0].Data["ok"] != false || got[0].Data["reason"] != wantReason || got[0].TargetOrigin != "https://studio.toolbay.test" {
			t.Fatalf("%s: expected ok=false reason=%q, got %+v", key, wantReason, got)
		}
	}
	checkErrReason("empty", "empty")
	checkErrReason("tainted", "tainted")
	checkErrReason("imgError", "error")
	checkErrReason("unsupported", "unsupported")

	mp := res["messagePort"]
	if len(mp.Sent) != 0 {
		t.Fatalf("messagePort: expected no fallback window.parent.postMessage, got %+v", mp.Sent)
	}
	if len(mp.PortReplies) != 1 || mp.PortReplies[0]["ok"] != true || mp.PortReplies[0]["requestId"] != "port-1" || !mp.PortClosed {
		t.Fatalf("messagePort: unexpected reply=%+v closed=%v", mp.PortReplies, mp.PortClosed)
	}
}
