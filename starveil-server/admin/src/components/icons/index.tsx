/**
 * 后台图标：统一走 Phosphor 图标库，不再手画 path。
 *
 * 为什么换：手画 SVG 是每个图标各写一段 path，改粗细要逐个改、新增图标只能照着描，
 * 而且和客户端那套图标风格对不上。现在全站用同一套图标，
 * 粗细由入口的 `IconContext` 统一给 `bold`——笔画更实、端点圆润，
 * 在后台这种小尺寸下比细线更容易看清。
 *
 * 导出名保持不变：调用点只认 `IconGrid` 这类语义名，换库不用改页面。
 * 尺寸仍由 `className` 控制，颜色跟随 `currentColor`。
 */
import type { ComponentType, ReactElement } from 'react';
import {
  Bell,
  Broadcast,
  FilmSlate,
  House,
  Receipt,
  SlidersHorizontal,
  SquaresFour,
  Tag,
  UploadSimple,
  User,
  Wallet,
  type IconProps,
} from '@phosphor-icons/react';

type Props = { className?: string };

/** 统一包装：只暴露 className，并标记 aria-hidden（这些图标都是文字旁的装饰）。 */
function wrap(Icon: ComponentType<IconProps>) {
  return function IconWrap({ className }: Props): ReactElement {
    return <Icon className={className} aria-hidden />;
  };
}

export const IconGrid = wrap(SquaresFour);
export const IconHome = wrap(House);
export const IconFilm = wrap(FilmSlate);
export const IconTag = wrap(Tag);
export const IconRadio = wrap(Broadcast);
export const IconBell = wrap(Bell);
export const IconUpload = wrap(UploadSimple);
export const IconReceipt = wrap(Receipt);
export const IconWallet = wrap(Wallet);
export const IconUser = wrap(User);
export const IconSliders = wrap(SlidersHorizontal);
