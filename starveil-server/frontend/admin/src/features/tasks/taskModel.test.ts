import { describe, expect, it } from 'vitest';
import {
  draftFromTaskRow,
  emptyTaskDraft,
  formatTaskTarget,
  validateTaskDraft,
} from './taskModel';

describe('积分任务表单校验与格式化', () => {
  it('watch 目标会换算成分钟说明，其余动作显示次数', () => {
    expect(formatTaskTarget('watch', 1800)).toBe('30 分钟');
    expect(formatTaskTarget('watch', 90)).toBe('90 秒');
    expect(formatTaskTarget('sign', 1)).toBe('1 次');
  });

  it('校验任务名称、积分数与目标边界', () => {
    const valid = emptyTaskDraft(2);
    valid.task_name = '观看 30 分钟';
    expect(validateTaskDraft(valid)).toBe('');

    expect(validateTaskDraft({ ...valid, task_name: '  ' })).toBe('请填写任务名称');
    expect(validateTaskDraft({ ...valid, task_points: '-1' })).toContain('奖励积分');
    expect(validateTaskDraft({ ...valid, task_action: 'sign', task_target: '101' })).toContain('不能超过 100');
    expect(validateTaskDraft({ ...valid, task_target: '0' })).toContain('目标值');
  });

  it('draftFromTaskRow 能回填已有任务并规范 action', () => {
    const draft = draftFromTaskRow({
      id: 2,
      task_name: '观看时长',
      task_type: 1,
      task_action: 'watch',
      task_icon: '',
      task_desc: '看满 30 分钟',
      task_points: 10,
      task_target: 1800,
      task_sort: 2,
      task_status: 1,
      today_completed: 4,
      today_claimed: 2,
    });
    expect(draft).toMatchObject({
      id: 2,
      task_name: '观看时长',
      task_action: 'watch',
      task_points: '10',
      task_target: '1800',
      task_status: 1,
    });
  });
});
