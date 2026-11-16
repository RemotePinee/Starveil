import { FieldControl } from '@/components/ui/FieldControl';
import type { Field } from './schema';
import { groupFields } from './resource-utils';

/**
 * 目录页右栏的表单字段。
 *
 * 单独成文件有两个原因：
 *   1. ResourcePage 已经贴着 450 行硬上限，表单渲染是最独立的一块；
 *   2. 按 section 分组这件事对「会员组 → 权限」这类持续增长的字段很重要，
 *      独立出来才好单独测。
 *
 * 分组规则见 groupFields：只有相邻且 section 相同的字段会并进同一块。
 */
export function ResourceFormFields({
  fields,
  values,
  onChange,
}: {
  fields: Field[];
  values: Record<string, unknown>;
  onChange: (key: string, value: unknown) => void;
}) {
  return (
    <div className="flex flex-col gap-4 p-4">
      {groupFields(fields).map((group, i) => (
        <div key={group.section ?? `_${i}`} className="flex flex-col gap-3">
          {group.section ? (
            <div className="flex items-center gap-2">
              <span className="text-mini font-semibold text-fg2">{group.section}</span>
              <span className="h-px flex-1 bg-soft" />
            </div>
          ) : null}
          {group.fields.map((field) => (
            <FieldControl
              key={field.key}
              field={field}
              value={values[field.key]}
              onChange={(v) => onChange(field.key, v)}
            />
          ))}
        </div>
      ))}
    </div>
  );
}
