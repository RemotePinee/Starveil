import { api } from '@/shared/api/client';

export type SignState = { points: number; signed: number; sign_points: number };
export type PointsTask = {
  key: string;
  title: string;
  points: number;
  done: number;
  target: number;
  progress: number;
  claimed: number;
};
export type ShareInfo = {
  share_url: string;
  share_logo: string;
  share_title: string;
  share_description: string;
};
export type Score = { score: string };

export const fetchSignState = () => api.get<SignState>('v1.user/sign');
export const signToday = () => api.post<Score>('v1.user/sign');
export const fetchTasks = () => api.get<{ list: PointsTask[] }>('v1.user/task');
export const claimTask = (key: string) => api.post<Score>('v1.user/task', { key });
export const fetchShareInfo = () => api.get<ShareInfo>('v1.user/shareInfo');
export const claimShare = () => api.post<Score>('v1.user/shareScore');
