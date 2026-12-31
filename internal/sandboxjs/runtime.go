package sandboxjs

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	wapi "github.com/tetratelabs/wazero/api"
	wsp1 "github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed qjs.wasm
var qjsWasmBytes []byte

const (
	qjsEvalTypeGlobal = 0
	qjsEvalFlagStrict = 1 << 3

	maxStdioBytes   = 4 * 1024
	defaultStackCap = 512 * 1024
	defaultGCHeap   = 4 * 1024 * 1024
)

// ExecStatus categorizes a single sandboxed script execution outcome.
type ExecStatus string

const (
	StatusRunning   ExecStatus = "running"
	StatusSuccess   ExecStatus = "success"
	StatusFailed    ExecStatus = "failed"
	StatusTimeout   ExecStatus = "timeout"
	StatusOOM       ExecStatus = "oom"
	StatusSkipped   ExecStatus = "skipped"
	StatusSuspended ExecStatus = "suspended"
)

// ExecResult captures the bounded outcome, metrics, logs, return JSON, and optional
// two-stage ProxyStreamDirective or durable workflow Suspend decision of one execution.
// By the time Engine.Run returns ExecResult, the Wasm instance has already been closed and freed.
type ExecResult struct {
	Status       ExecStatus
	DurationMs   int64
	MemoryPeakKB int64
	HTTPRequests int
	Logs         string
	ResultJSON   any
	Error        string
	ProxyStream  *ProxyStreamDirective
	Suspend      *StepDecision
}

type boundedWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
	cap int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	remain := w.cap - w.buf.Len()
	if remain > 0 {
		if len(p) <= remain {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:remain])
		}
	}
	return len(p), nil
}

func (w *boundedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// Engine caches compiled qjs.wasm machine code and executes isolated JS runs inside
// memory- and time-capped Wazero instances.
type Engine struct {
	cache wazero.CompilationCache
}

var (
	sharedQJSCacheOnce sync.Once
	sharedQJSCache     wazero.CompilationCache
)

func getSharedCache() wazero.CompilationCache {
	sharedQJSCacheOnce.Do(func() {
		sharedQJSCache = wazero.NewCompilationCache()
	})
	return sharedQJSCache
}

// NewEngine creates a reusable Wazero + QuickJS engine sharing the process-wide compilation cache.
func NewEngine() *Engine {
	return &Engine{cache: getSharedCache()}
}

// NewIsolatedEngine creates an Engine with its own private CompilationCache (useful for cold-start benchmarks).
func NewIsolatedEngine() *Engine {
	return &Engine{cache: wazero.NewCompilationCache()}
}

// Prewarm compiles qjs.wasm into the shared process-wide CompilationCache so the first live request
// avoids the ~360ms cold Wasm compilation spike.
func Prewarm(ctx context.Context) error {
	return NewEngine().Prewarm(ctx)
}

// Prewarm compiles qjs.wasm into this Engine's CompilationCache and releases the temporary runtime immediately.
func (e *Engine) Prewarm(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rtCfg := wazero.NewRuntimeConfig().
		WithCompilationCache(e.cache).
		WithCloseOnContextDone(true)
	wrt := wazero.NewRuntimeWithConfig(ctx, rtCfg)
	defer wrt.Close(context.Background())

	_, err := wrt.CompileModule(ctx, qjsWasmBytes)
	return err
}

// jsBootstrap deletes QuickJS built-in OS/std/timer globals and exposes only frozen ctx.* wrappers over __tb_call.
const jsBootstrap = `(function() {
  "use strict";
  const __call = globalThis.__tb_call;
  delete globalThis.__tb_call;
  for (const name of ["std", "os", "bjson", "setTimeout", "setInterval", "clearTimeout", "clearInterval"]) {
    try { delete globalThis[name]; } catch (_) {}
  }

  function invoke(op, payload) {
    const raw = __call(op, JSON.stringify(payload === undefined ? {} : payload));
    if (typeof raw !== "string" || !raw) {
      throw new Error("宿主调用返回空结果 (" + op + ")");
    }
    const resp = JSON.parse(raw);
    if (!resp.ok) {
      throw new Error(resp.error || ("host error: " + op));
    }
    return resp.data;
  }

  function deepFreeze(val) {
    if (val === null || typeof val !== "object") return val;
    if (Object.isFrozen(val)) return val;
    Object.freeze(val);
    for (const k of Object.keys(val)) {
      deepFreeze(val[k]);
    }
    return val;
  }

  function fmtArg(v) {
    if (typeof v === "string") return v;
    if (v instanceof Error) return v.stack || v.message || String(v);
    try { return JSON.stringify(v); } catch (_) { return String(v); }
  }

  function makeLog(level) {
    return (...args) => { invoke("log", { level, message: args.map(fmtArg).join(" ") }); };
  }

  function normalizeForm(obj) {
    const out = {};
    if (obj && typeof obj === "object") {
      for (const k of Object.keys(obj)) {
        const v = obj[k];
        if (v === undefined || v === null) continue;
        out[k] = String(v);
      }
    }
    return out;
  }

  function normalizeQuery(obj) {
    return normalizeForm(obj);
  }

  function wrapHTTPResp(data) {
    const text = typeof data.text === "string" ? data.text : "";
    return Object.freeze({
      status: data.status,
      ok: Boolean(data.ok),
      url: data.url || "",
      headers: Object.freeze(data.headers || {}),
      text,
      json() { return JSON.parse(text); }
    });
  }

  function buildHTTPPayload(opts) {
    const o = opts || {};
    const hasForm = Object.prototype.hasOwnProperty.call(o, "form") && o.form !== undefined && o.form !== null;
    const hasJson = Object.prototype.hasOwnProperty.call(o, "json") && o.json !== undefined;
    const hasMultipart = Array.isArray(o.multipart) && o.multipart.length > 0;
    const multipart = hasMultipart ? o.multipart.map((p) => ({
      name: p && p.name !== undefined && p.name !== null ? String(p.name) : "",
      value: p && p.value !== undefined && p.value !== null ? String(p.value) : "",
      filename: p && p.filename ? String(p.filename) : "",
      contentType: p && p.contentType ? String(p.contentType) : "",
      dataBase64: p && p.dataBase64 ? String(p.dataBase64) : ""
    })) : undefined;
    const payload = {
      method: o.method || "",
      url: o.url !== undefined && o.url !== null ? String(o.url) : "",
      conn: o.conn ? String(o.conn) : "",
      path: o.path !== undefined && o.path !== null ? String(o.path) : "",
      headers: normalizeForm(o.headers),
      query: normalizeQuery(o.query),
      hasForm,
      form: hasForm ? normalizeForm(o.form) : undefined,
      hasJson,
      json: hasJson ? o.json : undefined,
      hasMultipart,
      multipart,
      body: typeof o.body === "string" ? o.body : "",
      timeoutMs: typeof o.timeoutMs === "number" ? Math.floor(o.timeoutMs) : 0
    };
    if (typeof o.followRedirects === "boolean") {
      payload.followRedirects = o.followRedirects;
    }
    return payload;
  }

  function httpRequest(opts) {
    const payload = buildHTTPPayload(opts);
    if (!payload.method) payload.method = "GET";
    return wrapHTTPResp(invoke("http", payload));
  }

  function proxyStreamCall(opts) {
    const o = opts || {};
    const payload = buildHTTPPayload(o);
    payload.idleTimeoutMs = typeof o.idleTimeoutMs === "number" ? Math.floor(o.idleTimeoutMs) : 0;
    payload.mode = o.mode ? String(o.mode) : "";
    return Object.freeze(invoke("proxy_stream", payload));
  }

  function normalizeConnArgs(pathOrOpts, opts) {
    if (typeof pathOrOpts === "string") {
      return Object.assign({}, opts || {}, { path: pathOrOpts });
    }
    return Object.assign({}, pathOrOpts || {});
  }

  function resolveConn(name) {
    const meta = invoke("conn", { name: String(name || "") });
    const connName = String(meta.name || name || "");
    return Object.freeze({
      name: connName,
      provider_type: meta.provider_type || "",
      base_url: meta.base_url || "",
      endpoint_url: meta.endpoint_url || "",
      default_model: meta.default_model || "",
      protocol: meta.protocol || "",
      request(pathOrOpts, opts) {
        const merged = normalizeConnArgs(pathOrOpts, opts);
        merged.conn = connName;
        return httpRequest(merged);
      },
      get(path, opts) {
        const merged = normalizeConnArgs(path, opts);
        merged.conn = connName;
        merged.method = "GET";
        return httpRequest(merged);
      },
      post(path, opts) {
        const merged = normalizeConnArgs(path, opts);
        merged.conn = connName;
        merged.method = "POST";
        return httpRequest(merged);
      },
      put(path, opts) {
        const merged = normalizeConnArgs(path, opts);
        merged.conn = connName;
        merged.method = "PUT";
        return httpRequest(merged);
      },
      patch(path, opts) {
        const merged = normalizeConnArgs(path, opts);
        merged.conn = connName;
        merged.method = "PATCH";
        return httpRequest(merged);
      },
      del(path, opts) {
        const merged = normalizeConnArgs(path, opts);
        merged.conn = connName;
        merged.method = "DELETE";
        return httpRequest(merged);
      },
      proxyStream(pathOrOpts, opts) {
        const merged = normalizeConnArgs(pathOrOpts, opts);
        merged.conn = connName;
        return proxyStreamCall(merged);
      }
    });
  }

  const rtMeta = invoke("runtime_meta", {});
  const jobMeta = Object.freeze(rtMeta.job || {});

  let reqObj = null;
  if (rtMeta.hasReq && rtMeta.req) {
    const r = rtMeta.req;
    const rawText = typeof r.text === "string" ? r.text : "";
    const reqHeaders = Object.freeze(r.headers || {});
    const reqParams = Object.freeze(r.params || {});
    const reqQuery = Object.freeze(r.query || {});
    const hasInput = Boolean(r.hasInput);
    const reqInput = hasInput ? deepFreeze(r.input) : null;
    reqObj = Object.freeze({
      method: r.method || "",
      path: r.path || "",
      route: r.route || "",
      url: r.url || "",
      params: reqParams,
      query: reqQuery,
      headers: reqHeaders,
      header(name) {
        return reqHeaders[String(name || "").toLowerCase()] || "";
      },
      text: rawText,
      body: rawText,
      bodyBytes: typeof r.bodyBytes === "number" ? r.bodyBytes : rawText.length,
      bodyBase64: r.bodyBase64 || "",
      json() {
        if (rawText === "" && hasInput) {
          return JSON.parse(JSON.stringify(reqInput));
        }
        return JSON.parse(rawText);
      },
      actor: r.actor ? deepFreeze(r.actor) : null,
      visitor: r.visitor ? deepFreeze(r.visitor) : null,
      clientIp: r.clientIp || "",
      action: r.action || "",
      input: reqInput
    });
  }

  const cryptoObj = Object.freeze({
    sha256(data, encoding) {
      return invoke("crypto", { op: "sha256", data: String(data === undefined || data === null ? "" : data), encoding: encoding ? String(encoding) : "hex" });
    },
    hmacSha256(secret, data, encoding) {
      return invoke("crypto", { op: "hmacSha256", secret: String(secret === undefined || secret === null ? "" : secret), data: String(data === undefined || data === null ? "" : data), encoding: encoding ? String(encoding) : "hex" });
    },
    hmacSha1(secret, data, encoding) {
      return invoke("crypto", { op: "hmacSha1", secret: String(secret === undefined || secret === null ? "" : secret), data: String(data === undefined || data === null ? "" : data), encoding: encoding ? String(encoding) : "hex" });
    },
    timingSafeEqual(a, b) {
      return Boolean(invoke("crypto", { op: "timingSafeEqual", a: String(a === undefined || a === null ? "" : a), b: String(b === undefined || b === null ? "" : b) }));
    },
    randomUUID() {
      return invoke("crypto", { op: "randomUUID" });
    },
    base64Encode(data) {
      return invoke("crypto", { op: "base64Encode", data: String(data === undefined || data === null ? "" : data) });
    },
    base64Decode(data) {
      return invoke("crypto", { op: "base64Decode", data: String(data === undefined || data === null ? "" : data) });
    }
  });

  const resHelpers = Object.freeze({
    json(data, status, headers) {
      return {
        status: typeof status === "number" ? Math.floor(status) : 200,
        headers: Object.assign({ "content-type": "application/json; charset=utf-8" }, normalizeForm(headers)),
        json: data
      };
    },
    text(text, status, headers) {
      return {
        status: typeof status === "number" ? Math.floor(status) : 200,
        headers: Object.assign({ "content-type": "text/plain; charset=utf-8" }, normalizeForm(headers)),
        text: String(text === undefined || text === null ? "" : text)
      };
    },
    html(html, status, headers) {
      return {
        status: typeof status === "number" ? Math.floor(status) : 200,
        headers: Object.assign({ "content-type": "text/html; charset=utf-8" }, normalizeForm(headers)),
        body: String(html === undefined || html === null ? "" : html)
      };
    },
    redirect(location, status) {
      return {
        status: typeof status === "number" ? Math.floor(status) : 302,
        headers: { location: String(location || "/") },
        body: ""
      };
    }
  });

  const ctxObj = {
    job: jobMeta,
    req: reqObj,
    res: resHelpers,
    input: rtMeta.hasInput ? deepFreeze(rtMeta.input) : null,
    crypto: cryptoObj,
    conn: resolveConn,
    proxyStream: proxyStreamCall,
    time: Object.freeze({
      nowISO() { return invoke("time", { op: "nowISO" }); },
      today(offsetDays) { return invoke("time", { op: "today", offsetDays: Number(offsetDays || 0) }); },
      weekday(offsetDays) { return invoke("time", { op: "weekday", offsetDays: Number(offsetDays || 0) }); }
    }),
    sleep(ms) { return invoke("sleep", { ms: Math.floor(Number(ms || 0)) }); },
    log: Object.freeze({
      info: makeLog("INFO"),
      warn: makeLog("WARN"),
      error: makeLog("ERROR")
    }),
    secret(name) { return invoke("secret", { name: String(name || "") }); },
    kv: Object.freeze({
      get(key) { return invoke("kv_get", { key: String(key || "") }); },
      set(key, value) { return invoke("kv_set", { key: String(key || ""), value }); },
      del(key) { return invoke("kv_del", { key: String(key || "") }); }
    }),
    table(tableName) {
      const t = String(tableName || "");
      return Object.freeze({
        query(opts) {
          const o = opts || {};
          return invoke("table_query", {
            table: t,
            where: normalizeForm(o.where),
            q: o.q ? String(o.q) : "",
            sort: o.sort ? String(o.sort) : "",
            limit: typeof o.limit === "number" ? Math.floor(o.limit) : 50,
            offset: typeof o.offset === "number" ? Math.floor(o.offset) : 0
          });
        },
        add(data) { return invoke("table_add", { table: t, data: data || {} }); },
        update(id, data, opts) {
          const o = opts || {};
          return invoke("table_update", {
            table: t,
            id: String(id || ""),
            data: data || {},
            replace: Boolean(o.replace),
            expectedUpdated: o.expectedUpdated ? String(o.expectedUpdated) : "",
            expect: o.expect
          });
        },
        remove(id) { return invoke("table_remove", { table: t, id: String(id || "") }); }
      });
    },
    http: Object.freeze({
      request: httpRequest,
      get(url, opts) { return httpRequest(Object.assign({}, opts || {}, { method: "GET", url })); },
      post(url, opts) { return httpRequest(Object.assign({}, opts || {}, { method: "POST", url })); },
      put(url, opts) { return httpRequest(Object.assign({}, opts || {}, { method: "PUT", url })); },
      patch(url, opts) { return httpRequest(Object.assign({}, opts || {}, { method: "PATCH", url })); },
      del(url, opts) { return httpRequest(Object.assign({}, opts || {}, { method: "DELETE", url })); }
    })
  };

  if (rtMeta.hasWorkflowSteps) {
    const stepObj = Object.freeze({
      run(key, fn) {
        const k = String(key || "").trim();
        if (!k) throw new Error("step.run key is required");
        if (typeof fn !== "function") throw new Error("step.run requires a callback function");
        const lookup = invoke("step_run_lookup", { key: k });
        if (lookup && lookup.hit) {
          return lookup.output;
        }
        const t0 = Date.now();
        const val = fn();
        const dur = Math.max(0, Date.now() - t0);
        invoke("step_run_commit", { key: k, output: val === undefined ? null : val, durationMs: dur });
        return val;
      },
      sleep(key, durationMs) {
        const k = String(key || "").trim();
        if (!k) throw new Error("step.sleep key is required");
        const dec = invoke("step_sleep", { key: k, durationMs: Math.floor(Number(durationMs || 0)) });
        if (dec && dec.suspend) {
          throw { __tb_workflow_suspend__: true, decision: dec };
        }
        return undefined;
      },
      waitForEvent(key, eventKey, timeoutMs) {
        const k = String(key || "").trim();
        if (!k) throw new Error("step.waitForEvent key is required");
        const dec = invoke("step_wait_event", {
          key: k,
          eventKey: String(eventKey || "").trim(),
          timeoutMs: typeof timeoutMs === "number" ? Math.floor(timeoutMs) : 0
        });
        if (dec && dec.suspend) {
          throw { __tb_workflow_suspend__: true, decision: dec };
        }
        return dec ? dec.payload : null;
      }
    });
    ctxObj.step = stepObj;
    Object.defineProperty(globalThis, "step", {
      value: stepObj,
      writable: false,
      enumerable: true,
      configurable: false
    });
  }

  Object.defineProperty(globalThis, "ctx", {
    value: Object.freeze(ctxObj),
    writable: false,
    enumerable: true,
    configurable: false
  });
})();`

// Run executes script inside a brand-new memory- and time-limited Wazero + QuickJS instance.
// The Wasm runtime is unconditionally closed before Run returns so zero linear memory is retained
// during subsequent Go-native streaming or durable workflow suspension.
func (e *Engine) Run(
	parentCtx context.Context,
	script string,
	memoryLimitMB int,
	timeout time.Duration,
	bridge *HostBridge,
) ExecResult {
	start := time.Now()
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	if memoryLimitMB < 16 {
		memoryLimitMB = 16
	}
	if memoryLimitMB > 256 {
		memoryLimitMB = 256
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	runCtx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	// Hard Wasm linear memory page ceiling (1 page = 64 KiB).
	maxPages := uint32(memoryLimitMB * 16)
	rtCfg := wazero.NewRuntimeConfig().
		WithCompilationCache(e.cache).
		WithMemoryLimitPages(maxPages).
		WithCloseOnContextDone(true)
	wrt := wazero.NewRuntimeWithConfig(runCtx, rtCfg)
	defer wrt.Close(context.Background())

	compiled, err := wrt.CompileModule(runCtx, qjsWasmBytes)
	if err != nil {
		return e.classifyError(runCtx, start, 0, false, bridge, fmt.Errorf("compile qjs.wasm: %w", err), "")
	}

	if _, err := wsp1.Instantiate(runCtx, wrt); err != nil {
		return ExecResult{
			Status:     StatusFailed,
			DurationMs: time.Since(start).Milliseconds(),
			Error:      "init wasi: " + err.Error(),
		}
	}

	var (
		mod         wapi.Module
		fnMalloc    wapi.Function
		fnFree      wapi.Function
		fnToCString wapi.Function
		fnFreeCStr  wapi.Function
		fnNewString wapi.Function
		oomFlag     bool
	)

	writeCString := func(ctx context.Context, s string) (uint32, bool) {
		res, err := fnMalloc.Call(ctx, uint64(len(s)+1))
		if err != nil || len(res) == 0 || res[0] == 0 {
			oomFlag = true
			return 0, false
		}
		ptr := uint32(res[0])
		mem := mod.Memory()
		if !mem.Write(ptr, []byte(s)) || !mem.WriteByte(ptr+uint32(len(s)), 0) {
			_, _ = fnFree.Call(ctx, uint64(ptr))
			oomFlag = true
			return 0, false
		}
		return ptr, true
	}

	readJSString := func(ctx context.Context, jsCtx uint32, jsVal uint64, maxBytes uint32) (string, bool, error) {
		packed, err := fnToCString.Call(ctx, uint64(jsCtx), jsVal)
		if err != nil {
			return "", false, err
		}
		if len(packed) == 0 || packed[0] == 0 {
			return "", false, nil
		}
		pairPtr := uint32(packed[0])
		defer fnFree.Call(context.Background(), uint64(pairPtr))
		rawPair, ok := mod.Memory().ReadUint64Le(pairPtr)
		if !ok {
			return "", false, fmt.Errorf("read packed string pointer failed")
		}
		strPtr := uint32(rawPair >> 32)
		strLen := uint32(rawPair & 0xffffffff)
		defer fnFreeCStr.Call(context.Background(), uint64(jsCtx), uint64(strPtr))
		if maxBytes > 0 && strLen > maxBytes {
			return "", true, fmt.Errorf("host payload exceeds %d bytes", maxBytes)
		}
		data, ok := mod.Memory().Read(strPtr, strLen)
		if !ok {
			return "", false, fmt.Errorf("read string bytes failed")
		}
		return string(data), true, nil
	}

	returnJSString := func(ctx context.Context, jsCtx uint32, s string) uint64 {
		ptr, ok := writeCString(ctx, s)
		if !ok {
			return 0
		}
		defer fnFree.Call(context.Background(), uint64(ptr))
		res, err := fnNewString.Call(ctx, uint64(jsCtx), uint64(ptr))
		if err != nil || len(res) == 0 {
			oomFlag = true
			return 0
		}
		return res[0]
	}

	if _, err := wrt.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(func(ctx context.Context, m wapi.Module, jsCtx uint32, _ uint64, argc uint32, argv uint32) uint64 {
			if argc < 6 || bridge == nil {
				return returnJSString(ctx, jsCtx, marshalBridgeErr("invalid bridge invocation"))
			}
			mem := m.Memory()
			opVal, ok1 := mem.ReadUint64Le(argv + 4*8)
			payloadVal, ok2 := mem.ReadUint64Le(argv + 5*8)
			if !ok1 || !ok2 {
				return returnJSString(ctx, jsCtx, marshalBridgeErr("failed to read bridge args"))
			}
			op, _, err := readJSString(ctx, jsCtx, opVal, 256)
			if err != nil {
				return returnJSString(ctx, jsCtx, marshalBridgeErr(err.Error()))
			}
			payload, _, err := readJSString(ctx, jsCtx, payloadVal, MaxHostPayloadBytes)
			if err != nil {
				return returnJSString(ctx, jsCtx, marshalBridgeErr(err.Error()))
			}
			out := bridge.Call(ctx, op, payload)
			return returnJSString(ctx, jsCtx, out)
		}).
		Export("jsFunctionProxy").
		Instantiate(runCtx); err != nil {
		return ExecResult{
			Status:     StatusFailed,
			DurationMs: time.Since(start).Milliseconds(),
			Error:      "init host bridge: " + err.Error(),
		}
	}

	stdoutBuf := &boundedWriter{cap: maxStdioBytes}
	stderrBuf := &boundedWriter{cap: maxStdioBytes}

	// Zero DirMount, zero Env, zero Args — complete WASI filesystem & environment isolation.
	modCfg := wazero.NewModuleConfig().
		WithStartFunctions().
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().
		WithFSConfig(wazero.NewFSConfig()).
		WithStdout(stdoutBuf).
		WithStderr(stderrBuf)

	mod, err = wrt.InstantiateModule(runCtx, compiled, modCfg)
	if err != nil {
		return e.classifyError(runCtx, start, 0, oomFlag, bridge, err, stderrBuf.String())
	}

	fnMalloc = mod.ExportedFunction("malloc")
	fnFree = mod.ExportedFunction("free")
	fnToCString = mod.ExportedFunction("QJS_ToCString")
	fnFreeCStr = mod.ExportedFunction("JS_FreeCString")
	fnNewString = mod.ExportedFunction("QJS_NewString")
	fnNewQJS := mod.ExportedFunction("New_QJS")
	fnFreeQJS := mod.ExportedFunction("QJS_Free")
	fnGetCtx := mod.ExportedFunction("QJS_GetContext")
	fnCreateOpt := mod.ExportedFunction("QJS_CreateEvalOption")
	fnEval := mod.ExportedFunction("QJS_Eval")
	fnHasExc := mod.ExportedFunction("JS_HasException")
	fnGetExc := mod.ExportedFunction("JS_GetException")
	fnFreeVal := mod.ExportedFunction("QJS_FreeValue")
	fnGetGlobal := mod.ExportedFunction("JS_GetGlobalObject")
	fnSetPropStr := mod.ExportedFunction("JS_SetPropertyStr")
	fnCreateProxy := mod.ExportedFunction("QJS_CreateFunctionProxy")

	// Reserve 8 MiB headroom for QuickJS runtime metadata and Wasm stack below the hard page limit.
	jsHeapLimit := (memoryLimitMB - 8) * 1024 * 1024
	if jsHeapLimit < 4*1024*1024 {
		jsHeapLimit = 4 * 1024 * 1024
	}
	rtRes, err := fnNewQJS.Call(runCtx, uint64(jsHeapLimit), uint64(defaultStackCap), 0, uint64(defaultGCHeap))
	if err != nil || len(rtRes) == 0 || rtRes[0] == 0 {
		return e.classifyError(runCtx, start, memPeakKB(mod), true, bridge, err, stderrBuf.String())
	}
	qjsHandle := rtRes[0]
	defer func() {
		if runCtx.Err() == nil {
			_, _ = fnFreeQJS.Call(context.Background(), qjsHandle)
		}
	}()

	ctxRes, err := fnGetCtx.Call(runCtx, qjsHandle)
	if err != nil || len(ctxRes) == 0 || ctxRes[0] == 0 {
		return e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, err, stderrBuf.String())
	}
	jsCtx := uint32(ctxRes[0])

	// Bind globalThis.__tb_call -> env.jsFunctionProxy (captured & deleted immediately by jsBootstrap).
	proxyRes, err := fnCreateProxy.Call(runCtx, jsCtx64(jsCtx), 1, 0, 0)
	if err != nil || len(proxyRes) == 0 {
		return e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, err, stderrBuf.String())
	}
	globalRes, err := fnGetGlobal.Call(runCtx, jsCtx64(jsCtx))
	if err != nil || len(globalRes) == 0 {
		return e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, err, stderrBuf.String())
	}
	propNamePtr, ok := writeCString(runCtx, "__tb_call")
	if !ok {
		return e.classifyError(runCtx, start, memPeakKB(mod), true, bridge, errors.New("out of memory"), stderrBuf.String())
	}
	_, err = fnSetPropStr.Call(runCtx, jsCtx64(jsCtx), globalRes[0], uint64(propNamePtr), proxyRes[0])
	_, _ = fnFree.Call(context.Background(), uint64(propNamePtr))
	_, _ = fnFreeVal.Call(context.Background(), jsCtx64(jsCtx), globalRes[0])
	if err != nil {
		return e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, err, stderrBuf.String())
	}

	maxResBytes := bridge.maxResultBytesLimit()
	envelopeReadLimit := uint32(maxResBytes + 16*1024)

	evalJS := func(filename, code string, readLimit uint32) (string, bool, ExecResult, bool) {
		codePtr, ok1 := writeCString(runCtx, code)
		filePtr, ok2 := writeCString(runCtx, filename)
		if !ok1 || !ok2 {
			if ok1 {
				_, _ = fnFree.Call(context.Background(), uint64(codePtr))
			}
			if ok2 {
				_, _ = fnFree.Call(context.Background(), uint64(filePtr))
			}
			return "", false, e.classifyError(runCtx, start, memPeakKB(mod), true, bridge, errors.New("out of memory"), stderrBuf.String()), false
		}
		defer fnFree.Call(context.Background(), uint64(codePtr))
		defer fnFree.Call(context.Background(), uint64(filePtr))

		optRes, cErr := fnCreateOpt.Call(runCtx, uint64(codePtr), 0, 0, uint64(filePtr), uint64(qjsEvalTypeGlobal|qjsEvalFlagStrict))
		if cErr != nil || len(optRes) == 0 || optRes[0] == 0 {
			return "", false, e.classifyError(runCtx, start, memPeakKB(mod), true, bridge, cErr, stderrBuf.String()), false
		}
		optPtr := optRes[0]
		defer fnFree.Call(context.Background(), optPtr)

		evalRes, eErr := fnEval.Call(runCtx, jsCtx64(jsCtx), optPtr)
		if eErr != nil || len(evalRes) == 0 {
			return "", false, e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, eErr, stderrBuf.String()), false
		}
		val := evalRes[0]
		hasExcRes, _ := fnHasExc.Call(runCtx, jsCtx64(jsCtx))
		if len(hasExcRes) > 0 && hasExcRes[0] != 0 {
			_, _ = fnFreeVal.Call(context.Background(), jsCtx64(jsCtx), val)
			excRes, gErr := fnGetExc.Call(runCtx, jsCtx64(jsCtx))
			msg := "JavaScript exception"
			if gErr == nil && len(excRes) > 0 {
				if s, hasStr, rErr := readJSString(runCtx, jsCtx, excRes[0], 16*1024); rErr == nil && hasStr && s != "" {
					msg = s
				}
				_, _ = fnFreeVal.Call(context.Background(), jsCtx64(jsCtx), excRes[0])
			}
			return "", false, e.classifyError(runCtx, start, memPeakKB(mod), oomFlag || strings.Contains(strings.ToLower(msg), "out of memory"), bridge, errors.New(msg), stderrBuf.String()), false
		}
		defer fnFreeVal.Call(context.Background(), jsCtx64(jsCtx), val)

		s, hasStr, rErr := readJSString(runCtx, jsCtx, val, readLimit)
		if rErr != nil {
			return "", false, e.classifyError(runCtx, start, memPeakKB(mod), oomFlag, bridge, rErr, stderrBuf.String()), false
		}
		return s, hasStr, ExecResult{}, true
	}

	if _, _, failRes, ok := evalJS("<toolbay-bootstrap>", jsBootstrap, 16*1024); !ok {
		return failRes
	}

	wrapped := `(function() {
  try {
    const __tb_ret = (function() {
` + script + `
    })();
    if (__tb_ret === undefined) return JSON.stringify({ __tb_ok: true, hasResult: false });
    const __tb_json = JSON.stringify(__tb_ret);
    if (__tb_json === undefined) return JSON.stringify({ __tb_ok: true, hasResult: false });
    return JSON.stringify({ __tb_ok: true, hasResult: true, valueJson: __tb_json });
  } catch (__tb_err) {
    if (__tb_err && __tb_err.__tb_workflow_suspend__) {
      return JSON.stringify({ __tb_ok: true, suspended: true, suspend: __tb_err.decision });
    }
    return JSON.stringify({
      __tb_ok: false,
      message: String((__tb_err && __tb_err.message) ? __tb_err.message : __tb_err),
      stack: String((__tb_err && __tb_err.stack) ? __tb_err.stack : "")
    });
  }
})()`

	rawEnvelope, _, failRes, ok := evalJS(bridge.scriptName(), wrapped, envelopeReadLimit)
	if !ok {
		return failRes
	}

	peakKB := memPeakKB(mod)
	durationMs := time.Since(start).Milliseconds()

	var env struct {
		OK        bool          `json:"__tb_ok"`
		HasResult bool          `json:"hasResult"`
		ValueJSON string        `json:"valueJson"`
		Suspended bool          `json:"suspended"`
		Suspend   *StepDecision `json:"suspend"`
		Message   string        `json:"message"`
		Stack     string        `json:"stack"`
	}
	if err := json.Unmarshal([]byte(rawEnvelope), &env); err != nil {
		return e.classifyError(runCtx, start, peakKB, oomFlag, bridge, fmt.Errorf("invalid script return envelope: %w", err), stderrBuf.String())
	}

	if !env.OK {
		errMsg := env.Message
		if env.Stack != "" && !strings.Contains(env.Stack, errMsg) {
			errMsg = errMsg + "\n" + env.Stack
		}
		return e.classifyError(runCtx, start, peakKB, oomFlag || strings.Contains(strings.ToLower(errMsg), "out of memory"), bridge, errors.New(errMsg), stderrBuf.String())
	}

	// Check durable workflow suspension (even if user script caught the internal sentinel).
	if env.Suspended || (bridge != nil && bridge.SuspendDecision() != nil) {
		dec := env.Suspend
		if dec == nil && bridge != nil {
			dec = bridge.SuspendDecision()
		}
		return ExecResult{
			Status:       StatusSuspended,
			DurationMs:   durationMs,
			MemoryPeakKB: peakKB,
			HTTPRequests: httpReqCount(bridge),
			Logs:         safeLogs(bridge),
			Suspend:      dec,
		}
	}

	var resultVal any
	if env.HasResult && env.ValueJSON != "" {
		if len(env.ValueJSON) > maxResBytes {
			return ExecResult{
				Status:       StatusFailed,
				DurationMs:   durationMs,
				MemoryPeakKB: peakKB,
				HTTPRequests: httpReqCount(bridge),
				Logs:         safeLogs(bridge),
				Error:        fmt.Sprintf("返回值超过 %d 字节上限", maxResBytes),
			}
		}
		redacted := env.ValueJSON
		if bridge != nil {
			redacted = bridge.Redact(redacted)
		}
		_ = json.Unmarshal([]byte(redacted), &resultVal)
	}

	var streamDir *ProxyStreamDirective
	if bridge != nil {
		streamDir = bridge.ProxyStreamDirective()
	}

	return ExecResult{
		Status:       StatusSuccess,
		DurationMs:   durationMs,
		MemoryPeakKB: peakKB,
		HTTPRequests: httpReqCount(bridge),
		Logs:         safeLogs(bridge),
		ResultJSON:   resultVal,
		ProxyStream:  streamDir,
	}
}

func jsCtx64(jsCtx uint32) uint64 {
	return uint64(jsCtx)
}

func memPeakKB(mod wapi.Module) int64 {
	if mod == nil || mod.Memory() == nil {
		return 0
	}
	return int64(mod.Memory().Size()) / 1024
}

func httpReqCount(bridge *HostBridge) int {
	if bridge == nil {
		return 0
	}
	return bridge.HTTPRequests()
}

func safeLogs(bridge *HostBridge) string {
	if bridge == nil {
		return ""
	}
	return bridge.Logs()
}

func (e *Engine) classifyError(
	runCtx context.Context,
	start time.Time,
	peakKB int64,
	oomFlag bool,
	bridge *HostBridge,
	err error,
	stderr string,
) ExecResult {
	status := StatusFailed
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	lower := strings.ToLower(msg + " " + stderr)
	switch {
	case errors.Is(runCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || strings.Contains(lower, "closed with context"):
		status = StatusTimeout
		msg = "任务执行超时，已被沙箱强制终止"
	case oomFlag || strings.Contains(lower, "out of memory") || strings.Contains(lower, "failed to allocate"):
		status = StatusOOM
		msg = "任务触发内存硬上限，已被沙箱隔离终止"
	case strings.TrimSpace(msg) == "":
		if s := strings.TrimSpace(stderr); s != "" {
			msg = s
		} else {
			msg = "script execution failed"
		}
	}
	if bridge != nil {
		msg = bridge.Redact(msg)
	}
	return ExecResult{
		Status:       status,
		DurationMs:   time.Since(start).Milliseconds(),
		MemoryPeakKB: peakKB,
		HTTPRequests: httpReqCount(bridge),
		Logs:         safeLogs(bridge),
		Error:        TruncateUTF8Bytes(msg, 2000),
	}
}
