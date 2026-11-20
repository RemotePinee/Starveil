import { Info } from '@phosphor-icons/react';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/components/ui/Toast';
import { ResourcePage } from '@/features/resources/ResourcePage';

type GroupRow = {
  id: number;
  name: string;
  status: string;
  is_default: boolean;
  guest_default: boolean;
};

/**
 * 会员组：两个全局归入组用下拉框选，不再塞进每一行的开关。
 *
 * 这两个角色是全局唯一的：保存时后端在同一事务里清掉旧标记，
 * 所以"换组"就是重新选一下，不需要先取消再设置。
 *
 * 布局必须包在 `flex min-h-0 flex-1 flex-col` 里：外壳是纵向 flex，
 * ResourcePage 的 `.workbench` 靠 `flex:1` 撑满剩余高度；外面套普通 div，
 * 表格只会按内容高度收住，下面留一大片空黑。
 */
export function GroupsPage() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [registerId, setRegisterId] = useState('');
  const [guestId, setGuestId] = useState('');
  const [error, setError] = useState('');

  const query = useQuery({
    queryKey: ['groups', 'roles'],
    queryFn: () => api.get<{ list: GroupRow[] }>('groups'),
  });
  const groups = query.data?.list ?? [];
  const options = groups
    .filter((group) => group.status === 'published')
    .map((group) => ({ value: String(group.id), label: group.name }));

  // 没动过下拉框时展示服务端当前值；动过就以本地选择为准。
  const currentRegister = registerId || String(groups.find((group) => group.is_default)?.id ?? '');
  const currentGuest = guestId || String(groups.find((group) => group.guest_default)?.id ?? '');

  const save = useMutation({
    mutationFn: () =>
      api.post('groups/defaults', {
        register_id: Number(currentRegister),
        guest_id: Number(currentGuest),
      }),
    onSuccess: () => {
      setError('');
      toast.success('已保存自动归入组');
      void queryClient.invalidateQueries({ queryKey: ['groups', 'roles'] });
      void queryClient.invalidateQueries({ queryKey: ['resource', 'groups'] });
    },
    onError: (err) => setError(errorText(err)),
  });

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-[var(--sf-space-3)]">
      <section className="flex flex-wrap items-end gap-[var(--sf-space-3)] rounded-card bg-tile px-[var(--sf-space-4)] py-[var(--sf-space-3)]">
        <div className="mr-auto min-w-52">
          <div className="flex items-center gap-1.5">
            <h2 className="text-title font-semibold text-fg">自动归入</h2>
            <Tooltip text="至少需要两个启用状态的组，才能分别承担注册归入与设备归入。两个角色全局唯一，保存时自动从原组转移；担任角色的组不允许删除。">
              <Info className="size-3.5 text-fg3" aria-hidden />
            </Tooltip>
          </div>
          <p className="mt-1 text-mini leading-5 text-fg3">
            两个角色全局唯一，保存时自动从原组转移；担任角色的组不允许删除。
          </p>
        </div>
        <label htmlFor="group-register" className="flex w-56 flex-col gap-1 text-kicker text-fg2">
          注册后归入
          <Select
            id="group-register"
            value={currentRegister}
            options={options}
            onChange={setRegisterId}
            ariaLabel="注册后归入"
            placeholder="选择会员组"
          />
        </label>
        <label htmlFor="group-guest" className="flex w-56 flex-col gap-1 text-kicker text-fg2">
          设备登录归入
          <Select
            id="group-guest"
            value={currentGuest}
            options={options}
            onChange={setGuestId}
            ariaLabel="设备登录归入"
            placeholder="选择游客组"
          />
        </label>
        <button
          type="button"
          className="btn btn-primary"
          disabled={save.isPending || !currentRegister || !currentGuest}
          onClick={() => save.mutate()}
        >
          {save.isPending ? '保存中…' : '保存'}
        </button>
      </section>
      {error ? <p className="shrink-0 text-mini text-tomato">{error}</p> : null}

      <ResourcePage name="groups" />
    </div>
  );
}
