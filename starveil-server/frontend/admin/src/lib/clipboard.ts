/**
 * 复制文本到剪贴板。
 *
 * 后台常挂在内网 http 下，navigator.clipboard 只在安全上下文（https / localhost）
 * 才可用，所以保留 textarea + execCommand 的退路；两条都失败返回 false，
 * 由调用方提示"手动选择"。
 */
export async function copyText(text: string): Promise<boolean> {
  if (text === '') return false;
  try {
    if (window.isSecureContext && navigator.clipboard) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 浏览器策略或用户授权拒绝：继续走下面的退路，不向上抛
  }
  return legacyCopy(text);
}

/** legacyCopy 是给非安全上下文用的退路，执行完立刻移除临时节点。 */
function legacyCopy(text: string): boolean {
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.opacity = '0';
  document.body.appendChild(area);
  area.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
  } catch {
    // execCommand 已被废弃，部分浏览器直接抛错：按复制失败处理
    ok = false;
  }
  document.body.removeChild(area);
  return ok;
}
