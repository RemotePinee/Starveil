export type LegalDoc = 'terms' | 'privacy';
export type LegalSearch = { doc?: LegalDoc };

/** /terms?doc=privacy 与用户协议共用一页；未知值回落到用户协议。 */
export function validateLegalSearch(raw: Record<string, unknown>): LegalSearch {
  return { doc: raw.doc === 'privacy' ? 'privacy' : 'terms' };
}
