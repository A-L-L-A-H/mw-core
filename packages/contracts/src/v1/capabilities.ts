export const CAPABILITY_SCHEMA_VERSION = '1.1.0' as const;
export type CapabilitySchemaVersion = typeof CAPABILITY_SCHEMA_VERSION;
export type CapabilityKind = 'core' | 'addon' | 'peer-service';
export type PeerServiceState = 'healthy' | 'degraded' | 'unavailable' | 'unknown';

export interface CapabilityManifest {
  readonly schemaVersion: CapabilitySchemaVersion;
  readonly manifestId: string;
  readonly service: string;
  readonly version: string;
  readonly capabilities: readonly string[];
  readonly generatedAt: string;
}

export interface AddonCapabilityContract {
  readonly schemaVersion: CapabilitySchemaVersion;
  readonly addonId: string;
  readonly addonVersion: string;
  readonly hostService: string;
  readonly capabilities: readonly string[];
  readonly requires: readonly string[];
  readonly manifest: CapabilityManifest;
}

export interface PeerServiceStatus {
  readonly schemaVersion: CapabilitySchemaVersion;
  readonly service: string;
  readonly state: PeerServiceState;
  readonly checkedAt: string;
  readonly endpoint?: string;
  readonly message?: string;
}

const PEER_STATES = new Set<string>(['healthy', 'degraded', 'unavailable', 'unknown']);
const nonEmpty = (value: unknown): value is string => typeof value === 'string' && value.trim().length > 0;
const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);
const strings = (value: unknown): value is readonly string[] =>
  Array.isArray(value) && value.every((entry) => typeof entry === 'string' && entry.trim().length > 0);

export function isCapabilityManifest(value: unknown): value is CapabilityManifest {
  if (!record(value) || value.schemaVersion !== CAPABILITY_SCHEMA_VERSION) return false;
  return ['manifestId', 'service', 'version', 'generatedAt'].every((key) => nonEmpty(value[key])) && strings(value.capabilities);
}

export function isAddonCapabilityContract(value: unknown): value is AddonCapabilityContract {
  if (!record(value) || value.schemaVersion !== CAPABILITY_SCHEMA_VERSION) return false;
  return nonEmpty(value.addonId) && nonEmpty(value.addonVersion) && nonEmpty(value.hostService) &&
    strings(value.capabilities) && strings(value.requires) && isCapabilityManifest(value.manifest);
}

export function isPeerServiceStatus(value: unknown): value is PeerServiceStatus {
  if (!record(value) || value.schemaVersion !== CAPABILITY_SCHEMA_VERSION) return false;
  return nonEmpty(value.service) && PEER_STATES.has(String(value.state)) && nonEmpty(value.checkedAt) &&
    (value.endpoint === undefined || nonEmpty(value.endpoint)) && (value.message === undefined || nonEmpty(value.message));
}

