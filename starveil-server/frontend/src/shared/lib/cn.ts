import { clsx, type ClassValue } from 'clsx';
import { extendTailwindMerge } from 'tailwind-merge';

/**
 * 注册 tokens.css 中的自定义字号与圆角令牌，防止 tailwind-merge 将
 * `text-body` / `text-kicker` 等字号类误判为文字颜色类而覆盖 `text-on-accent`。
 */
const customTwMerge = extendTailwindMerge({
  extend: {
    classGroups: {
      'font-size': [{ text: ['micro', 'kicker', 'body', 'title', 'heading', 'display', 'hero'] }],
      rounded: [{ rounded: ['poster', 'card', 'panel', 'control', 'button', 'pill'] }],
    },
  },
});

export function cn(...inputs: ClassValue[]): string {
  return customTwMerge(clsx(inputs));
}
