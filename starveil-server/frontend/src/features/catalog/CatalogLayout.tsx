import { useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { CatalogView } from './CatalogView';
import { validateCatalogSearch, withoutType, type CatalogSearch } from './searchParams';

function cleared(search: CatalogSearch): CatalogSearch {
  return { by: search.by, page: 1 };
}

/**
 * 片库共享布局容器：/filter 与 /type/:typeId 共享同一个已挂载实例，
 * 切分类时保留已拉取海报墙、横向滚动位置与排序胶囊指示器，不重播整页进场动画。
 */
export function CatalogLayout() {
  const params = useParams({ strict: false }) as { typeId?: string };
  const rawSearch = useSearch({ strict: false }) as Record<string, unknown>;
  const search = validateCatalogSearch(rawSearch);
  const navigate = useNavigate();

  const paramType = Number(params.typeId) || 0;
  const selectedType = paramType > 0 ? paramType : (search.type ?? 0);

  return (
    <CatalogView
      search={search}
      selectedType={selectedType}
      onSearch={(next) => {
        if (paramType > 0) {
          void navigate({
            to: '/type/$typeId',
            params: { typeId: String(paramType) },
            search: withoutType(next),
          });
        } else {
          void navigate({ to: '/filter', search: withoutType(next) });
        }
      }}
      onTypeChange={(next) => {
        if (next > 0) {
          void navigate({ to: '/type/$typeId', params: { typeId: String(next) }, search: cleared(search) });
        } else {
          void navigate({ to: '/filter', search: cleared(search) });
        }
      }}
    />
  );
}
