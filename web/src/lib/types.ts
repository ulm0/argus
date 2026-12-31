// Application status & features

export interface Features {
  videos_available: boolean;
  analytics_available: boolean;
  chimes_available: boolean;
  shows_available: boolean;
  wraps_available: boolean;
  music_available: boolean;
}

export type ModeToken = "present" | "edit" | "unknown";

export interface ModeInfo {
  mode: ModeToken;
  mode_label: string;
  mode_class: string;
  share_paths?: Record<string, string>;
}

export interface AppStatus {
  mode: ModeToken;
  mode_label: string;
  hostname: string;
  features: Features;
}

// Videos

export interface VideoFolder {
  name: string;
  path: string;
  count: number;
}

export interface VideoEvent {
  name: string;
  datetime: string;
  city: string;
  reason: string;
  size_mb: number;
  has_thumbnail: boolean;
  camera_videos: Record<string, string>;
  encrypted_videos: Record<string, boolean>;
  clips?: string[];
  starting_clip_index?: number;
  /** Seconds from the start of the first clip to the event trigger. */
  trigger_offset_sec?: number;
  /** Neighbouring event directory names, newest-first ordering. */
  prev?: string;
  next?: string;
  /** True when a `.argus-keep` marker pins the event against cleanup. */
  kept?: boolean;
  /** GPS estimate written by Tesla into event.json. */
  est_lat?: number;
  est_lon?: number;
  /** Tesla's triggering camera index, as written in event.json. */
  camera?: string;
}

export interface SessionGroup {
  session: string;
  cameras: string[];
  timestamp: string;
}

export interface VideoListResponse {
  folders: VideoFolder[];
  teslacam_path: string;
}

export interface VideoEventsResponse {
  events: VideoEvent[];
  page: number;
  per_page: number;
  has_next: boolean;
}

export interface VideoSessionsResponse {
  sessions: SessionGroup[];
  page: number;
  per_page: number;
  has_next: boolean;
}

// Chimes

export interface ChimeListResponse {
  chimes: string[];
  active: string;
  active_exists: boolean;
  random_mode: RandomConfig;
}

export interface ChimeFilenamesResponse {
  filenames: string[];
}

export type ScheduleType = "weekly" | "date" | "holiday" | "recurring";

export interface Schedule {
  id: string;
  chime_filename: string;
  time: string;
  type: ScheduleType;
  days?: number[];
  month?: number;
  day?: number;
  holiday?: string;
  interval?: string;
  name?: string;
  enabled: boolean;
  last_run?: string;
}

export interface ChimeGroup {
  id: string;
  name: string;
  description?: string;
  chimes: string[];
}

export interface RandomConfig {
  enabled: boolean;
  group_id: string;
  last_used?: string;
}

export interface ChimeGroupsResponse {
  groups: ChimeGroup[];
}

// Light Shows

export interface LightShow {
  base_name: string;
  fseq_file?: string;
  audio_file?: string;
  partition_key: string;
}

export interface LightShowListResponse {
  shows: LightShow[];
}

// Wraps

export interface WrapFile {
  filename: string;
  width: number;
  height: number;
  size: number;
  size_str: string;
  partition_key: string;
}

export interface WrapListResponse {
  wraps: WrapFile[];
  max_count: number;
  max_size: number;
}

// Music

export interface FileInfo {
  name: string;
  path: string;
  size: number;
}

export interface DirInfo {
  name: string;
  path: string;
}

export interface MusicListResult {
  current_path: string;
  dirs: DirInfo[];
  files: FileInfo[];
  used_bytes: number;
  free_bytes: number;
  total_bytes: number;
}

export interface ChunkUploadResponse {
  status: string;
  upload_id: string;
  complete: boolean;
}

// Analytics

export interface PartitionUsage {
  name: string;
  label: string;
  total_bytes: number;
  used_bytes: number;
  free_bytes: number;
  percent_used: number;
}

export interface VideoStats {
  folder: string;
  count: number;
  size_bytes: number;
}

export interface HealthStatus {
  status: "healthy" | "caution" | "warning" | "critical";
  score: number;
  alerts: string[];
  recommendations: string[];
}

export interface FolderBreakdown {
  name: string;
  count: number;
  size_mb: number;
  priority: "high" | "medium" | "low";
}

export interface CompleteAnalytics {
  partition_usage: PartitionUsage[];
  video_statistics: VideoStats[];
  storage_health: HealthStatus;
  recording_estimate: Record<string, number>;
  folder_breakdown: FolderBreakdown[];
  last_updated: string;
}

export interface SystemMetrics {
  cpu: {
    usage_percent: number;
    cores: number;
    capacity_mhz?: number;
    temp_c?: number;
  };
  ram: {
    used_bytes: number;
    total_bytes: number;
  };
  power: {
    watts?: number;
  };
}

// Cleanup
//
// One dial per folder: keep the last N events, optionally also at boot.
// Legacy multi-policy configs (age/size/count) are migrated server-side.

export interface CleanupPolicy {
  enabled: boolean;
  boot_cleanup: boolean;
  keep_last: number;
}

export interface EventToDelete {
  folder: string;
  name: string;
  path: string;
  files: string[];
  size: number;
  modified: string;
}

export interface CleanupPlan {
  total_count: number;
  total_size: number;
  breakdown_by_folder: Record<string, EventToDelete[]>;
}

export interface CleanupReport {
  dry_run: boolean;
  deleted_count: number;
  deleted_size_gb: number;
  errors?: string[];
}

export interface CleanupSettingsResponse {
  policies: Record<string, CleanupPolicy>;
}

export interface CleanupPreviewResponse {
  plan: CleanupPlan;
  report: CleanupReport;
}

// Fsck

export type FsckStatusValue = "idle" | "running" | "done" | "failed";

export type FsckMode = "quick" | "repair";

export interface FsckCheckResult {
  partition: string;
  mode?: FsckMode;
  fs_type?: string;
  started_at: string;
  finished_at?: string;
  status: FsckStatusValue;
  output?: string;
  exit_code: number;
  error?: string;
}

export interface FsckStatus {
  running: boolean;
  partition?: string;
  started_at?: string;
  results?: FsckCheckResult[];
}

export interface FsckHistoryResponse {
  history: FsckCheckResult[];
}

// Access Point

export interface APStatus {
  enabled: boolean;
  active: boolean;
  ssid: string;
  passphrase: string;
  force_mode: string;
  client_count: number;
  share_internet?: boolean;
  upstream?: string;
}

export interface BluetoothDevice {
  mac: string;
  name: string;
  paired: boolean;
  connected: boolean;
}

export interface BluetoothStatus {
  available: boolean;
  powered: boolean;
  discoverable: boolean;
  tethered: boolean;
  interface?: string;
  device_mac?: string;
  device_name?: string;
}

export interface APConfig {
  ssid: string;
  passphrase: string;
  channel: number;
  interface: string;
  ipv4_cidr: string;
  dhcp_start: string;
  dhcp_end: string;
  check_interval: number;
  disconnect_grace: number;
}

// WiFi

export interface WifiConnection {
  connected: boolean;
  ssid?: string;
  signal?: number;
  frequency?: string;
  ip?: string;
}

export interface WifiNetwork {
  ssid: string;
  signal: number;
  frequency: string;
  security: string;
  in_use: boolean;
}

export interface WifiChangeStatus {
  pending: boolean;
  message?: string;
  timestamp?: string;
}

export interface WifiStatus {
  connection: WifiConnection;
  change_status: WifiChangeStatus;
}

export interface WifiScanResponse {
  networks: WifiNetwork[];
}

export interface SavedWifiNetwork {
  name: string;
  uuid: string;
  autoconnect: boolean;
  priority: number;
  active: boolean;
}

// Telegram

export interface TelegramStatus {
  enabled: boolean;
  queue_size: number;
  max_queue: number;
  online: boolean;
  bot_configured: boolean;
  /** Why the last message or video did not arrive. */
  last_error?: string;
  /** Echoed back so the settings field round-trips; the token never is. */
  chat_id?: string;
}

// Archive

export interface ArchiveStatus {
  enabled: boolean;
  ssid: string;
  target_path: string;
  include_recent: boolean;
  running: boolean;
  last_run?: string;
  last_error?: string;
  copied_total: number;
}

// Update
export interface UpdateStatus {
  current: string;
  latest?: string;
  update_available: boolean;
  published_at?: string;
  /** When Argus last asked GitHub. */
  checked_at?: string;
  /** The Argus card image, which never installs an update by itself. */
  card_image: boolean;
  install: {
    /** Why updates cannot be installed here. */
    unavailable?: string;
    /** download, write, verify, restart or trial; absent when nothing runs. */
    phase?: string;
    done?: number;
    total?: number;
    error?: string;
    last?: { version: string; ok: boolean; cause?: string; at: string };
  };
}

// Camera types

export type CameraName =
  | "front"
  | "back"
  | "left_repeater"
  | "right_repeater"
  | "left_pillar"
  | "right_pillar";

export const CAMERA_LABELS: Record<CameraName, string> = {
  front: "Front",
  back: "Back",
  left_repeater: "Left Repeater",
  right_repeater: "Right Repeater",
  left_pillar: "Left Pillar",
  right_pillar: "Right Pillar",
};

// Generic API responses

export interface StatusResponse {
  status: string;
  [key: string]: unknown;
}

export interface ErrorResponse {
  error: string;
}

// Gadget

export interface GadgetState {
  mode: ModeToken;
  gadget_present: boolean;
  lun0_file?: string;
}

export interface OperationStatus {
  in_progress: boolean;
  lock_age?: number;
  estimated_completion?: number;
}

// Samba

export interface SambaShare {
  name: string;
  label: string;
  path: string;
}

export interface SambaStatus {
  user: string;
  config_path: string;
  password_set: boolean;
  enabled: boolean;
  shares: SambaShare[];
}

// Config

export interface NetworkConfigPublic {
  web_port: number;
}

export interface OfflineAPPublic {
  enabled: boolean;
  ssid: string;
  channel: number;
  ipv4_cidr: string;
  dhcp_start: string;
  dhcp_end: string;
  check_interval: number;
  disconnect_grace: number;
  min_rssi: number;
  stable_seconds: number;
  ping_target: string;
  retry_seconds: number;
  force_mode: string;
}

export interface WebConfigPublic {
  max_lock_chime_size: number;
  max_lock_chime_duration: number;
  min_lock_chime_duration: number;
  speed_range_min: number;
  speed_range_max: number;
  speed_step: number;
  max_upload_size_mb: number;
  max_upload_chunk_mb: number;
}

export interface TelegramConfigPublic {
  enabled: boolean;
  /** The token itself is never sent to the browser — only whether one is set. */
  bot_token_set: boolean;
  chat_id: string;
  offline_mode: string;
  max_queue_size: number;
  video_quality: string;
}

export interface UpdateConfigPublic {
  auto_update: boolean;
  check_on_startup: boolean;
  channel: string;
  check_interval_hours: number;
  /** "03:00"; both empty: any time */
  window_start: string;
  window_end: string;
}

export interface StartupConfigPublic {
  boot_present_on_start: boolean;
  boot_block_until_ready: boolean;
  boot_cleanup_on_start: boolean;
  boot_random_chime_on_start: boolean;
  boot_fsck_enabled: boolean;
  watchdog_enabled: boolean;
  watchdog_timeout_sec: number;
  reapply_sysctl_on_start: boolean;
}

export interface ViewerPrefsConfigPublic {
  speed_unit: "kph" | "mph";
  hud_scale: number;
  map_scale: number;
}

export interface ArchiveConfigPublic {
  enabled: boolean;
  ssid: string;
  target_path: string;
  include_recent: boolean;
}

export interface AuthConfigPublic {
  enabled: boolean;
  username: string;
  using_default: boolean;
}

export interface StorageInfo {
  cam_name: string;
  cam_label: string;
  part2_enabled: boolean;
  chimes_enabled: boolean;
  lightshow_enabled: boolean;
  wraps_enabled: boolean;
  music_enabled: boolean;
  music_fs: string;
  boot_fsck_enabled: boolean;
  install_dir: string;
  mount_dir: string;
  target_user: string;
}

export interface ConfigResponse {
  network: NetworkConfigPublic;
  offline_ap: OfflineAPPublic;
  web: WebConfigPublic;
  telegram: TelegramConfigPublic;
  update: UpdateConfigPublic;
  startup: StartupConfigPublic;
  viewer_prefs: ViewerPrefsConfigPublic;
  archive: ArchiveConfigPublic;
  auth: AuthConfigPublic;
  log_level: string;
  storage: StorageInfo;
}

// Logs

export type LogPriority = "error" | "warn" | "info" | "debug";

export interface LogLine {
  timestamp: string;
  priority: LogPriority;
  message: string;
}
