import { api } from '@/shared/api/client';
import type { Page, Topic, TopicDetail } from '@/shared/api/types';

export const fetchTopics = () => api.get<Page<Topic>>('v1.topic/topicList', { limit: 50 });
export const fetchTopicDetail = (id: string) => api.get<TopicDetail>('v1.topic/topicDetail', { topic_id: id });
