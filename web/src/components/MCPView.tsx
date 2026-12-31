import React, { useEffect, useState } from 'react';
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Download,
  ExternalLink,
  KeyRound,
  MessageSquare,
  Terminal,
  Upload,
} from 'lucide-react';
import { api } from '../api';
import { BlurText } from './motion';
import { useToast } from './Toast';

interface MCPViewProps {
  isLoggedIn: boolean;
  onNeedLogin: () => void;
  onOpenTokens: () => void;
  onOpenPublish?: (mode?: 'ai' | 'file' | 'paste') => void;
}

const IDEA_PRESETS = ['活动报名表', '团建投票统计', '值班排班表'] as const;

export const MCPView: React.FC<MCPViewProps> = ({
  isLoggedIn,
  onNeedLogin,
  onOpenTokens,
  onOpenPublish,
}) => {
  const { notify } = useToast();
  const [skillMarkdown, setSkillMarkdown] = useState('');
  const [skillLoading, setSkillLoading] = useState(false);
  const [tokenCount, setTokenCount] = useState<number | null>(null);
  const [copiedId, setCopiedId] = useState('');
  const [aiIdea, setAiIdea] = useState('');
  const [showDevTools, setShowDevTools] = useState(false);

  const origin = window.location.origin;
  const cliInstallUrl = `${origin}/downloads/toolbay-cli.tgz`;
  const skillUrl = `${origin}/skills/toolbay/SKILL.md`;
  const cliCommand = `npm install -g ${cliInstallUrl} && toolbay login --server ${origin} && toolbay skill install --agent all`;
  const oneSentencePrompt = `请帮我接入 兔贝 ToolBay（${origin}）：先运行 npm install -g ${cliInstallUrl} 安装 CLI，再执行 toolbay login --server ${origin} 引导我完成浏览器授权，并下载 ${skillUrl} 安装为本地 toolbay skill。完成后帮我做一个好用的在线小工具并直接发布。`;
  const doubaoPrompt = `请帮我做一个「${aiIdea.trim() || '活动报名表'}」在线小工具：界面简洁好看、手机电脑都能用，把所有内容做成一个可以直接打开的单个网页文件发给我，并支持把收集到的数据自动保存和导出 Excel 表格。`;

  useEffect(() => {
    if (!showDevTools || skillMarkdown) return;
    let active = true;
    setSkillLoading(true);
    api
      .getSkillMarkdown()
      .then((text) => {
        if (active) setSkillMarkdown(text);
      })
      .catch(() => {
        if (active) setSkillMarkdown('加载 SKILL.md 失败，请刷新重试。');
      })
      .finally(() => {
        if (active) setSkillLoading(false);
      });
    return () => {
      active = false;
    };
  }, [showDevTools, skillMarkdown]);

  useEffect(() => {
    if (!isLoggedIn || !showDevTools) {
      setTokenCount(null);
      return;
    }
    let active = true;
    api
      .listTokens()
      .then((res) => {
        if (active) setTokenCount(res.items?.length ?? 0);
      })
      .catch(() => {
        if (active) setTokenCount(null);
      });
    return () => {
      active = false;
    };
  }, [isLoggedIn, showDevTools]);

  const copyText = async (id: string, text: string, label = '已复制到剪贴板') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      notify(label, 'success');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      notify('复制失败，请手动选中复制', 'error');
    }
  };

  return (
    <div className="mx-auto max-w-4xl space-y-6 px-4 py-10 sm:px-6">
      <div className="border-b border-[var(--border-hairline)] pb-5">
        <BlurText text="用 AI 做应用" as="h1" className="t-display" />
        <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
          不需要懂代码，把想法告诉豆包或电脑里的 AI 助手，几分钟就能做出自己的在线小工具
        </p>
      </div>

      {/* Card 1: Local AI Assistant */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="t-heading flex items-center gap-2">
            <Terminal className="h-4 w-4 text-[var(--accent)]" />
            用电脑里的本地 AI 助手，一句话自动做好并上线
          </h2>
          <span className="t-sm rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-medium text-[var(--accent)]">
            推荐 · 全自动
          </span>
        </div>
        <p className="t-body mt-2 leading-relaxed text-[var(--ink-secondary)]">
          把下面这句话发给 Claude Code、Cursor、Codex 等本地 AI 助手，它会自动完成账号授权、制作应用并上线发布：
        </p>

        <div className="mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
          <p className="t-body break-all leading-relaxed text-[var(--ink-primary)]">
            {oneSentencePrompt}
          </p>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={() => void copyText('prompt', oneSentencePrompt, '已复制给本地 AI 的指令')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            {copiedId === 'prompt' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copiedId === 'prompt' ? '已复制指令' : '复制发给本地 AI'}
          </button>
        </div>
      </section>

      {/* Card 2: Doubao / Web & Mobile AI */}
      <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="t-heading flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-[var(--ok)]" />
            用豆包、Kimi、ChatGPT 等网页/手机 AI 制作
          </h2>
          <span className="t-sm rounded-full bg-[var(--mint-soft)] px-2.5 py-0.5 font-medium text-[var(--ok)]">
            零门槛
          </span>
        </div>
        <p className="t-body mt-2 leading-relaxed text-[var(--ink-secondary)]">
          输入你想做的小工具，复制下面这段话发给豆包等 AI 对话。拿到文件或复制结果后，回到兔贝一键上传即可在线使用：
        </p>

        <div className="mt-4 space-y-2">
          <input
            value={aiIdea}
            onChange={(e) => setAiIdea(e.target.value)}
            placeholder="例如：活动报名表，收集姓名、手机号和参加人数，支持导出 Excel"
            aria-label="你想做的应用"
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
          />
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="t-sm text-[var(--ink-muted)]">常见模板：</span>
            {IDEA_PRESETS.map((preset) => (
              <button
                key={preset}
                type="button"
                onClick={() => setAiIdea(preset)}
                className={`t-sm rounded-full border px-2.5 py-0.5 transition-colors ease-studio ${
                  aiIdea.trim() === preset
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                    : 'border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--ink-primary)]'
                }`}
              >
                {preset}
              </button>
            ))}
          </div>
        </div>

        <div className="mt-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
          <p className="t-body leading-relaxed text-[var(--ink-primary)]">
            {doubaoPrompt}
          </p>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={() => void copyText('doubao', doubaoPrompt, '已复制给豆包 / AI 的话术')}
            className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            {copiedId === 'doubao' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copiedId === 'doubao' ? '已复制话术' : '复制给豆包 / AI'}
          </button>

          {onOpenPublish && (
            <button
              type="button"
              onClick={() => {
                if (!isLoggedIn) {
                  onNeedLogin();
                  return;
                }
                onOpenPublish('file');
              }}
              className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
            >
              <Upload className="h-4 w-4 text-[var(--ink-secondary)]" />
              已有文件，去上传发布
            </button>
          )}
        </div>
      </section>

      {/* Collapsible Developer Tools & Skill Docs */}
      <section className="overflow-hidden rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
        <button
          type="button"
          onClick={() => setShowDevTools((v) => !v)}
          aria-expanded={showDevTools}
          className="flex w-full items-center justify-between gap-3 px-6 py-4 text-left transition-colors ease-studio hover:bg-[var(--bg-canvas)]"
        >
          <span className="t-heading flex items-center gap-2">
            {showDevTools ? (
              <ChevronDown className="h-4 w-4 text-[var(--ink-muted)]" />
            ) : (
              <ChevronRight className="h-4 w-4 text-[var(--ink-muted)]" />
            )}
            开发者工具与技能文档（高级）
          </span>
          <span className="t-sm text-[var(--ink-muted)]">
            {showDevTools ? '收起' : '展开查看 CLI、访问密钥与 SKILL.md'}
          </span>
        </button>

        {showDevTools && (
          <div className="space-y-5 border-t border-[var(--border-hairline)] p-6">
            <div className="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                onClick={() => void copyText('cli', cliCommand, '已复制 CLI 安装与授权命令')}
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                {copiedId === 'cli' ? (
                  <Check className="h-4 w-4 text-[var(--ok)]" />
                ) : (
                  <Terminal className="h-4 w-4 text-[var(--ink-secondary)]" />
                )}
                复制 CLI 安装与授权命令
              </button>

              <a
                href="/skills/toolbay/SKILL.md"
                download="SKILL.md"
                className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
              >
                <Download className="h-4 w-4 text-[var(--ink-secondary)]" />
                下载 SKILL.md
              </a>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-5 py-4">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <KeyRound className="h-4 w-4 text-[var(--accent)]" />
                  <h3 className="t-heading">
                    凭证与访问密钥
                    {isLoggedIn && tokenCount !== null ? ` (${tokenCount})` : ''}
                  </h3>
                </div>
                <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                  需要用于自动化发布或限定单个应用的授权密钥？前往工作台统一管理。
                </p>
              </div>

              <button
                type="button"
                onClick={() => {
                  if (!isLoggedIn) {
                    onNeedLogin();
                    return;
                  }
                  onOpenTokens();
                }}
                className="t-sm inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2 font-medium text-[var(--ink-primary)] transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
              >
                <span>{isLoggedIn ? '前往授权密钥中心' : '登录后管理授权密钥'}</span>
                <ArrowRight className="h-4 w-4 text-[var(--ink-secondary)]" />
              </button>
            </div>

            <div className="overflow-hidden rounded-xl border border-[var(--border-hairline)]">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-3">
                <span className="t-sm t-mono font-semibold text-[var(--ink-primary)]">
                  skills/toolbay/SKILL.md
                </span>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    disabled={skillLoading || !skillMarkdown}
                    onClick={() => void copyText('skill-body', skillMarkdown, '已复制 SKILL.md 正文')}
                    className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)] hover:underline disabled:opacity-40"
                  >
                    {copiedId === 'skill-body' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                    {copiedId === 'skill-body' ? '已复制' : '复制正文'}
                  </button>
                  <a
                    href="/skills/toolbay/SKILL.md"
                    target="_blank"
                    rel="noreferrer"
                    className="t-sm inline-flex items-center gap-1 font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]"
                  >
                    原始文件 <ExternalLink className="h-3.5 w-3.5" />
                  </a>
                </div>
              </div>

              <pre className="t-sm t-mono overflow-x-auto whitespace-pre-wrap break-words bg-[var(--bg-canvas)]/55 p-5 leading-relaxed text-[var(--ink-primary)]">
                {skillLoading ? '正在加载 SKILL.md...' : skillMarkdown}
              </pre>
            </div>
          </div>
        )}
      </section>
    </div>
  );
};
