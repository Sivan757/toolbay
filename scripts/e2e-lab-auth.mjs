#!/usr/bin/env node
import { spawn } from 'node:child_process';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, '..');
const STUDIO_PORT = Number(process.env.E2E_STUDIO_PORT || 6180);
const SANDBOX_PORT = Number(process.env.E2E_SANDBOX_PORT || 6181);
const STUDIO_URL = `http://127.0.0.1:${STUDIO_PORT}`;
const SANDBOX_URL = `http://127.0.0.1:${SANDBOX_PORT}`;
const LAB_URL = `${SANDBOX_URL}/t/lab/`;
const SHOT_DIR = process.env.E2E_SHOT_DIR || '';

async function waitForHealth(timeoutMs = 30000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const r = await fetch(`${STUDIO_URL}/api/toolbay/health`);
      if (r.ok) return;
    } catch {
      // retry
    }
    await new Promise((r) => setTimeout(r, 300));
  }
  throw new Error(`Timed out waiting for ${STUDIO_URL}/api/toolbay/health`);
}

function runEgoBrowserScript(script) {
  return new Promise((resolve, reject) => {
    const proc = spawn('ego-browser', ['nodejs'], {
      stdio: ['pipe', 'pipe', 'pipe'],
      env: process.env,
    });
    let stdout = '';
    let stderr = '';
    proc.stdout.on('data', (d) => {
      const s = d.toString();
      stdout += s;
      process.stdout.write(s);
    });
    proc.stderr.on('data', (d) => {
      const s = d.toString();
      stderr += s;
      process.stderr.write(s);
    });
    proc.on('close', (code) => {
      if (code === 0) resolve({ stdout, stderr });
      else reject(new Error(`ego-browser exited with ${code}\n${stderr}`));
    });
    proc.stdin.write(script);
    proc.stdin.end();
  });
}

async function main() {
  const dataDir = await fs.mkdtemp(path.join(os.tmpdir(), 'toolbay-e2e-lab-'));
  if (SHOT_DIR) {
    await fs.mkdir(SHOT_DIR, { recursive: true });
  }

  const binPath = path.join(dataDir, 'toolbay-e2e');
  console.log(`[e2e] building toolbay binary to ${binPath}...`);
  await new Promise((resolve, reject) => {
    const build = spawn('go', ['build', '-o', binPath, './cmd/toolbay'], {
      cwd: ROOT,
      stdio: 'inherit',
    });
    build.on('close', (code) => {
      if (code === 0) resolve();
      else reject(new Error(`go build failed with ${code}`));
    });
  });

  console.log(`[e2e] starting isolated ToolBay on :${STUDIO_PORT} / :${SANDBOX_PORT} (dataDir=${dataDir})`);
  const server = spawn(binPath, [], {
    cwd: ROOT,
    env: {
      ...process.env,
      TOOLBAY_DATA_DIR: dataDir,
      TOOLBAY_PORT: String(STUDIO_PORT),
      TOOLBAY_SANDBOX_PORT: String(SANDBOX_PORT),
      TOOLBAY_STUDIO_URL: STUDIO_URL,
      TOOLBAY_SANDBOX_BASE_URL: SANDBOX_URL,
      TOOLBAY_SEED_DEMOS: 'true',
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  server.stderr.on('data', (d) => {
    const line = d.toString();
    if (line.includes('panic:') || line.includes('Error')) process.stderr.write(`[server] ${line}`);
  });

  try {
    await waitForHealth();
    console.log('[e2e] server healthy, running ego-browser suites...');

    const configJSON = JSON.stringify({
      STUDIO_URL,
      SANDBOX_URL,
      LAB_URL,
      SHOT_DIR,
    });

    const egoScript = `
const path = await import("node:path");
const CFG = ${configJSON};
const spaceName = "toolbay-e2e-lab-auth-" + Date.now();
const task = await createTaskSpace(spaceName);

function assert(cond, msg) {
  if (!cond) throw new Error("ASSERT FAIL: " + msg);
}
async function sleep(ms) { await new Promise((r) => setTimeout(r, ms)); }
async function setVP(page, width, height) {
  await page.cdp("Emulation.setDeviceMetricsOverride", {
    width,
    height,
    deviceScaleFactor: 2,
    mobile: width < 768
  });
}
async function waitForFn(page, expr, timeoutMs = 10000, label = expr, arg = null) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const ok = arg === null ? await page.evaluate(expr) : await page.evaluate(expr, arg);
    if (ok) return ok;
    await sleep(150);
  }
  throw new Error("WAIT TIMEOUT (" + timeoutMs + "ms): " + label);
}
async function snap(page, filename) {
  if (!CFG.SHOT_DIR) return;
  await page.screenshot({ path: path.join(CFG.SHOT_DIR, filename) });
  console.log("[shot]", filename);
}
async function checkOverflow(page, label) {
  const ov = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  assert(ov <= 1, label + " horizontal overflow: " + ov);
  console.log("[ok] " + label + " overflowX=" + ov);
}
async function installErrorTrap(page) {
  await page.cdp("Page.addScriptToEvaluateOnNewDocument", {
    source: "window.__e2eErrs = []; window.addEventListener('error', (e) => window.__e2eErrs.push('ERR:' + (e.message || e.error))); window.addEventListener('unhandledrejection', (e) => window.__e2eErrs.push('REJ:' + ((e.reason && e.reason.message) || e.reason)));"
  });
}
async function assertNoErrors(page, label) {
  const errs = await page.evaluate(() => window.__e2eErrs || []);
  assert(errs.length === 0, label + " JS errors: " + JSON.stringify(errs));
}

async function getOneTapIframeFrameId(page) {
  // Use CDP Page.getFrameTree or DOM traversal to read One Tap shadow-root iframe URL
  const hasHost = await page.evaluate(() => {
    const host = document.getElementById("toolbay-onetap-root");
    if (!host || !host.shadowRoot) return null;
    const f = host.shadowRoot.querySelector("iframe.ot-frame");
    const card = host.shadowRoot.querySelector(".ot-card");
    return f ? { src: f.src, cls: card ? card.className : "" } : null;
  });
  return hasHost;
}

// Helper: evaluate JS inside an OOPIF / cross-origin iframe matching urlSubstring via CDP Target.getTargets / attach or dedicated page fallback
async function openOneTapCardState(page, expectedText) {
  await waitForFn(page, () => {
    const host = document.getElementById("toolbay-onetap-root");
    if (!host || !host.shadowRoot) return false;
    const card = host.shadowRoot.querySelector(".ot-card");
    return Boolean(card && card.className.includes("visible"));
  }, 8000, "One Tap card visible");
  const info = await getOneTapIframeFrameId(page);
  assert(info && info.src.includes("/oauth/sandbox-prompt"), "Expected One Tap iframe src");
  console.log("[ok] One Tap card visible:", expectedText);
  return info.src;
}

// Helper: click button inside cross-origin One Tap iframe using CDP DOM/Input or direct target
async function clickInOneTapIframe(parentPage, buttonText, uncheckLabel) {
  const snapText = await parentPage.snapshot();
  const lines = snapText.split("\\n");
  let targetRef = null;
  let uncheckRef = null;
  for (const line of lines) {
    const m = line.match(/@(\\d+)/);
    if (!m) continue;
    if (uncheckLabel && line.includes(uncheckLabel)) {
      uncheckRef = "@" + m[1];
    }
    if (line.includes(buttonText)) {
      targetRef = "@" + m[1];
    }
  }
  if (uncheckRef) {
    await parentPage.click(uncheckRef);
    await sleep(150);
  }
  if (targetRef) {
    await parentPage.click(targetRef);
    return true;
  }
  throw new Error("Could not find ref for One Tap button: " + buttonText + "\\nSNAPSHOT_TAIL:\\n" + snapText.slice(-1500));
}

try {
  const p1 = task.page("p1");
  await installErrorTrap(p1);
  await setVP(p1, 1440, 900);

  // Suite 1: Guest load & core lab UI
  console.log("\\n=== Suite 1: Guest Load & Core Lab UI ===");
  await p1.goto(CFG.LAB_URL);
  await waitForFn(p1, () => document.querySelectorAll(".task-row").length === 5, 10000, "5 starter tasks");
  await waitForFn(p1, () => Boolean(document.getElementById("topbarLoginBtn")), 5000, "topbarLoginBtn");
  const title = await p1.evaluate(() => document.getElementById("heroWelcomeTitle").textContent);
  assert(title.includes("兔贝创意工坊"), "Unexpected hero title: " + title);
  const logsText = await p1.evaluate(() => document.getElementById("apiLogList").innerText);
  assert(logsText.includes("KV.GET") && logsText.includes("TABLE.LIST") && logsText.includes("AUTH.GET_USER"), "Missing init SDK logs");
  await checkOverflow(p1, "suite1-guest-desktop");
  await assertNoErrors(p1, "suite1");
  await snap(p1, "01-lab-guest-desktop.png");
  console.log("[pass] Suite 1");

  // Suite 2: Core user operations (CRUD, filter, KV, track, feedback, export)
  console.log("\\n=== Suite 2: Core Lab Operations ===");
  await p1.evaluate(() => {
    const input = document.getElementById("newTaskTitle");
    input.value = "E2E临时任务";
    document.getElementById("addTaskBtn").click();
  });
  await waitForFn(p1, () => document.querySelectorAll(".task-row").length === 6, 8000, "task added");
  // Toggle done on first row
  await p1.evaluate(() => {
    const row = [...document.querySelectorAll(".task-row")].find((r) => r.textContent.includes("E2E临时任务"));
    row.querySelector(".check-btn").click();
  });
  await waitForFn(p1, () => {
    const row = [...document.querySelectorAll(".task-row")].find((r) => r.textContent.includes("E2E临时任务"));
    return row && row.classList.contains("is-done");
  }, 5000, "task toggled done");
  // Cycle priority
  await p1.evaluate(() => {
    const row = [...document.querySelectorAll(".task-row")].find((r) => r.textContent.includes("E2E临时任务"));
    row.querySelector(".prio-pill").click();
  });
  await sleep(300);
  // Delete the temp task
  await p1.evaluate(() => {
    const row = [...document.querySelectorAll(".task-row")].find((r) => r.textContent.includes("E2E临时任务"));
    row.querySelector(".icon-btn.is-danger").click();
  });
  await waitForFn(p1, () => document.querySelectorAll(".task-row").length === 5, 8000, "task deleted");

  // KV theme + sparks + reload persistence
  await p1.evaluate(() => {
    document.querySelector('.color-pill[data-accent="#F26430"]').click();
  });
  await sleep(300);
  await p1.evaluate(() => {
    document.getElementById("sparkBoostBtn").click();
  });
  await waitForFn(p1, () => document.getElementById("heroSparkCount").textContent === "29", 5000, "sparks boosted");
  await p1.reload();
  await waitForFn(p1, () => document.getElementById("heroSparkCount").textContent === "29", 8000, "sparks persisted");
  const accentAfter = await p1.evaluate(() => document.documentElement.style.getPropertyValue("--accent"));
  assert(accentAfter === "#F26430", "Accent did not persist: " + accentAfter);
  // Restore default cobalt accent
  await p1.evaluate(() => {
    document.querySelector('.color-pill[data-accent="#2347E5"]').click();
  });
  await sleep(300);

  // Track + Feedback
  await p1.evaluate(() => {
    document.querySelector('[data-track-event="explore_card"]').click();
    document.getElementById("fbContentInput").value = "E2E 体验反馈";
    document.getElementById("fbSubmitBtn").click();
  });
  await waitForFn(p1, () => document.getElementById("fbStatus").textContent.includes("成功"), 6000, "feedback submitted");

  // Export links check
  const exportStatuses = await p1.evaluate(async () => {
    const urls = [
      document.getElementById("exportCsvLink").getAttribute("href"),
      document.getElementById("exportJsonLink").getAttribute("href"),
      document.getElementById("exportBackupLink").getAttribute("href"),
    ];
    const out = [];
    for (const u of urls) {
      const r = await fetch(u, { credentials: "same-origin" });
      out.push({ u, status: r.status, len: (await r.text()).length });
    }
    return out;
  });
  for (const s of exportStatuses) {
    assert(s.status === 200 && s.len > 10, "Export failed: " + JSON.stringify(s));
  }
  await assertNoErrors(p1, "suite2");
  console.log("[pass] Suite 2");

  // Suite 3: One Tap signed-out -> popup /oauth/sandbox auto-opens AuthModal -> login -> consent -> onChange
  console.log("\\n=== Suite 3: One Tap -> Popup Login -> Consent -> Real-time onChange ===");
  await p1.evaluate(() => {
    document.getElementById("authLoginOneTapBtn").click();
  });
  await openOneTapCardState(p1, "signed_out prompt");
  await sleep(400);
  await snap(p1, "02-onetap-signed-out.png");

  // Click 使用账号密码登录 inside One Tap iframe
  await clickInOneTapIframe(p1, "使用账号密码登录");
  await sleep(1200);
  const pages = await task.listPages ? await task.listPages() : [];
  console.log("[info] checking popup page...");
  // Note: ego-browser auto-exposes popup page as p2 or in status line
  const popupPage = task.page("p2");
  await waitForFn(popupPage, () => Boolean(document.querySelector('input[type="email"]')), 10000, "AuthModal auto-opened in popup");
  await snap(popupPage, "03-popup-auth-modal.png");

  await popupPage.evaluate(() => {
    const email = document.querySelector('input[type="email"]');
    const pw = document.querySelector('input[type="password"]');
    const nativeSetter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    nativeSetter.call(email, "admin@toolbay.local");
    email.dispatchEvent(new Event("input", { bubbles: true }));
    nativeSetter.call(pw, "toolbay-admin-2026");
    pw.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await popupPage.evaluate(() => {
    const btn = [...document.querySelectorAll("form button")].find((b) => b.type === "submit");
    if (btn) btn.click();
  });

  await waitForFn(popupPage, () => document.body.innerText.includes("切换账号") && document.body.innerText.includes("平台管理员"), 10000, "SandboxAuthorizeCard visible");
  await snap(popupPage, "04-popup-consent-card.png");

  await popupPage.evaluate(() => {
    const btn = [...document.querySelectorAll("button")].find((b) => b.textContent && b.textContent.includes("继续"));
    if (btn) btn.click();
  });

  await waitForFn(p1, () => Boolean(document.getElementById("topbarUserPill")), 10000, "lab logged in after consent");
  const authName = await p1.evaluate(() => document.getElementById("authUserName").textContent);
  const scopeBadge = await p1.evaluate(() => document.getElementById("authScopeBadge").textContent);
  assert(authName.includes("平台管理员"), "Unexpected authName: " + authName);
  assert(scopeBadge === "实名身份", "Expected 实名身份 badge, got: " + scopeBadge);
  await snap(p1, "05-lab-signed-in-desktop.png");
  console.log("[pass] Suite 3");

  // Suite 4: Personalized operations & reload persistence
  console.log("\\n=== Suite 4: Personalized Tasks, Filter & Session Persistence ===");
  const fbPrefill = await p1.evaluate(() => document.getElementById("fbContactInput").value);
  assert(fbPrefill.includes("平台管理员"), "Feedback contact not prefilled: " + fbPrefill);
  await p1.evaluate(() => {
    document.getElementById("newTaskTitle").value = "我的专属任务";
    document.getElementById("addTaskBtn").click();
  });
  await waitForFn(p1, () => document.body.innerText.includes("我添加的"), 6000, "creator badge rendered");
  await p1.evaluate(() => document.getElementById("filterMineBtn").click());
  await waitForFn(p1, () => document.querySelectorAll(".task-row").length === 1, 5000, "mine filter shows 1 task");
  await p1.reload();
  await waitForFn(p1, () => Boolean(document.getElementById("topbarUserPill")), 8000, "session persisted across reload");
  await assertNoErrors(p1, "suite4");
  console.log("[pass] Suite 4");

  // Suite 5: Re-consent anonymous ID-only mode
  console.log("\\n=== Suite 5: Re-consent Anonymous ID-Only Mode ===");
  await p1.evaluate(() => {
    document.getElementById("authReconsentBtn").click();
  });
  await openOneTapCardState(p1, "re-consent card");
  await sleep(400);
  await snap(p1, "06-onetap-consent-card.png");
  await clickInOneTapIframe(p1, "继续", "共享昵称与头像");
  await waitForFn(p1, () => document.getElementById("authScopeBadge").textContent === "仅匿名标识", 8000, "switched to anonymous");
  const anonName = await p1.evaluate(() => document.getElementById("authUserName").textContent);
  assert(anonName === "匿名访客", "Expected 匿名访客, got: " + anonName);
  await snap(p1, "07-lab-anonymous-mode.png");
  console.log("[pass] Suite 5");

  // Suite 6: Logout guard & scope-respecting silent re-login (stays anonymous for id-only grant, never escalates!)
  console.log("\\n=== Suite 6: Logout Guard & Silent Re-Login ===");
  await p1.evaluate(() => document.getElementById("authLogoutBtn").click());
  await waitForFn(p1, () => Boolean(document.getElementById("topbarLoginBtn")), 6000, "logged out");
  await p1.reload();
  await waitForFn(p1, () => Boolean(document.getElementById("topbarLoginBtn")), 6000, "stays logged out after reload");
  // Requesting default profile scopes after downgrading grant to id-only must prompt consent (never silently escalate)
  await p1.evaluate(() => document.getElementById("authLoginOneTapBtn").click());
  await openOneTapCardState(p1, "consent required for profile upgrade");
  // Re-grant full profile scope for subsequent redirect tests
  await clickInOneTapIframe(p1, "继续");
  await waitForFn(p1, () => Boolean(document.getElementById("topbarUserPill")) && document.getElementById("authScopeBadge").textContent === "实名身份", 8000, "re-granted profile scope ok");
  console.log("[pass] Suite 6");

  // Suite 7: Redirect mode cancel returns to lab (NOT Studio /)
  console.log("\\n=== Suite 7: Redirect Mode Cancel Returns to lab ===");
  await p1.evaluate(() => document.getElementById("authLogoutBtn").click());
  await waitForFn(p1, () => Boolean(document.getElementById("topbarLoginBtn")), 6000, "logged out for redirect");
  const cancelRedirectUrl = CFG.STUDIO_URL + "/oauth/sandbox?slug=lab&origin=" + encodeURIComponent(CFG.SANDBOX_URL) + "&state=e2e-cancel&prompt=consent&return_url=" + encodeURIComponent(CFG.LAB_URL);
  await p1.goto(cancelRedirectUrl);
  await waitForFn(p1, () => document.body.innerText.includes("暂不授权"), 8000, "cancel button visible");
  await p1.evaluate(() => {
    const btn = [...document.querySelectorAll("button")].find((b) => b.textContent && b.textContent.trim() === "暂不授权");
    if (btn) btn.click();
  });
  await waitForFn(p1, (u) => location.href.startsWith(u), 8000, "cancel returned to lab", CFG.LAB_URL);
  console.log("[pass] Suite 7");

  // Suite 8: Redirect mode approve & #tb_auth_code hash exchange (auto-silent via remembered grant)
  console.log("\\n=== Suite 8: Redirect Mode Approve & Hash Exchange ===");
  await waitForFn(p1, () => Boolean(document.getElementById("authLoginRedirectBtn")), 6000, "lab ready for redirect approve");
  await p1.evaluate(() => document.getElementById("authLoginRedirectBtn").click());
  await waitForFn(p1, (u) => location.href.startsWith(u) && Boolean(document.getElementById("topbarUserPill")), 12000, "redirect approve returned logged in", CFG.LAB_URL);
  const hasCodeHash = await p1.evaluate(() => location.hash.includes("tb_auth_code"));
  assert(!hasCodeHash, "tb_auth_code hash should be stripped after exchange");
  console.log("[pass] Suite 8");

  // Suite 9: Mobile (390x844) layout & overflow checks
  console.log("\\n=== Suite 9: Mobile 390x844 Overflow Checks ===");
  await setVP(p1, 390, 844);
  await sleep(400);
  await checkOverflow(p1, "suite9-signed-in-mobile");
  await snap(p1, "08-lab-signed-in-mobile.png");

  await p1.evaluate(() => document.getElementById("authLogoutBtn").click());
  await waitForFn(p1, () => Boolean(document.getElementById("topbarLoginBtn")), 6000, "logged out mobile");
  await sleep(300);
  await checkOverflow(p1, "suite9-guest-mobile");
  await snap(p1, "09-lab-guest-mobile.png");

  await assertNoErrors(p1, "suite9");
  console.log("\\nALL E2E SUITES PASSED!");
} finally {
  await task.finish({ keep: [] }).catch(() => {});
}
`;

    await runEgoBrowserScript(egoScript);
  } finally {
    server.kill('SIGTERM');
    await new Promise((r) => setTimeout(r, 800));
    if (!server.killed) server.kill('SIGKILL');
    await fs.rm(dataDir, { recursive: true, force: true });
    console.log('[e2e] cleaned up server and temp dataDir');
  }
}

main().catch((err) => {
  console.error('[e2e] FAILED:', err);
  process.exit(1);
});
