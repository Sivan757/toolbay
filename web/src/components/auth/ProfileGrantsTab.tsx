import React, { useEffect, useState } from 'react';
import { AppWindow, Loader2, Trash2 } from 'lucide-react';
import { api, buildToolThumbnailURL } from '../../api';
import type { VisitorGrantDTO } from '../../types';
import { useToast } from '../Toast';

function formatLastUsed(raw: string): string {
  if (!raw) return '暂未记录';
  const ts = Date.parse(raw.includes('T') ? raw : raw.replace(' ', 'T'));
  if (Number.isNaN(ts)) return raw.slice(0, 10);
  const diffMin = Math.floor((Date.now() - ts) / 60000);
  if (diffMin < 1) return '刚刚使用';
  if (diffMin < 60) return `${diffMin} 分钟前`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr} 小时前`;
  const d = new Date(ts);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

export const ProfileGrantsTab: React.FC = () => {
  const { notify } = useToast();
  const [grants, setGrants] = useState<VisitorGrantDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [revokingSlug, setRevokingSlug] = useState('');
  const [thumbFailedMap, setThumbFailedMap] = useState<Record<string, boolean>>({});

  const loadGrants = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listVisitorGrants();
      setGrants(res.items || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载已授权应用失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadGrants();
  }, []);

  const handleRevoke = async (item: VisitorGrantDTO) => {
    const target = item.slug || item.tool_id;
    setRevokingSlug(target);
    try {
      await api.revokeVisitorGrant(target);
      setGrants((prev) => prev.filter((g) => g.tool_id !== item.tool_id));
      notify(`已撤销对「${item.tool_name || item.slug}」的授权`, 'info');
    } catch (err) {
      notify(err instanceof Error ? err.message : '撤销授权失败', 'error');
    } finally {
      setRevokingSlug('');
    }
  };

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center py-12 text-[var(--ink-muted)]">
        <Loader2 className="h-5 w-5 animate-spin" />
        <p className="t-sm mt-2.5">正在读取已授权应用...</p>
      </div>
    );
  }

  if (error) {
    return (
      <div className="rounded-xl border border-[var(--danger)]/25 bg-[var(--danger)]/6 p-4 text-center">
        <p className="t-sm text-[var(--danger)]">{error}</p>
        <button
          type="button"
          onClick={() => void loadGrants()}
          className="t-sm mt-3 rounded-lg border border-[#E8E4DC] bg-white px-3.5 py-1.5 font-medium text-[#171615] hover:bg-[var(--bg-subtle)]"
        >
          重新加载
        </button>
      </div>
    );
  }

  if (grants.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-[#E8E4DC] bg-[#FAF8F5] px-6 py-12 text-center">
        <div className="flex h-11 w-11 items-center justify-center rounded-2xl border border-[#E8E4DC] bg-white text-[var(--ink-muted)]">
          <AppWindow className="h-5 w-5" />
        </div>
        <p className="t-body mt-3 font-medium text-[#171615]">暂无已授权的微应用</p>
        <p className="t-sm mt-1 max-w-xs text-[var(--ink-muted)]">
          当你使用兔贝账号登录微应用并选择记住授权后，可在这里随时查看或撤销。
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <p className="t-sm text-[var(--ink-muted)]">
        撤销后，下次进入该应用时需要重新确认授权。
      </p>
      <ul className="space-y-2.5">
        {grants.map((item) => {
          const target = item.slug || item.tool_id;
          const sharesProfile = item.scopes.includes('profile');
          const showThumb =
            item.has_custom_thumbnail && item.thumbnail_tag && !thumbFailedMap[item.tool_id];
          const isRevoking = revokingSlug === target;

          return (
            <li
              key={item.tool_id}
              className="flex items-center justify-between gap-3 rounded-xl border border-[#E8E4DC] bg-[#FAF8F5] p-3"
            >
              <div className="flex min-w-0 flex-1 items-center gap-3">
                {showThumb ? (
                  <img
                    src={buildToolThumbnailURL(item.slug, item.thumbnail_tag)}
                    alt={item.tool_name || item.slug}
                    onError={() =>
                      setThumbFailedMap((prev) => ({ ...prev, [item.tool_id]: true }))
                    }
                    className="h-11 w-11 shrink-0 rounded-xl border border-[#E8E4DC] bg-white object-cover"
                  />
                ) : (
                  <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-[#E8E4DC] bg-white text-[15px] font-semibold text-[#171615]">
                    {(item.tool_name || item.slug || 'A').slice(0, 1).toUpperCase()}
                  </div>
                )}
                <div className="min-w-0 flex-1">
                  <div className="t-body truncate font-medium text-[#171615]">
                    {item.tool_name || item.slug}
                  </div>
                  <div className="t-sm mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[var(--ink-muted)]">
                    <span className="text-[var(--ink-secondary)]">
                      {sharesProfile ? '用户标识、昵称与头像' : '仅用户标识'}
                    </span>
                    <span aria-hidden="true">·</span>
                    <span>{formatLastUsed(item.last_used_at || item.created)}</span>
                  </div>
                </div>
              </div>

              <button
                type="button"
                disabled={isRevoking}
                onClick={() => void handleRevoke(item)}
                className="t-sm inline-flex shrink-0 items-center gap-1 rounded-lg border border-[#E8E4DC] bg-white px-2.5 py-1.5 font-medium text-[var(--danger)] transition-colors hover:border-[var(--danger)]/40 hover:bg-[var(--danger)]/6 disabled:opacity-50"
              >
                {isRevoking ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Trash2 className="h-3.5 w-3.5" />
                )}
                撤销授权
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
};
