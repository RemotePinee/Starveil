import { useEffect, useState } from 'react';
import { GrainGradient } from '@paper-design/shaders-react';

/**
 * 登录页背景：带颗粒的多色渐变（`@paper-design/shaders` 的 GrainGradient）。
 *
 * 参数与参考站逐项对齐——不是"照着做"，是同一组值：
 *
 *   colors     青 / 紫 / 洋红 / 全透明深蓝   四个色带，最后一个的 alpha 是 00
 *   colorBack  全透明                        真黑由页面的 bg-scrim 提供
 *   softness   1                             色带之间完全过渡，没有硬边
 *   intensity  0.7                           色带互相挤压的强度
 *   noise      0.28                          颗粒感的来源，也是"电影感"的来源
 *   shape      "corners"                     四角形变轨迹，色带从边角流动
 *   speed      1（库默认，未显式传）           它本身就在动，不需要额外动画
 *
 * 为什么不是 MeshGradient：一开始猜错了组件。MeshGradient 的参数是
 * distortion / swirl / grainMixer，而参考站传的是 softness / intensity / noise / shape，
 * 只有 GrainGradient 有这一组——组件不同，效果就永远对不上。
 *
 * 颜色与底色都从令牌读，组件里不写色值：令牌闸门会拦，换主题时也跟不上。
 */
export function MeshBackdrop({ className }: { className?: string }) {
  const [palette, setPalette] = useState<string[]>([]);
  const [back, setBack] = useState<string>('');

  useEffect(() => {
    const styles = getComputedStyle(document.documentElement);
    const read = ['--sf-mesh-1', '--sf-mesh-2', '--sf-mesh-3', '--sf-mesh-4']
      .map((key) => styles.getPropertyValue(key).trim())
      .filter(Boolean);
    setPalette(read);
    setBack(styles.getPropertyValue('--sf-mesh-back').trim());
  }, []);

  // 令牌还没读到就先不渲染：着色器收到空色板会先画一帧黑，比空白更难看
  if (palette.length === 0 || back === '') return null;

  return (
    <GrainGradient
      className={className}
      colors={palette}
      colorBack={back}
      softness={1}
      intensity={0.7}
      noise={0.28}
      shape="corners"
    />
  );
}
