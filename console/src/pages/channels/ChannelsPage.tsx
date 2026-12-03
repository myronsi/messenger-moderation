import { useEffect, useId, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Search, X } from 'lucide-react';
import { ApiError } from '@/shared/api/client';
import { channelsApi, type BlockedTag, type ChannelsApi } from '@/shared/api/channels';
import { formatDateTime } from '@/shared/lib/time';
import { Button } from '@/shared/ui/button';
import { Input } from '@/shared/ui/input';

type Load<T> = { state: 'loading' } | { state: 'error' } | { state: 'ready'; value: T };

export interface ChannelsPageProps {
  api?: Pick<ChannelsApi, 'blockedTags' | 'blockTag' | 'unblockTag'>;
  channelHref: (id: string) => string;
}

export function ChannelsPage({ api = channelsApi, channelHref }: ChannelsPageProps) {
  const navigate = useNavigate();
  const lookupId = useId();
  const tagId = useId();
  const [chatId, setChatId] = useState('');
  const [load, setLoad] = useState<Load<BlockedTag[]>>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [tag, setTag] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ kind: 'ok' | 'error'; text: string } | null>(null);

  useEffect(() => {
    let live = true;
    setLoad({ state: 'loading' });
    api.blockedTags().then(
      (value) => live && setLoad({ state: 'ready', value }),
      () => live && setLoad({ state: 'error' }),
    );
    return () => {
      live = false;
    };
  }, [api, attempt]);

  const validId = /^\d{1,19}$/.test(chatId.trim());

  const run = async (work: () => Promise<string>) => {
    setBusy(true);
    setMessage(null);
    try {
      setMessage({ kind: 'ok', text: await work() });
      setAttempt((n) => n + 1);
    } catch (caught) {
      setMessage({ kind: 'error', text: caught instanceof ApiError ? caught.message : 'The change could not be sent. Try again.' });
    } finally {
      setBusy(false);
    }
  };

  const block = (event: React.FormEvent) => {
    event.preventDefault();
    const wanted = tag.trim();
    if (!wanted || busy) return;
    void run(async () => {
      const res = await api.blockTag(wanted);
      setTag('');
      return `#${res.tag} is blocked and was removed from ${res.removed_from_channels} ${res.removed_from_channels === 1 ? 'channel' : 'channels'}.`;
    });
  };

  const unblock = (value: string) => {
    if (busy) return;
    void run(async () => {
      await api.unblockTag(value);
      return `#${value} is allowed again.`;
    });
  };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold">Channels</h1>
        <p className="text-sm text-muted-foreground">Open a channel by its ID to act on the whole channel, and keep tags off every channel.</p>
      </div>
      <form
        className="flex flex-col gap-2 rounded-lg border bg-card p-4 sm:flex-row sm:items-end"
        onSubmit={(event) => {
          event.preventDefault();
          if (validId) navigate(channelHref(chatId.trim()));
        }}
      >
        <div className="flex flex-1 flex-col gap-1">
          <label htmlFor={lookupId} className="text-xs font-medium text-muted-foreground">
            Channel ID (from a content report)
          </label>
          <Input id={lookupId} value={chatId} onChange={(event) => setChatId(event.target.value)} inputMode="numeric" autoComplete="off" />
        </div>
        <Button type="submit" disabled={!validId}>
          <Search aria-hidden />
          Open channel
        </Button>
      </form>
      <section aria-labelledby="blocklist-title" className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="blocklist-title" className="font-semibold">
            Blocked tags
          </h2>
          <p className="text-sm text-muted-foreground">No channel can use a blocked tag. Blocking removes it from every channel at once.</p>
        </div>
        <form onSubmit={block} className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <div className="flex flex-1 flex-col gap-1">
            <label htmlFor={tagId} className="text-xs font-medium text-muted-foreground">
              Tag to block
            </label>
            <Input id={tagId} value={tag} onChange={(event) => setTag(event.target.value)} maxLength={64} autoComplete="off" />
          </div>
          <Button type="submit" variant="destructive" disabled={busy || tag.trim() === ''}>
            Block tag
          </Button>
        </form>
        {message && (
          <p role={message.kind === 'error' ? 'alert' : 'status'} className={message.kind === 'error' ? 'text-sm text-destructive' : 'text-sm'}>
            {message.text}
          </p>
        )}
        {load.state === 'loading' && (
          <p role="status" className="py-4 text-center text-sm text-muted-foreground">
            Loading blocked tags…
          </p>
        )}
        {load.state === 'error' && (
          <div role="alert" className="flex flex-col items-center gap-3 rounded-md border border-destructive/40 bg-destructive-soft p-6 text-sm">
            <p>The blocked tags could not be loaded.</p>
            <Button variant="outline" size="sm" onClick={() => setAttempt((n) => n + 1)}>
              Try again
            </Button>
          </div>
        )}
        {load.state === 'ready' && load.value.length === 0 && (
          <p className="rounded-md border border-dashed p-6 text-center text-sm text-muted-foreground">No tags are blocked.</p>
        )}
        {load.state === 'ready' && load.value.length > 0 && (
          <ul aria-label="Blocked tags" className="flex flex-col gap-2">
            {load.value.map((b) => (
              <li key={b.tag} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-card p-3 text-sm">
                <span>
                  <span className="font-medium">#{b.tag}</span>
                  <span className="text-muted-foreground">
                    {' · '}
                    {formatDateTime(b.created_at)}
                    {b.staff_ref && ` · ${b.staff_ref}`}
                  </span>
                </span>
                <Button variant="outline" size="sm" disabled={busy} onClick={() => unblock(b.tag)} aria-label={`Allow #${b.tag} again`}>
                  <X aria-hidden />
                  Allow again
                </Button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
