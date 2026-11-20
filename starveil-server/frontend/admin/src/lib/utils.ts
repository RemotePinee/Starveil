import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

/**
 * 合并 className：clsx 负责条件拼装，tailwind-merge 负责消掉互相冲突的工具类
 * （`px-2` 与 `px-4` 同时出现时只留后者）。shadcn 那套组件都按这个约定写。
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}
