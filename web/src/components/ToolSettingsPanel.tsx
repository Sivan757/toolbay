import React from 'react';
import { Lock } from 'lucide-react';

import { ConfirmDialog } from './ConfirmDialog';
import { useToolSettingsPanelController } from './settings/useToolSettingsPanelController';
import type { ToolSettingsPanelProps } from './settings/useToolSettingsPanelController';
import { ToolSettingsSidebar } from './settings/ToolSettingsSidebar';

export const ToolSettingsPanel: React.FC<ToolSettingsPanelProps> = (props) => {
  const ctrl = useToolSettingsPanelController(props);
  const { tool, isAdmin, editName, setEditName, editSlug, setEditSlug, renamingSlug, handleRenameSlug, editDesc, setEditDesc, editCat, setEditCat, editVis, setEditVis, editStrict, setEditStrict, editCDN, setEditCDN, editCrossOriginIsolated, setEditCrossOriginIsolated, editReadOnly, setEditReadOnly, editKVReadOnly, setEditKVReadOnly, editAllowRemix, setEditAllowRemix, editAllowIndex, setEditAllowIndex, editProxyAllowGitHub, setEditProxyAllowGitHub, editPinned, setEditPinned, editPasscode, setEditPasscode, clearPasscode, setClearPasscode, saving, confirmDeleteOpen, setConfirmDeleteOpen, deleteForce, setDeleteForce, deleting, handleSaveSettings, handleDelete } = ctrl;
  return (
    <div className="tb-animate-slide-up mx-auto grid max-w-5xl grid-cols-1 gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[1.6fr_1fr]">
      <form
        onSubmit={handleSaveSettings}
        className="space-y-5 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6"
      >
        <h2 className="t-heading">基本设置与内网安全</h2>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
              工具名称
            </label>
            <input
              value={editName}
              onChange={(e) => setEditName(e.target.value)}
              className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
            />
          </div>
          <div>
            <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
              分类
            </label>
            <input
              value={editCat}
              onChange={(e) => setEditCat(e.target.value)}
              className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
            />
          </div>
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            访问路径（Slug，修改后旧直链自动 301 重定向且数据 100% 保留）
          </label>
          <div className="flex items-center gap-2">
            <input
              value={editSlug}
              onChange={(e) => setEditSlug(e.target.value)}
              placeholder="小写字母、数字和连字符"
              className="t-body t-mono min-w-0 flex-1 rounded-lg border border-[var(--border-hairline)] px-3 py-2"
            />
            <button
              type="button"
              disabled={renamingSlug || !editSlug.trim() || editSlug.trim().toLowerCase() === tool.slug}
              onClick={() => void handleRenameSlug()}
              className="t-sm shrink-0 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3.5 py-2 font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--bg-subtle)] disabled:opacity-45"
            >
              {renamingSlug ? '修改中...' : '修改路径'}
            </button>
          </div>
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            工具简介
          </label>
          <input
            value={editDesc}
            onChange={(e) => setEditDesc(e.target.value)}
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] px-3 py-2"
          />
        </div>

        <div>
          <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
            可见范围
          </label>
          <select
            value={editVis}
            onChange={(e) => setEditVis(e.target.value as 'public' | 'private')}
            className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2"
          >
            <option value="public">公开（展示在工具广场）</option>
            <option value="private">私密（仅直链可访问）</option>
          </select>
        </div>

        <div className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-canvas)] p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Lock className="h-4 w-4 text-[var(--ink-secondary)]" />
              <span className="t-sm font-medium text-[var(--ink-primary)]">访问口令保护</span>
            </div>
            <span
              className={`t-sm font-medium ${
                tool.has_passcode ? 'text-[var(--accent)]' : 'text-[var(--ink-muted)]'
              }`}
            >
              {tool.has_passcode ? '已开启口令保护' : '未设置口令'}
            </span>
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-2.5">
            <input
              type="text"
              disabled={clearPasscode}
              maxLength={32}
              value={clearPasscode ? '' : editPasscode}
              onChange={(e) => setEditPasscode(e.target.value)}
              placeholder={
                clearPasscode
                  ? '保存后将清除现有口令'
                  : tool.has_passcode
                    ? '输入 4-32 位新口令（留空保持不变）'
                    : '输入 4-32 位口令（可选）'
              }
              className="t-body min-w-[220px] flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 disabled:bg-[var(--bg-subtle)]"
            />
            {tool.has_passcode && (
              <button
                type="button"
                onClick={() => {
                  setClearPasscode((v) => !v);
                  setEditPasscode('');
                }}
                className={`t-sm rounded-lg border px-3 py-2 font-medium transition-colors ease-studio ${
                  clearPasscode
                    ? 'border-[var(--danger)]/40 bg-[var(--danger)]/8 text-[var(--danger)]'
                    : 'border-[var(--border-hairline)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]'
                }`}
              >
                {clearPasscode ? '已标记清除（点击撤销）' : '清除口令'}
              </button>
            )}
          </div>
          <p className="t-sm mt-2 text-[var(--ink-muted)]">
            设置口令后，访问者需输入正确口令才可进入；广场缩略图也会自动隐藏界面细节。
          </p>
        </div>

        <div className="space-y-3 border-t border-[var(--border-hairline)] pt-4">
          <label
            className={`t-body flex items-center justify-between gap-4 ${
              isAdmin ? '' : 'text-[var(--ink-muted)]'
            }`}
          >
            <span>
              严格 CSP 防外泄（阻止脚本访问外部接口）
              {!isAdmin && (
                <span className="t-sm ml-1.5 text-[var(--ink-muted)]">· 仅管理员可修改</span>
              )}
            </span>
            <input
              type="checkbox"
              checked={editStrict}
              disabled={!isAdmin}
              onChange={(e) => setEditStrict(e.target.checked)}
            />
          </label>
          <label className="t-body flex items-center justify-between gap-4">
            <span>允许加载 HTTPS 外部静态脚本与样式</span>
            <input
              type="checkbox"
              checked={editCDN}
              onChange={(e) => setEditCDN(e.target.checked)}
            />
          </label>
          <div className="space-y-1">
            <label className="t-body flex items-center justify-between gap-4">
              <span>多线程性能模式（WebAssembly）</span>
              <input
                type="checkbox"
                checked={editCrossOriginIsolated}
                onChange={(e) => setEditCrossOriginIsolated(e.target.checked)}
              />
            </label>
            <p className="t-sm text-[var(--ink-muted)]">
              开启后会下发 COOP/COEP 跨源隔离响应头以启用高性能多线程计算；若影响内嵌预览或部分外部资源加载，建议改为独立标签页打开。
            </p>
          </div>
          <label className="t-body flex items-center justify-between gap-4">
            <span>只读归档模式（锁定线上数据禁止写入）</span>
            <input
              type="checkbox"
              checked={editReadOnly}
              onChange={(e) => setEditReadOnly(e.target.checked)}
            />
          </label>
          <label className="t-body flex items-center justify-between gap-4">
            <span>公开访问时 KV 设为只读（访客只读，仅作者管理台或授权令牌可更新）</span>
            <input
              type="checkbox"
              checked={editKVReadOnly}
              onChange={(e) => setEditKVReadOnly(e.target.checked)}
            />
          </label>
          <label className="t-body flex items-center justify-between gap-4">
            <span>允许其他用户复刻此应用源码（默认关闭，仅公开或退场阶段可复刻）</span>
            <input
              type="checkbox"
              checked={editAllowRemix}
              onChange={(e) => setEditAllowRemix(e.target.checked)}
            />
          </label>
          <label className="t-body flex items-center justify-between gap-4">
            <span>允许搜索引擎收录（仅对公开、无访问密码且正常运行中的应用生效）</span>
            <input
              type="checkbox"
              checked={editAllowIndex}
              onChange={(e) => setEditAllowIndex(e.target.checked)}
            />
          </label>
          <label className="t-body flex items-center justify-between gap-4">
            <span>允许 GitHub 公开仓库元数据缓存代理（仅放行 api.github.com/repos/* 只读查询）</span>
            <input
              type="checkbox"
              checked={editProxyAllowGitHub}
              onChange={(e) => setEditProxyAllowGitHub(e.target.checked)}
            />
          </label>
          {isAdmin && (
            <label className="t-body flex items-center justify-between gap-4">
              <span>置顶到微应用广场首位（管理员）</span>
              <input
                type="checkbox"
                checked={editPinned}
                onChange={(e) => setEditPinned(e.target.checked)}
              />
            </label>
          )}
        </div>

        <button
          type="submit"
          disabled={saving}
          className="t-sm rounded-lg bg-[var(--ink-primary)] px-5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
        >
          {saving ? '保存中...' : '保存设置'}
        </button>
      </form>

      <ToolSettingsSidebar ctrl={ctrl} />

      <ConfirmDialog
        open={confirmDeleteOpen}
        title={deleteForce ? `强制删除「${tool.name}」` : `删除「${tool.name}」`}
        description={
          deleteForce
            ? '管理员强制删除将跳过下线冷静期并立即永久删除全部历史版本与线上数据记录。确定继续吗？'
            : '删除后无法恢复，包括全部历史版本与线上数据记录。确定继续吗？'
        }
        confirmLabel={deleteForce ? '确认强制删除' : '确认删除'}
        danger
        loading={deleting}
        onCancel={() => {
          setConfirmDeleteOpen(false);
          setDeleteForce(false);
        }}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
};
