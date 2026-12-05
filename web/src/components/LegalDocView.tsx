import React from 'react';
import { ArrowLeft, ShieldCheck } from 'lucide-react';
import { SpringTabs } from './motion';

export type LegalDocKind = 'terms' | 'privacy';

interface LegalDocViewProps {
  doc: LegalDocKind;
  onSwitchDoc: (next: LegalDocKind) => void;
  onBack: () => void;
}

export const LegalDocView: React.FC<LegalDocViewProps> = ({
  doc,
  onSwitchDoc,
  onBack,
}) => {
  return (
    <main className="mx-auto max-w-3xl px-4 py-8 sm:px-6 sm:py-12">
      <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          onClick={onBack}
          className="t-sm inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-surface)] px-3 py-1.5 font-medium text-[var(--ink-secondary)] transition-colors ease-studio hover:text-[var(--ink-primary)]"
        >
          <ArrowLeft className="h-4 w-4" /> 返回广场
        </button>

        <SpringTabs
          layoutId="legal-doc-switch"
          size="sm"
          value={doc}
          onChange={(v) => onSwitchDoc(v)}
          options={[
            { value: 'terms', label: '用户服务协议' },
            { value: 'privacy', label: '隐私保护政策' },
          ]}
        />
      </div>

      <article className="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6 sm:p-10">
        {doc === 'terms' ? (
          <>
            <header className="border-b border-[var(--border-hairline)] pb-6">
              <div className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)]">
                <ShieldCheck className="h-4 w-4" />
                <span>平台规范与条款</span>
              </div>
              <h1 className="t-display mt-2">ToolBay 用户服务协议</h1>
              <p className="t-sm mt-2 text-[var(--ink-muted)]">
                版本：2026-12-05.2 · 更新日期：2026 年 12 月 5 日
              </p>
            </header>

            <div className="mt-6 space-y-6 text-[var(--body-size,15px)] leading-relaxed text-[var(--ink-secondary)]">
              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">一、总则与平台定位</h2>
                <p>
                  欢迎使用 ToolBay（以下简称“本平台”）。ToolBay 是一个由个人开发者独立开发与维护的轻量化微应用托管与学习交流平台，旨在为个人学习、技术交流、创意 / Idea 验证、简单效率工具分享以及 AI 工作流（CLI / Skills）体验提供便捷的技术承载服务。
                </p>
                <p>
                  一旦你在注册页面勾选同意本协议或实际使用本平台服务，即视为你已充分阅读、理解并同意接受本协议及《ToolBay 隐私保护政策》的全部内容。本平台定位为非商业化、非企业级 SLA 保障的个人项目，不建议将核心生产业务完全依赖本平台运行。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">二、账号注册、授权与资源配额</h2>
                <ul className="list-disc space-y-1.5 pl-5">
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">真实性与安全性：</strong>
                    你需使用本人可正常接收信息的邮箱注册账号，并妥善保管密码及通过 CLI / OAuth2 签发的设备访问令牌。因账号或访问令牌泄露造成的风险与损失由你自行承担；如发现异常授权，可随时在「AI 接入」页面撤销对应设备令牌。
                  </li>
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">人机验证与邀请机制：</strong>
                    为防止自动化脚本恶意注册与资源滥用，本平台会采取人机安全验证、频率限制及必要时的邀请码准入机制。
                  </li>
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">默认资源配额与版本滚动策略：</strong>
                    默认情况下，每位普通注册用户最多可创建 5 个微应用，每个微应用最多保留最近 3 个历史版本（发布新版本时将自动清理最旧的非线上版本，正在线上运行的活跃版本始终受到保护），单个微应用在线表格与 KV 数据亦设有合理容量上限。管理员可根据平台承载情况动态调整全站或个别用户的配额。
                  </li>
                </ul>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">三、用户行为规范与内容合规</h2>
                <p>你在使用本平台发布、托管微应用或存储任何数据时，必须严格遵守相关法律法规，严禁利用本平台从事以下行为：</p>
                <ul className="list-disc space-y-1.5 pl-5">
                  <li>发布、传播违反宪法原则、危害国家安全、涉黄涉赌涉毒、暴力恐怖、诈骗勒索或侵犯他人合法权益的违法违规内容；</li>
                  <li>制作并传播钓鱼页面、仿冒官方登录页、恶意脚本、木马病毒，或诱导访客提交账号密码、身份证件、银行卡、验证码及支付凭证；</li>
                  <li>通过技术手段绕过沙箱安全隔离、CSP 策略、接口频率限制，或对平台服务器及其他用户发起扫描、爆破、拒绝服务攻击；</li>
                  <li>在本平台托管的代码、KV 配置或在线表格中存放高敏感个人隐私、商业机密、密钥凭证或违法违规资料。</li>
                </ul>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">四、平台技术防护、违规下架与举报机制</h2>
                <p>
                  为维护社区安全，本平台对托管微应用采取泛域名同源隔离、严格内容安全策略（CSP）、静态高危模式告警、接口频率限制与可选访问口令等中立技术措施。但平台仅作技术托管，不对用户发布内容的真实性、合法性及安全性作任何审查保证或背书。
                </p>
                <p>
                  如平台收到举报或自主发现涉嫌违法违规、钓鱼仿冒或滥用资源的微应用及账号，开发者有权在不事先通知的情况下立即执行下架、清空数据或封禁账号处理，并依法保留必要记录。任何用户如在浏览时发现违规内容，均可通过对应微应用右下角「反馈」渠道向管理员举报。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">五、知识产权说明</h2>
                <p>
                  你通过本平台上传、托管的微应用源码及合法数据，其知识产权仍归你或原合法权利人所有。你授予本平台在提供托管展示、版本管理与数据持久化服务所需范围内的免费、非独占存储与分发许可。ToolBay 平台自身的源码、界面设计与品牌标识归开发者及对应开源协议权利人所有。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">六、服务变更、数据导出与免责声明</h2>
                <p>
                  <strong className="font-medium text-[var(--ink-primary)]">独立责任与免责：</strong>
                  本平台仅作为中立的技术托管工具。使用者对其发布的微应用源码、收集或展示的数据以及在应用内产生的一切行为独立承担全部法律与赔偿责任；本平台及开发者不承担任何直接、间接或连带责任。
                </p>
                <p>
                  <strong className="font-medium text-[var(--ink-primary)]">数据备份提醒：</strong>
                  因个人服务器维护、版本滚动淘汰、配置调整或不可抗力，平台无法保证数据永久零损耗留存。请创作者定期通过控制台或 CLI 的 CSV / JSON 导出功能自行备份重要数据。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">七、协议更新与联系</h2>
                <p>
                  开发者可根据平台演进情况适时修订本协议并在本页面更新版本号与生效日期。若你不同意修订后的条款，请停止使用本平台并及时导出删除你的数据；继续使用即视为接受更新后的协议。
                </p>
              </section>
            </div>
          </>
        ) : (
          <>
            <header className="border-b border-[var(--border-hairline)] pb-6">
              <div className="t-sm inline-flex items-center gap-1.5 font-medium text-[var(--accent)]">
                <ShieldCheck className="h-4 w-4" />
                <span>数据合规与隐私承诺</span>
              </div>
              <h1 className="t-display mt-2">ToolBay 隐私保护政策</h1>
              <p className="t-sm mt-2 text-[var(--ink-muted)]">
                版本：2026-12-05.2 · 更新日期：2026 年 12 月 5 日
              </p>
            </header>

            <div className="mt-6 space-y-6 text-[var(--body-size,15px)] leading-relaxed text-[var(--ink-secondary)]">
              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">一、我们的基本承诺</h2>
                <p>
                  ToolBay 深知个人数据与隐私安全的重要性，本政策旨在清晰、如实地说明当你使用 ToolBay 平台及访问托管微应用时，我们如何收集、使用、存储与保护相关信息。
                </p>
                <p>
                  我们严格遵循“合法、正当、最小必要”原则：
                  <strong className="font-medium text-[var(--ink-primary)]">
                    开发者不会主动窥视用户托管微应用中的业务数据或未公开源码，绝不将你的账号信息或托管数据出售、出租或非法提供给任何第三方。
                  </strong>
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">二、我们收集的信息及具体用途</h2>
                <p>为保障平台注册、登录鉴权、微应用运行与防滥用能力，我们仅在必要范围内收集以下信息：</p>
                <ul className="list-disc space-y-2 pl-5">
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">1. 账号注册与身份认证信息：</strong>
                    当你注册或登录时，我们会收集你主动填写的电子邮箱地址、昵称（可选）、经单向加密保存的密码凭证、使用的邀请码（如适用），以及同意服务协议与隐私政策的时间与版本号。
                    上述信息仅用于为你创建身份、验证登录状态、支持 CLI / OAuth2 设备授权、统计邀请归因以及执行账号资源配额管理。
                  </li>
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">2. 你主动托管的应用与运行时数据：</strong>
                    当你发布微应用，或在微应用中通过 <span className="t-mono">ToolBay.kv</span> / <span className="t-mono">ToolBay.table</span> 写入数据时，以及访客提交的微应用反馈信息，平台服务器会将对应内容存储于应用数据库与内容寻址文件库中，以实现页面渲染、版本回滚、数据持久化及创作者反馈查看功能。
                  </li>
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">3. 必要的安全防刷与脱敏访问统计：</strong>
                    在注册、登录、数据写入或口令解锁请求到达时，服务器会在内存中短暂使用请求来源 IP 执行速率限制（防止注册机与恶意刷接口），不会长期留存访客访问日志用于画像；微应用的独立访客（UV）统计通过“日期 + 应用标识 + 来源特征”的不可逆单向加盐哈希进行去重计数，不保存明文 IP 或跨站追踪 ID。
                  </li>
                </ul>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">三、Cookie 与浏览器本地存储的使用</h2>
                <ul className="list-disc space-y-1.5 pl-5">
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">控制台登录态：</strong>
                    主站工作台会在浏览器 <span className="t-mono">localStorage</span> 中保存登录凭证（JWT），用于保持你的登录状态；退出登录后会立即清除。
                  </li>
                  <li>
                    <strong className="font-medium text-[var(--ink-primary)]">独立沙箱与访问口令 Cookie：</strong>
                    每个托管微应用均运行在独立的泛域名沙箱下，互相之间不共享主站登录状态与 Cookie。仅当某个应用开启了「访问口令」且访客验证通过后，系统会在该应用子域下设置一个有效期 7 天的 <span className="t-mono">HttpOnly</span> 口令校验 Cookie（<span className="t-mono">tb_pass_*</span>），仅用于免重复输入口令，不用于任何广告或追踪用途。
                  </li>
                </ul>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">四、第三方安全验证服务说明</h2>
                <p>
                  为抵御自动化批量注册，注册页面在启用 Cloudflare Turnstile 人机安全验证时，会加载 Cloudflare 提供的验证脚本，并在校验过程中向 Cloudflare 验证接口发送一次性验证令牌与来源 IP，该数据仅用于判断是否为正常人工操作，不用于用户画像或商业营销。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">五、信息存储期限、安全措施与风险提示</h2>
                <p>
                  所有平台数据均留存于开发者维护的服务器中，并采取全站 HTTPS 传输加密、泛域名同源隔离、严格内容安全策略（CSP）、API 令牌哈希存储与密码加密校验等措施降低安全风险。
                </p>
                <p>
                  但请理解，由于本项目为个人独立开发维护，服务器硬件条件与安全保障能力有限。
                  <strong className="font-medium text-[var(--ink-primary)]">
                    我们郑重建议并要求：切勿将账号密码、个人证件号、银行卡或支付密钥、高度涉密的企业数据存放在公开或私密微应用中。
                  </strong>
                  除非依法需要配合处理违法违规调查，或应用户本人请求进行故障排查，开发者不会查看你的私有数据。
                </p>
              </section>

              <section className="space-y-2">
                <h2 className="t-heading text-[var(--ink-primary)]">六、你的权利与联系渠道</h2>
                <ul className="list-disc space-y-1.5 pl-5">
                  <li>你可随时登录「工作台」或使用 CLI 查看自己发布的全部应用、版本与在线数据，并随时导出（CSV / JSON）或修改。</li>
                  <li>当你删除某个微应用时，系统会同步删除该应用关联的版本记录、KV 数据、表格数据、统计汇总以及用户反馈记录。</li>
                  <li>你可以在「AI 接入 → 已授权设备」中随时吊销任意 CLI 设备令牌；如希望注销账号或彻底清理个人档案数据，可通过平台内微应用右下角「反馈」入口留言联系管理员处理。</li>
                </ul>
              </section>
            </div>
          </>
        )}
      </article>
    </main>
  );
};
