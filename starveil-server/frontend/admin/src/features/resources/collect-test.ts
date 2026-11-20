import { api } from '@/lib/api';

/**
 * 采集源连通性测试。
 *
 * 后端按苹果CMS 的方式探测：先 ac=list&at=json，解析失败再 at=xml；
 * 回包给出真实格式与分类数，调用方把它写回表单的 api_type。
 *
 * 单独一个文件而不是塞在 ResourcePage 里：那段页面已经接近行数上限，
 * 而且这段逻辑与"渲染表单"无关，只是"打一次接口、把结果换算成给人看的文案"。
 */
export type CollectTestResult = {
  /** 源站实际使用的格式：json / xml */
  format: string;
  /** 对应 collect_type：1 XML / 2 JSON，可直接写回表单 */
  apiType: number;
  /** 源站分类总数 */
  typeCount: number;
  /** 前三个分类名，拼成"电影、电视剧、综艺…"用于回显 */
  sample: string;
};

export async function testCollectSource(apiUrl: string, collectParam: string): Promise<CollectTestResult> {
  const res = await api.post<{
    format: string;
    api_type: number;
    type_count: number;
    types: { type_id: string; type_name: string }[];
  }>('collect/sources/test', { api_url: apiUrl, collect_param: collectParam });

  const names = (res.types ?? []).slice(0, 3).map((t) => t.type_name);
  return {
    format: res.format,
    apiType: res.api_type,
    typeCount: res.type_count,
    sample: names.length > 0 ? `${names.join('、')}${res.type_count > names.length ? '…' : ''}` : '',
  };
}

/** 把探测结果拼成一句给运营看的话。 */
export function describeTestResult(r: CollectTestResult): string {
  if (r.typeCount === 0) {
    return `${r.format.toUpperCase()} 格式，但源站返回了 0 个分类——检查地址是否指向 api.php/provide/vod/`;
  }
  return `源站可用：${r.format.toUpperCase()} 格式，共 ${r.typeCount} 个分类${r.sample ? `（${r.sample}）` : ''}`;
}
