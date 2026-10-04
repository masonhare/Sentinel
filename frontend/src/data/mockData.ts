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
  title: string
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
    title: 'Traffic Volume Spike',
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
    title: 'New Device Discovered',
    summary: 'An unfamiliar device was observed on the network.',
    risk: 'high',
    status: 'reviewing',
    createdAt: '2026-09-26T17:30:00Z',
    updatedAt: '2026-09-26T18:00:00Z',
    evidence: [mockObservations[2]],
  },
  {
    id: 'change-003',
    deviceId: 'device-001',
    title: 'New Communication Pattern',
    summary: 'Initiated connection to an external server over port 443.',
    risk: 'medium',
    status: 'detected',
    createdAt: '2026-09-26T18:40:00Z',
    updatedAt: '2026-09-26T18:40:00Z',
    evidence: [mockObservations[0]],
  },
]


export type Stat = {
  label: string
  value: string
  caption: string
  status: 'ok' | 'warning' | 'info'
}

export const mockStats: Stat[] = [
  {label: 'Active Devices', value: '28 / 32', caption: '3 new detected this week', status: 'ok'},
  {label: 'Changes Detected Today', value: '5', caption: '2 flagged as suspicious', status: 'warning'},
  {label: 'Baseline Health', value: '94.2%', caption: 'Normal behavioral bounds', status: 'ok'},
  {label: 'Avg Detection Latency', value: '140 ms', caption: 'Live stream analysis', status: 'info'}

]

export type ActivityPoint = {
  time: string
  actual: number
  baseline: number
}

export const mockActivity: ActivityPoint[] = [
  { time: '00:00', actual: 22, baseline: 20 },
  { time: '02:00', actual: 25, baseline: 21 },
  { time: '04:00', actual: 21, baseline: 20 },
  { time: '06:00', actual: 28, baseline: 23 },
  { time: '08:00', actual: 70, baseline: 26 },
  { time: '10:00', actual: 74, baseline: 27 },
  { time: '12:00', actual: 40, baseline: 26 },
  { time: '14:00', actual: 37, baseline: 25 },
  { time: '16:00', actual: 32, baseline: 24 },
  { time: '18:00', actual: 58, baseline: 26 },
  { time: '20:00', actual: 52, baseline: 25 },
  { time: '22:00', actual: 46, baseline: 23 },
]

export type DeviceStatusSlice ={
  label: string
  count: number
  status: 'online' | 'anomalous' | "offline"
}

export const mockDeviceStatus: DeviceStatusSlice[] = [
  {label: 'Online', count: 24, status: 'online'},
  {label: 'Anomalous', count: 5, status: 'anomalous'},
  {label: 'Offline', count: 3, status: 'offline'}
]