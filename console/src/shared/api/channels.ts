import { api } from './client';
import type { Reason } from './decisions';

export type ChannelAction =
  | 'remove_public_name'
  | 'unlock_public_name'
  | 'suspend'
  | 'unsuspend'
  | 'mark_sensitive'
  | 'unmark_sensitive'
  | 'remove_topics';

export interface Channel {
  chat_id: string;
  name: string | null;
  public_name: string | null;
  category: string | null;
  tags: string[];
  sensitive: boolean;
  sensitive_by_staff: boolean;
  suspended_at: string | null;
  public_name_locked: boolean;
}

export interface ChannelActionEntry {
  id: string;
  action: ChannelAction;
  reason_code: string;
  reason_text: string;
  detail: string;
  staff_ref: string | null;
  created_at: string;
}

export interface ChannelView {
  channel: Channel;
  actions: ChannelActionEntry[];
}

export interface ChannelChange {
  channel: Channel;
  changed: boolean;
}

export interface TopicsChoice {
  category?: boolean;
  tags?: string[];
}

export interface BlockedTag {
  tag: string;
  staff_ref: string | null;
  created_at: string;
}

export interface BlockResult {
  tag: string;
  removed_from_channels: number;
}

const channel = (id: string) => `/api/channels/${encodeURIComponent(id)}`;
const blocked = (tag: string) => `/api/channel-tags/blocked/${encodeURIComponent(tag)}`;

export interface ChannelsApi {
  get(id: string): Promise<ChannelView>;
  act(id: string, action: ChannelAction, reason: Reason, topics?: TopicsChoice): Promise<ChannelChange>;
  blockedTags(): Promise<BlockedTag[]>;
  blockTag(tag: string): Promise<BlockResult>;
  unblockTag(tag: string): Promise<{ removed: boolean }>;
}

export const channelsApi: ChannelsApi = {
  get: (id) => api.get<ChannelView>(channel(id)),
  act: (id, action, reason, topics) => api.post<ChannelChange>(`${channel(id)}/actions`, { action, ...reason, ...topics }),
  blockedTags: () => api.get<{ tags: BlockedTag[] }>('/api/channel-tags/blocked').then((result) => result.tags),
  blockTag: (tag) => api.put<BlockResult>(blocked(tag)),
  unblockTag: (tag) => api.del<{ removed: boolean }>(blocked(tag)),
};
