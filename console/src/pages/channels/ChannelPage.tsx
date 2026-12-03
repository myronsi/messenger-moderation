import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft, Ban, Lock, LockOpen, Play, ShieldAlert, ShieldCheck, Tags } from 'lucide-react';
import { ruleLabel } from '@/entities/moderation';
import { DecisionDialog } from '@/features/decision-dialog';
import { ApiError } from '@/shared/api/client';
import { channelsApi, type Channel, type ChannelAction, type ChannelsApi, type ChannelView } from '@/shared/api/channels';
import { formatDateTime } from '@/shared/lib/time';
import { Button } from '@/shared/ui/button';
import { ACTION_COPY, ACTION_LABELS, NOTE_LABEL, stateLines } from './channelCopy';

type Load<T> = { state: 'loading' } | { state: 'missing' } | { state: 'error' } | { state: 'ready'; value: T };

interface TopicsPickerProps {
  channel: Channel;
  category: boolean;
  tags: string[];
  onCategory: (on: boolean) => void;
  onTags: (tags: string[]) => void;
}

function TopicsPicker({ channel, category, tags, onCategory, onTags }: TopicsPickerProps) {
  const groupId = useId();
  return (
    <fieldset aria-labelledby={groupId} className="flex flex-col gap-2 rounded-md border p-3 text-sm">
      <legend id={groupId} className="px-1 text-xs font-medium text-muted-foreground">
        What to remove
      </legend>
      {channel.category && (
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={category} onChange={(event) => onCategory(event.target.checked)} />
          Category: {channel.category}
        </label>
      )}
      {channel.tags.map((tag) => (
        <label key={tag} className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={tags.includes(tag)}
            onChange={(event) => onTags(event.target.checked ? [...tags, tag] : tags.filter((t) => t !== tag))}
          />
          #{tag}
        </label>
      ))}
    </fieldset>
  );
}

export interface ChannelPageProps {
  id: string;
  api?: Pick<ChannelsApi, 'get' | 'act'>;
  channelsHref: string;
}

export function ChannelPage({ id, api = channelsApi, channelsHref }: ChannelPageProps) {
  const [load, setLoad] = useState<Load<ChannelView>>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [acting, setActing] = useState<ChannelAction | null>(null);
  const [category, setCategory] = useState(false);
  const [tags, setTags] = useState<string[]>([]);

  useEffect(() => {
    let live = true;
    setLoad({ state: 'loading' });
    api.get(id).then(
      (value) => live && setLoad({ state: 'ready', value }),
      (error: unknown) => live && setLoad({ state: error instanceof ApiError && error.status === 404 ? 'missing' : 'error' }),
    );
    return () => {
      live = false;
    };
  }, [api, id, attempt]);

  const open = (action: ChannelAction) => {
    setCategory(false);
    setTags([]);
    setActing(action);
  };

  const done = () => {
    setActing(null);
    setAttempt((n) => n + 1);
  };

  return (
    <div className="flex flex-col gap-4">
      <Link to={channelsHref} className="inline-flex items-center gap-1 self-start text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft aria-hidden className="size-4" />
        Back to channels
      </Link>
      {load.state === 'loading' && (
        <p role="status" className="py-8 text-center text-sm text-muted-foreground">
          Loading the channel…
        </p>
      )}
      {load.state === 'missing' && (
        <p role="alert" className="rounded-md border border-dashed p-8 text-center text-sm">
          No channel with ID {id}. Groups that are not channels have no channel actions.
        </p>
      )}
      {load.state === 'error' && (
        <div role="alert" className="flex flex-col items-center gap-3 rounded-md border border-destructive/40 bg-destructive-soft p-6 text-sm">
          <p>The channel could not be loaded.</p>
          <Button variant="outline" size="sm" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </Button>
        </div>
      )}
      {load.state === 'ready' && (
        <ChannelDetail
          view={load.value}
          onAction={open}
          dialog={
            acting && (
              <DecisionDialog
                title={ACTION_COPY[acting].title}
                description={ACTION_COPY[acting].description}
                submitLabel={ACTION_COPY[acting].submit}
                destructive={ACTION_COPY[acting].destructive}
                textLabel={NOTE_LABEL}
                onSubmit={(reason) => {
                  if (acting === 'remove_topics' && !category && tags.length === 0) {
                    return Promise.reject(new ApiError(400, 'invalid_request', 'Choose the category, tags or both.'));
                  }
                  return api.act(id, acting, reason, acting === 'remove_topics' ? { category, tags } : undefined);
                }}
                onDone={done}
                onCancel={() => setActing(null)}
              >
                {acting === 'remove_topics' && (
                  <TopicsPicker channel={load.value.channel} category={category} tags={tags} onCategory={setCategory} onTags={setTags} />
                )}
              </DecisionDialog>
            )
          }
        />
      )}
    </div>
  );
}

interface ChannelDetailProps {
  view: ChannelView;
  onAction: (action: ChannelAction) => void;
  dialog: React.ReactNode;
}

function ChannelDetail({ view, onAction, dialog }: ChannelDetailProps) {
  const c = view.channel;
  const hasTopics = c.category !== null || c.tags.length > 0;
  return (
    <>
      <header className="flex flex-col gap-3 rounded-lg border bg-card p-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <p className="text-xs uppercase tracking-wide text-muted-foreground">Channel · ID {c.chat_id}</p>
          <h1 className="truncate text-xl font-semibold">{c.name ?? 'Untitled channel'}</h1>
          <p className="text-sm text-muted-foreground">
            {c.public_name ? `@${c.public_name}` : 'No public name'}
            {c.category && ` · ${c.category}`}
            {c.tags.length > 0 && ` · ${c.tags.map((t) => `#${t}`).join(' ')}`}
          </p>
          <ul className="mt-1 text-sm" data-testid="channel-state">
            {stateLines(c).map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </div>
        <div className="flex flex-col gap-2 sm:items-end">
          {c.suspended_at ? (
            <Button variant="outline" onClick={() => onAction('unsuspend')}>
              <Play aria-hidden />
              Lift suspension
            </Button>
          ) : (
            <Button variant="destructive" onClick={() => onAction('suspend')}>
              <Ban aria-hidden />
              Suspend
            </Button>
          )}
          {c.public_name && (
            <Button variant="outline" onClick={() => onAction('remove_public_name')}>
              <Lock aria-hidden />
              Remove public name
            </Button>
          )}
          {c.public_name_locked && (
            <Button variant="outline" onClick={() => onAction('unlock_public_name')}>
              <LockOpen aria-hidden />
              Allow public name
            </Button>
          )}
          {c.sensitive_by_staff ? (
            <Button variant="outline" onClick={() => onAction('unmark_sensitive')}>
              <ShieldCheck aria-hidden />
              Remove 18+ mark
            </Button>
          ) : (
            <Button variant="outline" onClick={() => onAction('mark_sensitive')}>
              <ShieldAlert aria-hidden />
              Mark 18+
            </Button>
          )}
          {hasTopics && (
            <Button variant="outline" onClick={() => onAction('remove_topics')}>
              <Tags aria-hidden />
              Remove topics
            </Button>
          )}
        </div>
      </header>
      <section aria-labelledby="history-title" className="flex flex-col gap-2">
        <h2 id="history-title" className="font-semibold">
          Staff actions
        </h2>
        {view.actions.length === 0 ? (
          <p className="rounded-md border border-dashed p-6 text-center text-sm text-muted-foreground">No staff actions on this channel yet.</p>
        ) : (
          <ul aria-label="Staff actions" className="flex flex-col gap-2">
            {view.actions.map((a) => (
              <li key={a.id} className="rounded-lg border bg-card p-3 text-sm">
                <span className="font-medium">{ACTION_LABELS[a.action] ?? a.action}</span>
                {a.detail && <span className="text-muted-foreground"> · {a.detail}</span>}
                <span className="text-muted-foreground"> · {ruleLabel(a.reason_code)}</span>
                {a.reason_text && <span className="block whitespace-pre-wrap break-words">{a.reason_text}</span>}
                <span className="block text-xs text-muted-foreground">
                  {formatDateTime(a.created_at)}
                  {a.staff_ref && ` · ${a.staff_ref}`}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
      {dialog}
    </>
  );
}
