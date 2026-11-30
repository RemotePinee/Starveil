import { useLocation, useParams } from '@tanstack/react-router';
import { toId } from './useWatch';

/**
 * 播放页参数归一化：正式路由与对外别名共用一套。
 *
 * - `/watch/$vodId/$sid/$nid`：参数全在 path 里；
 * - `/play/$id?sid=&ep=`（助手卡片/外链别名）：id 在 path，sid/ep 在 search。
 *
 * 抽出来是因为 WatchPage 已贴 450 行闸门，这段解析不该再往里塞。
 */
export function useWatchParams(): { vodId: number; sid: number; nid: number } {
  const params = useParams({ strict: false }) as {
    vodId?: string;
    sid?: string;
    nid?: string;
    id?: string;
  };
  const search = useLocation({ select: (s) => s.search as { sid?: string; ep?: string } });
  return {
    vodId: toId(params.vodId ?? params.id),
    sid: toId(params.sid ?? search.sid),
    nid: toId(params.nid ?? search.ep),
  };
}
