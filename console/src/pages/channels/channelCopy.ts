import type { Channel, ChannelAction } from '@/shared/api/channels';
import { formatDateTime } from '@/shared/lib/time';

export const ACTION_LABELS: Record<ChannelAction, string> = {
  remove_public_name: 'Public name removed',
  unlock_public_name: 'Public name allowed again',
  suspend: 'Suspended',
  unsuspend: 'Suspension lifted',
  mark_sensitive: 'Marked 18+',
  unmark_sensitive: '18+ mark removed',
  remove_topics: 'Topics removed',
};

interface ActionCopy {
  title: string;
  description: string;
  submit: string;
  destructive: boolean;
}

export const ACTION_COPY: Record<ChannelAction, ActionCopy> = {
  suspend: {
    title: 'Suspend the channel',
    description: 'Subscribers keep reading, but nobody can post, edit or comment. The channel cannot be found, previewed or joined.',
    submit: 'Suspend',
    destructive: true,
  },
  unsuspend: { title: 'Lift the suspension', description: 'Posting, comments, search and joining work again.', submit: 'Lift suspension', destructive: false },
  remove_public_name: {
    title: 'Remove the public name',
    description: 'The name is free for others at once. The owner cannot set a new public name until you allow it again.',
    submit: 'Remove public name',
    destructive: true,
  },
  unlock_public_name: {
    title: 'Allow a public name again',
    description: 'The owner may set a public name again. The old name is not restored.',
    submit: 'Allow public name',
    destructive: false,
  },
  mark_sensitive: {
    title: 'Mark the channel 18+',
    description: 'Apps label the channel 18+. The owner cannot remove this mark.',
    submit: 'Mark 18+',
    destructive: true,
  },
  unmark_sensitive: {
    title: 'Remove the 18+ mark',
    description: "Removes the staff mark. The owner's own 18+ setting stays as it is.",
    submit: 'Remove mark',
    destructive: false,
  },
  remove_topics: {
    title: 'Remove topics',
    description: 'Removes the chosen category or tags from the channel. To keep a tag off every channel, block it on the Channels page.',
    submit: 'Remove topics',
    destructive: true,
  },
};

export const NOTE_LABEL = 'Note for the audit log (the owner does not see it)';

export function stateLines(c: Channel) {
  const lines: string[] = [];
  if (c.suspended_at) lines.push(`Suspended since ${formatDateTime(c.suspended_at)}`);
  if (c.public_name_locked) lines.push('Public name removed by staff');
  if (c.sensitive_by_staff) lines.push('Marked 18+ by staff');
  else if (c.sensitive) lines.push('Marked 18+ by the owner');
  return lines.length > 0 ? lines : ['No staff restrictions'];
}
