import React, { useMemo, useState } from 'react';
import { ArrowUpRight, Building2, GitFork, Lock, Search, X } from 'lucide-react';
import { buildToolURL } from '../api';
import type { WorkspaceTab } from '../feedbackHelpers';
import type { PublicConfig, ToolItem } from '../types';
import {
  getCategoryBucket,
  getCategoryDisplayLabel,
  getCategoryPillClass,
  getOrderedFilterCategories,
} from '../categories';
import { BrandMark } from './BrandMark';
import { AppCapabilityBadges } from './AppCapabilityBadges';
import { AmbientDotGrid, BlurText, SpotlightCard, SpringTabs } from './motion';
import { ToolThumbnail } from './ToolThumbnail';

interface GalleryViewProps {
  config: PublicConfig | null;
  tools: ToolItem[];
  loading: boolean;
  onOpenToolDetail: (
    slug: string,
    tab?: WorkspaceTab,
    returnTo?: 'gallery' | 'console'
  ) => void;
  onRemixTool?: (slug: string) => void;
  onPrefetchWorkspace?: () => void;
}

export const GalleryView: React.FC<GalleryViewProps> = ({
  config,
  tools,
  loading,
  onOpenToolDetail,
  onRemixTool,
  onPrefetchWorkspace,
}) => {
  const [categoryFilter, setCategoryFilter] = useState('全部');
  const [search, setSearch] = useState('');

  const categories = useMemo(() => getOrderedFilterCategories(tools), [tools]);

  const filteredTools = useMemo(() => {
    const q = search.trim().toLowerCase();
    return tools.filter((t) => {
      if (categoryFilter !== '全部' && getCategoryBucket(t.category) !== categoryFilter) {
        return false;
      }
      if (!q) return true;
      return (
        t.name.toLowerCase().includes(q) ||
        t.slug.toLowerCase().includes(q) ||
        (t.owner_name || '').toLowerCase().includes(q) ||
        (t.workspace_name || '').toLowerCase().includes(q) ||
        t.description.toLowerCase().includes(q)
      );
    });
  }, [tools, categoryFilter, search]);

  return (
    <main className="relative overflow-hidden">
      <AmbientDotGrid />

      <div className="relative mx-auto min-h-[60vh] max-w-[1400px] px-4 py-8 sm:px-6 sm:py-10">
        <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border-hairline)] pb-6">
          <div>
            <BlurText text="兔贝微应用广场" as="h1" className="t-display" />
            <p className="t-body mt-1.5 text-[var(--ink-secondary)]">
              让 AI 帮你做个小工具，拖进来或一句话发布，立刻获得在线网址与数据收集表格
            </p>
          </div>

          <div className="flex w-full flex-wrap items-center gap-3 sm:w-auto">
            {categories.length > 1 && (
              <div className="tb-scroll-fade-x no-scrollbar max-w-full">
                <SpringTabs
                  layoutId="gallery-cat"
                  size="sm"
                  className="flex-nowrap whitespace-nowrap"
                  value={categoryFilter}
                  onChange={setCategoryFilter}
                  options={categories.map((cat) => ({ value: cat, label: cat }))}
                />
              </div>
            )}

            <div className="relative w-full sm:w-56">
              <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-[var(--ink-muted)]" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="搜索应用或空间..."
                aria-label="搜索应用或空间"
                className="t-sm w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] py-2 pl-9 pr-8 text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
              />
              {search && (
                <button
                  type="button"
                  aria-label="清空搜索"
                  onClick={() => setSearch('')}
                  className="absolute right-2.5 top-2 rounded p-0.5 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                >
                  <X className="h-4 w-4" />
                </button>
              )}
            </div>
          </div>
        </div>

        {loading ? (
          <div className="grid grid-cols-1 gap-6 pt-8 md:grid-cols-2 lg:grid-cols-3">
            {[1, 2, 3, 4, 5, 6].map((n) => (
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
              {categoryFilter !== '全部' || search
                ? '试试切换分类或清空搜索关键词，也可以直接拖入 AI 生成的网页文件发布新应用。'
                : '把 AI 做好的网页文件拖到这里，就能立刻生成可分享的在线应用。'}
            </p>
            {(categoryFilter !== '全部' || search) && (
              <button
                type="button"
                onClick={() => {
                  setCategoryFilter('全部');
                  setSearch('');
                }}
                className="t-sm mt-5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-4 py-2 font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
              >
                重置筛选
              </button>
            )}
          </div>
        ) : (
          <>
            {(categoryFilter !== '全部' || search.trim()) && (
              <p className="t-sm t-num pt-5 text-[var(--ink-muted)]">
                找到 {filteredTools.length} 个微应用
              </p>
            )}
            <div className="grid grid-cols-1 gap-6 pt-6 md:grid-cols-2 lg:grid-cols-3">
            {filteredTools.map((tool, index) => {
              const liveURL = buildToolURL(config, tool);
              const categoryLabel = getCategoryDisplayLabel(tool.category);
              const canRemix = Boolean(tool.allow_remix && !tool.has_passcode);
              const lifecycleLabel =
                tool.lifecycle_status === 'archived'
                  ? '已归档'
                  : tool.lifecycle_status === 'sunsetting'
                    ? '计划下线'
                    : tool.lifecycle_status === 'offline'
                      ? '已下线'
                      : null;
              const metaParts = [
                `v${tool.active_version}`,
                tool.owner_name || null,
                tool.views_7d && tool.views_7d > 0 ? `近7日 ${tool.views_7d} 浏览` : null,
                tool.can_manage ? `${tool.row_count || 0} 条记录` : null,
              ].filter(Boolean);

              return (
                <SpotlightCard key={tool.id} index={index}>
                  <ToolThumbnail
                    slug={tool.slug}
                    href={liveURL}
                    src={liveURL}
                    title={tool.name}
                    description={tool.description}
                    category={categoryLabel}
                    activeVersion={tool.active_version}
                    visibility={tool.visibility}
                    hasPasscode={tool.has_passcode}
                    thumbnailTag={tool.thumbnail_tag}
                    ogImageTag={tool.og_image_tag}
                    eager={index < 3}
                    priority={index === 0}
                  />

                  <div className="flex flex-1 flex-col p-5">
                    <div className="flex items-start justify-between gap-3">
                      <a
                        href={liveURL}
                        target="_blank"
                        rel="noreferrer"
                        className="t-heading flex min-w-0 items-center gap-1.5 text-left transition-colors ease-studio group-hover:text-[var(--accent)]"
                      >
                        <span className="truncate">{tool.name}</span>
                        {tool.has_passcode && (
                          <Lock
                            className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]"
                            aria-label="口令保护"
                          />
                        )}
                      </a>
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
                      {tool.description || '打开即可使用的轻量在线微应用'}
                    </p>

                    <div className="mt-3 flex flex-wrap items-center gap-1.5">
                      {tool.pinned && (
                        <span className="t-sm inline-flex items-center rounded-md bg-[var(--amber-soft)] px-2 py-0.5 font-semibold text-[var(--warn)]">
                          置顶
                        </span>
                      )}
                      <span
                        className={`t-sm inline-flex items-center rounded-md px-2 py-0.5 font-semibold ${getCategoryPillClass(categoryLabel)}`}
                      >
                        {categoryLabel}
                      </span>
                      {tool.workspace_name && (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-2 py-0.5 text-[var(--ink-secondary)]">
                          <Building2 className="h-3 w-3 text-[var(--ink-muted)]" />
                          {tool.workspace_name}
                        </span>
                      )}
                      {canRemix && (
                        <span className="t-sm inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                          可复制
                        </span>
                      )}
                      {lifecycleLabel && (
                        <span
                          className={`t-sm inline-flex items-center rounded-md px-2 py-0.5 font-semibold ${
                            tool.lifecycle_status === 'sunsetting'
                              ? 'bg-[var(--amber-soft)] text-[var(--warn)]'
                              : tool.lifecycle_status === 'offline'
                                ? 'bg-[var(--danger)]/10 text-[var(--danger)]'
                                : 'bg-[var(--bg-subtle)] text-[var(--ink-secondary)]'
                          }`}
                        >
                          {lifecycleLabel}
                        </span>
                      )}
                      {tool.visibility === 'private' && (
                        <span className="t-sm inline-flex items-center rounded-md bg-[var(--bg-subtle)] px-2 py-0.5 font-medium text-[var(--ink-secondary)]">
                          仅链接可见
                        </span>
                      )}
                      <AppCapabilityBadges tool={tool} max={2} includeRemix={false} />
                    </div>

                    <div className="t-sm t-num mt-auto flex items-center justify-between gap-2 pt-3.5 text-[var(--ink-muted)]">
                      <span className="min-w-0 truncate">{metaParts.join(' · ')}</span>
                      <div className="flex shrink-0 items-center gap-1">
                        {canRemix && onRemixTool && (
                          <button
                            type="button"
                            onClick={() => onRemixTool(tool.slug)}
                            className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]"
                          >
                            <GitFork className="h-3.5 w-3.5" />
                            复制一份
                          </button>
                        )}
                        {tool.can_manage && (
                          <button
                            type="button"
                            onMouseEnter={onPrefetchWorkspace}
                            onFocus={onPrefetchWorkspace}
                            onClick={() => onOpenToolDetail(tool.slug, 'preview', 'gallery')}
                            className="rounded-md bg-[var(--accent-soft)] px-2.5 py-0.5 font-medium text-[var(--accent)] transition-opacity ease-studio hover:opacity-90"
                          >
                            工作台
                          </button>
                        )}
                      </div>
                    </div>
                  </div>
                </SpotlightCard>
              );
            })}
            </div>
          </>
        )}
      </div>

      <footer className="border-t border-[var(--border-hairline)]">
        <div className="mx-auto flex max-w-[1400px] flex-wrap items-center justify-between gap-3 px-4 py-6 sm:px-6">
          <div className="flex items-center gap-2 text-[var(--ink-muted)]">
            <BrandMark size={20} />
            <p className="t-sm">兔贝 ToolBay · 轻量化微应用创意工坊</p>
          </div>
          <div className="t-sm flex flex-wrap items-center gap-4 text-[var(--ink-secondary)]">
            <a href="/explore" className="hover:text-[var(--ink-primary)] hover:underline">
              专题目录
            </a>
            <a
              href={buildToolURL(config, 'home')}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--ink-primary)] hover:underline"
            >
              官方首页
            </a>
            <a
              href={config ? buildToolURL(config, 'terms') : '/terms'}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--ink-primary)] hover:underline"
            >
              用户服务协议
            </a>
            <a
              href={config ? buildToolURL(config, 'privacy') : '/privacy'}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--ink-primary)] hover:underline"
            >
              隐私保护政策
            </a>
          </div>
        </div>
      </footer>
    </main>
  );
};
