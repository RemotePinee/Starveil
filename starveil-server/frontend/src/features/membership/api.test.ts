import { describe, expect, it } from 'vitest';
import type { MemberGroupCatalog } from '@/shared/api/types';
import { vipPlans } from './api';

const catalog: MemberGroupCatalog = {
  list: {
    '1': { group_id: 1, group_name: '普通', group_status: 1, group_points_day: 0, group_points_week: 0, group_points_month: 0, group_points_year: 0, plans: [] },
    '3': {
      group_id: 3,
      group_name: 'VIP',
      group_status: 1,
      group_points_day: 0,
      group_points_week: 0,
      group_points_month: 0,
      group_points_year: 0,
      plans: [{ plan_id: 9, title: '月卡', period: 'month', days: 30, price_yuan: 30, points_price: 300 }],
    },
  },
};

describe('vipPlans', () => {
  it('reads the VIP group plans', () => {
    expect(vipPlans(catalog)).toHaveLength(1);
    expect(vipPlans(catalog)[0]?.plan_id).toBe(9);
  });

  it('falls back to the first group with plans', () => {
    const fallback: MemberGroupCatalog = {
      list: {
        '1': { ...catalog.list['1']!, plans: [{ plan_id: 4, title: '周卡', period: 'week', days: 7, price_yuan: 10, points_price: 0 }] },
      },
    };
    expect(vipPlans(fallback)[0]?.plan_id).toBe(4);
  });

  it('returns an empty list for missing data', () => {
    expect(vipPlans(undefined)).toEqual([]);
  });

  it('handles null plans from Go nil slice without throwing', () => {
    const nullPlans: MemberGroupCatalog = {
      list: {
        '4': { ...catalog.list['1']!, group_id: 4, plans: null },
      },
    };
    expect(vipPlans(nullPlans)).toEqual([]);
  });
});
