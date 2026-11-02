import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import BaselineComparison from './BaselineComparison';
import {
  parseDurationMs,
  isObservationOffHours,
} from './baselineHelpers';
import type { ApiBaseline, ApiChange } from '../../api/types';

const baseBaseline: ApiBaseline = {
  deviceId: 'device-1',
  normalVolume: { min: 1000, max: 5000 },
  normalConnections: { min: 1, max: 10 },
  normalDestinations: ['192.168.1.1', '8.8.8.8'],
  normalActivity: [{ start: '08:00:00', end: '18:00:00' }],
  measurementWindow: '1h',
  builtAt: '2025-01-01T00:00:00Z',
  learnedFrom: '2025-01-01T00:00:00Z',
  learnedUntil: '2025-01-07T00:00:00Z',
};

const makeChange = (
  baseline?: ApiBaseline,
  evidence: ApiChange['evidence'] = [],
): ApiChange => ({
  id: 'change-1',
  deviceId: 'device-1',
  risk: 'medium',
  status: 'detected',
  summary: 'Volume spike detected',
  detectedBaseline: baseline,
  evidence,
  createdAt: '2025-01-08T10:00:00Z',
  updatedAt: '2025-01-08T10:00:00Z',
});

describe('BaselineComparison helpers', () => {
  it('parses duration strings accurately', () => {
    expect(parseDurationMs('01:30:00')).toBe(90 * 60 * 1000);
    expect(parseDurationMs('08:00:00')).toBe(8 * 3600 * 1000);
    expect(parseDurationMs('2h30m15s')).toBe((2 * 3600 + 30 * 60 + 15) * 1000);
    expect(parseDurationMs('')).toBe(0);
  });

  it('determines off-hours observations accurately', () => {
    const windows = [{ start: '08:00:00', end: '18:00:00' }];
    // 12:00 UTC is inside 08:00 - 18:00
    expect(isObservationOffHours('2025-01-01T12:00:00Z', windows)).toBe(false);
    // 03:00 UTC is outside 08:00 - 18:00
    expect(isObservationOffHours('2025-01-01T03:00:00Z', windows)).toBe(true);
    // Overnight window: 22:00 to 06:00
    const nightWindows = [{ start: '22:00:00', end: '06:00:00' }];
    expect(isObservationOffHours('2025-01-01T23:30:00Z', nightWindows)).toBe(false);
    expect(isObservationOffHours('2025-01-01T04:00:00Z', nightWindows)).toBe(false);
    expect(isObservationOffHours('2025-01-01T12:00:00Z', nightWindows)).toBe(true);
  });
});

describe('BaselineComparison component', () => {
  it('renders fallback notice when no baseline is saved', () => {
    const change = makeChange(undefined, []);
    render(<BaselineComparison change={change} />);

    expect(screen.getByText(/no baseline was saved with this finding/i)).toBeInTheDocument();
  });

  it('renders volume spike as "above" baseline', () => {
    const change = makeChange(baseBaseline, [
      {
        deviceId: 'device-1',
        observedAt: '2025-01-08T10:00:00Z',
        destination: '192.168.1.1',
        protocol: 'TCP',
        bytes: 100000, // max is 5000
        connections: 5,
      },
    ]);
    const { container } = render(<BaselineComparison change={change} />);

    const trafficRow = screen.getByText(/traffic per 1h/i).closest('tr')!;
    const observedTd = trafficRow.querySelector('td:last-child');
    expect(observedTd).toHaveClass('above');
    expect(container.querySelector('td.above')).toBeInTheDocument();
  });

  it('renders values within baseline bounds as "within"', () => {
    const change = makeChange(baseBaseline, [
      {
        deviceId: 'device-1',
        observedAt: '2025-01-08T10:00:00Z',
        destination: '192.168.1.1',
        protocol: 'TCP',
        bytes: 3000, // between 1000 and 5000
        connections: 5, // between 1 and 10
      },
    ]);
    render(<BaselineComparison change={change} />);

    const trafficRow = screen.getByText(/traffic per 1h/i).closest('tr')!;
    const observedTraffic = trafficRow.querySelector('td:last-child');
    expect(observedTraffic).toHaveClass('within');

    const connRow = screen.getByText(/connections per 1h/i).closest('tr')!;
    const observedConn = connRow.querySelector('td:last-child');
    expect(observedConn).toHaveClass('within');

    const destRow = screen.getByText(/new destinations/i).closest('tr')!;
    const observedDest = destRow.querySelector('td:last-child');
    expect(observedDest).toHaveClass('within');
    expect(observedDest).toHaveTextContent('None');
  });

  it('renders destination anomaly with new peer addresses highlighted as "above"', () => {
    const change = makeChange(baseBaseline, [
      {
        deviceId: 'device-1',
        observedAt: '2025-01-08T10:00:00Z',
        destination: '203.0.113.99', // Not in normal destinations
        protocol: 'TCP',
        bytes: 2000,
        connections: 2,
      },
    ]);
    render(<BaselineComparison change={change} />);

    const destRow = screen.getByText(/new destinations/i).closest('tr')!;
    const observedDest = destRow.querySelector('td:last-child');
    expect(observedDest).toHaveClass('above');
    expect(observedDest).toHaveTextContent('203.0.113.99');
  });

  it('renders off-hours activity flagged as "above" with observation count', () => {
    const change = makeChange(baseBaseline, [
      {
        // 03:00 UTC is outside 08:00 - 18:00 normalActivity
        deviceId: 'device-1',
        observedAt: '2025-01-08T03:00:00Z',
        destination: '192.168.1.1',
        protocol: 'TCP',
        bytes: 2000,
        connections: 2,
      },
      {
        // 04:30 UTC is also outside
        deviceId: 'device-1',
        observedAt: '2025-01-08T04:30:00Z',
        destination: '192.168.1.1',
        protocol: 'TCP',
        bytes: 2000,
        connections: 2,
      },
    ]);
    render(<BaselineComparison change={change} />);

    const timingRow = screen.getByText(/activity timing/i).closest('tr')!;
    const observedTiming = timingRow.querySelector('td:last-child');
    expect(observedTiming).toHaveClass('above');
    expect(observedTiming).toHaveTextContent('2 off-hours observations');
  });

  it('renders activity timing within normal bounds when evidence is during normal hours', () => {
    const change = makeChange(baseBaseline, [
      {
        // 14:00 UTC is inside 08:00 - 18:00
        deviceId: 'device-1',
        observedAt: '2025-01-08T14:00:00Z',
        destination: '192.168.1.1',
        protocol: 'TCP',
        bytes: 2000,
        connections: 2,
      },
    ]);
    render(<BaselineComparison change={change} />);

    const timingRow = screen.getByText(/activity timing/i).closest('tr')!;
    const observedTiming = timingRow.querySelector('td:last-child');
    expect(observedTiming).toHaveClass('within');
    expect(observedTiming).toHaveTextContent('Within normal hours');
  });
});
