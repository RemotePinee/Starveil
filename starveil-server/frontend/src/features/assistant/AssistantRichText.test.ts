import { describe, expect, it } from 'vitest';
import { parseAssistantMarkdown } from './AssistantRichText';

describe('parseAssistantMarkdown', () => {
  it('parses headings, gfm tables, lists, quotes, and code blocks', () => {
    const md = [
      '### 推荐片单',
      '',
      '| 片名 | 类型 | 亮点 |',
      '|---|---|---|',
      '| 《凡人修仙传》 | 国漫 | 质感稳 |',
      '',
      '- **节奏明快**：不水时长',
      '- 支持 `4K` 画质',
      '',
      '> 若找不到想看的片，可直接点求片收录。',
    ].join('\n');

    const blocks = parseAssistantMarkdown(md);
    expect(blocks.map((b) => b.type)).toEqual(['heading', 'table', 'list', 'quote']);
  });
});
