import { useEffect } from 'react';
import { Link, useSearch } from '@tanstack/react-router';
import { ArrowLeft } from '@phosphor-icons/react';
import { useSiteName, useStartup } from '@/shared/api/config';
import { safeExternalHref } from '@/shared/lib/format';
import { PageHeader } from '@/shared/ui/PageHeader';

const TERMS_SECTIONS = [
  ['账户', '账户仅限本人使用。请妥善保管密码；发现异常登录时尽快修改密码并联系站点管理员。'],
  ['会员与支付', '会员权益、价格与有效期以下单页展示为准。支付成功后由服务端结算；积分兑换与卡密核销同样以服务端结果为准。'],
  ['内容与版权', '站内影片信息来自内容采集与运营配置。若权利人认为内容侵权，请通过留言反馈提供权属证明，我们会按流程处理。'],
  ['使用规范', '禁止使用脚本、爬虫或自动化工具批量请求接口、抓取内容或干扰服务。违规账号可能被限流或封禁。'],
  ['免责声明', '第三方播放源与直播信号由外部提供，站点不保证其持续可用。因网络、设备或第三方原因造成的播放中断，站点不承担赔偿责任。'],
] as const;

const PRIVACY_SECTIONS = [
  ['我们收集的信息', '账号标识、昵称、头像、观看历史、收藏、积分与会员状态；为保障播放与安全，还会记录必要的设备与访问日志。'],
  ['使用目的', '用于提供播放、收藏、历史、会员与积分服务，处理支付与售后，排查故障并防止滥用。'],
  ['共享与披露', '仅在完成支付、内容分发或遵守法律要求时，向必要的服务商提供最少信息；不会出售你的个人信息。'],
  ['存储与安全', '数据保存在服务端，并通过访问控制与传输加密降低泄露风险。超出必要期限后会删除或匿名化。'],
  ['你的权利', '你可以查看和修改账号资料，申请删除内容或注销账号。相关请求可通过「留言反馈」提交。'],
] as const;

export function TermsPage() {
  const siteName = useSiteName();
  const search = useSearch({ from: '/terms' });
  const startup = useStartup();
  const privacy = search.doc === 'privacy';
  const title = privacy ? '隐私政策' : '服务条款';
  const content = (privacy ? startup.data?.privacy_content : startup.data?.agreement_content)?.trim() ?? '';
  const external = safeExternalHref((privacy ? startup.data?.privacy_url : startup.data?.agreement_url) ?? '');
  const sections = privacy ? PRIVACY_SECTIONS : TERMS_SECTIONS;

  useEffect(() => {
    document.title = `${title} · ${siteName}`;
  }, [title, siteName]);

  return (
    <main className="screen-pad">
      <div className="page-shell-narrow">
        <Link
          to="/"
          className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          回首页
        </Link>
        <PageHeader
          title={title}
          lead={
            privacy
              ? '最后更新：2026-11-20。这里说明我们如何收集、使用与保护你的信息。'
              : '最后更新：2026-11-20。使用本站前，请先阅读以下约定。'
          }
        />

        {content ? (
          <section className="mt-14 rounded-panel bg-surface p-6 md:p-8">
            <div className="whitespace-pre-wrap break-words text-body leading-8 text-secondary">{content}</div>
          </section>
        ) : external ? (
          <section className="mt-14 rounded-panel bg-surface p-6 md:p-8">
            <div className="flex flex-col items-start gap-3">
              <p className="text-body leading-7 text-secondary">运营已把{title}配置为外部链接。</p>
              <a
                href={external}
                target="_blank"
                rel="noopener noreferrer"
                className="break-all text-body text-accent underline underline-offset-4 transition-colors hover:text-primary"
              >
                {external}
              </a>
            </div>
          </section>
        ) : (
          <div className="mt-14 flex flex-col gap-3">
            {sections.map(([sectionTitle, body], index) => (
              <section key={sectionTitle} className="rounded-panel bg-surface p-6 md:p-8">
                <div className="flex items-baseline gap-4">
                  <span className="font-mono text-micro text-accent">{String(index + 1).padStart(2, '0')}</span>
                  <h2 className="display-title text-title text-primary">{sectionTitle}</h2>
                </div>
                <p className="mt-3 pl-8 text-body leading-7 text-secondary">{body}</p>
              </section>
            ))}
          </div>
        )}
      </div>
    </main>
  );
}
