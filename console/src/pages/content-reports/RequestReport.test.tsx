import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import type { ContentReportDetail, ContentReportSummary } from '@/shared/api/content';
import { ContentReportPage } from './ContentReportPage';
import { ContentReportsPage } from './ContentReportsPage';

const request: ContentReportSummary = {
  id: '30',
  kind: 'request',
  chat_id: '0',
  message_id: '5001',
  reason: 'scam',
  note: null,
  reporter: { id: '1', username: 'reporter', display_name: 'Reporter' },
  target: { id: '2', username: 'spammer', display_name: 'Spammer' },
  chat_title: null,
  excerpt: 'send me money',
  created_at: '2026-12-05T10:05:00Z',
  withdrawn_at: null,
  reports_on_item: 1,
  decision: null,
};

const detail: ContentReportDetail = {
  ...request,
  copy: {
    chat: { id: '0', type: 'direct' },
    request: { id: '5001', reserved_chat_id: '88' },
    messages: [
      { id: '5001', sender_id: '2', sender_name: 'Spammer', type: 'text', text: 'send me money', files: [], sent_at: '2026-12-05T10:00:00Z', reported: true, encrypted: true, verified: true },
    ],
  },
  other_reports: [],
};

describe('message request reports', () => {
  it('shows the request like a direct message, without removal or files', async () => {
    const api = { get: vi.fn(async () => detail), remove: vi.fn(), dismiss: vi.fn() };
    render(
      <MemoryRouter>
        <ContentReportPage
          id="30"
          api={api}
          accountHref={(id) => `/users/${id}`}
          reportHref={(id) => `/content-reports/${id}`}
          listHref="/content-reports"
          channelHref={(id) => `/channels/${id}`}
        />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Reported message request')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Message request as the reporter saw it' })).toBeInTheDocument();
    const reported = screen.getByTestId('reported-message');
    expect(reported).toHaveTextContent('send me money');
    expect(reported).toHaveTextContent('Verified text');
    expect(screen.getByRole('link', { name: '@spammer' })).toHaveAttribute('href', '/users/2');
    expect(screen.queryByRole('button', { name: 'Remove message' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Channel actions' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Reported files' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'No violation' })).toBeInTheDocument();
  });

  it('labels the request in the list', async () => {
    const api = { list: vi.fn(async () => [request]) };
    render(
      <MemoryRouter>
        <ContentReportsPage api={api} reportHref={(id) => `/content-reports/${id}`} />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('link', { name: 'Message request: Scam or fraud' })).toHaveAttribute('href', '/content-reports/30');
    expect(screen.getByText('@spammer: send me money')).toBeInTheDocument();
  });
});
