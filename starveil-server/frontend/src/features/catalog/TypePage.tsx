import { useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { CatalogView } from './CatalogView';
import type { CatalogSearch } from './searchParams';
import { withoutType } from './searchParams';

function cleared(search: CatalogSearch): CatalogSearch {
  return { by: search.by, page: 1 };
}

export function TypePage() {
  const { typeId } = useParams({ from: '/type/$typeId' });
  const search = useSearch({ from: '/type/$typeId' });
  const navigate = useNavigate();
  const selectedType = Number(typeId) || 0;

  return (
    <CatalogView
      search={search}
      selectedType={selectedType}
      onSearch={(next) =>
        void navigate({
          to: '/type/$typeId',
          params: { typeId: String(selectedType) },
          search: withoutType(next),
        })
      }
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
