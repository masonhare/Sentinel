export type HealthResponse = {
  service: string;
  environment: string;
  ready: boolean;
  message: string;
  checked: string;
};

export type ApiObservation = {
  deviceId: string;
  destination: string;
  protocol: string;
  bytes: number;
  connections: number;
  observedAt: string;
};

export type ApiChange = {
 riskAssessment?: {Policy:string;Reason:string;Factors:string[]};
  id: string;
  deviceId: string;
  summary: string;
  evidence: ApiObservation[];
  risk: "low" | "medium" | "high" | "critical";
  status: "detected" | "reviewing" | "explained" | "dismissed";
  createdAt: string;
  updatedAt: string;
  notes?: string;
  reviewedBy?: string;
  notesUpdatedAt?: string | null;
  detectedBaseline?: ApiBaseline;
  notificationStatus?: "none" | "queued" | "delivered" | "suppressed_cooldown" | "excluded_policy" | "failed";
  notifiedAt?: string | null;
  notificationError?: string | null;
};

export type ApiTestAlertResult = {
  success: boolean;
  sinks: number;
  message: string;
  error?: string;
};

export type ApiDevice = {
  id: string;
  deviceId: string;
  name: string;
  mac?: string;
  macAddresses?: string[];
  nameSource?: string;
  vendor?: string;
  openPorts?: number[];
  identificationChecked?: string;
  inventorySource?: string;
  fingerprint?: {
    engine: string;
    manufacturer?: string;
    model?: string;
    error?: string;
    evidence?: string[];
    services?: { port: number; protocol: string; name: string; product?: string; version?: string; extra?: string; method?: string }[];
  };
  identification?: { category: string; group: string; manufacturer?: string; model?: string; confidence: string; evidence: string[]; reason?: string };
  identityGroup?: string;
  relatedAddresses?: string[];
  sharedMacAddresses?: string[];
  currentLocalHost?: boolean;
  historicalMacAddresses?: string[];
  identityWarnings?: string[];
  ipAddress: string;
  type: string;
  status: string;
  statusReason?: string;
  lastTrafficAt?: string;
  lastRespondedAt?: string;
  presenceCheckedAt?: string;
  lastSeen: string;
  totalBytes: number;
  totalConnections: number;
  openChangeCount: number;
};

export type ApiError = {
  error: string;
};

export type ApiBaseline = {
  version?: string;
  quality?: string;
  sampleWindows?: number;
  activeWindows?: number;
  medianBytes?: number;
  p95Bytes?: number;
  normalProtocols?: string[];
  normalDomains?: string[];
  deviceId: string;
  learnedFrom: string;
  learnedUntil: string;
  builtAt: string;
  measurementWindow: string;
  normalDestinations: string[];
  normalVolume: { min: number; max: number };
  normalConnections: { min: number; max: number };
  normalActivity: { start: string; end: string }[];
};
export type ApiOverview = {
  start: string;
  end: string;
  knownDevices: number;
  observedDevices: number;
  openChanges: number;
  changesInWindow: number;
  devicesWithBaseline: number;
  totalBytes: number;
  totalConnections: number;
  activity: { start: string; bytes: number; connections: number }[];
};
export type RuntimeConfig = {
  collectorStatus?: { runtime?: RuntimeConfig; configured: boolean; connected: boolean; captureHealthy: boolean; captureReason?: string; captureCheckedAt?: string; status: string; lastContact: string; lastObservation: string; backlog: number; initialComplete: boolean; sequence: number };
  networkCollectionAvailable?: boolean;
  collectorLabel?: string;
  demoMode?: boolean;
  demoSession?: string;
  service: string;
  environment: string;
  port: number;
  requestTimeout: string;
  analysisInterval: string;
  scheduledAnalysis: boolean;
  observationStorage: string;
  baselineStorage: string;
  findingStorage: string;
  collector: string;
  pcapStreaming?: boolean;
  fixtureScenario: string;
  corsOrigins: string[];
  authEnabled?: boolean;
  authRequireRead?: boolean;
  retentionDays?: number;
  retentionInterval?: string;
};

export type ApiExplanation = {
  changeId: string;
  text: string;
  source: "template" | "ai";
  model?: string;
  fallback: boolean;
  fallbackReason?: string;
  providerHttpStatus?: number;
  baselineAvailable: boolean;
};

export type ActivityBucket = { name: string; observations: number; bytes: number; connections: number };
export type ApiActivitySummary = { deviceId: string; start: string; end: string; observations: number; bytes: number; connections: number; uniqueDestinations: number; protocols: ActivityBucket[]; destinations: ActivityBucket[] };

export type ApiCollectionDiagnostics = {
  available: boolean;
  running: boolean;
  unit: string;
  ingested: number;
  capacityRejections: number;
  droppedRecords: number;
  malformedPackets?: number;
  flushFailures: number;
  bufferEntries: number;
  bufferCapacity: number;
  bufferUtilizationPercent: number;
  flushInterval: string;
  driverDropsAvailable: boolean;
  socketDropsAvailable?: boolean;
  socketDrops?: number;
  socketDropSource?: string;
  note: string;
};

export type ApiStorageDiagnostics = {
  mode: string;
  databaseBytes: number;
  walBytes: number;
  rows: Record<string, number>;
  openConnections: number;
  inUseConnections: number;
  connectionWaitCount: number;
  connectionWaitSeconds: number;
  freelistPages?: number;
  vacuumStatus?: string;
  retentionDays?: number;
  retentionStatus?: string;
  diskExhausted?: boolean;
  warning?: string;
};

export type ApiDispatcherDiagnostics = {
  simulated?: boolean;
  cooldownSuppressed?: number;
  lastError?: string;
  alertsQueued: number;
  webhookAttempts: number;
  webhookDelivered: number;
  webhookFailed: number;
  lastAttemptAt?: string;
  lastDeliveryAt?: string;
  lastAttemptLatencyMs: number;
  targetUrl?: string;
};

export type ApiDiagnostics = {
  startedAt: string;
  checkedAt: string;
  uptimeSeconds: number;
  collection: ApiCollectionDiagnostics;
  storage: ApiStorageDiagnostics;
  dispatcher: ApiDispatcherDiagnostics;
  errors: string[];
};
