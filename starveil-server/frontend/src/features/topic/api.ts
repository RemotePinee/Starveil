import { api } from '@/shared/api/client';
import type { TopicDetail } from '@/shared/api/types';

export const fetchTopicDetail = (id: string) => api.get<TopicDetail>('v1.topic/topicDetail', { topic_id: id });
