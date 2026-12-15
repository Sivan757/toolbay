import React, { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  Building2,
  Check,
  ChevronDown,
  Loader2,
  Plus,
  Settings,
  ShieldCheck,
  User,
  Users,
  X,
} from 'lucide-react';
import { api } from '../api';
import type { WorkspaceDTO, WorkspaceRole } from '../types';
import { useToast } from './Toast';

interface WorkspaceSwitcherProps {
  workspaces: WorkspaceDTO[];
  activeWorkspace: WorkspaceDTO | null;
  onSelect: (workspaceId: string) => void;
  onCreated?: (workspace: WorkspaceDTO) => void | Promise<void>;
  onOpenSettings?: () => void;
  compact?: boolean;
  align?: 'left' | 'right';
}

export const WORKSPACE_ROLE_LABELS: Record<WorkspaceRole, string> = {
  owner: '所有者',
  admin: '管理员',
  developer: '开发者',
  viewer: '只读成员',
};

function slugifyWorkspace(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
}

function WorkspaceKindIcon({
  workspace,
  className = 'h-4 w-4',
}: {
  workspace: WorkspaceDTO;
  className?: string;
}) {
  if (workspace.is_system) {
    return <ShieldCheck className={`${className} text-[var(--coral)]`} />;
  }
  if (workspace.kind === 'personal') {
    return <User className={`${className} text-[var(--accent)]`} />;
  }
  return <Users className={`${className} text-[var(--ok)]`} />;
}

export const WorkspaceSwitcher: React.FC<WorkspaceSwitcherProps> = ({
  workspaces,
  activeWorkspace,
  onSelect,
  onCreated,
  onOpenSettings,
  compact = false,
  align = 'left',
}) => {
  const { notify } = useToast();
  const [open, setOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState('');
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDocClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onDocClick);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const { personalList, teamList } = useMemo(() => {
    const personal: WorkspaceDTO[] = [];
    const team: WorkspaceDTO[] = [];
    for (const ws of workspaces) {
      if (ws.kind === 'personal') personal.push(ws);
      else team.push(ws);
    }
    return { personalList: personal, teamList: team };
  }, [workspaces]);

  const openCreateDialog = () => {
    setOpen(false);
    setName('');
    setSlug('');
    setSlugTouched(false);
    setDescription('');
    setFormError('');
    setCreateOpen(true);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    const trimmedName = name.trim();
    const trimmedSlug = slug.trim().toLowerCase();
    if (!trimmedName) {
      setFormError('请输入工作空间名称');
      return;
    }
    if (!/^[a-z0-9][a-z0-9-]{1,63}$/.test(trimmedSlug)) {
      setFormError('空间标识需为 2-64 位小写字母、数字或连字符，且以字母或数字开头');
      return;
    }

    setSubmitting(true);
    try {
      const res = await api.createWorkspace({
        name: trimmedName,
        slug: trimmedSlug,
        description: description.trim(),
      });
      notify(`已创建团队工作空间「${res.workspace.name}」`, 'success');
      setCreateOpen(false);
      onSelect(res.workspace.id);
      await onCreated?.(res.workspace);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '创建工作空间失败');
    } finally {
      setSubmitting(false);
    }
  };

  const displayWorkspace = activeWorkspace || workspaces[0] || null;
  const activeRoleLabel = displayWorkspace?.my_role
    ? WORKSPACE_ROLE_LABELS[displayWorkspace.my_role]
    : '';

  const renderWorkspaceItem = (ws: WorkspaceDTO) => {
    const isActive = displayWorkspace?.id === ws.id;
    const roleLabel = ws.my_role ? WORKSPACE_ROLE_LABELS[ws.my_role] : '';
    return (
      <button
        key={ws.id}
        type="button"
        onClick={() => {
          onSelect(ws.id);
          setOpen(false);
        }}
        className={`flex w-full items-center justify-between gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors ease-studio ${
          isActive
            ? 'bg-[var(--accent-soft)] text-[var(--ink-primary)]'
            : 'text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
        }`}
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)]">
            <WorkspaceKindIcon workspace={ws} className="h-3.5 w-3.5" />
          </span>
          <div className="min-w-0">
            <div className="t-sm truncate font-medium text-[var(--ink-primary)]">{ws.name}</div>
            <div className="t-sm flex items-center gap-1.5 truncate text-[var(--ink-muted)]">
              <span className="t-mono truncate">{ws.slug}</span>
              {roleLabel && <span>· {roleLabel}</span>}
              {typeof ws.tool_count === 'number' && (
                <span className="t-num">· {ws.tool_count} 应用</span>
              )}
            </div>
          </div>
        </div>
        {isActive && <Check className="h-4 w-4 shrink-0 text-[var(--accent)]" />}
      </button>
    );
  };

  return (
    <>
      <div ref={containerRef} className="relative min-w-0">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          aria-haspopup="listbox"
          title={
            displayWorkspace
              ? `当前工作空间：${displayWorkspace.name} (${displayWorkspace.slug})`
              : '选择工作空间'
          }
          className={`inline-flex max-w-full items-center gap-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] text-left transition-colors ease-studio hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]/60 ${
            compact ? 'px-2.5 py-1.5' : 'px-3 py-2'
          }`}
        >
          <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md bg-[var(--bg-canvas)]">
            {displayWorkspace ? (
              <WorkspaceKindIcon workspace={displayWorkspace} className="h-3.5 w-3.5" />
            ) : (
              <Building2 className="h-3.5 w-3.5 text-[var(--ink-muted)]" />
            )}
          </span>
          <span
            className={`t-sm truncate font-medium text-[var(--ink-primary)] ${
              compact ? 'max-w-[96px] sm:max-w-[148px]' : 'max-w-[160px] sm:max-w-[220px]'
            }`}
          >
            {displayWorkspace ? displayWorkspace.name : '默认空间'}
          </span>
          {!compact && displayWorkspace && (
            <span className="t-sm hidden shrink-0 rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.2 text-[var(--ink-secondary)] sm:inline">
              {displayWorkspace.is_system
                ? '官方'
                : displayWorkspace.kind === 'personal'
                  ? '个人'
                  : activeRoleLabel || '团队'}
            </span>
          )}
          <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)]" />
        </button>

        {open && (
          <div
            className={`tb-animate-slide-up absolute top-full z-40 mt-2 w-[280px] max-w-[calc(100vw-2rem)] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-2 shadow-xl ${
              align === 'right' ? 'right-0' : 'left-0'
            }`}
          >
            <div className="flex items-center justify-between px-2.5 py-1.5">
              <span className="t-sm font-semibold text-[var(--ink-secondary)]">工作空间</span>
              <span className="t-sm t-num text-[var(--ink-muted)]">
                共 {workspaces.length} 个
              </span>
            </div>

            <div className="max-h-72 space-y-2 overflow-y-auto py-1">
              {personalList.length > 0 && (
                <div>
                  <div className="t-sm px-2.5 pb-1 text-[var(--ink-muted)]">个人空间</div>
                  <div className="space-y-0.5">{personalList.map(renderWorkspaceItem)}</div>
                </div>
              )}

              {teamList.length > 0 && (
                <div>
                  <div className="t-sm px-2.5 pb-1 text-[var(--ink-muted)]">团队与官方空间</div>
                  <div className="space-y-0.5">{teamList.map(renderWorkspaceItem)}</div>
                </div>
              )}

              {workspaces.length === 0 && (
                <div className="t-sm px-3 py-4 text-center text-[var(--ink-muted)]">
                  暂无可用工作空间
                </div>
              )}
            </div>

            <div className="mt-1.5 space-y-0.5 border-t border-[var(--border-hairline)] pt-1.5">
              {onOpenSettings && displayWorkspace && (
                <button
                  type="button"
                  onClick={() => {
                    setOpen(false);
                    onOpenSettings();
                  }}
                  className="t-sm flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                >
                  <Settings className="h-4 w-4" />
                  <span>管理空间与成员</span>
                </button>
              )}
              <button
                type="button"
                onClick={openCreateDialog}
                className="t-sm flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left font-medium text-[var(--accent)] transition-colors ease-studio hover:bg-[var(--accent-soft)]"
              >
                <Plus className="h-4 w-4" />
                <span>新建团队工作空间</span>
              </button>
            </div>
          </div>
        )}
      </div>

      {createOpen &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            onClick={() => setCreateOpen(false)}
            className="tb-animate-fade-in fixed inset-0 z-[95] flex items-center justify-center bg-black/35 p-4 backdrop-blur-[2px]"
          >
            <form
              onClick={(e) => e.stopPropagation()}
              onSubmit={handleCreate}
              className="tb-animate-dialog-in w-full max-w-md rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 shadow-2xl"
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="t-heading">新建团队工作空间</h2>
                  <p className="t-sm mt-1 text-[var(--ink-secondary)]">
                    与团队成员协作发布微应用，并共享工作空间级通知通道
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  aria-label="关闭"
                  className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="mt-5 space-y-4">
                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    空间名称
                  </label>
                  <input
                    required
                    value={name}
                    onChange={(e) => {
                      const val = e.target.value;
                      setName(val);
                      if (!slugTouched) {
                        const auto = slugifyWorkspace(val);
                        if (auto) setSlug(auto);
                      }
                    }}
                    placeholder="例如：产品研发组"
                    className="t-body w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>

                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    空间标识（Slug）
                  </label>
                  <input
                    required
                    value={slug}
                    onChange={(e) => {
                      setSlugTouched(true);
                      setSlug(e.target.value.toLowerCase());
                    }}
                    placeholder="例如：product-team"
                    pattern="^[a-z0-9][a-z0-9-]{1,63}$"
                    spellCheck={false}
                    className="t-body t-mono w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                  <p className="t-sm mt-1 text-[var(--ink-muted)]">
                    2-64 位小写字母、数字或连字符，创建后用于 CLI `--workspace` 定位
                  </p>
                </div>

                <div>
                  <label className="t-sm mb-1.5 block font-medium text-[var(--ink-primary)]">
                    空间简介（可选）
                  </label>
                  <textarea
                    rows={2}
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="说明这个团队空间承载的业务或协作范围"
                    className="t-body w-full rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>

                {formError && (
                  <div className="t-sm rounded-xl border border-[var(--danger)]/30 bg-[var(--danger)]/5 px-3 py-2 text-[var(--danger)]">
                    {formError}
                  </div>
                )}
              </div>

              <div className="mt-6 flex items-center justify-end gap-2.5">
                <button
                  type="button"
                  disabled={submitting}
                  onClick={() => setCreateOpen(false)}
                  className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="t-sm inline-flex items-center gap-1.5 rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
                >
                  {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
                  <span>{submitting ? '创建中...' : '创建工作空间'}</span>
                </button>
              </div>
            </form>
          </div>,
          document.body
        )}
    </>
  );
};
