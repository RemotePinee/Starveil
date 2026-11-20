import { useNavigate, useSearch } from '@tanstack/react-router';
import { CatalogView } from './CatalogView';
import type { CatalogSearch } from './searchParams';
import { withoutType } from './searchParams';

function cleared(search: CatalogSearch): CatalogSearch {
  return { by: search.by, page: 1 };
}

export function FilterPage() {
  const search = useSearch({ from: '/filter' });
  const navigate = useNavigate();
  const selectedType = search.type ?? 0;

  return (
    <CatalogView
      search={search}
      selectedType={selectedType}
      onSearch={(next) => void navigate({ to: '/filter', search: withoutType(next) })}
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
