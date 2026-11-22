import { useEffect } from 'react';
import { Link } from '@tanstack/react-router';
import { ArrowLeft } from '@phosphor-icons/react';
import { PageHeader } from '@/shared/ui/PageHeader';

const SECTIONS = [
  ['账户', '账户仅限本人使用。请妥善保管密码；发现异常登录时尽快修改密码并联系站点管理员。'],
  ['会员与支付', '会员权益、价格与有效期以下单页展示为准。支付成功后由服务端结算；积分兑换与卡密核销同样以服务端结果为准。'],
  ['内容与版权', '站内影片信息来自内容采集与运营配置。若权利人认为内容侵权，请通过留言反馈提供权属证明，我们会按流程处理。'],
  ['使用规范', '禁止使用脚本、爬虫或自动化工具批量请求接口、抓取内容或干扰服务。违规账号可能被限流或封禁。'],
  ['免责声明', '第三方播放源与直播信号由外部提供，站点不保证其持续可用。因网络、设备或第三方原因造成的播放中断，站点不承担赔偿责任。'],
] as const;

export function TermsPage() {
  useEffect(() => {
    document.title = '服务条款 · Starveil';
  }, []);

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
          index="Legal"
          eyebrow="Terms"
          title="服务条款"
          lead="最后更新：2026-11-20。使用本站前，请先阅读以下约定。"
        />

        <div className="mt-14 flex flex-col gap-3">
          {SECTIONS.map(([title, body], index) => (
            <section key={title} className="rounded-panel bg-surface p-6 md:p-8">
              <div className="flex items-baseline gap-4">
                <span className="font-mono text-micro text-accent">{String(index + 1).padStart(2, '0')}</span>
                <h2 className="display-title text-title text-primary">{title}</h2>
              </div>
              <p className="mt-3 pl-8 text-body leading-7 text-secondary">{body}</p>
            </section>
          ))}
        </div>
      </div>
    </main>
  );
}
