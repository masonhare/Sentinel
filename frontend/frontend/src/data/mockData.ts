// Shared sample data for the frontend while the API is being developed.

export type Device = {
  id: string
  name: string
  ipAddress: string
  type: string
  status: 'online' | 'offline'
  lastSeen: string
}

export type Observation = {
  deviceId: string
  destination: string
  protocol: string
  bytes: number
  connections: number
  observedAt: string
}

export type Change = {
  id: string
  deviceId: string
  summary: string
  risk: 'low' | 'medium' | 'high' | 'critical'
  status: 'detected' | 'reviewing' | 'explained' | 'dismissed'
  createdAt: string
  updatedAt: string
  evidence: Observation[]
}

export const mockDevices: Device[] = [
  {
    id: 'device-001',
    name: 'Office Laptop',
    ipAddress: '192.168.1.10',
    type: 'Laptop',
    status: 'online',
    lastSeen: '2026-09-26T19:00:00Z',
  },
  {
    id: 'device-002',
    name: 'Office Printer',
    ipAddress: '192.168.1.20',
    type: 'Printer',
    status: 'online',
    lastSeen: '2026-09-26T18:45:00Z',
  },
  {
    id: 'device-003',
    name: 'Unknown Device',
    ipAddress: '192.168.1.35',
    type: 'Unknown',
    status: 'offline',
    lastSeen: '2026-09-26T17:30:00Z',
  },
]

export const mockObservations: Observation[] = [
  {
    deviceId: 'device-001',
    destination: 'example.com',
    protocol: 'HTTPS',
    bytes: 4_500_000,
    connections: 25,
    observedAt: '2026-09-26T18:55:00Z',
  },
  {
    deviceId: 'device-002',
    destination: 'print.local',
    protocol: 'IPP',
    bytes: 120_000,
    connections: 2,
    observedAt: '2026-09-26T18:40:00Z',
  },
  {
    deviceId: 'device-003',
    destination: 'example.net',
    protocol: 'HTTPS',
    bytes: 80_000,
    connections: 1,
    observedAt: '2026-09-26T17:30:00Z',
  },
]

export const mockChanges: Change[] = [
  {
    id: 'change-001',
    deviceId: 'device-001',
    summary: 'Traffic volume increased from its normal pattern.',
    risk: 'medium',
    status: 'detected',
    createdAt: '2026-09-26T19:00:00Z',
    updatedAt: '2026-09-26T19:00:00Z',
    evidence: [mockObservations[0]],
  },
  {
    id: 'change-002',
    deviceId: 'device-003',
    summary: 'An unfamiliar device was observed on the network.',
    risk: 'high',
    status: 'reviewing',
    createdAt: '2026-09-26T17:30:00Z',
    updatedAt: '2026-09-26T18:00:00Z',
    evidence: [mockObservations[2]],
  },
]
