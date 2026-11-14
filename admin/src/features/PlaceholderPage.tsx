import { Kicker, Tile } from '@/components/bento/Tile';

type PlaceholderPageProps = {
  title: string;
  description: string;
  /** 该页面后续要做的具体能力，先列清楚，避免实现时再猜需求。 */
  planned: string[];
};

/**
 * 占位页：沿用总览的 bento 语言，只列"这一步要交付什么"。
 * 不做假数据表格——假数据会让人误以为功能已经做完。
 */
export function PlaceholderPage({ title, description, planned }: PlaceholderPageProps) {
  return (
    <div className="bento">
      <Tile className="lg:col-span-12">
        <Kicker dot="lime">{title}</Kicker>
        <p className="mt-2 text-sm text-fg2">{description}</p>
        <ul className="mt-4 flex flex-col gap-2">
          {planned.map((item) => (
            <li key={item} className="flex items-start gap-2 text-sm text-fg2">
              <span aria-hidden className="mt-2 h-1 w-1 shrink-0 rounded-pill bg-lime" />
              {item}
            </li>
          ))}
        </ul>
      </Tile>
    </div>
  );
}
