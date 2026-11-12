import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import NotesEditor from './NotesEditor';
import type { ApiChange } from '../../api/types';
import * as client from '../../api/client';

vi.mock('../../api/client', () => ({
  updateNotes: vi.fn(),
}));

const mockChange: ApiChange = {
  id: 'change-1',
  deviceId: 'device-1',
  risk: 'high',
  status: 'reviewing',
  summary: 'Unusual spike in network traffic',
  evidence: [],
  createdAt: '2025-01-01T00:00:00Z',
  updatedAt: '2025-01-01T00:00:00Z',
};

describe('NotesEditor', () => {
  it('shows live saved notes while preserving an unsaved draft', () => {
    const {rerender}=render(<NotesEditor change={{...mockChange,notes:'Initial note'}} onSaved={()=>{}}/>);
    rerender(<NotesEditor change={{...mockChange,notes:'Updated elsewhere'}} onSaved={()=>{}}/>);
    expect(screen.getByPlaceholderText(/what did you find/i)).toHaveValue('Updated elsewhere');
    fireEvent.change(screen.getByPlaceholderText(/what did you find/i),{target:{value:'My unsaved work'}});
    rerender(<NotesEditor change={{...mockChange,notes:'Another server update'}} onSaved={()=>{}}/>);
    expect(screen.getByPlaceholderText(/what did you find/i)).toHaveValue('My unsaved work');
  });
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
  });

  it('renders correctly with empty initial state', () => {
    render(<NotesEditor change={mockChange} onSaved={() => {}} />);

    expect(screen.getByRole('heading', { name: /investigation notes/i })).toBeInTheDocument();
    expect(screen.getByPlaceholderText(/what did you find/i)).toHaveValue('');
    expect(screen.getByRole('button', { name: /save notes/i })).toBeDisabled();
  });

  it('saves notes and announces status feedback', async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const updatedChange = { ...mockChange, notes: 'Investigated and verified safe', reviewedBy: 'Analyst Jane' };
    vi.mocked(client.updateNotes).mockResolvedValueOnce(updatedChange);

    render(<NotesEditor change={mockChange} onSaved={onSaved} />);

    const reviewerInput = screen.getByPlaceholderText(/saved in this browser/i);
    const textarea = screen.getByPlaceholderText(/what did you find/i);
    const saveButton = screen.getByRole('button', { name: /save notes/i });

    await user.type(reviewerInput, 'Analyst Jane');
    await user.type(textarea, 'Investigated and verified safe');

    expect(saveButton).toBeEnabled();
    await user.click(saveButton);

    expect(client.updateNotes).toHaveBeenCalledWith('change-1', 'Investigated and verified safe', 'Analyst Jane');
    expect(onSaved).toHaveBeenCalledWith(updatedChange);

    const announcement = await screen.findByRole('status');
    expect(announcement).toHaveTextContent('Notes saved');
    expect(announcement).toHaveAttribute('aria-live', 'polite');
  });

  it('displays approaching character limit warning at >= 3,600 characters', () => {
    render(<NotesEditor change={mockChange} onSaved={() => {}} />);

    const textarea = screen.getByPlaceholderText(/what did you find/i);
    const text3600 = 'a'.repeat(3600);

    fireEvent.change(textarea, { target: { value: text3600 } });

    const warning = screen.getByRole('status');
    expect(warning).toHaveTextContent(/approaching character limit/i);
    expect(warning).not.toHaveClass('limit-reached');
  });

  it('displays character limit reached warning at 4,000 characters', () => {
    render(<NotesEditor change={mockChange} onSaved={() => {}} />);

    const textarea = screen.getByPlaceholderText(/what did you find/i);
    const text4000 = 'x'.repeat(4000);

    fireEvent.change(textarea, { target: { value: text4000 } });

    const warning = screen.getByRole('status');
    expect(warning).toHaveTextContent(/character limit reached \(4,000 max\)/i);
    expect(warning).toHaveClass('limit-reached');
  });

  it('clears notes and announces "Notes cleared" when cleared and saved', async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const initialChange: ApiChange = {
      ...mockChange,
      notes: 'Initial investigation comment',
      reviewedBy: 'Analyst Bob',
    };
    const clearedChange: ApiChange = {
      ...initialChange,
      notes: '',
      reviewedBy: 'Analyst Bob',
    };
    vi.mocked(client.updateNotes).mockResolvedValueOnce(clearedChange);

    // Pre-populate reviewer in localStorage
    localStorage.setItem('sentinel-view-v1:reviewer.name', JSON.stringify('Analyst Bob'));

    render(<NotesEditor change={initialChange} onSaved={onSaved} />);

    const textarea = screen.getByPlaceholderText(/what did you find/i);
    expect(textarea).toHaveValue('Initial investigation comment');

    const clearButton = screen.getByRole('button', { name: /clear note/i });
    expect(clearButton).toBeInTheDocument();

    await user.click(clearButton);
    expect(textarea).toHaveValue('');

    const saveButton = screen.getByRole('button', { name: /save notes/i });
    expect(saveButton).toBeEnabled();

    await user.click(saveButton);
    expect(client.updateNotes).toHaveBeenCalledWith('change-1', '', 'Analyst Bob');
    expect(onSaved).toHaveBeenCalledWith(clearedChange);

    const announcement = await screen.findByRole('status');
    expect(announcement).toHaveTextContent('Notes cleared');
  });

  it('disables inputs and buttons when disabled', () => {
    render(<NotesEditor change={mockChange} onSaved={() => {}} disabled={true} />);

    expect(screen.getByPlaceholderText(/saved in this browser/i)).toBeDisabled();
    expect(screen.getByPlaceholderText(/what did you find/i)).toBeDisabled();
    expect(screen.getByRole('button', { name: /save notes/i })).toBeDisabled();
    expect(screen.getByText(/notes editing is disabled/i)).toBeInTheDocument();
  });
});
