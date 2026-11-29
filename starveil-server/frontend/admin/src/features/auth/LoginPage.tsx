import { useEffect, useRef, useState, type FormEvent } from 'react';
import { GithubLogo } from '@phosphor-icons/react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { ApiError, login, rememberOperator } from '@/lib/api';
import { safeNextPath } from '@/lib/safe-next';
import { useToast } from '@/components/ui/Toast';
import { MeshBackdrop } from '@/components/ui/mesh-backdrop';
// 品牌图与客户端首页左上角是同一张（feature/home 的 feature_home_logo.png）
import brandLogo from '@/assets/brand-logo.png';

/**
 * 独立登录页（路由 /login，不套后台外壳）。
 *
 * 之前是"每个页面自己渲染一个内嵌登录框"，那会造成两个问题：
 * 一是登录框和页面内容一起闪（反复横跳），二是多个页面各有一份登录逻辑。
 * 现在只有这一个页面，其它页面在 401 时导航过来，并带上 `next` 回跳。
 */
export function LoginPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const search = useSearch({ strict: false }) as { next?: string; reason?: string };
  const [username, setUsername] = useState(() => localStorage.getItem('sf_last_user') ?? '');
  const [password, setPassword] = useState('');
  const [totp, setTotp] = useState('');
  const [needTOTP, setNeedTOTP] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const totpRef = useRef<HTMLInputElement>(null);
  // 登录失败也走右下角：表单中间插一块红条会把按钮顶下去
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);

  /*
   * 401 回跳带的原因**不再弹右下角提示**，改成卡片内的一行静态说明。
   *
   * 之前用 toast：登录页一挂载就弹一条"会话已失效"，用户填完口令登录成功、
   * 页面已经回到概览，那条提示还在屏上（3.2 秒没走完），看起来就是"重新登录后
   * 又提示登录失效"。这类"你为什么来到这里"的背景信息本来就该常驻页面，
   * 不该用一次性浮层表达。
   */

  /*
   * jsx-a11y/no-autofocus 拦的是 autoFocus 属性本身：它会在读屏软件开始朗读之前抢走焦点。
   * 登录页确实需要默认聚焦账号框，但上次登录已经有记忆账号时不抢（对方可能只想改口令），
   * 所以换成挂载后自己 focus，判定条件与原来的 autoFocus={username === ''} 保持一致。
   */
  const userRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (username === '') userRef.current?.focus();
  }, []);

  useEffect(() => {
    if (needTOTP) totpRef.current?.focus();
  }, [needTOTP]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await login(username.trim(), password, totp);
      localStorage.setItem('sf_last_user', username.trim());
      rememberOperator(username.trim());
      /*
       * 丢掉失效期间的查询缓存。
       *
       * 401 时各页的 useQuery 都以 AuthError 落库，页面里「有 error 就 toast」的
       * effect 会把它翻成"登录已失效，请重新登录"。登录成功后如果直接回跳，
       * 那些页面重新挂载、react-query 先把缓存的错误吐出来一次，
       * 于是刚登录完又看到一条"登录已失效"——这就是重复提示的来源。
       * clear() 之后新会话的请求会重新发，缓存里的旧错误不再重放。
       */
      queryClient.clear();
      // 上个会话残留的提示也一并清掉：否则登录成功回跳后，右下角还挂着一条旧报错
      toast.clear();
      // 回跳地址只接受站内路径，且不能回登录页自己（否则登录成功后原地打转）
      const next = safeNextPath(search.next ?? '');
      await navigate({ to: next === '/' || next.startsWith('/login') ? '/' : next });
    } catch (err) {
      /*
       * 登录走的是不套 401 守卫的通道（api.login 里 probeSession=false），
       * 所以 ApiError 的 message 就是后端原文：
       * "账号或口令错误" / "尝试过于频繁，请 15 分钟后再试" / "登录服务暂不可用，请稍后重试"。
       * 4011 是"口令已通过、还需要动态码"，不提示错误，直接展开输入框。
       */
      if (err instanceof ApiError && err.code === 4011) {
        setNeedTOTP(true);
        setTotp('');
        return;
      }
      setError(err instanceof ApiError ? err.message : '登录失败，请重试');
    } finally {
      setBusy(false);
    }
  }

  /*
   * 两栏（品牌主视觉 + 登录面板）在 lg 以上作为**一个整体**居中，中间留 5vw：
   * 列宽由内容决定（`grid-cols-[auto_auto]` + `justify-center`），不是 50:50 硬切。
   * 窄屏退回单列——两栏挤在 1024px 以下会把卡片压成一条缝。
   */
  return (
    <div className="relative grid min-h-screen grid-cols-1 overflow-hidden bg-scrim lg:grid-cols-[auto_auto] lg:items-center lg:justify-center lg:gap-[5vw]">
      {/* 背景：GrainGradient 着色器，参数与参考站逐项一致（见 mesh-backdrop.tsx 的注释） */}
      <MeshBackdrop className="pointer-events-none absolute inset-0" />

      {/*
       * 一层很轻的暗角：着色器的色斑均匀铺满，四个角跟中心一样亮，粉紫会直接压到文字上。
       * 中心留亮、四周收暗之后，左侧标题和右侧卡片才立得住。
       */}
      <div aria-hidden className="login-vignette pointer-events-none absolute inset-0" />

      {/*
       * 左上角品牌标识：整页的"署名"。留白与底部信息带取同一档（left-8 对 inset-x-8），
       * 四边呼吸值统一。z-20 压在暗角层之上，否则会被那层径向渐变吃掉亮度。
       */}
      <div className="absolute top-8 left-8 z-20 flex items-center gap-3">
        <img src={brandLogo} alt="" aria-hidden className="h-8 w-8 select-none" />
        <span className="flex items-end gap-1.5">
          <span className="text-lg leading-none font-bold tracking-tight text-onimage">Starveil</span>
          {/*
           * OPS 是裸文字（无底色无描边），字脚与 "Starveil" 的字脚齐平。
           * 两行都 leading-none 之后按盒子底对齐并不等于字脚齐平：
           * 字标字号 18px、OPS 10px，两者的字体上下伸量不同，
           * 实测要再上提 0.1em，两条底边才落在同一像素行上。
           */}
          <span className="-translate-y-[0.1em] font-mono text-micro leading-none font-bold tracking-[0.22em] text-onimage/45">
            OPS
          </span>
        </span>
      </div>

      {/*
       * 左栏：品牌主视觉（窄屏隐藏，只留卡片）。
       *
       * 为什么不再用 50:50 双栏 + 各自贴中线：品牌区（大标题）比卡片宽得多，
       * 两块各自贴中线之后，整组的中点被品牌区拽到页面中线左侧 100px 以上，
       * 卡片右边反而空出一大片——看起来就是"卡片偏左、间距还很大"。
       * 现在列宽跟着内容走、两栏整体居中：品牌区往右、卡片往中间各让一步，
       * 5vw 的间距和两侧留白才能同时成立。
       */}
      <div className="relative z-10 hidden lg:block">
        {/*
         * 品牌区与卡片同步按视口缩放，两者宽度比锁在 ~1.5，任何视口下都不失衡。
         *
         * 之前踩的两个坑：
         *   1. 用 `text-5xl` + `xl:text-6xl` 这种断点跳变 —— 视口一过 1280 字号就硬跳 12px，
         *      而卡片宽度固定，中间那段比例全错；
         *   2. 加 clamp 后把上限设成 4.5rem（72px）、容器限死 34rem —— 大屏上字号封顶、
         *      容器又不够宽，"Stream Beyond" 直接被折成两行，整块塌成三行。
         *
         * 现在的写法：字号跟着视口涨到 5.5rem（88px）才封顶，容器不带宽度上限（由 px-12 决定
         * 可用宽度），两行标题各加 nowrap 兜底 —— 宁可容器窄一点也不许折行。
         */}
        <div className="min-w-0">
          {/*
           * 两行大标题：第一行白、第二行品牌青柠。
           * 斜体 + 紧行距是这套版式的性格，换成常规字重会立刻变成普通 slogan。
           */}
          <h1 className="text-[clamp(3rem,5.6vw,5.5rem)] leading-[0.95] font-extrabold tracking-tight italic">
            <span className="block whitespace-nowrap text-onimage">Stream Beyond</span>
            <span className="block whitespace-nowrap text-lime">Imagination</span>
          </h1>

          <p className="mt-[clamp(1rem,1.8vw,2rem)] font-mono text-[clamp(0.75rem,0.95vw,1rem)] font-bold tracking-[0.28em] text-onimage/60">
            DISCOVER · ORGANIZE · ENJOY
          </p>
          <p className="mt-2 font-mono text-[clamp(0.75rem,0.95vw,1rem)] tracking-[0.22em] text-onimage/30">
            FILM MANAGEMENT PLATFORM
          </p>
        </div>
      </div>

      {/*
       * 右半区：登录面板。
       *
       * 紧凑版（Compact Premium）：宽 27rem（432px）、高约 400px、内边距 34px。
       * 上一版把卡片放到 480px 后，卡片比左侧大标题还重，视线先落在表单上——
       * 这一页的主角应该是左侧的 slogan。
       *
       * 材质走深炭黑（令牌 `--sf-login-card`，94% 不透明度），不走玻璃拟态：
       * 背后是一整片粉紫光斑，玻璃越透越像那块渐变上的一层膜，边界和层次全没了。
       * 玻璃越透越像那块渐变上的一层膜，边界和层次全没了。
       */}
      <div className="relative z-10 flex items-center justify-center px-6 py-20 lg:px-0">
        {/*
         * 卡片换成"圆标 + 居中标题 + 大圆角输入"这一套（参考 modern-stunning-sign-in）：
         *   - Logo 圆标居中，给卡片一个视觉起点；
         *   - 标题与副标居中，比左对齐更像"产品登录页"而不是"表单"；
         *   - 输入框 12px 圆角、无边框、靠底色区分，聚焦才出现一圈极淡的环；
         *   - 按钮整宽胶囊。
         *
         * 参考组件里的 Google 登录、注册链接、头像墙都没有搬：后台只有账号+口令，
         * 加三个点不动的按钮等于给自己造客诉。
         */}
        <form
          onSubmit={submit}
          className="relative w-[clamp(20rem,24vw,25rem)] max-w-full rounded-3xl bg-gradient-to-br from-onimage/8 to-scrim p-8 shadow-2xl backdrop-blur-md"
          aria-label="后台登录"
        >
          {/*
           * Logo 直接用客户端那套品牌标（core:designsystem 的 brand_mark.png），
           * 不在这里另画一个：同一个品牌在客户端与后台必须长得一样，
           * 两处各画各的最后一定对不上。
           *
           * 只给它光和影，不套底板：这张 PNG 是透明底线稿，背后一团化开的柔光
           * 加上一层下偏投影，就够让它在玻璃卡上"浮"起来；
           * 套底板会把品牌标变成一枚 UI 控件（像按钮或头像框），在卡上又重又硬。
           */}
          <div className="login-mark">
            <img src={brandLogo} alt="" aria-hidden className="h-14 w-14 select-none" />
          </div>

          <h2 className="mt-6 text-center text-2xl font-semibold text-onimage">Starveil OPS</h2>
          <p className="mt-2 text-center text-sm text-onimage/50">欢迎回来，请验证管理员身份</p>

          {/* 为什么会被踢回登录页：常驻一行，不弹浮层、不顶按钮 */}
          {search.reason ? (
            <p className="mt-4 rounded-control bg-warn/12 px-3 py-2 text-center text-micro text-warn">
              {search.reason}
            </p>
          ) : null}

          <div className="mt-8 flex flex-col gap-3">
            <label className="sr-only" htmlFor="username">
              账号
            </label>
            <input
              id="username"
              autoComplete="username"
              ref={userRef}
              placeholder="账号"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="login-input"
            />

            <label className="sr-only" htmlFor="password">
              口令
            </label>
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              placeholder="口令"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="login-input"
            />

            {needTOTP ? (
              <>
                <label className="sr-only" htmlFor="totp">
                  动态验证码
                </label>
                <input
                  id="totp"
                  ref={totpRef}
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  placeholder="6 位动态验证码"
                  value={totp}
                  onChange={(e) => setTotp(e.target.value.replace(/\D/g, ''))}
                  className="login-input"
                />
              </>
            ) : null}
          </div>

          {/*
           * 按钮：品牌青柠实底 + 近黑字，整宽胶囊。
           * 禁用态只降低不透明度，不换暗黄色——换了看着像"坏了"。
           */}
          <button
            type="submit"
            disabled={busy || password.length === 0 || username.trim() === '' || (needTOTP && totp.length !== 6)}
            className="login-submit mt-6 w-full"
          >
            {busy ? '登录中…' : '登录'}
          </button>

          <p className="mt-5 text-center text-xs text-onimage/35">账号或口令由系统管理员分配</p>
        </form>
      </div>

      {/*
       * 底部信息带横跨整页，两端对齐：左边环境标识、右边仓库与版权。
       * 左右两栏内容各自居中的同时，脚注在同一条水平基线上，页面才有收口。
       */}
      <footer className="absolute inset-x-8 bottom-5 flex flex-wrap items-center justify-between gap-3 font-mono text-xs font-bold tracking-widest text-onimage/40 uppercase">
        <span>STARVEIL · MAIN · API V1</span>
        <div className="flex items-center gap-5">
          {/*
           * GitHub 图标用内联 SVG 而不是再装一个图标库：整个后台对图标的需求
           * 只有这一处，lucide-react 的几万个图标里我们只要一个。
           * path 是 GitHub 官方 mark（16×16），fill 跟随 currentColor，hover 时和文字一起变色。
           */}
          <a
            href="https://github.com/RemotePinee/Starveil"
            target="_blank"
            rel="noreferrer"
            className="flex items-center gap-2 transition-colors hover:text-onimage/75"
          >
            <GithubLogo className="h-3.5 w-3.5" aria-hidden />
            GitHub
          </a>
          <span>© 2026 星幕 · Starveil</span>
        </div>
      </footer>
    </div>
  );
}
