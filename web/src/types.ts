export interface AdapterInfo {
  os: string;
  backend_name: string;
  available: boolean;
  hardware_present: boolean;
  hardware_name?: string;
  wake_supported: boolean;
  power_state: "on" | "off" | "not_found";
  address: string;
  presented_name: string;
  system_name: string;
  can_rename_live: boolean;
  rename_note?: string;
  connectable: boolean;
  discoverable: boolean;
  discoverable_timeout_s: number;
  manufacturer?: string;
}

export interface DeviceInfo {
  address: string;
  name: string;
  class_of_device?: string;
  paired: boolean;
  authenticated: boolean;
  connected: boolean;
  trusted: boolean;
  rssi?: number;
  supports_opp?: boolean;
  opp_channel?: number;
  last_seen?: string;
  uuids?: string[];
  is_likely_dumb_phone: boolean;
  dumb_phone_reason?: string;
}

export type SendMethod =
  | "chunked_paced"
  | "single_shot_unpaced"
  | "single_packet_put_final"
  | "multi_file_session"
  | "prompt_only_probe";

export type NameEncoding =
  | "utf16be_bom"
  | "utf16be_no_bom"
  | "utf16be_no_nul"
  | "omit";

export interface SendConfig {
  method: SendMethod;
  chunk_size: number;
  inter_chunk_delay_ms: number;
  pre_send_delay_ms: number;
  local_max_packet: number;
  obex_version: number;
  obex_flags: number;
  push_timeout_seconds?: number | null;
  max_retries: number;
  retry_base_backoff_ms: number;
  name_override?: string;
  name_encoding: NameEncoding;
  include_length_header: boolean;
  length_override?: number | null;
  type_header?: string;
  type_null_terminated: boolean;
  description_header?: string;
  send_disconnect: boolean;
  enable_srm?: boolean;
  multi_file_count?: number;
  rfcomm_channel?: number;
}

export interface StudioPrefs {
  auto_wake_bluetooth: boolean;
  radio_watchdog: boolean;
  radar_interval_sec: number;
}

export interface RadarStatus {
  running: boolean;
  interval_sec: number;
  last_scan_at?: string;
  found_count: number;
  dumb_phones: number;
  message?: string;
}

export interface PhoneProfile {
  mac: string;
  name: string;
  updated_at: string;
  supports_opp: boolean;
  opp_channel?: number;
  negotiated_max_packet?: number;
  best_chunk_size?: number;
  best_delay_ms: number;
  peak_throughput_kbps?: number;
  max_filename_chars?: number;
  max_file_bytes?: number;
  allowed_chars?: string[];
  blocked_chars?: Record<string, string>;
  notes?: string;
}

export interface SweepStepResult {
  step: number;
  name: string;
  success: boolean;
  error?: string;
  duration_ms: number;
  throughput_kbps: number;
  data_throughput_kbps?: number;
  srm_negotiated?: boolean;
  post_ping_alive?: boolean;
  post_ping_ms?: number;
  crash_detected?: boolean;
  reboot_recovery_s?: number;
  negotiated_max_packet: number;
  chunk_size: number;
  delay_ms: number;
  file_name_sent: string;
  payload_bytes?: number;
}

export interface SweepReport {
  id: string;
  suite: string;
  target_mac: string;
  started_at: string;
  completed_at?: string;
  total_steps: number;
  passed_steps: number;
  negotiated_max_packet?: number;
  peak_throughput_kbps: number;
  best_chunk_size?: number;
  best_delay_ms: number;
  max_filename_chars?: number;
  max_file_bytes?: number;
  allowed_chars?: string[];
  blocked_chars?: Record<string, string>;
  limit_reached?: string;
  crash_culprit?: string;
  steps: SweepStepResult[];
}

export interface AutoFindResult {
  woke_radio: boolean;
  wake_message?: string;
  devices: DeviceInfo[];
  recommended?: DeviceInfo;
}

export interface PacketTrace {
  index: number;
  phase: string;
  file_index?: number;
  opcode_hex: string;
  wire_bytes: number;
  body_bytes: number;
  offset: number;
  total_bytes: number;
  response_hex: string;
  response_name: string;
  send_ms: number;
  ack_wait_ms: number;
  throughput_kbps: number;
  note?: string;
  timestamp: string;
}

export interface TransferReport {
  success: boolean;
  error?: string;
  target_mac: string;
  file_name_sent: string;
  name_header_bytes: number;
  payload_bytes: number;
  negotiated_max_packet: number;
  remote_obex_version?: string;
  srm_negotiated?: boolean;
  effective_chunk_size: number;
  packet_count: number;
  total_duration_ms: number;
  avg_throughput_kbps: number;
  data_throughput_kbps?: number;
  first_ack_wait_ms: number;
  estimated_timeout_s: number;
  config: SendConfig;
  packets: PacketTrace[];
}

export interface ExperimentRecord {
  id: string;
  timestamp: string;
  actor: string;
  intent?: string;
  label?: string;
  report: TransferReport;
}

export interface ActivityEntry {
  id: string;
  timestamp: string;
  actor: string;
  source: string;
  action: string;
  intent?: string;
  target?: string;
  status: "running" | "ok" | "error" | "blocked";
  summary?: string;
}

export interface InboundFile {
  id: string;
  received_at: string;
  remote_mac: string;
  raw_name: string;
  safe_name: string;
  size: number;
  declared_length?: number;
  type_header?: string;
  remote_max_packet: number;
  packet_count: number;
  duration_ms: number;
  headers_seen: Record<string, string>;
  saved_path?: string;
  preview_text?: string;
  packets: PacketTrace[];
}

export interface CapabilityItem {
  category: "supported" | "unsupported" | "quirk" | "limit" | "os_difference";
  title: string;
  status: "confirmed" | "unsupported" | "caution";
  details: string;
  source: string;
}

export interface ActiveTransferStatus {
  active: boolean;
  actor?: string;
  intent?: string;
  target_mac?: string;
  file_name?: string;
  bytes_sent: number;
  total_bytes: number;
  packets_sent: number;
  last_status?: string;
  started_at?: string;
}

export interface AutoPairStatus {
  active: boolean;
  code?: string;
  pin?: string;
  expires_at?: string;
  last_scan_at?: string;
  last_message?: string;
}

export interface UpdateCheckResult {
  current_version: string;
  latest_version?: string;
  update_available: boolean;
  channel: string;
  base_url: string;
  platform_key: string;
  signature_valid: boolean;
  notes?: string;
  published_at?: string;
  error?: string;
}

export type ExtensionMode = "omit" | "auto" | "custom";

export interface SavedSendConfig {
  id: string;
  name: string;
  description?: string;
  target_mac?: string;
  synthetic_preset?: string;
  synthetic_bytes?: number;
  file_path?: string;
  file_name?: string;
  content_base64?: string;
  random_name: boolean;
  random_name_len?: number;
  extension_mode?: ExtensionMode;
  custom_extension?: string;
  config: SendConfig;
  created_at?: string;
  updated_at?: string;
}

export interface ScheduleBatchItem {
  saved_config_id: string;
  count: number;
}

export interface ScheduleJob {
  id: string;
  name: string;
  target_mac?: string;
  items: ScheduleBatchItem[];
  interval_seconds: number;
  delay_between_items_ms: number;
  max_runs: number;
  stop_on_error: boolean;
  enabled: boolean;
  running: boolean;
  runs_completed: number;
  total_sent: number;
  total_failed: number;
  last_run_at?: string;
  next_run_at?: string;
  last_status?: string;
  last_error?: string;
  created_at?: string;
  updated_at?: string;
}

export interface StateSnapshot {
  version: string;
  adapter: AdapterInfo;
  paired_devices: DeviceInfo[];
  discovered_devices: DeviceInfo[];
  config: SendConfig;
  btserver_defaults: SendConfig;
  prefs: StudioPrefs;
  radar: RadarStatus;
  agent_locked: boolean;
  active_transfer: ActiveTransferStatus;
  receiver_running: boolean;
  auto_pair: AutoPairStatus;
  recent_activity: ActivityEntry[];
  experiments: ExperimentRecord[];
  sweeps: SweepReport[];
  profiles: PhoneProfile[];
  saved_configs: SavedSendConfig[];
  schedules: ScheduleJob[];
  inbound_files: InboundFile[];
  knowledge_base: CapabilityItem[];
}
