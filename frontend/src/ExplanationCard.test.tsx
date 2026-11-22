import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import ExplanationCard, { FindingExplanation } from './ExplanationCard';
import type { ApiChange, ApiExplanation } from './api/types';
import * as client from './api/client';
import { GuestExplanationContext } from './explanationAccess';

vi.mock('./api/client', () => ({
  getExplanation: vi.fn(),
}));

const mockFinding: ApiChange = {
  id: 'finding-101',
  deviceId: 'device-alpha',
  risk: 'high',
  status: 'reviewing',
  summary: 'Unusual spike in DNS queries',
  evidence: [],
  createdAt: '2025-01-01T12:00:00Z',
  updatedAt: '2025-01-01T12:00:00Z',
};

describe('FindingExplanation', () => {
  it('requires sign-in in guest mode without calling the explanation API', () => {
    render(<GuestExplanationContext.Provider value={true}><FindingExplanation finding={mockFinding}/></GuestExplanationContext.Provider>);
    expect(screen.getByText(/sign in to use AI explanations/i)).toBeInTheDocument();
    expect(screen.queryByRole('button', {name:/generate explanation/i})).not.toBeInTheDocument();
    expect(client.getExplanation).not.toHaveBeenCalled();
  });
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
  });

  it('renders initial prompt and generate button', () => {
    render(<FindingExplanation finding={mockFinding} />);

    expect(screen.getByText(mockFinding.summary)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /generate explanation/i })).toBeInTheDocument();
  });

  it('displays AI-generated source attribution and model name', async () => {
    const user = userEvent.setup();
    const aiExplanation: ApiExplanation = {
      changeId: mockFinding.id,
      source: 'ai',
      model: 'gemini-1.5-flash',
      fallback: false,
      baselineAvailable: true,
      text: 'The device generated 450 DNS lookups in 3 minutes, which is 10x above baseline.',
    };
    vi.mocked(client.getExplanation).mockResolvedValueOnce(aiExplanation);

    render(<FindingExplanation finding={mockFinding} />);

    await user.click(screen.getByRole('button', { name: /generate explanation/i }));

    expect(client.getExplanation).toHaveBeenCalledWith(mockFinding.id, expect.any(AbortSignal));
    expect(await screen.findByText('AI-GENERATED')).toBeInTheDocument();
    expect(screen.getByText(/model: gemini-1.5-flash/i)).toBeInTheDocument();
    expect(screen.getByText(aiExplanation.text)).toBeInTheDocument();
  });

  it('displays local template attribution when generated from template', async () => {
    const user = userEvent.setup();
    const templateExplanation: ApiExplanation = {
      changeId: mockFinding.id,
      source: 'template',
      fallback: false,
      baselineAvailable: true,
      text: 'Rule-based evaluation: Traffic exceeded standard deviation threshold.',
    };
    vi.mocked(client.getExplanation).mockResolvedValueOnce(templateExplanation);

    render(<FindingExplanation finding={mockFinding} />);

    await user.click(screen.getByRole('button', { name: /generate explanation/i }));

    expect(await screen.findByText('LOCAL TEMPLATE')).toBeInTheDocument();
    expect(screen.queryByText(/model:/i)).not.toBeInTheDocument();
    expect(screen.getByText(templateExplanation.text)).toBeInTheDocument();
  });

  it('displays local fallback notice when AI generation fails with quota limit', async () => {
    const user = userEvent.setup();
    const fallbackExplanation: ApiExplanation = {
      changeId: mockFinding.id,
      source: 'template',
      fallback: true,
      fallbackReason: 'provider_quota_or_rate_limit',
      providerHttpStatus: 429,
      baselineAvailable: true,
      text: 'Fallback template explanation for DNS anomaly.',
    };
    vi.mocked(client.getExplanation).mockResolvedValueOnce(fallbackExplanation);

    render(<FindingExplanation finding={mockFinding} />);

    await user.click(screen.getByRole('button', { name: /generate explanation/i }));

    expect(await screen.findByText('LOCAL TEMPLATE')).toBeInTheDocument();
    const fallbackNotice = screen.getByRole('status');
    expect(fallbackNotice).toHaveTextContent(/provider's quota or rate limit was reached/i);
    expect(fallbackNotice).toHaveTextContent(/HTTP 429/i);
    expect(fallbackNotice).toHaveTextContent(/showing a local template explanation instead/i);
  });

  it('displays error alert when explanation request completely fails', async () => {
    const user = userEvent.setup();
    vi.mocked(client.getExplanation).mockRejectedValueOnce(new Error('Network connection timeout'));

    render(<FindingExplanation finding={mockFinding} />);

    await user.click(screen.getByRole('button', { name: /generate explanation/i }));

    const errorAlert = await screen.findByRole('alert');
    expect(errorAlert).toHaveTextContent(/explanation could not load: network connection timeout/i);
  });
});

describe('ExplanationCard parent component', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
  });

  it('keeps a generated answer across live updates, view changes and regeneration failure', async () => {
    const user = userEvent.setup();
    const answer: ApiExplanation = { changeId: mockFinding.id, source: 'ai', fallback: false, baselineAvailable: false, text: 'An explanation of the original evidence.' };
    vi.mocked(client.getExplanation).mockResolvedValueOnce(answer);
    const view = render(<ExplanationCard findings={[mockFinding]} />);
    await user.click(screen.getByRole('button', { name: 'Generate explanation' }));
    expect(await screen.findByText(answer.text)).toBeInTheDocument();
    const updated = { ...mockFinding, updatedAt: '2025-01-01T12:01:00Z' };
    view.rerender(<ExplanationCard findings={[updated]} />);
    expect(screen.getByText(answer.text)).toBeInTheDocument();
    expect(screen.getByText(/finding has updated since/i)).toBeInTheDocument();
    expect(client.getExplanation).toHaveBeenCalledTimes(1);
    view.unmount();
    render(<FindingExplanation finding={updated} />);
    expect(screen.getByText(answer.text)).toBeInTheDocument();
    vi.mocked(client.getExplanation).mockRejectedValueOnce(new Error('Provider unavailable'));
    await user.click(screen.getByRole('button', { name: 'Generate again' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Provider unavailable');
    expect(screen.getByText(answer.text)).toBeInTheDocument();
  });

  it('does not abort generation when a live update arrives or mix answers between findings', async () => {
    const user = userEvent.setup();
    let finish!: (answer: ApiExplanation) => void;
    vi.mocked(client.getExplanation).mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    const second = { ...mockFinding, id: 'finding-102' };
    const view = render(<ExplanationCard findings={[mockFinding, second]} />);
    await user.click(screen.getByRole('button', { name: 'Generate explanation' }));
    view.rerender(<ExplanationCard findings={[{ ...mockFinding, updatedAt: '2025-01-01T12:02:00Z' }, second]} />);
    expect(vi.mocked(client.getExplanation).mock.calls[0][1]?.aborted).toBe(false);
    finish({ changeId: mockFinding.id, source: 'ai', fallback: false, baselineAvailable: false, text: 'Retained in-flight answer.' });
    expect(await screen.findByText('Retained in-flight answer.')).toBeInTheDocument();
    await user.selectOptions(screen.getByRole('combobox', { name: /finding to explain/i }), second.id);
    expect(screen.queryByText('Retained in-flight answer.')).not.toBeInTheDocument();
    await user.selectOptions(screen.getByRole('combobox', { name: /finding to explain/i }), mockFinding.id);
    expect(screen.getByText('Retained in-flight answer.')).toBeInTheDocument();
  });

  it('renders finding selection and search controls', () => {
    const findings: ApiChange[] = [
      mockFinding,
      {
        ...mockFinding,
        id: 'finding-102',
        summary: 'New external outbound connection',
      },
    ];

    render(<ExplanationCard findings={findings} />);

    expect(screen.getByRole('heading', { name: /behavioral explanation/i })).toBeInTheDocument();
    expect(screen.getByPlaceholderText(/destination, description or finding id/i)).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: /finding to explain/i })).toBeInTheDocument();
  });

  it('renders empty notice when no findings are available', () => {
    render(<ExplanationCard findings={[]} />);
    expect(screen.getByText(/no recorded findings for this device to explain/i)).toBeInTheDocument();
  });
});
