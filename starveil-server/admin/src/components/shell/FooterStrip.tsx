/**
 * 底部状态条：品牌 / 环境 / 关键计数 / 时间。
 * 与拍板稿一致——等宽小字、宽字距，只在最底部占 18px。
 */
export function FooterStrip() {
  const now = new Date();
  const stamp = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')} ${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`;

  return (
    <footer className="flex h-(--sf-footer-height) shrink-0 items-center gap-4 font-mono text-xs font-bold uppercase tracking-widest text-fg3">
      <span>STARVEIL</span>
      <b className="text-fg2">MAIN</b>
      <span>API V1</span>
      <span className="flex-1" />
      <span>采集 3</span>
      <span>待审 63</span>
      <span>P95 38MS</span>
      <span>{stamp}</span>
    </footer>
  );
}
