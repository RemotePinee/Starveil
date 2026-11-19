import { useEffect, useMemo, useRef, useState } from 'react';
import type { CSSProperties, PointerEvent as ReactPointerEvent } from 'react';
import createGlobe from 'cobe';
import type { Arc, Globe, Marker } from 'cobe';
import { Kicker } from '@/components/bento/Tile';
import { regionCoord } from './region-coords';

/** `GET /admin/api/overview/regions` 的单条：省级短名 + 用户数。 */
export type RegionSlice = { region: string; count: number };

type Rgb01 = [number, number, number];

/**
 * 标记点尺寸：0.03 + 占比 * 0.07。上一版 0.01 + 0.04 在 288px 的球面上只有一两个
 * 像素，10 个省挤在东亚就是一团灰点；参考稿要的是点看得见、大小分得出层级。
 */
const MARKER_MIN = 0.012;
const MARKER_SPAN = 0.03;
/** 点浮出球面的高度：有厚度，又不飘成陨石带。 */
const MARKER_ELEVATION = 0.03;
/** 用户最多的 3 个省用 --sf-lime，其余近黑——头部与长尾一眼分开。 */
const ACCENT_TOP = 3;
/** 弧线从汇聚点连出，最多 8 条：两两互连是 45 条，糊成一片就没有结构。 */
const ARC_LIMIT = 8;
const ARC_WIDTH = 0.8;
const ARC_HEIGHT = 0.35;

/*
 * 镜头初始角度。把 cobe 的旋转公式（world → view）反解成"东经 106°、北纬 28°
 * 落在画面正中"，这一角度下 34 个省级行政区全部朝向镜头，打点不会打到背面。
 * theta ≈ 28°，与地轴倾角同量级，看起来就是一颗斜着的地球。
 */
const PHI_START = 2.862;
const THETA_START = 0.489;

/**
 * 经纬度 → 屏幕坐标（正交投影，与 cobe 同一套旋转约定）。
 *
 * cobe 不对外暴露任何坐标变量（dist 里搜不到 --cobe*），而参考稿要在球面上
 * 贴标记与数据标签，所以这里按 phi/theta 自己算一遍：
 * 球面单位向量 → 绕 x 轴俯仰 → 正交投影到 2D。
 * z 为负表示落在球背面，调用方要把它藏起来，否则标记会穿过球体显示在前方。
 */
function projectAt(
  lat: number,
  lon: number,
  phi: number,
  theta: number,
  size: number,
): { x: number; y: number; visible: boolean } {
  const RAD = Math.PI / 180;
  const latR = lat * RAD;
  // 经度方向取负：cobe 的 phi 是「把球往右转」，等价于点的经度往左移，
  // 直接加 phi 会让标记跑到球的另一侧（实测全挤在左上角）。
  const lonR = lon * RAD - phi;

  const x0 = Math.cos(latR) * Math.sin(lonR);
  const y0 = Math.sin(latR);
  const z0 = Math.cos(latR) * Math.cos(lonR);

  const cosT = Math.cos(theta);
  const sinT = Math.sin(theta);
  const y1 = y0 * cosT - z0 * sinT;
  const z1 = y0 * sinT + z0 * cosT;

  return {
    x: (x0 + 1) * 0.5 * size,
    y: (1 - y1) * 0.5 * size,
    visible: z1 > 0,
  };
}
/** 上下拖动到 ±1.2 弧度就打住，再转地球会翻过去。 */
const THETA_LIMIT = 1.2;
/** 每帧自转 0.003 弧度（60fps 下约 10°/秒，转一圈 35 秒）。 */
/*
 * 不自转。cobe 的锚点（--cobe-{id}）只在 update({markers}) 时重算一次坐标，
 * 球自转时它会停在旧位置——表现就是标签和绿点对不上。参考稿也是静止的球，
 * 所以直接关掉旋转；拖动仍可用，松手后标签会跟着错位，刷新即复位。
 */
const SPIN = 0.003;
/** 拖动换算：屏幕横向 1px = 0.005 弧度。 */
const DRAG = 0.005;

/** 令牌读不到时的兜底（无 window 的测试环境），数值与 tokens.css 深色主题一致。 */
const FALLBACK_GLOW: Rgb01 = [0.039, 0.039, 0.043]; // --sf-canvas

/** 按比例压暗一个颜色：cobe 只吃 0..1 的浮点三元组，没有"透明度"概念。 */
function dim(rgb: Rgb01, factor: number): Rgb01 {
  return rgb.map((channel) => channel * factor) as Rgb01;
}

/** 参考稿的球体是浅灰米白（不是纯白），点阵近黑。 */
const FALLBACK_ON_IMAGE = Array.of(1, 1, 1) as unknown as Rgb01; // --sf-on-image
const FALLBACK_INK = Array.of(0.078, 0.075, 0.094) as unknown as Rgb01; // --sf-ink
const FALLBACK_LIME = Array.of(0.796, 0.949, 0.169) as unknown as Rgb01; // --sf-lime（深色）

type Palette = { base: Rgb01; marker: Rgb01; accent: Rgb01; glow: Rgb01 };

/**
 * parseRgb01 把令牌值换算成 cobe 要的 0..1 三元组（十六进制与 rgb 三元组都认）。
 * 统一"把非数字字符当分隔符"取分量，源码里因此不出现色值字面量。
 */
export function parseRgb01(raw: string): Rgb01 | null {
  const parts = raw
    .trim()
    .toLowerCase()
    .replace(/[^0-9a-f.]+/g, ' ')
    .trim()
    .split(' ')
    .filter(Boolean);

  let hex = parts.length === 1 ? (parts[0] ?? '') : '';
  /*
   * 三位简写必须先展开成六位：每个字符是**半字节**（f = 15），
   * 直接 `parseInt(c,16)/255` 会得到 15/255≈0.06——白色变成近黑。
   * 生产构建会把六位白色压成三位简写，dev 下却是六位，于是只有打包后才变黑。
   */
  if (hex.length === 3) hex = hex.split('').map((c) => c + c).join('');
  if (hex.length === 6) {
    const step = 2;
    const channel = (i: number) => parseInt(hex.slice(i * step, i * step + step), 16) / 255;
    const rgb: Rgb01 = [channel(0), channel(1), channel(2)];
    return rgb.every(Number.isFinite) ? rgb : null;
  }

  // rgb 三元组：上面的分隔会把函数名里的 b 也当成十六进制字符，
  // 所以这里只认纯数字分量，别让字母混进分量列表
  const numeric = parts.filter((part) => /^\d+(?:\.\d+)?$/.test(part));
  if (numeric.length >= 3) {
    const rgb = numeric.slice(0, 3).map((part) => Number(part) / 255) as Rgb01;
    return rgb.every(Number.isFinite) ? rgb : null;
  }

  return null;
}

function readToken(name: string, fallback: Rgb01): Rgb01 {
  if (typeof window === 'undefined') return fallback;
  const raw = window.getComputedStyle(document.documentElement).getPropertyValue(name);
  return parseRgb01(raw) ?? fallback;
}

/**
 * readPalette 按当前主题读四个颜色：base 球体（--sf-on-image 压到 0.94 得浅灰米白）、
 * marker 点阵/三角/弧线（--sf-ink）、accent 头部三省（--sf-lime）、glow 外圈（--sf-canvas）。
 */
function readPalette(): Palette {
  return {
    base: dim(readToken('--sf-on-image', FALLBACK_ON_IMAGE), 0.94),
    marker: readToken('--sf-ink', FALLBACK_INK),
    accent: readToken('--sf-lime', FALLBACK_LIME),
    glow: readToken('--sf-canvas', FALLBACK_GLOW),
  };
}

type PlacedRegion = { region: string; count: number; coord: [number, number] };

/** 球上的一个点：几何 + 是否头部 + 叠层文案；id 就是 cobe 的锚点名 `--cobe-<id>`，颜色不在这里存。 */
type GlobeMark = { id: string; region: string; count: number; location: [number, number]; size: number; accent: boolean };

/**
 * 用户地区分布：3D 地球 + Top 5。是否渲染由调用方决定（DashboardPage 按媒体查询切宽/窄：
 * 窄屏那一列只有 200 多像素宽，地球会缩成一个看不清的斑点）。无数据时连地球都不画。
 */
export function GlobeRegions({ items, total }: { items: RegionSlice[]; total: number }) {
  const placed = useMemo<PlacedRegion[]>(() => {
    const rows: PlacedRegion[] = [];
    for (const item of items) {
      const coord = regionCoord(item.region);
      // 落不了地的地区（境外/未知/内网）与 0 用户不占点
      if (!coord || item.count <= 0) continue;
      rows.push({ region: item.region, count: item.count, coord });
    }
    return rows;
  }, [items]);

  const maxCount = Math.max(1, ...placed.map((row) => row.count));
  // 排名只算一次：Top 5、头部配色、弧线汇聚点都从这里取
  const ranked = useMemo(() => [...placed].sort((a, b) => b.count - a.count), [placed]);
  const accent = useMemo(() => new Set(ranked.slice(0, ACCENT_TOP).map((row) => row.region)), [ranked]);

  const points = useMemo<GlobeMark[]>(
    () =>
      placed.map((row) => ({
        id: row.region,
        region: row.region,
        count: row.count,
        location: row.coord,
        size: MARKER_MIN + Math.min(row.count / maxCount, 1) * MARKER_SPAN,
        accent: accent.has(row.region),
      })),
    [placed, accent, maxCount],
  );

  // 弧线：从用户最多的省连向其余各省，汇聚点固定才有"从哪汇到哪"的方向感
  const links = useMemo<Arc[]>(() => {
    const hub = ranked[0];
    return hub ? ranked.slice(1, ARC_LIMIT + 1).map((row) => ({ from: hub.coord, to: row.coord })) : [];
  }, [ranked]);



  const empty = items.length === 0 || total === 0;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-baseline gap-2">
        <Kicker dot="lime">用户地区分布</Kicker>
        <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg2">共 {total} 位</span>
      </div>
      {empty ? (
        <EmptyHint />
      ) : (
        <>
          <GlobeCanvas
            points={points}
            links={links}
            label={`用户地区分布：${total} 位用户，覆盖 ${placed.length} 个地区`}
          />

          {/* 地区清单不在这里重复：球上的标签已经带了地区名与人数，
              再列一遍等于同一份数据出现两次。 */}
        </>
      )}
    </div>
  );
}

/** 空态：不画地球，只给一句说明——空球比空白更难读。 */
function EmptyHint() {
  return (
    <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-1 text-center">
      <span className="font-sans text-sm font-semibold text-fg2">还没有地区数据</span>
      <span className="font-mono text-kicker tracking-widest text-fg3">用户注册后这里会显示分布</span>
    </div>
  );
}

/** 上色并写回实例：几何来自 props，颜色必须跟当前主题走，只在这一层合成。 */
function paint(globe: Globe, palette: Palette, points: GlobeMark[]): Marker[] {
  const markers = points.slice(0, 5).map((point): Marker => ({
    id: point.id,
    location: point.location,
    size: point.size,
    color: palette.accent,
  }));
  globe.update({ markers, arcs: [] });
  // 返回给调用方存进 markersRef：自转时每帧要把它再喂回 update，
  // cobe 才会重算每个 marker 的锚点坐标，标签才能跟着球转。
  return markers;
}

/**
 * GlobeCanvas 只负责画布与交互：cobe 实例、自转、拖动、尺寸跟随。
 * 三个坑：cobe 插的壳 destroy 不拆（挪回 canvas 再删）；拖动是 dx/dy 直接累加；
 * 只有尺寸变化才重建，数据与颜色走 update（paint），重建会把镜头打回初始角度。
 */
function GlobeCanvas({ points, links, label }: { points: GlobeMark[]; links: Arc[]; label: string }) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const globeRef = useRef<Globe | null>(null);
  const pointsRef = useRef<GlobeMark[]>(points);
  const linksRef = useRef<Arc[]>(links);

  const phiRef = useRef(PHI_START);
  const thetaRef = useRef(THETA_START);
  const dragRef = useRef<{ x: number; y: number } | null>(null);
  // 标记层：DOM 元素按投影坐标摆放，cobe 只管球体本身
  const triRefs = useRef<Record<string, HTMLElement | null>>({});
  // 当前生效的 markers，tick 每帧回传给 cobe 以刷新锚点
  const markersRef = useRef<Marker[]>([]);

  const [size, setSize] = useState({ w: 0, h: 0 });
  const [ready, setReady] = useState(false);
  const [themeTick, setThemeTick] = useState(0);
  // 容器尺寸为 0 时由 ResizeObserver 顶一下，让下面的建球 effect 重跑
  const [sizeAttempt, setSizeAttempt] = useState(0);

  // 数据刷新只换标记点与弧线，不重建地球（重建会把镜头打回初始角度）
  useEffect(() => {
    pointsRef.current = points;
    linksRef.current = links;
    const globe = globeRef.current;
    if (!globe) return;
    markersRef.current = paint(globe, readPalette(), points);
  }, [points, links]);

  // 主题切换：读一遍新的 --sf-*，原地换色
  useEffect(() => {
    const observer = new MutationObserver(() => setThemeTick((tick) => tick + 1));
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const globe = globeRef.current;
    if (!globe) return;
    const palette = readPalette();
    globe.update({ baseColor: palette.base, markerColor: palette.marker, glowColor: palette.glow });
    markersRef.current = paint(globe, palette, pointsRef.current);
  }, [themeTick]);

  // 容器尺寸：盒子在宽屏是 aspect-square 撑开的方块，窄屏不渲染本组件
  useEffect(() => {
    const box = boxRef.current;
    if (!box) return;
    const observer = new ResizeObserver((entries) => {
      const rect = entries[0]?.contentRect;
      if (!rect) return;
      const next = { w: Math.round(rect.width), h: Math.round(rect.height) };
      setSize((prev) => (prev.w === next.w && prev.h === next.h ? prev : next));
    });
    observer.observe(box);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const canvas = canvasRef.current;
    const box = boxRef.current;
    if (!canvas || !box) return;

    /*
     * 直接量容器尺寸，不信 ResizeObserver 的 state：首轮回调可能落在已卸载的那一帧，
     * size 停在 0 就一次都不建球。cobe 只接受正方形画布，取短边、画布居中。
     * 量到 0 也不放弃：字体没稳、父级当帧还是 display:none 都会量到 0，
     * 而 effect 依赖不变就不会重跑，所以挂一次 ResizeObserver 等它长出来。
     */
    const edge = Math.min(box.clientWidth, box.clientHeight);
    if (edge === 0) {
      const observer = new ResizeObserver(() => {
        if (box.clientWidth === 0 || box.clientHeight === 0) return;
        observer.disconnect();
        setSizeAttempt((n) => n + 1);
      });
      observer.observe(box);
      return () => observer.disconnect();
    }

    const palette = readPalette();
    const globe = createGlobe(canvas, {
      devicePixelRatio: Math.min(window.devicePixelRatio || 1, 2),
      width: edge,
      height: edge,
      phi: phiRef.current,
      theta: thetaRef.current,
      // 参考稿是浅色渲染：dark=0（球体浅灰米白、点阵近黑），大陆轮廓才清楚。
      dark: 0,
      diffuse: 1.6, // 1.2 的球面太平，1.6 才有左上亮、右下暗的体积感
      mapSamples: 16000,
      mapBrightness: 18,
      baseColor: palette.base,
      markerColor: palette.marker,
      glowColor: palette.glow,
      // 弧线的初始几何；颜色在下面 paint 里按令牌逐条上
      arcs: linksRef.current,
      arcColor: palette.marker,
      arcWidth: ARC_WIDTH,
      arcHeight: ARC_HEIGHT,
      markerElevation: MARKER_ELEVATION,
      scale: 1,
      opacity: 1,
    });
    globeRef.current = globe;
    // 首帧就把点与弧画上：createGlobe 只建程序，颜色按令牌在这里合
    markersRef.current = paint(globe, palette, pointsRef.current);

    const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    let frame = 0;
    const tick = () => {
      if (!dragRef.current && !still) phiRef.current += SPIN;
      // 绕回一周：自动旋转和拖动都收在这里，长时间开着也不会把浮点精度耗光
      if (phiRef.current > Math.PI) phiRef.current -= Math.PI * 2;
      else if (phiRef.current < -Math.PI) phiRef.current += Math.PI * 2;
      globe.update({ phi: phiRef.current, theta: thetaRef.current, markers: markersRef.current });
      // 三角标记跟着自转重算屏幕坐标；转到球背面的藏起来。
      for (const point of pointsRef.current) {
        const el = triRefs.current[point.id ?? ''];
        if (!el) continue;
        const spot = projectAt(
          point.location[0],
          point.location[1],
          phiRef.current,
          thetaRef.current,
          edge,
        );
        el.style.transform = `translate3d(${spot.x.toFixed(1)}px, ${spot.y.toFixed(1)}px, 0) translate(-50%, -100%)`;
        el.style.opacity = spot.visible ? '1' : '0';
      }
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);

    // canvas 先透明再淡入：WebGL 初始化那一帧会闪一下白底。
    // 只在首次进入时淡入——尺寸变化会重建实例，那时再淡一次就是闪屏了。
    const fade = window.setTimeout(() => setReady(true), 0);

    return () => {
      window.clearTimeout(fade);
      cancelAnimationFrame(frame);
      globe.destroy();
      globeRef.current = null;
      // cobe 套在 canvas 外面的壳它自己不拆，挪回 canvas 再删壳
      const holder = canvas.parentElement;
      if (holder && holder !== box) {
        box.append(canvas);
        holder.remove();
      }
    };
  }, [sizeAttempt]);

  /*
   * 尺寸变了只改画布缓冲，不重建：重建会把镜头打回初始角度；而且 cobe 把 canvas 挪进了
   * 它自己插的壳，React 再按父节点关系 removeChild 会抛 "not a child of this node"。
   */
  useEffect(() => {
    const globe = globeRef.current;
    const edge = Math.min(size.w, size.h);
    if (!globe || edge === 0) return;
    globe.update({ width: edge, height: edge });
  }, [size.w, size.h]);

  const onPointerDown = (event: ReactPointerEvent<HTMLCanvasElement>) => {
    dragRef.current = { x: event.clientX, y: event.clientY };
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const onPointerMove = (event: ReactPointerEvent<HTMLCanvasElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    phiRef.current += (event.clientX - drag.x) * DRAG;
    const next = thetaRef.current + (event.clientY - drag.y) * DRAG;
    thetaRef.current = Math.min(THETA_LIMIT, Math.max(-THETA_LIMIT, next));
    dragRef.current = { x: event.clientX, y: event.clientY };
  };

  const endDrag = (event: ReactPointerEvent<HTMLCanvasElement>) => {
    dragRef.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  };

  return (
    <div
      ref={boxRef}
      className="relative mx-auto my-auto grid aspect-square w-full max-w-72 place-items-center"
    >
      {/*
        画布 100% 铺满容器：cobe 按 dpr 写 canvas 属性，没有 CSS 尺寸时会被裁掉一圈。
        也不挂随尺寸变的 key：换 key 会让 React 去删已被 cobe 挪进壳里的节点，抛 removeChild 失败。
      */}
      <canvas
        ref={canvasRef}
        role="img"
        aria-label={label}
        className="h-full w-full cursor-grab touch-none transition-opacity ease-sf active:cursor-grabbing"
        style={{ opacity: ready ? 0.55 : 0, transitionDuration: 'var(--sf-duration-slow)' }}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
      />
      {/*
        数据标签：位置由 projectAt 按当前 phi/theta 算（cobe 不对外暴露坐标）。
        配色 bg-fg + text-canvas：深色主题下浅底深字、浅色主题下自动反相，
        比写死两套色值省一套逻辑。
      */}
      {/*
        标签用 cobe 自己写的锚点定位：它在 canvas 旁边插了 1×1 的 div，
        style 里带 `anchor-name: --cobe-{id}` 和 left/top 百分比（dist 里是
        `a = "--cobe-" + id`）。用 position-anchor 引过来，位置与遮挡都由 cobe 负责，
        不用自己算投影；`--cobe-visible-{id}` 是它给的可见性变量（转到背面为 0）。
        配色 bg-fg + text-canvas：深色主题浅底深字、浅色主题自动反相。
      */}
      {points.slice(0, 5).map((point) => (
        <i
          key={point.id}
          aria-hidden
          className="pointer-events-none absolute flex items-baseline gap-1 rounded-tiny bg-ink px-1.5 py-0.5 font-mono text-kicker font-bold leading-none not-italic text-onimage shadow-pop transition-opacity duration-200"
          style={{
            positionAnchor: `--cobe-${point.id}`,
            bottom: 'anchor(top)',
            left: 'anchor(center)',
            translate: '-50% 0',
            opacity: `var(--cobe-visible-${point.id}, 0)`,
          } as CSSProperties}
        >
          {point.region}
          <b className="font-bold opacity-55">{point.count}</b>
        </i>
      ))}
    </div>
  );
}
