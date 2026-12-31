import React from 'react';
import { Link2, Lock } from 'lucide-react';

import { CategoryPicker } from './CategoryPicker';
import { ConfirmDialog } from './ConfirmDialog';
import { useToolSettingsPanelController } from './settings/useToolSettingsPanelController';
import type { ToolSettingsPanelProps } from './settings/useToolSettingsPanelController';
import { ToolSettingsSidebar } from './settings/ToolSettingsSidebar';

interface SettingsSwitchRowProps {
  label: string;
  description?: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}

const SettingsSwitchRow: React.FC<SettingsSwitchRowProps> = ({
  label,
  description,
  checked,
  disabled = false,
  onChange,
}) => (
  <div className="flex items-start justify-between gap-4 py-1">
    <div className="min-w-0">
      <div
        className={`t-body font-medium ${
          disabled ? 'text-[var(--ink-muted)]' : 'text-[var(--ink-primary)]'
        }`}
      >
        {label}
      </div>
      {description && (
        <p className="t-sm mt-0.5 text-[var(--ink-muted)]">{description}</p>
      )}
    </div>
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="tb-switch mt-0.5"
    >
      <span className="tb-switch-thumb" />
    </button>
  </div>
);

export const ToolSettingsPanel: React.FC<ToolSettingsPanelProps> = (props) => {
  const ctrl = useToolSettingsPanelController(props);
  const {
    tool,
    isAdmin,
    editName,
    setEditName,
    editSlug,
    setEditSlug,
    renamingSlug,
    handleRenameSlug,
    editDesc,
    setEditDesc,
    editCat,
    setEditCat,
    editVis,
    setEditVis,
    editStrict,
    setEditStrict,
    editCDN,
    setEditCDN,
    editCrossOriginIsolated,
    setEditCrossOriginIsolated,
    editReadOnly,
    setEditReadOnly,
    editKVReadOnly,
    setEditKVReadOnly,
    editAllowRemix,
    setEditAllowRemix,
    editAllowIndex,
    setEditAllowIndex,
    editProxyAllowGitHub,
    setEditProxyAllowGitHub,
    editPinned,
    setEditPinned,
    editPasscode,
    setEditPasscode,
    clearPasscode,
    setClearPasscode,
    saving,
    confirmDeleteOpen,
    setConfirmDeleteOpen,
    deleteForce,
    setDeleteForce,
    deleting,
    handleSaveSettings,
    handleDelete,
  } = ctrl;

  const isDirty =
    editName !== tool.name ||
    editDesc !== (tool.description || '') ||
    editCat !== (tool.category || editCat) ||
    editVis !== tool.visibility ||
    editStrict !== Boolean(tool.strict_csp) ||
    editCDN !== Boolean(tool.allow_external_cdn) ||
    editCrossOriginIsolated !== Boolean(tool.cross_origin_isolated) ||
    editReadOnly !== Boolean(tool.data_readonly) ||
    editKVReadOnly !== Boolean(tool.kv_readonly) ||
    editAllowRemix !== Boolean(tool.allow_remix) ||
    editAllowIndex !== (tool.allow_index ?? true) ||
    editProxyAllowGitHub !== Boolean(tool.proxy_allow?.length) ||
    editPinned !== Boolean(tool.pinned) ||
    Boolean(editPasscode) ||
    clearPasscode;

  return (
    <div className="tb-animate-slide-up mx-auto grid max-w-5xl grid-cols-1 gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[1.6fr_1fr]">
      <div className="space-y-6">
        <form
          onSubmit={handleSaveSettings}
          className="space-y-6 rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6"
        >
          {/* Section 1: Basic Info & Access */}
          <section className="space-y-4">
            <div className="border-b border-[var(--border-hairline)] pb-3">
              <h2 className="t-heading">基础信息与访问控制</h2>
              <p className="t-sm mt-0.5 text-[var(--ink-muted)]">
                配置应用在广场与分享卡片中的展示方式及访客准入规则
              </p>
            </div>

            <div className="space-y-4">
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  工具名称
                </label>
                <input
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  分类
                </label>
                <CategoryPicker value={editCat} onChange={setEditCat} />
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  工具简介
                </label>
                <input
                  value={editDesc}
                  onChange={(e) => setEditDesc(e.target.value)}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                />
              </div>
              <div>
                <label className="t-sm mb-1.5 block font-medium text-[var(--ink-secondary)]">
                  可见范围
                </label>
                <select
                  value={editVis}
                  onChange={(e) => setEditVis(e.target.value as 'public' | 'private')}
                  className="t-body w-full rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 focus:border-[var(--accent)] focus:outline-none"
                >
                  <option value="public">公开（展示在工具广场）</option>
                  <option value="private">私密（仅直链可访问）</option>
                </select>
              </div>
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
                  className="t-body min-w-[200px] flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-2 disabled:bg-[var(--bg-subtle)] focus:border-[var(--accent)] focus:outline-none"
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
          </section>

          {/* Section 2: Collaboration & Data */}
          <section className="space-y-3 border-t border-[var(--border-hairline)] pt-5">
            <h3 className="t-heading">协作与内容权限</h3>
            <div className="divide-y divide-[var(--border-hairline)]">
              <SettingsSwitchRow
                label="允许其他用户复刻"
                description="允许开发者复制前端代码包到自己空间，不包含任何私有数据"
                checked={editAllowRemix}
                onChange={setEditAllowRemix}
              />
              <SettingsSwitchRow
                label="允许搜索引擎收录"
                description="仅对公开且未设口令的应用生效"
                checked={editAllowIndex}
                onChange={setEditAllowIndex}
              />
              <SettingsSwitchRow
                label="只读模式"
                description="暂停所有数据表与配置写入，保留正常浏览"
                checked={editReadOnly}
                onChange={setEditReadOnly}
              />
              <SettingsSwitchRow
                label="访客只读配置数据"
                description="仅作者或授权令牌可以修改配置项"
                checked={editKVReadOnly}
                onChange={setEditKVReadOnly}
              />
              {isAdmin && (
                <SettingsSwitchRow
                  label="置顶到广场"
                  description="在微应用广场顶部优先展示"
                  checked={editPinned}
                  onChange={setEditPinned}
                />
              )}
            </div>
          </section>

          {/* Section 3: Advanced Runtime */}
          <section className="space-y-3 border-t border-[var(--border-hairline)] pt-5">
            <h3 className="t-heading">高级运行能力</h3>
            <div className="divide-y divide-[var(--border-hairline)]">
              <SettingsSwitchRow
                label="允许加载外部脚本与样式"
                description="应用需要引用外部字体、图片或前端资源时开启"
                checked={editCDN}
                onChange={setEditCDN}
              />
              <SettingsSwitchRow
                label="允许读取 GitHub 公开仓库信息"
                description="通过平台安全通道缓存读取公开仓库元数据"
                checked={editProxyAllowGitHub}
                onChange={setEditProxyAllowGitHub}
              />
              <SettingsSwitchRow
                label="多线程计算模式"
                description="开启后支持高性能计算，但可能影响内嵌预览或部分外部资源加载，建议独立标签页打开"
                checked={editCrossOriginIsolated}
                onChange={setEditCrossOriginIsolated}
              />
              <SettingsSwitchRow
                label={isAdmin ? '限制脚本访问外部接口' : '限制脚本访问外部接口 · 仅管理员'}
                description="启用更严格的网络隔离保护"
                checked={editStrict}
                disabled={!isAdmin}
                onChange={setEditStrict}
              />
            </div>
          </section>

          <div className="flex flex-wrap items-center gap-3 border-t border-[var(--border-hairline)] pt-5">
            <button
              type="submit"
              disabled={saving}
              className="t-sm rounded-lg bg-[var(--ink-primary)] px-5 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90 disabled:opacity-50"
            >
              {saving ? '保存中...' : '保存设置'}
            </button>
            {isDirty && (
              <span className="t-sm font-medium text-[var(--warn)]">有未保存的更改</span>
            )}
          </div>
        </form>

        {/* Separated Slug Rename Card */}
        <section className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
          <h3 className="t-heading flex items-center gap-2">
            <Link2 className="h-4 w-4 text-[var(--ink-secondary)]" />
            修改访问路径
          </h3>
          <p className="t-sm mt-1 text-[var(--ink-muted)]">
            修改后旧直链会自动跳转到新地址，历史版本与云端数据全部保留，操作立即生效。
          </p>
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <input
              value={editSlug}
              onChange={(e) => setEditSlug(e.target.value)}
              placeholder="小写字母、数字和连字符"
              aria-label="访问路径"
              className="t-body t-mono min-w-[200px] flex-1 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-canvas)] px-3 py-2 focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
            />
            <button
              type="button"
              disabled={
                renamingSlug ||
                !editSlug.trim() ||
                editSlug.trim().toLowerCase() === tool.slug
              }
              onClick={() => void handleRenameSlug()}
              className="t-sm shrink-0 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-4 py-2 font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--bg-subtle)] disabled:opacity-45"
            >
              {renamingSlug ? '修改中...' : '确认修改路径'}
            </button>
          </div>
        </section>
      </div>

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
