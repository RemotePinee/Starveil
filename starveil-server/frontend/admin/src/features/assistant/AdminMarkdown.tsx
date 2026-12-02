/**
 * 后台 AI 助手轻量 Markdown 渲染器（纯 React 节点，无 dangerouslySetInnerHTML）。
 *
 * 覆盖 Agent/知识库输出高频语法：标题（#..####）、GFM 表格、代码块、引用、
 * 有序/无序列表、行内 **加粗**、行内 `代码` 与 `《片名》` 高亮。
 */
import type { ReactNode } from 'react';

export type MdBlock =
  | { type: 'heading'; level: number; text: string }
  | { type: 'table'; headers: string[]; rows: string[][] }
  | { type: 'code'; lang: string; code: string }
  | { type: 'quote'; text: string }
  | { type: 'list'; ordered: boolean; items: { marker: string; text: string }[] }
  | { type: 'paragraph'; text: string };

const INLINE_RE = /(\*\*[^*]+\*\*|`[^`]+`|《[^》]+》)/g;
const TABLE_SEP_RE = /^\s*\|?(?:\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?\s*$/;

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  return trimmed.split('|').map((cell) => cell.trim());
}

function isTableStart(lines: string[], index: number): boolean {
  const cur = lines[index] ?? '';
  const next = lines[index + 1] ?? '';
  return cur.includes('|') && TABLE_SEP_RE.test(next);
}

/** 将 Markdown 文本切分为结构化块，便于流式与终态复用同一套排版。 */
export function parseMarkdownBlocks(raw: string): MdBlock[] {
  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const blocks: MdBlock[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i]!;
    const trimmed = line.trim();
    if (!trimmed) {
      i += 1;
      continue;
    }

    if (trimmed.startsWith('```')) {
      const lang = trimmed.slice(3).trim();
      const codeLines: string[] = [];
      i += 1;
      while (i < lines.length && !lines[i]!.trim().startsWith('```')) {
        codeLines.push(lines[i]!);
        i += 1;
      }
      if (i < lines.length) i += 1;
      blocks.push({ type: 'code', lang, code: codeLines.join('\n') });
      continue;
    }

    const heading = trimmed.match(/^(#{1,4})\s+(.+)$/);
    if (heading) {
      blocks.push({ type: 'heading', level: heading[1]!.length, text: heading[2]! });
      i += 1;
      continue;
    }

    if (isTableStart(lines, i)) {
      const headers = splitTableRow(lines[i]!);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i]!.includes('|') && lines[i]!.trim() !== '') {
        rows.push(splitTableRow(lines[i]!));
        i += 1;
      }
      blocks.push({ type: 'table', headers, rows });
      continue;
    }

    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i]!.trim().startsWith('>')) {
        quoteLines.push(lines[i]!.trim().replace(/^>\s?/, ''));
        i += 1;
      }
      blocks.push({ type: 'quote', text: quoteLines.join('\n') });
      continue;
    }

    const listMatch = trimmed.match(/^([-*•]|\d+[.、])\s+(.+)$/);
    if (listMatch) {
      const ordered = /^\d/.test(listMatch[1]!);
      const items: { marker: string; text: string }[] = [];
      while (i < lines.length) {
        const curTrim = lines[i]!.trim();
        const m = curTrim.match(/^([-*•]|\d+[.、])\s+(.+)$/);
        if (!m || /^\d/.test(m[1]!) !== ordered) break;
        items.push({ marker: m[1]!, text: m[2]! });
        i += 1;
      }
      blocks.push({ type: 'list', ordered, items });
      continue;
    }

    const paraLines: string[] = [trimmed];
    i += 1;
    while (i < lines.length) {
      const next = lines[i]!.trim();
      if (
        !next ||
        next.startsWith('```') ||
        next.startsWith('>') ||
        /^(#{1,4})\s+/.test(next) ||
        /^([-*•]|\d+[.、])\s+/.test(next) ||
        isTableStart(lines, i)
      ) {
        break;
      }
      paraLines.push(next);
      i += 1;
    }
    blocks.push({ type: 'paragraph', text: paraLines.join('\n') });
  }

  return blocks;
}

function renderInline(text: string): ReactNode[] {
  return text.split(INLINE_RE).map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return (
        <strong key={idx} className="font-semibold text-fg">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code
          key={idx}
          className="rounded-control bg-tile2 px-1 py-0.5 font-mono text-mini text-lime"
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    if (part.startsWith('《') && part.endsWith('》') && part.length > 2) {
      return (
        <span key={idx} className="font-medium text-lime">
          {part}
        </span>
      );
    }
    return <span key={idx}>{part}</span>;
  });
}

export function AdminMarkdown({
  text,
  streaming = false,
}: {
  text: string;
  streaming?: boolean;
}) {
  const blocks = parseMarkdownBlocks(text);
  const lastIdx = blocks.length - 1;

  return (
    <div className="flex flex-col gap-2 text-xs leading-5 text-fg2">
      {blocks.map((block, index) => {
        const cursor =
          streaming && index === lastIdx ? (
            <span className="ml-1 inline-block h-3 w-1.5 animate-pulse rounded-xs bg-lime align-middle" />
          ) : null;

        if (block.type === 'heading') {
          return (
            <h3
              key={index}
              className="mt-1 font-semibold text-fg first:mt-0"
            >
              {renderInline(block.text)}
              {cursor}
            </h3>
          );
        }

        if (block.type === 'table') {
          return (
            <div key={index} className="overflow-x-auto rounded-control border border-soft bg-canvas/50">
              <table className="w-full border-collapse text-left text-mini">
                <thead>
                  <tr className="border-b border-soft bg-tile2/70 text-fg">
                    {block.headers.map((h, col) => (
                      <th key={col} className="px-2.5 py-1.5 font-medium whitespace-nowrap">
                        {renderInline(h)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {block.rows.map((row, rIdx) => (
                    <tr key={rIdx} className="border-b border-soft/60 last:border-b-0">
                      {block.headers.map((_, col) => (
                        <td key={col} className="px-2.5 py-1.5 text-fg2">
                          {renderInline(row[col] ?? '')}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          );
        }

        if (block.type === 'code') {
          return (
            <pre
              key={index}
              className="overflow-x-auto rounded-control border border-soft bg-canvas px-3 py-2 font-mono text-mini leading-4 text-fg2"
            >
              <code>{block.code}</code>
            </pre>
          );
        }

        if (block.type === 'quote') {
          return (
            <blockquote
              key={index}
              className="border-l-2 border-lime/60 pl-2.5 text-fg3"
            >
              {renderInline(block.text)}
              {cursor}
            </blockquote>
          );
        }

        if (block.type === 'list') {
          return (
            <div key={index} className="flex flex-col gap-1">
              {block.items.map((item, itemIdx) => (
                <div key={itemIdx} className="flex items-start gap-2 pl-0.5">
                  <span className="shrink-0 font-mono text-mini text-lime" aria-hidden>
                    {block.ordered ? item.marker : '•'}
                  </span>
                  <span className="min-w-0 flex-1">
                    {renderInline(item.text)}
                    {itemIdx === block.items.length - 1 ? cursor : null}
                  </span>
                </div>
              ))}
            </div>
          );
        }

        return (
          <p key={index} className="whitespace-pre-line">
            {renderInline(block.text)}
            {cursor}
          </p>
        );
      })}
    </div>
  );
}
