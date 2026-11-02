import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import ExplanationCard, { FindingExplanation } from './ExplanationCard';
import type { ApiChange, ApiExplanation } from './api/types';
import * as client from './api/client';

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
