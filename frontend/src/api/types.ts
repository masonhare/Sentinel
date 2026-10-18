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
  id: string;
  deviceId: string;
  summary: string;
  evidence: ApiObservation[];
  risk: "low" | "medium" | "high" | "critical";
  status: "detected" | "reviewing" | "explained" | "dismissed";
  createdAt: string;
  updatedAt: string;
};

export type ApiDevice = {
  id: string;
  deviceId: string;
  name: string;
  ipAddress: string;
  type: string;
  status: string;
  lastSeen: string;
  totalBytes: number;
  totalConnections: number;
  openChangeCount: number;
};

export type ApiError = {
  error: string;
};

export type ApiBaseline = {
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
export type EvaluationMetrics = {
  expectedChanges: number;
  detectedChanges: number;
  truePositives: number;
  falsePositives: number;
  falseNegatives: number;
};
export type EvaluationReport = {
  totals: EvaluationMetrics;
  latencyDefinition: string;
  scenarios: {
    name: string;
    metrics: EvaluationMetrics;
    detectionLatencyNs: number;
    expected: { rule: string; deviceId: string; destination?: string }[];
    detected: { rule: string; deviceId: string; destination?: string }[];
  }[];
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
  fixtureScenario: string;
  corsOrigins: string[];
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
