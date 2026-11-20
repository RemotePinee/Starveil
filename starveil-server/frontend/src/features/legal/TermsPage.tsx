import { useEffect } from 'react';
import { Link } from '@tanstack/react-router';
import { ArrowLeft } from '@phosphor-icons/react';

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
    <main className="mx-auto w-full max-w-3xl px-page pb-20 pt-28">
      <Link to="/" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
        <ArrowLeft className="size-3.5" aria-hidden />
        回首页
      </Link>
      <p className="mt-3 text-kicker tracking-[0.18em] text-aqua">TERMS</p>
      <h1 className="mt-2 text-3xl font-semibold text-ink-50">服务条款</h1>
      <p className="mt-2 text-kicker text-ink-300">最后更新：2026-11-20</p>

      <div className="mt-8 flex flex-col gap-6">
        {SECTIONS.map(([title, body]) => (
          <section key={title}>
            <h2 className="text-title font-semibold text-ink-50">{title}</h2>
            <p className="mt-2 text-body leading-7 text-ink-300">{body}</p>
          </section>
        ))}
      </div>
    </main>
  );
}
