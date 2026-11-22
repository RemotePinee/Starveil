/**
 * 首页运营的分类下拉：轮播 / 首页栏目 / 快捷入口 / 三个推荐位共用。
 *
 * 只列父分类：App 顶部 Tab 用顶级分类，配在子分类上的运营位客户端永远取不到。
 * 0 表示首页/全局：Web 首页与 App「推荐」Tab 都只取 category_id=0 的行；
 * 分类 N 的 Tab 额外叠加自己那一行。下拉取不到时只保留 0，不影响编辑已有配置。
 */
import { useEffect, useState } from 'react';
import { Select } from '@/components/ui/Select';
import { api } from '@/lib/api';

type Category = { id: number; name: string; parent_id?: number };

/** 分类选项；`all` 为 true 时在最前面加「全部分类」（筛选用，不是保存值）。 */
export function useCategoryOptions(all = false): { value: string; label: string }[] {
  const [cats, setCats] = useState<Category[]>([]);

  useEffect(() => {
    void api
      .get<{ list: Category[] }>('categories')
      .then((res) => setCats(res.list ?? []))
      .catch(() => undefined); // 分类只用于选择；取不到仍可编辑 category_id=0 的全局配置
  }, []);

  const options = [
    { value: '0', label: '首页 / 全局' },
    ...cats
      .filter((c) => !c.parent_id)
      .map((c) => ({ value: String(c.id), label: c.name })),
  ];
  return all ? [{ value: '', label: '全部分类' }, ...options] : options;
}

type Props = {
  value: string;
  onChange: (value: string) => void;
  ariaLabel?: string;
  id?: string;
  all?: boolean;
};

/** 保存型分类下拉；传 all 时用于列表筛选（空串 = 不过滤）。 */
export function CategorySelect({ value, onChange, ariaLabel = '分类', id, all }: Props) {
  return (
    <Select
      value={value}
      options={useCategoryOptions(all)}
      onChange={onChange}
      ariaLabel={ariaLabel}
      id={id}
    />
  );
}
