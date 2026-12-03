import React, { useEffect, useMemo, useState } from 'react';
import { AnimatePresence, MotionConfig, motion } from 'motion/react';
import { ArrowUpRight, Plus, Search, Upload, X } from 'lucide-react';
import { api, buildToolURL, getStoredJWT, setStoredJWT } from './api';
import { CommandPalette } from './components/CommandPalette';
import { MCPView } from './components/MCPView';
import {
  AmbientDotGrid,
  BlurText,
  ClickSpark,
  Magnet,
  SpotlightCard,
  SpringTabs,
} from './components/motion';
import { PublishSheet } from './components/PublishSheet';
import { ToastProvider, useToast } from './components/Toast';
import { ToolThumbnail } from './components/ToolThumbnail';
import { ToolWorkspace } from './components/ToolWorkspace';
import type { PublicConfig, ToolItem } from './types';

function StudioShell() {
  const { notify } = useToast();
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const [isAdmin, setIsAdmin] = useState(false);
  const [adminEmail, setAdminEmail] = useState('');
  const [view, setView] = useState<'gallery' | 'mcp' | 'detail'>('gallery');
  const [selectedSlug, setSelectedSlug] = useState('');
  const [tools, setTools] = useState<ToolItem[]>([]);
  const [categoryFilter, setCategoryFilter] = useState('全部');
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);

  const [cmdOpen, setCmdOpen] = useState(false);
  const [showLogin, setShowLogin] = useState(false);
  const [loginEmail, setLoginEmail] = useState('admin@toolbay.local');
  const [loginPass, setLoginPass] = useState('');
  const [loginErr, setLoginErr] = useState('');

  const [publishTarget, setPublishTarget] = useState<ToolItem | null | undefined>(undefined);
  const [droppedFile, setDroppedFile] = useState<File | null>(null);
  const [windowDragging, setWindowDragging] = useState(false);

  const bootstrap = async () => {
    setLoading(true);
    try {
      const cfg = await api.getPublicConfig();
      setConfig(cfg);
      if (getStoredJWT()) {
        try {
          const me = await api.checkMe();
          setIsAdmin(true);
          setAdminEmail(me.email || '管理员');
          const res = await api.listTools();
          setTools(res.items);
          setLoading(false);
          return;
        } catch {
          setStoredJWT('');
        }
      }
      setIsAdmin(false);
      const res = await api.listPublicTools();
      setTools(res.items);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void bootstrap();
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
      }
      if (e.key === 'Escape') {
        setCmdOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    let dragDepth = 0;
    const hasFiles = (e: DragEvent) =>
      Array.from(e.dataTransfer?.types || []).includes('Files');

    const onDragEnter = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth++;
      setWindowDragging(true);
    };
    const onDragOver = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
    };
    const onDragLeave = () => {
      dragDepth = Math.max(0, dragDepth - 1);
      if (dragDepth === 0) setWindowDragging(false);
    };
    const onDrop = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth = 0;
      setWindowDragging(false);
      const file = e.dataTransfer?.files?.[0];
      if (!file) return;
      if (!/\.(html?|zip)$/i.test(file.name)) {
        notify('仅支持拖入 .html 或 .zip 前端包', 'error');
        return;
      }
      setDroppedFile(file);
      if (!isAdmin) {
        setShowLogin(true);
        notify('请先登录管理员账号后完成发布', 'info');
      } else {
        setPublishTarget(null);
      }
    };

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    return () => {
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
    };
  }, [isAdmin, notify]);

  const categories = useMemo(() => {
    const set = new Set<string>(['全部']);
    for (const t of tools) {
      if (t.category) set.add(t.category);
    }
    return Array.from(set);
  }, [tools]);

  const filteredTools = useMemo(() => {
    const q = search.trim().toLowerCase();
    return tools.filter((t) => {
      if (categoryFilter !== '全部' && t.category !== categoryFilter) return false;
      if (!q) return true;
      return (
        t.name.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q) ||
        t.description.toLowerCase().includes(q)
      );
    });
  }, [tools, categoryFilter, search]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginErr('');
    try {
      await api.loginSuperuser(loginEmail.trim(), loginPass);
      setShowLogin(false);
      setLoginPass('');
      notify('已登录管理员工作台', 'success');
      await bootstrap();
      if (droppedFile) {
        setPublishTarget(null);
      }
    } catch (err) {
      setLoginErr(err instanceof Error ? err.message : '邮箱或密码错误');
    }
  };

  const handleLogout = async () => {
    setStoredJWT('');
    setIsAdmin(false);
    setAdminEmail('');
    setView('gallery');
    notify('已退出登录', 'info');
    await bootstrap();
  };

  const activeNavTab: 'gallery' | 'mcp' = view === 'mcp' ? 'mcp' : 'gallery';

  return (
    <div className="min-h-screen bg-[var(--bg-canvas)] text-[var(--ink-primary)]">
      {/* Single-line calm header */}
      <header className="sticky top-0 z-30 h-14 border-b border-[var(--border-hairline)] bg-[var(--bg-surface)]/92 backdrop-blur-md">
        <div className="mx-auto flex h-full max-w-[1400px] items-center justify-between gap-4 px-4 sm:px-6">
          <div className="flex items-center gap-6">
            <Magnet strength={0.14} maxOffset={3}>
              <button
                type="button"
                onClick={() => setView('gallery')}
                className="flex items-center gap-2.5 text-left"
              >
                <svg
                  width="24"
                  height="24"
                  viewBox="0 0 24 24"
                  fill="none"
                  aria-hidden="true"
                  className="shrink-0"
                >
                  <rect x="2" y="2" width="20" height="20" rx="6" fill="#141413" />
                  <rect x="6" y="7" width="12" height="2.4" rx="1.2" fill="#FFFFFF" />
                  <rect x="6" y="11.5" width="7.5" height="5.5" rx="1.5" fill="#2347E5" />
                  <rect x="15" y="11.5" width="3" height="5.5" rx="1.2" fill="#FFFFFF" opacity="0.85" />
                </svg>
                <span className="text-[18px] font-bold tracking-[-0.03em] text-[var(--ink-primary)]">
                  ToolBay
                </span>
              </button>
            </Magnet>

            <nav className="hidden md:flex items-center gap-2">
              <SpringTabs
                layoutId="nav-tab"
                size="sm"
                value={activeNavTab}
                onChange={(v) => setView(v)}
                options={[
                  { value: 'gallery', label: '工具' },
                  { value: 'mcp', label: 'AI 接入' },
                ]}
              />
              <a
                href="/_/"
                target="_blank"
                rel="noreferrer"
                className="t-sm inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:text-[var(--ink-primary)]"
              >
                底层数据 <ArrowUpRight className="h-3.5 w-3.5" />
              </a>
            </nav>
          </div>

          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => setView(view === 'mcp' ? 'gallery' : 'mcp')}
              className="t-sm md:hidden rounded-lg px-2 py-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
            >
              {view === 'mcp' ? '广场' : 'AI 接入'}
            </button>

            <button
              type="button"
              onClick={() => setCmdOpen(true)}
              className="t-sm hidden sm:inline-flex items-center gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-1.5 text-[var(--ink-muted)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]"
            >
              <Search className="h-3.5 w-3.5" />
              <span>快速跳转</span>
              <span className="t-mono text-[var(--ink-muted)]">⌘K</span>
            </button>

            {isAdmin ? (
              <>
                <Magnet strength={0.18} maxOffset={5}>
                  <button
                    type="button"
                    onClick={() => {
                      setDroppedFile(null);
                      setPublishTarget(null);
                    }}
                    className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-3.5 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                  >
                    <Plus className="h-4 w-4" /> 发布工具
                  </button>
                </Magnet>
                <button
                  type="button"
                  onClick={() => void handleLogout()}
                  title={adminEmail}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                >
                  退出
                </button>
              </>
            ) : (
              <Magnet strength={0.18} maxOffset={5}>
                <button
                  type="button"
                  onClick={() => setShowLogin(true)}
                  className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-1.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
                >
                  管理员登录
                </button>
              </Magnet>
            )}
          </div>
        </div>
      </header>

      {/* Main content */}
      {view === 'gallery' && (
        <main className="relative overflow-hidden">
          <AmbientDotGrid />

          <div className="relative mx-auto max-w-[1400px] px-4 py-8 sm:px-6 sm:py-10">
            <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border-hairline)] pb-6">
              <div>
                <BlurText text="微应用广场" as="h1" className="t-display" />
                <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
                  拖入 HTML 或静态包即可分享给全员使用，数据自动在线保存
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                {categories.length > 1 && (
                  <SpringTabs
                    layoutId="gallery-cat"
                    size="sm"
                    value={categoryFilter}
                    onChange={setCategoryFilter}
                    options={categories.map((cat) => ({ value: cat, label: cat }))}
                  />
                )}

                <div className="relative">
                  <Search className="absolute left-3 top-2.5 h-4 w-4 text-[var(--ink-muted)]" />
                  <input
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="筛选工具..."
                    className="t-sm w-48 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-9 pr-3 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none sm:w-56"
                  />
                </div>
              </div>
            </div>

            {loading ? (
              <div className="grid grid-cols-1 gap-6 pt-8 md:grid-cols-2 lg:grid-cols-3">
                {[1, 2, 3].map((n) => (
                  <div
                    key={n}
                    className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]"
                  >
                    <div className="aspect-[16/10] bg-[var(--bg-subtle)]" />
                    <div className="space-y-2 p-5">
                      <div className="h-5 w-40 rounded bg-[var(--bg-subtle)]" />
                      <div className="h-4 w-full rounded bg-[var(--bg-subtle)]" />
                    </div>
                  </div>
                ))}
              </div>
            ) : filteredTools.length === 0 ? (
              <div className="mt-10 rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-6 py-20 text-center">
                <p className="t-heading">还没有符合条件的微应用</p>
                <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
                  直接将 .html 文件拖到页面任意位置，即可立刻生成可分享的在线工具。
                </p>
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-6 pt-8 md:grid-cols-2 lg:grid-cols-3">
                {filteredTools.map((tool, index) => {
                  const liveURL = buildToolURL(config, tool.slug);
                  const metaParts = [
                    tool.category || '效率工具',
                    `v${tool.active_version}`,
                    isAdmin ? `${tool.row_count || 0} 条记录` : null,
                    tool.visibility === 'private' ? '仅直链' : null,
                  ].filter(Boolean);

                  return (
                    <SpotlightCard key={tool.id} index={index}>
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedSlug(tool.slug);
                          setView('detail');
                        }}
                        className="block w-full text-left focus:outline-none"
                      >
                        <ToolThumbnail src={liveURL} title={tool.name} />
                      </button>

                      <div className="flex flex-1 flex-col p-5">
                        <div className="flex items-start justify-between gap-3">
                          <button
                            type="button"
                            onClick={() => {
                              setSelectedSlug(tool.slug);
                              setView('detail');
                            }}
                            className="t-heading text-left transition-colors ease-studio group-hover:text-[var(--accent)]"
                          >
                            {tool.name}
                          </button>
                          <a
                            href={liveURL}
                            target="_blank"
                            rel="noreferrer"
                            aria-label={`在新窗口打开 ${tool.name}`}
                            className="shrink-0 rounded-md p-1 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                          >
                            <ArrowUpRight className="h-4 w-4" />
                          </a>
                        </div>

                        <p className="t-body mt-1.5 line-clamp-2 text-[var(--ink-secondary)]">
                          {tool.description || '独立运行在安全沙箱中的单页微应用'}
                        </p>

                        <div className="t-sm t-num mt-auto pt-4 text-[var(--ink-muted)]">
                          {metaParts.join(' · ')}
                        </div>
                      </div>
                    </SpotlightCard>
                  );
                })}
              </div>
            )}
          </div>
        </main>
      )}

      {view === 'mcp' && (
        <MCPView isAdmin={isAdmin} onNeedLogin={() => setShowLogin(true)} />
      )}

      {view === 'detail' && selectedSlug && (
        <ToolWorkspace
          slug={selectedSlug}
          config={config}
          isAdmin={isAdmin}
          onBack={() => {
            setView('gallery');
            void bootstrap();
          }}
          onOpenPublishModal={(t) => {
            setDroppedFile(null);
            setPublishTarget(t);
          }}
          onDeleted={() => {
            setView('gallery');
            void bootstrap();
          }}
        />
      )}

      {/* Global drag-and-drop overlay */}
      <AnimatePresence>
        {windowDragging && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="pointer-events-none fixed inset-0 z-[110] flex items-center justify-center bg-[var(--bg-canvas)]/90 p-6 backdrop-blur-xs"
          >
            <motion.div
              initial={{ scale: 0.96, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.96, opacity: 0 }}
              transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
              className="flex flex-col items-center rounded-3xl border-2 border-dashed border-[var(--accent)] bg-[var(--bg-surface)] px-12 py-14 text-center shadow-2xl"
            >
              <Upload className="h-8 w-8 text-[var(--accent)]" />
              <p className="t-heading mt-3">松开即可发布到 ToolBay</p>
              <p className="t-body mt-1 text-[var(--ink-secondary)]">
                支持单个 .html 文件或纯前端构建 .zip 压缩包
              </p>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* Command Palette */}
      <CommandPalette
        open={cmdOpen}
        tools={tools}
        isAdmin={isAdmin}
        onClose={() => setCmdOpen(false)}
        onSelectTool={(slug) => {
          setSelectedSlug(slug);
          setView('detail');
        }}
        onOpenPublish={() => {
          setDroppedFile(null);
          setPublishTarget(null);
        }}
        onOpenMCP={() => setView('mcp')}
      />

      {/* Login Modal */}
      <AnimatePresence>
        {showLogin && (
          <motion.div
            onClick={() => setShowLogin(false)}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            className="fixed inset-0 z-[85] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[2px]"
          >
            <motion.form
              onClick={(e) => e.stopPropagation()}
              onSubmit={handleLogin}
              initial={{ opacity: 0, y: 10, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 6, scale: 0.97 }}
              transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
              className="w-full max-w-sm space-y-4 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
            >
              <div className="flex items-center justify-between">
                <h2 className="t-heading">管理员登录</h2>
                <button
                  type="button"
                  onClick={() => setShowLogin(false)}
                  className="rounded-md p-1 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  管理员邮箱
                </label>
                <input
                  required
                  type="email"
                  value={loginEmail}
                  onChange={(e) => setLoginEmail(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
                />
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  密码
                </label>
                <input
                  required
                  type="password"
                  value={loginPass}
                  onChange={(e) => setLoginPass(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
                />
              </div>
              {loginErr && <p className="t-sm text-[var(--danger)]">{loginErr}</p>}
              <button
                type="submit"
                className="t-body w-full rounded-lg bg-[var(--ink-primary)] py-2.5 font-medium text-white transition-opacity ease-studio hover:opacity-90"
              >
                登录
              </button>
            </motion.form>
          </motion.div>
        )}
      </AnimatePresence>

      {/* Publish Sheet */}
      <AnimatePresence>
        {publishTarget !== undefined && (
          <PublishSheet
            existingTool={publishTarget}
            initialFile={droppedFile}
            onClose={() => {
              setPublishTarget(undefined);
              setDroppedFile(null);
            }}
            onPublished={(tool) => {
              setPublishTarget(undefined);
              setDroppedFile(null);
              setSelectedSlug(tool.slug);
              setView('detail');
              void bootstrap();
            }}
          />
        )}
      </AnimatePresence>
    </div>
  );
}

export function App() {
  return (
    <MotionConfig reducedMotion="user">
      <ClickSpark>
        <ToastProvider>
          <StudioShell />
        </ToastProvider>
      </ClickSpark>
    </MotionConfig>
  );
}

export default App;
