import React from 'react';
import {
  BarChart3,
  Bell,
  Bot,
  Code2,
  Database,
  Eye,
  GitBranch,
  MessageSquare,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  Terminal,
  Workflow,
  X,
  Zap,
} from 'lucide-react';
import type { StudioWorkspaceTab, ToolItem } from '../../types';
import { ModalDialog } from '../ModalDialog';

export type WorkspaceNavItemId =
  | 'preview'
  | 'source'
  | 'versions'
  | 'data'
  | 'analytics'
  | 'feedback'
  | 'api'
  | 'functions'
  | 'workflows'
  | 'notifications'
  | 'jobs'
  | 'settings';

export interface WorkspaceNavItem {
  id: WorkspaceNavItemId;
  tab: StudioWorkspaceTab;
  label: string;
  icon: React.ReactNode;
  badge?: number;
  badgeTone?: 'neutral' | 'warn' | 'accent';
  warnDot?: boolean;
}

export interface WorkspaceNavGroup {
  id: string;
  label: string;
  items: WorkspaceNavItem[];
}

export function buildWorkspaceNavGroups(params: {
  versionsCount: number;
  openFeedbackCount: number;
  tool: ToolItem;
}): WorkspaceNavGroup[] {
  const { versionsCount, openFeedbackCount, tool } = params;
  const hasSettingsAlert =
    (tool.security_warning_count || 0) > 0 ||
    (tool.lifecycle_status && tool.lifecycle_status !== 'active');

  return [
    {
      id: 'run',
      label: '运行与发布',
      items: [
        { id: 'preview', tab: 'preview', label: '实时预览', icon: <Eye className="h-4 w-4 shrink-0" /> },
        { id: 'source', tab: 'preview', label: '源码热改', icon: <Code2 className="h-4 w-4 shrink-0" /> },
        {
          id: 'versions',
          tab: 'versions',
          label: '版本历史',
          icon: <GitBranch className="h-4 w-4 shrink-0" />,
          badge: versionsCount > 0 ? versionsCount : undefined,
          badgeTone: 'neutral',
        },
      ],
    },
    {
      id: 'data',
      label: '数据与洞察',
      items: [
        { id: 'data', tab: 'data', label: '数据与存储', icon: <Database className="h-4 w-4 shrink-0" /> },
        { id: 'analytics', tab: 'analytics', label: '访问分析', icon: <BarChart3 className="h-4 w-4 shrink-0" /> },
        {
          id: 'feedback',
          tab: 'feedback',
          label: '用户反馈',
          icon: <MessageSquare className="h-4 w-4 shrink-0" />,
          badge: openFeedbackCount > 0 ? openFeedbackCount : undefined,
          badgeTone: 'warn',
        },
      ],
    },
    {
      id: 'automation',
      label: '连接与自动化',
      items: [
        {
          id: 'api',
          tab: 'api',
          label: 'AI 接口契约',
          icon: <Bot className="h-4 w-4 shrink-0" />,
          badge: tool.api_action_count ? tool.api_action_count : undefined,
          badgeTone: 'accent',
        },
        { id: 'functions', tab: 'functions', label: '请求函数', icon: <Zap className="h-4 w-4 shrink-0" /> },
        { id: 'workflows', tab: 'workflows', label: '轻工作流', icon: <Workflow className="h-4 w-4 shrink-0" /> },
        { id: 'notifications', tab: 'notifications', label: '消息推送', icon: <Bell className="h-4 w-4 shrink-0" /> },
        { id: 'jobs', tab: 'jobs', label: '定时脚本', icon: <Terminal className="h-4 w-4 shrink-0" /> },
      ],
    },
    {
      id: 'config',
      label: '配置',
      items: [
        {
          id: 'settings',
          tab: 'settings',
          label: '应用设置',
          icon: <Settings className="h-4 w-4 shrink-0" />,
          warnDot: Boolean(hasSettingsAlert),
        },
      ],
    },
  ];
}

export function findActiveWorkspaceNavItem(
  groups: WorkspaceNavGroup[],
  activeId: WorkspaceNavItemId
): WorkspaceNavItem {
  for (const g of groups) {
    for (const item of g.items) {
      if (item.id === activeId) return item;
    }
  }
  return groups[0].items[0];
}

function getBadgeClass(tone: WorkspaceNavItem['badgeTone']) {
  if (tone === 'warn') return 'bg-[var(--amber-soft)] text-[var(--warn)]';
  if (tone === 'accent') return 'bg-[var(--accent-soft)] text-[var(--accent)]';
  return 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]';
}

interface ToolWorkspaceSidebarProps {
  groups: WorkspaceNavGroup[];
  activeId: WorkspaceNavItemId;
  collapsed: boolean;
  onToggleCollapse: () => void;
  onSelect: (item: WorkspaceNavItem) => void;
  onHoverItem?: (itemId: WorkspaceNavItemId) => void;
}

export const ToolWorkspaceSidebar: React.FC<ToolWorkspaceSidebarProps> = ({
  groups,
  activeId,
  collapsed,
  onToggleCollapse,
  onSelect,
  onHoverItem,
}) => {
  return (
    <aside
      aria-label="应用工作台导航"
      className={`sticky top-14 hidden h-[calc(100vh-56px)] shrink-0 flex-col border-r border-[var(--border-hairline)] bg-[var(--bg-surface)] transition-[width] duration-150 ease-studio lg:flex ${
        collapsed ? 'w-[60px]' : 'w-[220px]'
      }`}
    >
      <div className="flex-1 overflow-y-auto px-2 py-3 space-y-4">
        {groups.map((group) => (
          <div key={group.id}>
            {!collapsed && (
              <div className="t-sm px-2.5 pb-1.5 font-medium text-[var(--ink-muted)]">
                {group.label}
              </div>
            )}
            <div className="space-y-0.5">
              {group.items.map((item) => {
                const isActive = item.id === activeId;
                return (
                  <button
                    key={item.id}
                    type="button"
                    aria-current={isActive ? 'page' : undefined}
                    aria-label={item.label}
                    title={collapsed ? item.label : undefined}
                    onClick={() => onSelect(item)}
                    onMouseEnter={onHoverItem ? () => onHoverItem(item.id) : undefined}
                    onFocus={onHoverItem ? () => onHoverItem(item.id) : undefined}
                    className={`relative flex w-full items-center rounded-lg transition-colors ease-studio ${
                      collapsed ? 'justify-center px-0 py-2' : 'justify-between gap-2 px-2.5 py-2'
                    } ${
                      isActive
                        ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                        : 'text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      {item.icon}
                      {!collapsed && <span className="t-sm truncate">{item.label}</span>}
                    </span>

                    {!collapsed && item.badge !== undefined && (
                      <span
                        className={`t-sm t-num shrink-0 rounded-full px-1.5 py-0.2 font-medium ${getBadgeClass(item.badgeTone)}`}
                      >
                        {item.badge}
                      </span>
                    )}

                    {!collapsed && item.warnDot && (
                      <span
                        aria-hidden="true"
                        className="h-2 w-2 shrink-0 rounded-full bg-[var(--warn)]"
                      />
                    )}

                    {collapsed && (item.warnDot || (item.badge && item.badgeTone === 'warn')) && (
                      <span
                        aria-hidden="true"
                        className="absolute right-2 top-1.5 h-2 w-2 rounded-full bg-[var(--warn)]"
                      />
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        ))}
      </div>

      <div className="border-t border-[var(--border-hairline)] p-2">
        <button
          type="button"
          onClick={onToggleCollapse}
          aria-label={collapsed ? '展开侧栏' : '收起侧栏'}
          title={collapsed ? '展开侧栏' : '收起侧栏'}
          className={`t-sm flex w-full items-center rounded-lg px-2.5 py-2 text-[var(--ink-muted)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] ${
            collapsed ? 'justify-center' : 'gap-2'
          }`}
        >
          {collapsed ? (
            <PanelLeftOpen className="h-4 w-4 shrink-0" />
          ) : (
            <>
              <PanelLeftClose className="h-4 w-4 shrink-0" />
              <span>收起侧栏</span>
            </>
          )}
        </button>
      </div>
    </aside>
  );
};

interface ToolWorkspaceMobileDrawerProps {
  open: boolean;
  onClose: () => void;
  toolName: string;
  groups: WorkspaceNavGroup[];
  activeId: WorkspaceNavItemId;
  onSelect: (item: WorkspaceNavItem) => void;
}

export const ToolWorkspaceMobileDrawer: React.FC<ToolWorkspaceMobileDrawerProps> = ({
  open,
  onClose,
  toolName,
  groups,
  activeId,
  onSelect,
}) => {
  return (
    <ModalDialog
      open={open}
      onClose={onClose}
      lightDismiss
      ariaLabel={`${toolName} 功能导航`}
      className="w-[320px] max-w-[calc(100vw-2rem)]"
    >
      <div className="flex items-center justify-between border-b border-[var(--border-hairline)] px-4 py-3">
        <span className="t-heading truncate">{toolName}</span>
        <button
          type="button"
          onClick={onClose}
          aria-label="关闭导航"
          className="rounded-lg p-1 text-[var(--ink-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="max-h-[70vh] space-y-4 overflow-y-auto p-3">
        {groups.map((group) => (
          <div key={group.id}>
            <div className="t-sm px-2.5 pb-1.5 font-medium text-[var(--ink-muted)]">
              {group.label}
            </div>
            <div className="space-y-0.5">
              {group.items.map((item) => {
                const isActive = item.id === activeId;
                return (
                  <button
                    key={item.id}
                    type="button"
                    aria-current={isActive ? 'page' : undefined}
                    onClick={() => {
                      onSelect(item);
                      onClose();
                    }}
                    className={`flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2.5 text-left transition-colors ease-studio ${
                      isActive
                        ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                        : 'text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      {item.icon}
                      <span className="t-body truncate">{item.label}</span>
                    </span>
                    {item.badge !== undefined && (
                      <span
                        className={`t-sm t-num shrink-0 rounded-full px-2 py-0.2 font-medium ${getBadgeClass(item.badgeTone)}`}
                      >
                        {item.badge}
                      </span>
                    )}
                    {item.warnDot && (
                      <span
                        aria-hidden="true"
                        className="h-2 w-2 shrink-0 rounded-full bg-[var(--warn)]"
                      />
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        ))}
      </div>
    </ModalDialog>
  );
};
