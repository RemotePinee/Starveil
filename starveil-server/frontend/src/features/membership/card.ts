export type CardParts = { cardNo: string; cardPwd: string };

/**
 * 单码是默认形态；历史两段卡允许用 `-` / `:` / 空白粘贴。
 * 只拆两段：超过两段说明输入本身不对，原样交给服务端拒绝，不在前端猜。
 */
export function splitCardCode(raw: string): CardParts {
  const code = raw.trim().toUpperCase();
  const parts = code.split(/[-:\s]+/).filter(Boolean);
  return parts.length === 2
    ? { cardNo: parts[0] ?? '', cardPwd: parts[1] ?? '' }
    : { cardNo: code, cardPwd: '' };
}

/** H5 支付页：参数必须走 URLSearchParams，渠道码/订单号里的 & 不能改写查询串。 */
export function payPageUrl(payment: string, orderCode: string): string {
  const query = new URLSearchParams({ payment, order_code: orderCode });
  return `/api/v1.user/pay?${query.toString()}`;
}
