/**
 * PlansEditor：会员套餐编辑器。
 *
 * 存的还是 `vip_plans` 这个 JSON 字符串（客户端/插件都按它解析），
 * 但后台不该让人手写 JSON——之前那格直接显示 `[]`，谁也看不出来是什么。
 *
 * 每一项的字段照插件 Service\Plans::all() 的结构：
 * `{id, group_id, period(day|week|month|year), days, price_yuan}`。
 */
import { Select } from '@/components/ui/Select';

export type Plan = {
  id: number;
  group_id: number;
  period: string;
  days: number;
  price_yuan: number;
};

const PERIODS = [
  { value: 'day', label: '日卡' },
  { value: 'week', label: '周卡' },
  { value: 'month', label: '月卡' },
  { value: 'year', label: '年卡' },
];

/** 解析失败时返回空数组：脏数据不该让整页崩掉。 */
export function parsePlans(raw: string): Plan[] {
  try {
    const v = JSON.parse(raw || '[]');
    if (!Array.isArray(v)) return [];
    return v.map((p, i) => ({
      id: Number(p?.id ?? i + 1),
      group_id: Number(p?.group_id ?? 0),
      period: String(p?.period ?? 'month'),
      days: Number(p?.days ?? 30),
      price_yuan: Number(p?.price_yuan ?? 0),
    }));
  } catch {
    return [];
  }
}

export function PlansEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const plans = parsePlans(value);
  const emit = (next: Plan[]) => onChange(JSON.stringify(next));

  const patch = (index: number, part: Partial<Plan>) => {
    emit(plans.map((p, i) => (i === index ? { ...p, ...part } : p)));
  };

  return (
    <div className="flex flex-1 flex-col gap-1.5">
      {plans.length === 0 ? (
        <p className="text-kicker text-fg3">还没配套餐；留空时按会员组积分自动折算</p>
      ) : null}

      {plans.map((p, i) => (
        <div key={`${p.id}-${i}`} className="flex items-center gap-1.5">
          <Select
            className="w-20"
            value={p.period}
            options={PERIODS}
            ariaLabel="周期"
            onChange={(v) => patch(i, { period: v, days: v === 'day' ? 1 : v === 'week' ? 7 : v === 'month' ? 30 : 365 })}
          />
          <input
            value={String(p.days)}
            inputMode="numeric"
            aria-label="天数"
            onChange={(e) => patch(i, { days: Number(e.target.value || 0) })}
            className="h-7 w-14 rounded-control bg-tile2 px-2 text-mini text-fg outline-none"
          />
          <input
            value={String(p.price_yuan)}
            inputMode="decimal"
            aria-label="价格"
            onChange={(e) => patch(i, { price_yuan: Number(e.target.value || 0) })}
            className="h-7 w-16 rounded-control bg-tile2 px-2 text-mini text-fg outline-none"
          />
          <span className="text-kicker text-fg3">元</span>
          <button
            type="button"
            className="row-act row-act-danger ml-auto"
            onClick={() => emit(plans.filter((_, idx) => idx !== i))}
          >
            删除
          </button>
        </div>
      ))}

      <button
        type="button"
        className="btn btn-ghost h-7 self-start text-mini"
        onClick={() =>
          emit([
            ...plans,
            { id: plans.length + 1, group_id: 0, period: 'month', days: 30, price_yuan: 0 },
          ])
        }
      >
        + 增加套餐
      </button>
    </div>
  );
}
