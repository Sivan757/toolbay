import React, { useEffect } from 'react';
import { buildToolURL } from '../api';
import type { PublicConfig } from '../types';

interface LegalDocViewProps {
  docType: 'terms' | 'privacy';
  config: PublicConfig | null;
  onBackToGallery: () => void;
}

export const LegalDocView: React.FC<LegalDocViewProps> = ({
  docType,
  config,
  onBackToGallery,
}) => {
  const target = config ? buildToolURL(config, docType) : `/${docType}`;
  const docLabel = docType === 'privacy' ? '隐私保护政策' : '用户服务协议';

  useEffect(() => {
    if (config) {
      window.location.replace(buildToolURL(config, docType));
    }
  }, [config, docType]);

  return (
    <main className="mx-auto max-w-md px-4 py-20 text-center">
      <div className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-8">
        <p className="t-heading">正在前往{docLabel}…</p>
        <p className="t-body mt-2 text-[var(--ink-secondary)]">
          平台条款已托管为独立微应用页面，若浏览器未自动跳转，请点击下方按钮打开。
        </p>
        <div className="mt-6 flex items-center justify-center gap-2.5">
          <button
            type="button"
            onClick={onBackToGallery}
            className="t-sm rounded-lg border border-[var(--border-hairline)] px-4 py-2 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:bg-[var(--bg-subtle)]"
          >
            返回广场
          </button>
          <a
            href={target}
            className="t-sm rounded-lg bg-[var(--ink-primary)] px-4 py-2 font-medium text-white transition-opacity ease-studio hover:opacity-90"
          >
            立即前往
          </a>
        </div>
      </div>
    </main>
  );
};
