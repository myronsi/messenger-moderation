import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import { ApiError } from '@/shared/api/client';
import type { ChannelView } from '@/shared/api/channels';
import { ChannelPage } from './ChannelPage';
import { ChannelsPage } from './ChannelsPage';

const news: ChannelView = {
  channel: {
    chat_id: '70',
    name: 'Daily News',
    public_name: 'daily_news',
    category: 'news',
    tags: ['politics', 'world'],
    sensitive: false,
    sensitive_by_staff: false,
    suspended_at: null,
    public_name_locked: false,
  },
  actions: [
    { id: '3', action: 'mark_sensitive', reason_code: 'other', reason_text: 'Graphic photos', detail: '', staff_ref: 'staff:4', created_at: '2026-12-01T10:00:00Z' },
  ],
};

const setup = (get: () => Promise<ChannelView>) => {
  const api = { get: vi.fn(get), act: vi.fn(async () => ({ channel: news.channel, changed: true })) };
  render(
    <MemoryRouter>
      <ChannelPage id="70" api={api} channelsHref="/channels" />
    </MemoryRouter>,
  );
  return { api, user: userEvent.setup() };
};

describe('ChannelPage', () => {
  it('shows the channel, its state and the staff history', async () => {
    setup(async () => news);
    expect(await screen.findByRole('heading', { name: 'Daily News' })).toBeInTheDocument();
    expect(screen.getByText(/@daily_news · news · #politics #world/)).toBeInTheDocument();
    expect(screen.getByTestId('channel-state')).toHaveTextContent('No staff restrictions');
    const history = screen.getByRole('list', { name: 'Staff actions' });
    expect(within(history).getByText('Marked 18+')).toBeInTheDocument();
    expect(within(history).getByText('Graphic photos')).toBeInTheDocument();
  });

  it('suspends the channel with a rule and a note, then reloads it', async () => {
    const { api, user } = setup(async () => news);
    await user.click(await screen.findByRole('button', { name: 'Suspend' }));
    const dialog = screen.getByRole('dialog');
    await user.selectOptions(within(dialog).getByLabelText('Rule from the guidelines'), 'scam');
    await user.type(within(dialog).getByLabelText(/Note for the audit log/), 'Fake giveaways');
    await user.click(within(dialog).getByRole('button', { name: 'Suspend' }));
    expect(api.act).toHaveBeenCalledWith('70', 'suspend', { reason_code: 'scam', reason_text: 'Fake giveaways' }, undefined);
    expect(api.get).toHaveBeenCalledTimes(2);
  });

  it('removes only the chosen topics', async () => {
    const { api, user } = setup(async () => news);
    await user.click(await screen.findByRole('button', { name: 'Remove topics' }));
    const dialog = screen.getByRole('dialog');
    await user.click(within(dialog).getByLabelText('#politics'));
    await user.selectOptions(within(dialog).getByLabelText('Rule from the guidelines'), 'spam');
    await user.type(within(dialog).getByLabelText(/Note for the audit log/), 'Misleading tag');
    await user.click(within(dialog).getByRole('button', { name: 'Remove topics' }));
    expect(api.act).toHaveBeenCalledWith('70', 'remove_topics', { reason_code: 'spam', reason_text: 'Misleading tag' }, { category: false, tags: ['politics'] });
  });

  it('offers to lift a suspension and to allow a removed public name', async () => {
    setup(async () => ({
      ...news,
      channel: { ...news.channel, public_name: null, public_name_locked: true, suspended_at: '2026-12-02T09:00:00Z', sensitive_by_staff: true },
    }));
    expect(await screen.findByRole('button', { name: 'Lift suspension' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Allow public name' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Remove 18+ mark' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove public name' })).not.toBeInTheDocument();
    expect(screen.getByTestId('channel-state')).toHaveTextContent(/Suspended since.*Public name removed by staff.*Marked 18\+ by staff/);
  });

  it('says when the ID is not a channel', async () => {
    setup(async () => {
      throw new ApiError(404, 'not_found', 'no channel');
    });
    expect(await screen.findByRole('alert')).toHaveTextContent('No channel with ID 70');
  });
});

describe('ChannelsPage', () => {
  const renderPage = () => {
    const api = {
      blockedTags: vi.fn(async () => [{ tag: 'casino', staff_ref: 'staff:4', created_at: '2026-12-01T10:00:00Z' }]),
      blockTag: vi.fn(async (tag: string) => ({ tag: tag.toLowerCase(), removed_from_channels: 2 })),
      unblockTag: vi.fn(async () => ({ removed: true })),
    };
    render(
      <MemoryRouter>
        <ChannelsPage api={api} channelHref={(id) => `/channels/${id}`} />
      </MemoryRouter>,
    );
    return { api, user: userEvent.setup() };
  };

  it('blocks a tag and reports how many channels lost it', async () => {
    const { api, user } = renderPage();
    expect(await screen.findByText('#casino')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Tag to block'), 'Betting');
    await user.click(screen.getByRole('button', { name: 'Block tag' }));
    expect(api.blockTag).toHaveBeenCalledWith('Betting');
    expect(await screen.findByRole('status')).toHaveTextContent('#betting is blocked and was removed from 2 channels.');
    expect(api.blockedTags).toHaveBeenCalledTimes(2);
  });

  it('allows a blocked tag again', async () => {
    const { api, user } = renderPage();
    await user.click(await screen.findByRole('button', { name: 'Allow #casino again' }));
    expect(api.unblockTag).toHaveBeenCalledWith('casino');
  });

  it('opens a channel only for a numeric ID', async () => {
    const { user } = renderPage();
    const open = screen.getByRole('button', { name: 'Open channel' });
    await user.type(screen.getByLabelText(/Channel ID/), 'abc');
    expect(open).toBeDisabled();
    await user.clear(screen.getByLabelText(/Channel ID/));
    await user.type(screen.getByLabelText(/Channel ID/), '70');
    expect(open).toBeEnabled();
  });
});
