import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ReportFile } from '@/shared/api/content';
import { ReportFiles } from './ReportFiles';

const file: ReportFile = {
  n: 0,
  attachment_id: 'a0',
  kind: 'image',
  filename: 'pills.png',
  content_type: 'image/png',
  size: 2048,
  state: 'verified',
  checked_at: '2026-11-19T10:06:00Z',
};

describe('ReportFiles', () => {
  it('says when the release after the decision is still pending', () => {
    render(<ReportFiles reportId="10" files={[file]} unavailable={false} released releasePending />);
    expect(screen.getByRole('status')).toHaveTextContent('did not release these files yet');
    expect(screen.getAllByTestId('report-file')).toHaveLength(1);
    expect(screen.queryByText(/released after the decision/)).not.toBeInTheDocument();
  });

  it('shows no pending notice by default', () => {
    render(<ReportFiles reportId="10" files={[file]} unavailable={false} released={false} />);
    expect(screen.queryByText(/did not release these files yet/)).not.toBeInTheDocument();
  });
});
