import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import type { CopiedMessage } from '@/shared/api/content';
import { CopyView } from './CopyView';

const message: CopiedMessage = {
  id: '0', sender_id: '2', sender_name: 'Spammer', type: 'text', text: null, files: [], sent_at: '2026-12-05T10:00:00Z', reported: false, encrypted: true,
};
const poll = { question: 'Unchecked?', options: [{ text: 'Yes', votes: 1 }], multiple_answers: false, anonymous: true, quiz: false, closed: false };

const renderCopy = (messages: CopiedMessage[]) =>
  render(
    <MemoryRouter>
      <CopyView copy={{ chat: { id: '70', type: 'direct', title: null }, messages }} accountHref={(id) => `/users/${id}`} />
    </MemoryRouter>,
  );

describe('CopyView encrypted messages', () => {
  it('hides encrypted content the server did not verify', () => {
    renderCopy([
      { ...message, id: '920', text: 'Unchecked words', reported: true },
      { ...message, id: '921', type: 'poll', text: '📊 Unchecked?', poll },
      { ...message, id: '922', type: 'file', text: 'Unchecked caption', files: ['photo.jpg'] },
    ]);

    const reported = screen.getByTestId('reported-message');
    expect(reported).toHaveTextContent('Encrypted: no verified text in this report');
    expect(reported).not.toHaveTextContent('Unchecked words');
    const [pollRow, fileRow] = screen.getAllByTestId('context-message');
    expect(within(pollRow).queryByRole('region', { name: 'Poll' })).not.toBeInTheDocument();
    expect(pollRow).toHaveTextContent('Encrypted: no verified text in this report');
    expect(fileRow).not.toHaveTextContent('Unchecked caption');
    expect(fileRow).toHaveTextContent('photo.jpg');
    expect(fileRow).toHaveTextContent('Encrypted: no verified text in this report');
    expect(screen.queryByText('Verified text')).not.toBeInTheDocument();
  });

  it('shows verified encrypted content as before', () => {
    renderCopy([{ ...message, id: '923', type: 'poll', text: '📊 Unchecked?', poll, verified: true, reported: true }]);

    expect(screen.getByRole('region', { name: 'Poll' })).toHaveTextContent('Unchecked?');
    expect(screen.getByTestId('reported-message')).toHaveTextContent('Verified text');
    expect(screen.queryByText('Encrypted: no verified text in this report')).not.toBeInTheDocument();
  });
});
