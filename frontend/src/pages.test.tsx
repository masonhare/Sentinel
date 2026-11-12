import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within, act } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Alerts, Devices } from './pages';
import type { ApiChange, ApiDevice } from './api/types';
type DisplayDevice = ApiDevice & {
    mac?: string;
};
import * as client from './api/client';
import { notifyLiveUpdate } from './liveUpdates';
vi.mock('./api/client', () => ({
    getChange: vi.fn(),
    getBaseline: vi.fn(),
    getObservations: vi.fn(),
    getExplanation: vi.fn(),
    updateNotes: vi.fn(),
}));
const mockDevices: ApiDevice[] = [
    {
        id: 'device-1',
        deviceId: '192.168.1.10',
        name: 'Workstation Alpha',
        ipAddress: '192.168.1.10',
        macAddresses: ['00:11:22:33:44:55'],
        type: 'Workstation',
        status: 'online',
        lastSeen: '2025-01-01T12:00:00Z',
        openChangeCount: 1,
        totalBytes: 5000000,
        totalConnections: 120,
    },
    {
        id: 'device-2',
        deviceId: '192.168.1.20',
        name: 'Smart Camera',
        ipAddress: '192.168.1.20',
        macAddresses: ['00:11:22:33:44:66'],
        type: 'IoT',
        status: 'online',
        lastSeen: '2025-01-01T12:00:00Z',
        openChangeCount: 0,
        totalBytes: 1000000,
        totalConnections: 45,
    }
];
const mockFinding: ApiChange = {
    id: 'finding-spike-01',
    deviceId: '192.168.1.10',
    risk: 'high',
    status: 'reviewing',
    summary: 'Substantial outbound traffic spike',
    evidence: [
        {
            deviceId: '192.168.1.10',
            observedAt: '2025-01-01T12:00:00Z',
            destination: '198.51.100.42',
            protocol: 'TCP',
            bytes: 2500000,
            connections: 15,
        }
    ],
    createdAt: '2025-01-01T12:00:00Z',
    updatedAt: '2025-01-01T12:00:00Z',
};
it('shows available service clues for an unknown device without inventing a category', () => {
    localStorage.clear();
    const unknown: ApiDevice = {...mockDevices[0], type:'Unknown device', identification:{category:'Unknown device',group:'Unknown',confidence:'unknown',evidence:[],reason:'Insufficient identifying metadata'}, fingerprint:{engine:'native',services:[{port:443,protocol:'tcp',name:'https',method:'tls-certificate',extra:'Unverified device certificate subject: CN=controller.local,O=ExampleCo'}]}};
    render(<Devices devices={[unknown]} search="" onDevice={vi.fn()}/>);
    expect(screen.getByText('Available service clues')).toBeInTheDocument();
    expect(screen.getByText(/Unverified device certificate subject:/)).toBeInTheDocument();
    expect(screen.getByText('Unknown device', {selector:'strong'})).toBeInTheDocument();
});
// WCAG relative luminance and contrast calculation helper
function getLuminance(hex: string): number {
    const cleanHex = hex.replace('#', '');
    const r = parseInt(cleanHex.substring(0, 2), 16) / 255;
    const g = parseInt(cleanHex.substring(2, 4), 16) / 255;
    const b = parseInt(cleanHex.substring(4, 6), 16) / 255;
    const a = [r, g, b].map((v) => v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
    return a[0] * 0.2126 + a[1] * 0.7152 + a[2] * 0.0722;
}
function getContrastRatio(hex1: string, hex2: string): number {
    const lum1 = getLuminance(hex1);
    const lum2 = getLuminance(hex2);
    const brightest = Math.max(lum1, lum2);
    const darkest = Math.min(lum1, lum2);
    return (brightest + 0.05) / (darkest + 0.05);
}
describe('End-to-end Triage Integration', () => {
 it('shows the persisted risk reason and policy exclusion from the API',async()=>{
 const finding={...mockFinding,riskAssessment:{Policy:'behavioral-risk-v1',Reason:'Isolated novelty',Factors:['No approved baseline']},notificationStatus:'excluded_policy' as const,notificationError:'Minimum medium'};
 vi.mocked(client.getChange).mockResolvedValue(finding);
 render(<Alerts devices={mockDevices} changes={[finding]} search="" review={vi.fn()} onDevice={()=>{}}/>);
 expect(screen.getByText('Excluded by policy')).toHaveAttribute('title','Minimum medium');
 fireEvent.click(screen.getByRole('button',{name:`Inspect finding ${finding.id}`}));
 expect(await screen.findByText('Isolated novelty')).toBeInTheDocument();expect(screen.getByText('behavioral-risk-v1')).toBeInTheDocument();expect(screen.getByText('No approved baseline')).toBeInTheDocument();
 });

    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
    });
    it('keeps exactly one explanation and notes editor through repeated live dialog updates', async () => {
        const user = userEvent.setup();
        let current = mockFinding;
        vi.mocked(client.getChange).mockImplementation(async () => current);
        vi.mocked(client.getExplanation).mockResolvedValue({ changeId: mockFinding.id, text: 'Retained generated answer in review.', source: 'ai', fallback: false, baselineAvailable: false });
        const consoleError = vi.spyOn(console, 'error');
        try {
            render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn()} onDevice={() => { }}/>);
            await user.click(screen.getByRole('button', { name: `Inspect finding ${mockFinding.id}` }));
            const dialog = within(await screen.findByRole('dialog'));
            await user.click(await dialog.findByRole('button', { name: 'Generate explanation' }));
            expect(await dialog.findByText('Retained generated answer in review.')).toBeInTheDocument();
            for (let i = 1; i <= 20; i++) {
                current = { ...mockFinding, updatedAt: `2025-01-01T12:00:${String(i).padStart(2, '0')}Z`, summary: `Updated finding ${i}` };
                await act(async () => { notifyLiveUpdate(); });
                await waitFor(() => expect(dialog.getByRole('heading', { level: 2 })).toHaveTextContent(current.summary));
                expect(dialog.getAllByRole('button', { name: 'Generate again' })).toHaveLength(1);
                expect(dialog.queryByRole('button', { name: 'Generate explanation' })).not.toBeInTheDocument();
                expect(dialog.getAllByText('Retained generated answer in review.')).toHaveLength(1);
                expect(dialog.getAllByRole('button', { name: 'Save notes' })).toHaveLength(1);
            }
            expect(consoleError.mock.calls.flat().join(' ')).not.toMatch(/same key|unique.*key/i);
        } finally {
            consoleError.mockRestore();
        }
    });
    it('selects a finding, inspects evidence, and transitions review status to explained', async () => {
        const user = userEvent.setup();
        const reviewMock = vi.fn().mockResolvedValue(undefined);
        vi.mocked(client.getChange).mockResolvedValue(mockFinding);
        render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={reviewMock} onDevice={() => { }}/>);
        // Finding row is visible in the list
        expect(screen.getByText('Substantial outbound traffic spike')).toBeInTheDocument();
        // Inspect the finding
        const inspectBtn = screen.getByRole('button', {
            name: `Inspect finding ${mockFinding.id}`,
        });
        await user.click(inspectBtn);
        // Modal dialog is opened with evidence
        expect(await screen.findByRole('dialog')).toBeInTheDocument();
        expect(screen.getByText('Supporting observations (1)')).toBeInTheDocument();
        expect(screen.getByText('198.51.100.42')).toBeInTheDocument();
        // Transition status to explained
        const explainBtn = screen.getByRole('button', { name: /mark explained/i });
        await user.click(explainBtn);
        expect(reviewMock).toHaveBeenCalledWith(mockFinding.id, 'explained');
        // Status announcement is displayed
        const statusNotice = await screen.findByText('Finding status updated to explained');
        expect(statusNotice).toBeInTheDocument();
        expect(statusNotice).toHaveAttribute('aria-live', 'polite');
    });
    it('persists reviewer identity in localStorage across interactions', async () => {
        const user = userEvent.setup();
        vi.mocked(client.getChange).mockResolvedValue(mockFinding);
        render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        // Open finding
        await user.click(screen.getByRole('button', { name: `Inspect finding ${mockFinding.id}` }));
        const reviewerInput = await screen.findByPlaceholderText(/saved in this browser/i);
        await user.type(reviewerInput, 'SecOps Lead Alex');
        // Check localStorage persistence
        const saved = localStorage.getItem('sentinel-view-v1:reviewer.name');
        expect(JSON.parse(saved || '""')).toBe('SecOps Lead Alex');
    });
});
describe('Accessibility Verification', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
    });
    it('traps keyboard focus within ReviewDialog and dismisses on Escape', async () => {
        const user = userEvent.setup();
        vi.mocked(client.getChange).mockResolvedValue(mockFinding);
        render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        // Open dialog
        await user.click(screen.getByRole('button', { name: `Inspect finding ${mockFinding.id}` }));
        const dialog = await screen.findByRole('dialog');
        expect(dialog).toHaveAttribute('aria-modal', 'true');
        // Focusable interactive elements inside dialog
        const focusable = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'));
        expect(focusable.length).toBeGreaterThan(1);
        const firstElement = focusable[0];
        const lastElement = focusable[focusable.length - 1];
        // Focus first element, trigger Shift+Tab on dialog -> wraps to last element
        firstElement.focus();
        expect(document.activeElement).toBe(firstElement);
        fireEvent.keyDown(dialog, { key: 'Tab', shiftKey: true });
        expect(document.activeElement).toBe(lastElement);
        // Focus last element, trigger Tab on dialog -> wraps to first element
        lastElement.focus();
        expect(document.activeElement).toBe(lastElement);
        fireEvent.keyDown(dialog, { key: 'Tab', shiftKey: false });
        expect(document.activeElement).toBe(firstElement);
        // Escape key dismisses dialog
        fireEvent.keyDown(dialog, { key: 'Escape' });
        await waitFor(() => {
            expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        });
    });
    it('exposes essential ARIA labels, aria-expanded, and aria-live announcements', async () => {
        const user = userEvent.setup();
        const { unmount: unmountAlerts } = render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        // Verify filter aria labels
        expect(screen.getByRole('combobox', { name: /finding device/i })).toBeInTheDocument();
        expect(screen.getByRole('combobox', { name: /finding risk/i })).toBeInTheDocument();
        expect(screen.getByRole('combobox', { name: /finding status/i })).toBeInTheDocument();
        // Verify live matching findings announcement
        const countStatus = screen.getByText(/matching findings/i);
        expect(countStatus).toHaveAttribute('role', 'status');
        expect(countStatus).toHaveAttribute('aria-live', 'polite');
        unmountAlerts();
        // Verify Devices aria-expanded toggle
        const { container } = render(<Devices devices={mockDevices as unknown as DisplayDevice[]} search="" onDevice={() => { }}/>);
        const filtersBtn = screen.getByRole('button', { name: /^filters$/i });
        expect(filtersBtn).toHaveAttribute('aria-expanded', 'false');
        await user.click(filtersBtn);
        expect(filtersBtn).toHaveAttribute('aria-expanded', 'true');
        expect(container.querySelector('.filterbar')).toBeInTheDocument();
    });
    it('verifies theme contrast ratios meet WCAG 2.1 AA standards (>= 4.5:1)', () => {
        // Current theme tokens in index.css
        const surfaceBg = '#121a20';
        const darkBg = '#0a0f12';
        const textMuted = '#7d93a8';
        const textNormal = '#d6e2eb';
        // Normal text on dark surfaces
        const ratioNormalOnSurface = getContrastRatio(textNormal, surfaceBg);
        const ratioNormalOnBg = getContrastRatio(textNormal, darkBg);
        expect(ratioNormalOnSurface).toBeGreaterThanOrEqual(7.0); // WCAG AAA is 7:1
        expect(ratioNormalOnBg).toBeGreaterThanOrEqual(7.0);
        // Muted text on dark surfaces (must meet WCAG AA 4.5:1 for normal text)
        const ratioMutedOnSurface = getContrastRatio(textMuted, surfaceBg);
        const ratioMutedOnBg = getContrastRatio(textMuted, darkBg);
        expect(ratioMutedOnSurface).toBeGreaterThanOrEqual(4.5);
        expect(ratioMutedOnBg).toBeGreaterThanOrEqual(4.5);
        // Badges: Green (#27d796), Yellow (#f5b731), Orange (#ff6b4a) on their dark badge backgrounds
        // Badge tones are large text / UI component graphics (3:1 minimum for non-text / 4.5:1 for body)
        const badgeBg = '#16222a';
        expect(getContrastRatio('#27d796', badgeBg)).toBeGreaterThanOrEqual(4.5);
        expect(getContrastRatio('#f5b731', badgeBg)).toBeGreaterThanOrEqual(4.5);
        expect(getContrastRatio('#ff6b4a', badgeBg)).toBeGreaterThanOrEqual(4.5);
    });
});
describe('Responsive Breakpoint Checks', () => {
    it('renders without error at mobile viewport (375px)', () => {
        window.innerWidth = 375;
        window.innerHeight = 667;
        fireEvent(window, new Event('resize'));
        const { container } = render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        expect(container.querySelector('.finding-table')).toBeInTheDocument();
        expect(container.querySelector('.toolbar.finding-filters')).toBeInTheDocument();
    });
    it('renders without error at tablet viewport (768px)', () => {
        window.innerWidth = 768;
        window.innerHeight = 1024;
        fireEvent(window, new Event('resize'));
        const { container } = render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        expect(container.querySelector('.finding-risk-grid')).toBeInTheDocument();
    });
    it('renders without error at desktop viewport (1280px)', () => {
        window.innerWidth = 1280;
        window.innerHeight = 800;
        fireEvent(window, new Event('resize'));
        const { container } = render(<Alerts devices={mockDevices} changes={[mockFinding]} search="" review={vi.fn().mockResolvedValue(undefined)} onDevice={() => { }}/>);
        expect(container.querySelector('.finding-table')).toBeInTheDocument();
    });
});
