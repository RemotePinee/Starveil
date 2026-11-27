/**
 * 片库行内的「换分类」。
 *
 * 采集回来的片子分类经常要改（源站分类对不上、批量导入归错了组），
 * 但片库是只读资源页，走不到右侧编辑表单——之前只能下架重采。
 *
 * 只发 category_id 一个字段：后端 `vods/update` 对空值不覆盖，
 * 不像上下架那条路径要先取详情再把整列写回去，少一次请求也少一个竞态。
 */
import { useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { invalidateCategoriesCache, useCategoriesLite } from '@/lib/use-categories';
import { Modal } from '@/components/ui/Modal';
import { Select } from '@/components/ui/Select';
import type { Row } from './resource-utils';

/**
 * 片库可选的分类：含子分类（影片挂在末级分类上）。
 *
 * 所有片库行共享同一份 React Query `useCategoriesLite()` 缓存（60 秒 staleTime），
 * 避免 20 行表格并发打出 20 个 `categories` 请求。
 */
function useAllCategoryOptions(): { value: string; label: string }[] {
  const { data: cats = [] } = useCategoriesLite();
  return useMemo(() => {
    const byID = new Map(cats.map((c) => [c.id, c]));
    return cats
      .filter((c) => c.id > 0)
      .map((c) => {
        const parent = c.parent_id ? byID.get(c.parent_id) : undefined;
        return { value: String(c.id), label: parent ? `${parent.name} / ${c.name}` : c.name };
      });
  }, [cats]);
}

export function VodCategoryAction({ row, afterChange }: { row: Row; afterChange: () => void }) {
  const id = Number(row.id);
  const queryClient = useQueryClient();
  const options = useAllCategoryOptions();
  const [open, setOpen] = useState(false);
  const [current, setCurrent] = useState(0);
  const [value, setValue] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  // 列表行已带 category_id 时秒开弹窗；仅兼容老数据时才回落取详情。
  async function openDialog() {
    setOpen(true);
    setError('');
    if (typeof row.category_id === 'number') {
      const cid = row.category_id;
      setCurrent(cid);
      setValue(cid > 0 ? String(cid) : '');
      setLoading(false);
      return;
    }
    setValue('');
    setLoading(true);
    try {
      const detail = await api.get<{ category_id?: number }>(`vods/detail?id=${id}`);
      const cid = Number(detail.category_id ?? 0);
      setCurrent(cid);
      setValue(cid > 0 ? String(cid) : '');
    } catch (err) {
      setError(errorText(err, '读取当前分类失败，请重试'));
    } finally {
      setLoading(false);
    }
  }

  async function save() {
    const next = Number(value);
    if (next <= 0 || next === current) return;
    setBusy(true);
    setError('');
    try {
      await api.post('vods/update', { id, category_id: next });
      setOpen(false);
      void invalidateCategoriesCache(queryClient);
      afterChange();
    } catch (err) {
      setError(errorText(err, '换分类失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  const dirty = Number(value) > 0 && Number(value) !== current;

  return (
    <>
      <button type="button" className="row-act" onClick={() => void openDialog()}>
        换分类
      </button>

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title={`换分类 · ${String(row.name ?? '')}`}
        size="md"
        height="auto"
        footer={
          <>
            <span className="flex-1" />
            <button type="button" className="btn btn-ghost" onClick={() => setOpen(false)}>
              取消
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy || loading || !dirty}
              onClick={() => void save()}
            >
              {busy ? '保存中…' : '保存'}
            </button>
          </>
        }
      >
        <div className="flex flex-col gap-3 p-4">
          <p className="text-xs text-fg3">
            当前分类：{String(row.category ?? '未分类')}
          </p>
          {loading ? (
            <p className="text-xs text-fg3">读取中…</p>
          ) : (
            <Select
              value={value}
              options={[{ value: '', label: '选择分类' }, ...options]}
              onChange={setValue}
              ariaLabel="新分类"
            />
          )}
          {error ? <p className="text-xs text-tomato">{error}</p> : null}
          <p className="text-xs text-fg3">换分类只改归属，不动状态与排序；保存后列表立即刷新。</p>
        </div>
      </Modal>
    </>
  );
}
