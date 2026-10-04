export type HealthResponse = {
    service: string
    environment: string
    ready: boolean
    message: string
    checked: string
}

export type ApiObservation = {
    deviceId: string
    destination: string
    protocol: string
    bytes: number
    connections: number
    observedAt: string
}

export type ApiChange = {
    id: string
    deviceId: string
    summary: string
    evidence: ApiObservation[]
    risk: 'low' | 'medium' | 'high' | 'critical'
    status: 'detected' | 'reviewing' | 'explained' | "dismissed"
    createdAt: string
    updatedAt: string
}

export type ApiDevice = {
    id: string
    deviceId: string
    name: string
    ipAddress: string
    type: string
    status: string
    lastSeen: string
    totalBytes: number
    totalConnections: number
    openChangeCount: number
}

export type ApiError = {
    error: string
}