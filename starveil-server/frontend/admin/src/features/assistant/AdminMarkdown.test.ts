import { describe, expect, it } from 'vitest';
import { parseMarkdownBlocks } from './AdminMarkdown';

describe('parseMarkdownBlocks', () => {
  it('parses headings, gfm tables, lists, quotes, and code blocks', () => {
    const md = [
      '## 当前配置',
      '',
      '| 键 | 值 | 说明 |',
      '|---|---|---|',
      '| `assistant.rerank.enabled` | 0 | 关闭 |',
      '| `assistant.max_cards` | 6 | 最多卡片 |',
      '',
      '几点提醒：',
      '- 游客额度最低',
      '- `rerank.enabled=0` 暂不生效',
      '',
      '> 请在系统设置核对短剧分类 ID。',
      '',
      '```json',
      '{"ok":true}',
      '```',
    ].join('\n');

    const blocks = parseMarkdownBlocks(md);
    expect(blocks.map((b) => b.type)).toEqual([
      'heading',
      'table',
      'paragraph',
      'list',
      'quote',
      'code',
    ]);
    const table = blocks[1];
    expect(table?.type).toBe('table');
    if (table?.type === 'table') {
      expect(table.headers).toEqual(['键', '值', '说明']);
      expect(table.rows).toHaveLength(2);
      expect(table.rows[0]?.[0]).toBe('`assistant.rerank.enabled`');
    }
  });
});
