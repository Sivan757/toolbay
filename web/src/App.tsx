import React, { useEffect, useState } from 'react';
import {
  Bot,
  Box,
  Database,
  ExternalLink,
  Layers,
  Lock,
  LogIn,
  LogOut,
  Plus,
  Search,
  Shield,
  Sparkles,
  X,
} from 'lucide-react';
import { api, buildToolURL, getStoredJWT, setStoredJWT } from './api';
import { MCPIntegration } from './components/MCPIntegration';
import { PublishModal } from './components/PublishModal';
import { ToolDetail } from './components/ToolDetail';
import type { PublicConfig, ToolItem } from './types';

export function App() {
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const [isAdmin, setIsAdmin] = useState(false);
  const [adminEmail, setAdminEmail] = useState('');
  const [view, setView] = useState<'gallery' | 'mcp' | 'detail'>('gallery');
  const [selectedSlug, setSelectedSlug] = useState('');
  const [tools, setTools] = useState<ToolItem[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);

  const [showLogin, setShowLogin] = useState(false);
  const [loginEmail, setLoginEmail] = useState('admin@toolbay.local');
  const [loginPass, setLoginPass] = useState('');
  const [loginErr, setLoginErr] = useState('');

  const [publishTarget, setPublishTarget] = useState<ToolItem | null | undefined>(undefined);

  const bootstrap = async () => {
    setLoading(true);
    try {
      const cfg = await api.getPublicConfig();
      setConfig(cfg);
      if (getStoredJWT()) {
        try {
          const me = await api.checkMe();
          setIsAdmin(true);
          setAdminEmail(me.email || 'Admin');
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
    bootstrap();
  }, []);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginErr('');
    try {
      await api.loginSuperuser(loginEmail.trim(), loginPass);
      setShowLogin(false);
      setLoginPass('');
      await bootstrap();
    } catch (err) {
      setLoginErr(err instanceof Error ? err.message : '账号或密码错误');
    }
  };

  const handleLogout = async () => {
    setStoredJWT('');
    setIsAdmin(false);
    setAdminEmail('');
    setView('gallery');
    await bootstrap();
  };

  const filteredTools = tools.filter((t) => {
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return (
      t.name.toLowerCase().includes(q) ||
      t.slug.toLowerCase().includes(q) ||
      t.category.toLowerCase().includes(q) ||
      t.description.toLowerCase().includes(q)
    );
  });

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      {/* Top Navbar */}
      <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/90 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <div className="flex items-center gap-6">
            <button
              onClick={() => setView('gallery')}
              className="flex items-center gap-2.5 text-left"
            >
              <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-slate-900 text-white shadow-xs">
                <Box className="h-5 w-5" />
              </div>
              <div>
                <div className="flex items-center gap-2">
                  <span className="text-base font-bold tracking-tight text-slate-900">ToolBay</span>
                  <span className="rounded-md bg-blue-50 px-1.5 py-0.5 text-[10px] font-semibold text-blue-700">
                    v{config?.version || '0.1.0'}
                  </span>
                </div>
                <p className="text-[11px] text-slate-500">微应用托管 · 版本回滚 · 在线数据中心</p>
              </div>
            </button>

            <nav className="hidden md:flex items-center gap-1">
              <button
                onClick={() => setView('gallery')}
                className={`rounded-lg px-3 py-1.5 text-sm font-medium transition ${
                  view === 'gallery' || view === 'detail'
                    ? 'bg-slate-100 text-slate-900'
                    : 'text-slate-600 hover:bg-slate-50'
                }`}
              >
                工具广场
              </button>
              <button
                onClick={() => setView('mcp')}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium transition ${
                  view === 'mcp' ? 'bg-slate-100 text-slate-900' : 'text-slate-600 hover:bg-slate-50'
                }`}
              >
                <Bot className="h-4 w-4" /> AI / MCP 接入
              </button>
              <a
                href="/_/"
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 rounded-lg px-3 py-1.5 text-sm font-medium text-slate-600 hover:bg-slate-50"
              >
                PocketBase 后台 <ExternalLink className="h-3.5 w-3.5" />
              </a>
            </nav>
          </div>

          <div className="flex items-center gap-2">
            {isAdmin ? (
              <>
                <button
                  onClick={() => setPublishTarget(null)}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-3.5 py-2 text-xs font-semibold text-white shadow-xs hover:bg-slate-800"
                >
                  <Plus className="h-4 w-4" /> 发布工具
                </button>
                <span className="hidden sm:inline text-xs text-slate-500 px-2">{adminEmail}</span>
                <button
                  onClick={handleLogout}
                  title="退出登录"
                  className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                >
                  <LogOut className="h-3.5 w-3.5" /> 退出
                </button>
              </>
            ) : (
              <button
                onClick={() => setShowLogin(true)}
                className="inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800"
              >
                <LogIn className="h-3.5 w-3.5" /> 管理员登录
              </button>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        {view === 'gallery' && (
          <div className="space-y-6">
            {/* Hero Banner */}
            <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
              <div>
                <div className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-medium text-emerald-700">
                  <Sparkles className="h-3.5 w-3.5" /> 单容器内网自托管 · 双端口 Origin 隔离 (:{config?.sandbox_port || 6081})
                </div>
                <h1 className="mt-2 text-xl font-bold text-slate-900">公司 AI 微应用与单 HTML 工具港湾</h1>
                <p className="mt-1 text-sm text-slate-500">
                  拖入 AI 生成的 HTML 或静态前端 ZIP 即可生成分享链接；版本秒级回滚，业务数据直接持久化到线上表格。
                </p>
              </div>
              <div className="relative w-full sm:w-72">
                <Search className="absolute left-3 top-2.5 h-4 w-4 text-slate-400" />
                <input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="搜索工具名称、slug 或分类..."
                  className="w-full rounded-xl border border-slate-300 bg-slate-50 py-2 pl-9 pr-3 text-sm focus:bg-white focus:border-blue-500 focus:outline-none"
                />
              </div>
            </div>

            {/* Cards */}
            {loading ? (
              <div className="py-16 text-center text-sm text-slate-500">加载工具列表...</div>
            ) : filteredTools.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-slate-300 bg-white py-16 text-center">
                <p className="text-sm text-slate-500">暂无匹配的工具</p>
                {isAdmin && (
                  <button
                    onClick={() => setPublishTarget(null)}
                    className="mt-3 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white"
                  >
                    + 发布第一个 HTML 工具
                  </button>
                )}
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
                {filteredTools.map((tool) => (
                  <div
                    key={tool.id}
                    className="group flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 shadow-xs transition hover:border-slate-300 hover:shadow-md"
                  >
                    <div>
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <span className="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600">
                            {tool.category || '效率工具'}
                          </span>
                          <h3 className="mt-2 text-base font-bold text-slate-900">{tool.name}</h3>
                        </div>
                        <span className="rounded-full bg-blue-50 px-2.5 py-0.5 font-mono text-xs font-semibold text-blue-700">
                          v{tool.active_version}
                        </span>
                      </div>
                      <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-slate-500">
                        {tool.description || '暂无说明'}
                      </p>

                      <div className="mt-4 flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
                        <span className="inline-flex items-center gap-1 rounded bg-slate-50 px-2 py-0.5 font-mono">
                          /{tool.slug}
                        </span>
                        {tool.visibility === 'private' && (
                          <span className="inline-flex items-center gap-1 rounded bg-amber-50 px-2 py-0.5 text-amber-700">
                            <Lock className="h-3 w-3" /> 私密
                          </span>
                        )}
                        {tool.strict_csp && (
                          <span className="inline-flex items-center gap-1 rounded bg-emerald-50 px-2 py-0.5 text-emerald-700">
                            <Shield className="h-3 w-3" /> CSP
                          </span>
                        )}
                        {isAdmin && (
                          <>
                            <span className="inline-flex items-center gap-1">
                              <Layers className="h-3 w-3" /> {tool.version_count || tool.latest_version} 版
                            </span>
                            <span className="inline-flex items-center gap-1">
                              <Database className="h-3 w-3" /> {tool.row_count || 0} 行数据
                            </span>
                          </>
                        )}
                      </div>
                    </div>

                    <div className="mt-5 flex items-center gap-2 border-t border-slate-100 pt-3">
                      <button
                        onClick={() => {
                          setSelectedSlug(tool.slug);
                          setView('detail');
                        }}
                        className="flex-1 rounded-xl bg-slate-900 py-2 text-xs font-semibold text-white hover:bg-slate-800"
                      >
                        {isAdmin ? '进入工作台 / 数据管理' : '沙箱预览'}
                      </button>
                      <a
                        href={buildToolURL(config, tool.slug)}
                        target="_blank"
                        rel="noreferrer"
                        className="rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                      >
                        直链
                      </a>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {view === 'mcp' && (
          <MCPIntegration isAdmin={isAdmin} onNeedLogin={() => setShowLogin(true)} />
        )}

        {view === 'detail' && selectedSlug && (
          <ToolDetail
            slug={selectedSlug}
            config={config}
            isAdmin={isAdmin}
            onBack={() => {
              setView('gallery');
              bootstrap();
            }}
            onOpenPublishModal={(t) => setPublishTarget(t)}
            onDeleted={() => {
              setView('gallery');
              bootstrap();
            }}
          />
        )}
      </main>

      {/* Login Modal */}
      {showLogin && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs">
          <form onSubmit={handleLogin} className="w-full max-w-sm rounded-2xl bg-white p-6 shadow-2xl space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">PocketBase 管理员登录</h3>
              <button type="button" onClick={() => setShowLogin(false)} className="text-slate-400 hover:text-slate-600">
                <X className="h-5 w-5" />
              </button>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">管理员邮箱</label>
              <input
                required
                type="email"
                value={loginEmail}
                onChange={(e) => setLoginEmail(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">密码</label>
              <input
                required
                type="password"
                value={loginPass}
                onChange={(e) => setLoginPass(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            {loginErr && <p className="text-xs text-red-600">{loginErr}</p>}
            <button type="submit" className="w-full rounded-xl bg-slate-900 py-2.5 text-sm font-semibold text-white hover:bg-slate-800">
              登录工作台
            </button>
          </form>
        </div>
      )}

      {/* Publish Modal */}
      {publishTarget !== undefined && (
        <PublishModal
          existingTool={publishTarget}
          onClose={() => setPublishTarget(undefined)}
          onPublished={(tool) => {
            setPublishTarget(undefined);
            setSelectedSlug(tool.slug);
            setView('detail');
            bootstrap();
          }}
        />
      )}
    </div>
  );
}

export default App;
