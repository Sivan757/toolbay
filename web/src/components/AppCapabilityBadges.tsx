import React from 'react';
import { ArrowLeftRight, Eye, GitFork, Globe, Mic, Zap } from 'lucide-react';
import type { ToolItem } from '../types';

export interface CapabilityBadgeItem {
  key: 'isolated' | 'microphone' | 'proxy' | 'cdn' | 'readonly' | 'remix';
  label: string;
  title: string;
  className: string;
  icon: React.ReactNode;
}

export interface AppCapabilityBadgesProps {
  tool: Pick<
    ToolItem,
    'allow_external_cdn' | 'proxy_allow' | 'cross_origin_isolated' | 'allow_microphone' | 'data_readonly' | 'allow_remix'
  >;
  max?: number;
  includeRemix?: boolean;
  className?: string;
}

export function getAppCapabilityBadges(
  tool: AppCapabilityBadgesProps['tool'],
  opts?: { max?: number; includeRemix?: boolean }
): CapabilityBadgeItem[] {
  const items: CapabilityBadgeItem[] = [];

  if (tool.cross_origin_isolated) {
    items.push({
      key: 'isolated',
      label: '高性能模式',
      title: '该应用启用了高性能计算模式',
      className: 'bg-[var(--violet-soft)] text-[var(--violet)]',
      icon: <Zap className="h-3 w-3 shrink-0" />,
    });
  }
  if (tool.allow_microphone) {
    items.push({
      key: 'microphone',
      label: '语音录入',
      title: '该应用允许使用麦克风进行语音录入',
      className: 'bg-[var(--accent-soft)] text-[var(--accent)]',
      icon: <Mic className="h-3 w-3 shrink-0" />,
    });
  }
  if (tool.proxy_allow && tool.proxy_allow.length > 0) {
    items.push({
      key: 'proxy',
      label: '联网数据',
      title: '该应用通过平台安全通道读取公开数据',
      className: 'bg-[var(--accent-soft)] text-[var(--accent)]',
      icon: <ArrowLeftRight className="h-3 w-3 shrink-0" />,
    });
  }
  if (tool.data_readonly) {
    items.push({
      key: 'readonly',
      label: '只读',
      title: '当前为只读模式，数据不可修改',
      className: 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]',
      icon: <Eye className="h-3 w-3 shrink-0" />,
    });
  }
  if (tool.allow_external_cdn) {
    items.push({
      key: 'cdn',
      label: '含外部素材',
      title: '该应用会加载外部图片、字体或样式资源',
      className:
        'border border-[var(--border-hairline)] bg-[var(--bg-canvas)] text-[var(--ink-secondary)]',
      icon: <Globe className="h-3 w-3 shrink-0 text-[var(--ink-muted)]" />,
    });
  }
  if (opts?.includeRemix && tool.allow_remix) {
    items.push({
      key: 'remix',
      label: '可复制',
      title: '支持复制一份属于自己的版本进行调整',
      className: 'bg-[var(--mint-soft)] text-[var(--ok)]',
      icon: <GitFork className="h-3 w-3 shrink-0" />,
    });
  }

  const limit = opts?.max ?? 3;
  return limit > 0 ? items.slice(0, limit) : items;
}

export const AppCapabilityBadges: React.FC<AppCapabilityBadgesProps> = ({
  tool,
  max = 3,
  includeRemix = false,
  className = '',
}) => {
  const badges = getAppCapabilityBadges(tool, { max, includeRemix });
  if (badges.length === 0) return null;

  return (
    <>
      {badges.map((badge) => (
        <span
          key={badge.key}
          title={badge.title}
          className={`t-sm inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-0.5 font-medium ${badge.className} ${className}`.trim()}
        >
          {badge.icon}
          <span>{badge.label}</span>
        </span>
      ))}
    </>
  );
};
