export type TaskAction = 'sign' | 'watch' | 'share';

export type TaskRow = {
  id: number;
  task_name: string;
  task_type: number;
  task_action: TaskAction | string;
  task_icon: string;
  task_desc: string;
  task_points: number;
  task_target: number;
  task_sort: number;
  task_status: number;
  today_completed: number;
  today_claimed: number;
};

export type TaskDraft = {
  id: number;
  task_name: string;
  task_type: number;
  task_action: TaskAction;
  task_desc: string;
  task_points: string;
  task_target: string;
  task_sort: string;
  task_status: number;
};

export const TASK_ACTION_OPTIONS: { value: TaskAction; label: string }[] = [
  { value: 'sign', label: 'sign · 每日签到' },
  { value: 'watch', label: 'watch · 累计观看时长（秒）' },
  { value: 'share', label: 'share · 每日首次分享' },
];

export const ACTION_LABEL: Record<string, string> = {
  sign: '每日签到',
  watch: '观看时长',
  share: '每日分享',
};

export function normalizeAction(raw: string): TaskAction {
  if (raw === 'watch' || raw === 'share') return raw;
  return 'sign';
}

export function emptyTaskDraft(nextSort = 1): TaskDraft {
  return {
    id: 0,
    task_name: '',
    task_type: 1,
    task_action: 'watch',
    task_desc: '',
    task_points: '10',
    task_target: '1800',
    task_sort: String(nextSort),
    task_status: 1,
  };
}

export function draftFromTaskRow(row: TaskRow): TaskDraft {
  return {
    id: row.id,
    task_name: row.task_name,
    task_type: row.task_type || 1,
    task_action: normalizeAction(row.task_action),
    task_desc: row.task_desc ?? '',
    task_points: String(row.task_points ?? 0),
    task_target: String(row.task_target ?? 1),
    task_sort: String(row.task_sort ?? 0),
    task_status: row.task_status === 0 ? 0 : 1,
  };
}

export function formatTaskTarget(action: string, target: number): string {
  if (action === 'watch') {
    if (target >= 60 && target % 60 === 0) {
      return `${target / 60} 分钟`;
    }
    return `${target} 秒`;
  }
  return `${target} 次`;
}

export function validateTaskDraft(draft: TaskDraft): string {
  const name = draft.task_name.trim();
  if (!name) return '请填写任务名称';
  if (name.length > 40) return '任务名称不能超过 40 个字';
  if (draft.task_desc.trim().length > 120) return '任务说明不能超过 120 个字';

  const points = Number(draft.task_points);
  if (!Number.isInteger(points) || points < 0 || points > 100000) {
    return '奖励积分须为 0 ~ 100000 的整数';
  }

  const target = Number(draft.task_target);
  if (!Number.isInteger(target) || target < 1 || target > 86400) {
    return '目标值须为 1 ~ 86400 的整数';
  }
  if (draft.task_action !== 'watch' && target > 100) {
    return '签到或分享任务目标次数不能超过 100';
  }

  const sort = Number(draft.task_sort);
  if (!Number.isInteger(sort) || sort < 0) {
    return '排序值须为非负整数';
  }
  return '';
}
