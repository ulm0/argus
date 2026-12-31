"use client";

import { useEffect, useState, useCallback } from "react";
import type React from "react";
import * as api from "@/lib/api";
import type { ArchiveStatus, ConfigResponse, APStatus, UpdateStatus, WifiStatus, WifiNetwork, SavedWifiNetwork, BluetoothStatus, BluetoothDevice, TelegramStatus, SambaStatus } from "@/lib/types";
import { useToast } from "@/components/Toast";
import { useConfirm } from "@/components/ConfirmDialog";
import { DrivesCard } from "@/components/DrivesCard";
import { InstallUpdate } from "@/components/InstallUpdate";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import PageHeader from "@/components/PageHeader";
import { Info, TriangleAlert } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { useSpeedUnit } from "@/lib/useSpeedUnit";
import type { SpeedUnit } from "@/lib/useSpeedUnit";
import { useMapTheme } from "@/lib/useMapTheme";
import type { MapTheme } from "@/lib/useMapTheme";

const inputCls = "mt-1.5";

const selectCls = "mt-1.5 w-full";

// in columns, a card must not break across two of them
const cardCls = "mb-5 break-inside-avoid gap-0 px-5 py-5 sm:px-6 sm:py-6";
// cards of very different heights fill the width as columns: a grid would leave holes under the short ones
const groupCls = "-mb-5 gap-5 xl:columns-2 min-[1900px]:columns-3";

const GROUPS = [
  ["network", "Network"],
  ["alerts", "Alerts"],
  ["storage", "Storage"],
  ["system", "System"],
] as const;

const fieldLabel = "block text-sm font-semibold text-foreground";
const roValue = "mt-1.5 block w-full rounded-xl bg-muted px-3.5 py-2.5 text-[15px] text-foreground select-all";

function SectionHeader({
  title,
  description,
  action,
}: {
  title: React.ReactNode;
  description?: string;
  action?: React.ReactNode;
}) {
  return (
    <CardHeader className="mb-5 px-0">
      <CardTitle className="flex flex-wrap items-center gap-2">{title}</CardTitle>
      {action && <CardAction className="row-span-1">{action}</CardAction>}
      {description && (
        <CardDescription className={cn("text-[15px]", action && "col-span-2")}>{description}</CardDescription>
      )}
    </CardHeader>
  );
}

function ReadOnlyBadge() {
  return <Badge variant="outline" className="text-muted-foreground">Read-only</Badge>;
}

function StateBadge({ variant, children }: { variant: "success" | "warning" | "secondary"; children: React.ReactNode }) {
  return (
    <Badge variant={variant}>
      <span
        aria-hidden
        className={cn(
          "size-1.5 rounded-full",
          variant === "success" ? "bg-success" : variant === "warning" ? "bg-warning" : "bg-muted-foreground",
        )}
      />
      {children}
    </Badge>
  );
}

export default function SettingsPage() {
  const [group, setGroup] = useState<string>("network");
  useEffect(() => {
    const fromHash = () => {
      const id = window.location.hash.slice(1);
      if (GROUPS.some(([g]) => g === id)) setGroup(id);
    };
    fromHash();
    window.addEventListener("hashchange", fromHash);
    return () => window.removeEventListener("hashchange", fromHash);
  }, []);
  // kept in the address, so a reload or a link opens the same group
  const openGroup = (id: string) => {
    setGroup(id);
    window.history.replaceState(null, "", `#${id}`);
  };
  const [cfg, setCfg] = useState<ConfigResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState<string | null>(null);
  const { showToast } = useToast();
  const confirm = useConfirm();

  // Editable states — Web
  const [webMaxChimeSize, setWebMaxChimeSize] = useState(0);
  const [webMaxChimeDur, setWebMaxChimeDur] = useState(0);
  const [webMinChimeDur, setWebMinChimeDur] = useState(0);
  const [webSpeedMin, setWebSpeedMin] = useState(0);
  const [webSpeedMax, setWebSpeedMax] = useState(0);
  const [webSpeedStep, setWebSpeedStep] = useState(0);
  const [webMaxUpload, setWebMaxUpload] = useState(0);
  const [webMaxChunk, setWebMaxChunk] = useState(0);

  // Editable states — Log Level
  const [logLevel, setLogLevel] = useState("debug");

  // Editable states — Update
  const [updateAuto, setUpdateAuto] = useState(false);
  const [updateCheckOnStartup, setUpdateCheckOnStartup] = useState(true);
  const [updateInterval, setUpdateInterval] = useState("24");
  const [updateChannel, setUpdateChannel] = useState("stable");
  const [updateFrom, setUpdateFrom] = useState("");
  const [updateTo, setUpdateTo] = useState("");
  const [updateStatus, setUpdateStatus] = useState<UpdateStatus | null>(null);

  // Editable states — Archive (copy clips off the car onto a home NAS/disk)
  const [archiveEnabled, setArchiveEnabled] = useState(false);
  const [archiveSSID, setArchiveSSID] = useState("");
  const [archivePath, setArchivePath] = useState("");
  const [archiveIncludeRecent, setArchiveIncludeRecent] = useState(false);
  const [archiveStatus, setArchiveStatus] = useState<ArchiveStatus | null>(null);

  // Editable states — Startup & reliability
  const [bootPresentOnStart, setBootPresentOnStart] = useState(false);
  const [bootBlockUntilReady, setBootBlockUntilReady] = useState(false);
  const [bootCleanupOnStart, setBootCleanupOnStart] = useState(false);
  const [bootRandomChimeOnStart, setBootRandomChimeOnStart] = useState(false);
  const [bootFsckEnabled, setBootFsckEnabled] = useState(true);
  const [watchdogEnabled, setWatchdogEnabled] = useState(false);
  const [watchdogTimeoutSec, setWatchdogTimeoutSec] = useState(60);
  const [reapplySysctlOnStart, setReapplySysctlOnStart] = useState(false);

  // Editable states — Webhook
  const [webhookEnabled, setWebhookEnabled] = useState(false);
  const [webhookURL, setWebhookURL] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  // A failed load leaves the form showing disabled/empty defaults; saving those
  // would wipe a working webhook, so the section stays locked until it loads.
  const [webhookLoaded, setWebhookLoaded] = useState(false);

  // Network — AP basic
  const [apStatus, setApStatus] = useState<APStatus | null>(null);
  const [apSSID, setApSSID] = useState("");
  const [apPass, setApPass] = useState("");
  const [showApPass, setShowApPass] = useState(false);

  // Network — WiFi client
  const [wifiStatus, setWifiStatus] = useState<WifiStatus | null>(null);
  const [wifiNetworks, setWifiNetworks] = useState<WifiNetwork[]>([]);
  const [wifiSSID, setWifiSSID] = useState("");
  const [wifiPass, setWifiPass] = useState("");
  const [wifiNotice, setWifiNotice] = useState<string | null>(null);
  const [scanning, setScanning] = useState(false);
  const [savedWifi, setSavedWifi] = useState<SavedWifiNetwork[]>([]);
  const [btStatus, setBtStatus] = useState<BluetoothStatus | null>(null);
  const [btDevices, setBtDevices] = useState<BluetoothDevice[]>([]);
  const [btScanning, setBtScanning] = useState(false);

  // Notifications — Telegram
  const [telegramStatus, setTelegramStatus] = useState<TelegramStatus | null>(null);
  const [tgBotToken, setTgBotToken] = useState("");
  const [tgChatID, setTgChatID] = useState("");
  const [tgOffline, setTgOffline] = useState("queue");
  const [tgQuality, setTgQuality] = useState("hd");
  const [telegramLoaded, setTelegramLoaded] = useState(false);

  // File sharing — Samba
  const [sambaStatus, setSambaStatus] = useState<SambaStatus | null>(null);
  const [sambaPass, setSambaPass] = useState("");
  const [sambaPassConfirm, setSambaPassConfirm] = useState("");

  // Display preferences (localStorage only)
  const [speedUnit, setSpeedUnit] = useSpeedUnit();
  const [mapTheme, setMapTheme] = useMapTheme();

  // Editable states — AP advanced
  const [apCheckInterval, setApCheckInterval] = useState(0);
  const [apDisconnectGrace, setApDisconnectGrace] = useState(0);
  const [apMinRSSI, setApMinRSSI] = useState(0);
  const [apStableSeconds, setApStableSeconds] = useState(0);
  const [apPingTarget, setApPingTarget] = useState("");
  const [apRetrySeconds, setApRetrySeconds] = useState(0);

  const loadWebhook = useCallback(async () => {
    try {
      const data = await api.getWebhookStatus();
      setWebhookEnabled(data.enabled);
      setWebhookURL(data.url);
      setWebhookLoaded(true);
    } catch {
      setWebhookLoaded(false);
    }
  }, []);

  const loadTelegram = useCallback(async () => {
    try {
      const tg = await api.getTelegramStatus();
      setTelegramStatus(tg);
      // Round-trip the chat ID so saving another field cannot blank it.
      setTgChatID(tg.chat_id ?? "");
      setTelegramLoaded(true);
    } catch {
      setTelegramLoaded(false);
    }
  }, []);

  const loadArchiveStatus = useCallback(async () => {
    try {
      setArchiveStatus(await api.getArchiveStatus());
    } catch {}
  }, []);

  const loadNetwork = useCallback(async () => {
    const [ap, wifi, saved, bt, btDev, smb] = await Promise.allSettled([
      api.getAPStatus(),
      api.getWifiStatus(),
      api.getSavedWifi(),
      api.getBluetoothStatus(),
      api.getBluetoothDevices(),
      api.getSambaStatus(),
    ]);
    if (ap.status === "fulfilled") {
      setApStatus(ap.value);
      setApSSID(ap.value.ssid || "");
    }
    if (wifi.status === "fulfilled") {
      setWifiStatus(wifi.value);
      if (wifi.value.connection?.ssid) setWifiSSID(wifi.value.connection.ssid);
    }
    if (saved.status === "fulfilled") setSavedWifi(saved.value.networks || []);
    if (bt.status === "fulfilled") setBtStatus(bt.value);
    if (btDev.status === "fulfilled") setBtDevices(btDev.value.devices || []);
    if (smb.status === "fulfilled") setSambaStatus(smb.value);
  }, []);

  const dismissWifiChange = useCallback(async () => {
    try {
      await api.dismissWifiStatus();
      setWifiStatus(await api.getWifiStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast]);

  const refreshSavedWifi = useCallback(async () => {
    try {
      const res = await api.getSavedWifi();
      setSavedWifi(res.networks || []);
    } catch {}
  }, []);

  const refreshBluetooth = useCallback(async () => {
    const [st, dev] = await Promise.allSettled([
      api.getBluetoothStatus(),
      api.getBluetoothDevices(),
    ]);
    if (st.status === "fulfilled") setBtStatus(st.value);
    if (dev.status === "fulfilled") setBtDevices(dev.value.devices || []);
  }, []);

  const connectBluetooth = useCallback(async (mac: string, name: string) => {
    try {
      await api.bluetoothConnect(mac);
      showToast(`Connecting to ${name}…`);
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Bluetooth connect failed", false);
    }
  }, [showToast, refreshBluetooth]);

  const disconnectBluetooth = useCallback(async (mac: string, name: string) => {
    try {
      await api.bluetoothDisconnect(mac);
      showToast(`Disconnected ${name}`);
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Bluetooth disconnect failed", false);
    }
  }, [showToast, refreshBluetooth]);

  const toggleBluetoothPower = useCallback(async (enabled: boolean) => {
    try {
      await api.setBluetoothPower(enabled);
      showToast(enabled ? "Bluetooth on" : "Bluetooth off");
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast, refreshBluetooth]);

  const toggleBluetoothDiscoverable = useCallback(async (enabled: boolean) => {
    try {
      await api.setBluetoothDiscoverable(enabled);
      showToast(enabled ? "Pi is now discoverable — pair from your phone" : "Discoverable off");
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast, refreshBluetooth]);

  const scanBluetooth = useCallback(async () => {
    setBtScanning(true);
    try {
      const res = await api.scanBluetooth();
      setBtDevices(res.devices || []);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Bluetooth scan failed", false);
    } finally {
      setBtScanning(false);
    }
  }, [showToast]);

  const pairBluetooth = useCallback(async (mac: string, name: string) => {
    try {
      await api.bluetoothPair(mac);
      showToast(`Paired with ${name}`);
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Bluetooth pair failed", false);
    }
  }, [showToast, refreshBluetooth]);

  const removeBluetooth = useCallback(async (mac: string, name: string) => {
    if (!(await confirm(`Forget Bluetooth device "${name}"?`, { destructive: true, confirmLabel: "Forget" }))) return;
    try {
      await api.bluetoothRemove(mac);
      showToast(`Removed ${name}`);
      await refreshBluetooth();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast, refreshBluetooth, confirm]);

  const forgetWifi = useCallback(async (uuid: string, name: string) => {
    if (!(await confirm(`Forget WiFi network "${name}"? The device will no longer auto-join it.`, { destructive: true, confirmLabel: "Forget" }))) return;
    try {
      await api.forgetWifi(uuid);
      showToast(`Forgot ${name}`);
      refreshSavedWifi();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to forget network", false);
    }
  }, [showToast, refreshSavedWifi, confirm]);

  const toggleWifiAutoConnect = useCallback(async (n: SavedWifiNetwork) => {
    try {
      await api.setWifiAutoConnect(n.uuid, !n.autoconnect);
      refreshSavedWifi();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to update network", false);
    }
  }, [showToast, refreshSavedWifi]);

  const copyText = useCallback(async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      showToast(`${label} copied`);
    } catch {
      showToast("Copy failed — clipboard unavailable", false);
    }
  }, [showToast]);

  const loadConfig = useCallback(async () => {
    try {
      const data = await api.getConfig();
      setCfg(data);
      setLogLevel(data.log_level || "debug");
      setWebMaxChimeSize(data.web.max_lock_chime_size);
      setWebMaxChimeDur(data.web.max_lock_chime_duration);
      setWebMinChimeDur(data.web.min_lock_chime_duration);
      setWebSpeedMin(data.web.speed_range_min);
      setWebSpeedMax(data.web.speed_range_max);
      setWebSpeedStep(data.web.speed_step);
      setWebMaxUpload(data.web.max_upload_size_mb);
      setWebMaxChunk(data.web.max_upload_chunk_mb);
      setUpdateAuto(data.update.auto_update);
      setUpdateCheckOnStartup(data.update.check_on_startup);
      setUpdateInterval(String(data.update.check_interval_hours));
      setUpdateChannel(data.update.channel);
      setUpdateFrom(data.update.window_start);
      setUpdateTo(data.update.window_end);
      setArchiveEnabled(data.archive.enabled);
      setArchiveSSID(data.archive.ssid);
      setArchivePath(data.archive.target_path);
      setArchiveIncludeRecent(data.archive.include_recent);
      // Seeded from the server so saving the Telegram card cannot overwrite
      // these two with the component's "queue"/"hd" defaults.
      setTgOffline(data.telegram.offline_mode || "queue");
      setTgQuality(data.telegram.video_quality || "hd");
      setBootPresentOnStart(data.startup.boot_present_on_start);
      setBootBlockUntilReady(data.startup.boot_block_until_ready);
      setBootCleanupOnStart(data.startup.boot_cleanup_on_start);
      setBootRandomChimeOnStart(data.startup.boot_random_chime_on_start);
      setBootFsckEnabled(data.startup.boot_fsck_enabled);
      setWatchdogEnabled(data.startup.watchdog_enabled);
      setWatchdogTimeoutSec(data.startup.watchdog_timeout_sec);
      setReapplySysctlOnStart(data.startup.reapply_sysctl_on_start);
      setApCheckInterval(data.offline_ap.check_interval);
      setApDisconnectGrace(data.offline_ap.disconnect_grace);
      setApMinRSSI(data.offline_ap.min_rssi);
      setApStableSeconds(data.offline_ap.stable_seconds);
      setApPingTarget(data.offline_ap.ping_target);
      setApRetrySeconds(data.offline_ap.retry_seconds);
    } catch {
      showToast("Failed to load configuration", false);
    } finally {
      setLoading(false);
    }
  }, [showToast]);

  const saveWebhook = useCallback(async () => {
    setSaving("webhook");
    try {
      await api.configureWebhook({ enabled: webhookEnabled, url: webhookURL, secret: webhookSecret });
      setWebhookSecret("");
      showToast("Webhook settings saved");
      await loadWebhook();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to save webhook", false);
    } finally {
      setSaving(null);
    }
  }, [webhookEnabled, webhookURL, webhookSecret, showToast, loadWebhook]);

  const saveAP = useCallback(async () => {
    setSaving("ap-basic");
    try {
      await api.configureAP({ ssid: apSSID, passphrase: apPass });
      setApPass("");
      showToast("Access point configuration saved");
      const data = await api.getAPStatus();
      setApStatus(data);
      setApSSID(data.ssid || "");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [apSSID, apPass, showToast]);

  const forceAP = useCallback(async (mode: "auto" | "on" | "off") => {
    // "Always off" sits one tap from "Always on" and can cut the only link the
    // user is browsing over, with no way back short of physical access.
    if (
      mode === "off" &&
      apStatus?.active &&
      !(await confirm(
        "The hotspot will stop now and will NOT come back when Wi-Fi drops. If you are connected through it, you will be disconnected.",
        { confirmLabel: "Turn hotspot off" },
      ))
    ) {
      return;
    }
    try {
      await api.forceAP(mode);
      showToast(`AP mode: ${mode}`);
      setApStatus(await api.getAPStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast, apStatus, confirm]);

  const toggleShareInternet = useCallback(async (enabled: boolean) => {
    try {
      await api.setAPShareInternet(enabled);
      showToast(enabled ? "Internet sharing enabled" : "Internet sharing disabled");
      setApStatus(await api.getAPStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    }
  }, [showToast]);

  const connectWifi = useCallback(async () => {
    if (
      apStatus?.active &&
      !(await confirm(
        `Your phone will lose this connection while the Pi joins ${wifiSSID}. Reconnect to the hotspot or to that network afterwards.`,
        { confirmLabel: "Connect" },
      ))
    ) {
      return;
    }
    setSaving("wifi");
    setWifiPass("");
    // The Pi joins the network on the same radio that serves this page, so the
    // response usually never arrives. Say what will happen up front instead of
    // waiting for a reply that a torn-down link cannot deliver.
    setWifiNotice(
      `Joining ${wifiSSID}… the hotspot drops while the Pi switches networks. If this page stops responding, reconnect to the hotspot (or to ${wifiSSID}) and reload — the result is shown at the top of this card.`,
    );
    try {
      await api.configureWifi(wifiSSID, wifiPass);
      // The reply arrived, so this link survived — the warning no longer
      // applies and the change_status banner reports the real outcome.
      setWifiNotice(null);
      setWifiStatus(await api.getWifiStatus());
    } catch {
      // A timeout here is the expected outcome, not a failure.
    } finally {
      setSaving(null);
    }
  }, [wifiSSID, wifiPass, apStatus, confirm]);

  const scanWifi = useCallback(async () => {
    setScanning(true);
    try {
      const res = await api.scanWifi();
      setWifiNetworks(res.networks || []);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Scan failed", false);
    } finally {
      setScanning(false);
    }
  }, [showToast]);

  const saveTelegram = useCallback(async () => {
    setSaving("telegram");
    try {
      await api.configureTelegram(tgBotToken, tgChatID, tgOffline, tgQuality);
      setTgBotToken("");
      showToast("Telegram configuration saved");
      await loadTelegram();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [tgBotToken, tgChatID, tgOffline, tgQuality, showToast, loadTelegram]);

  // Blank fields mean "keep current" since the save path stopped wiping stored
  // credentials, so removing them needs the handler's explicit flag. Posted
  // directly because configureTelegram() takes no flag argument.
  const clearTelegram = useCallback(async () => {
    if (!(await confirm("Clear the stored Telegram bot token and chat ID?", { destructive: true, confirmLabel: "Clear" }))) return;
    setSaving("telegram-clear");
    try {
      const res = await fetch("/api/telegram/configure", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ clear_credentials: true }),
      });
      if (!res.ok) throw new Error("Failed to clear credentials");
      setTgBotToken("");
      setTgChatID("");
      showToast("Telegram credentials cleared");
      await loadTelegram();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [showToast, loadTelegram, confirm]);

  const runArchive = useCallback(async () => {
    setSaving("archive-run");
    try {
      await api.runArchive();
      showToast("Archive sync started");
      await loadArchiveStatus();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [showToast, loadArchiveStatus]);

  const testTelegram = useCallback(async () => {
    try {
      await api.testTelegram();
      showToast("Test message sent");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Test failed", false);
    }
  }, [showToast]);

  const saveSambaPassword = useCallback(async () => {
    if (!sambaPass) { showToast("Password is required", false); return; }
    if (sambaPass !== sambaPassConfirm) { showToast("Passwords do not match", false); return; }
    setSaving("samba");
    try {
      await api.setSambaPassword(sambaPass);
      setSambaPass("");
      setSambaPassConfirm("");
      showToast("Samba password updated");
      setSambaStatus(await api.getSambaStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [sambaPass, sambaPassConfirm, showToast]);

  const toggleSambaEnabled = useCallback(async (enabled: boolean) => {
    setSaving("samba-toggle");
    try {
      await api.setSambaEnabled(enabled);
      showToast(enabled ? "Samba enabled" : "Samba disabled");
      setSambaStatus(await api.getSambaStatus());
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed", false);
    } finally {
      setSaving(null);
    }
  }, [showToast]);

  const reloadAll = useCallback(() => {
    setLoading(true);
    loadConfig();
    loadWebhook();
    loadTelegram();
    loadNetwork();
    loadArchiveStatus();
    api.getUpdateStatus().then(setUpdateStatus).catch(() => {});
  }, [loadConfig, loadWebhook, loadTelegram, loadNetwork, loadArchiveStatus]);

  useEffect(() => {
    reloadAll();
  }, [reloadAll]);

  const saveSection = useCallback(
    async (section: string, patch: Parameters<typeof api.patchConfig>[0]) => {
      setSaving(section);
      try {
        await api.patchConfig(patch);
        showToast("Settings saved");
        await loadConfig();
      } catch (e) {
        showToast(e instanceof Error ? e.message : "Failed to save", false);
      } finally {
        setSaving(null);
      }
    },
    [showToast, loadConfig],
  );

  if (loading) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Settings" />
        <div className="space-y-5" aria-busy="true" aria-label="Loading settings">
          <Skeleton className="h-11 rounded-xl sm:w-96" />
          <div className="grid gap-5 xl:grid-cols-2">
            <Skeleton className="h-64 rounded-2xl" />
            <Skeleton className="h-48 rounded-2xl" />
          </div>
        </div>
      </div>
    );
  }

  if (!cfg) {
    return (
      <div className="w-full space-y-5 p-5 lg:p-8">
        <PageHeader title="Settings" />
        <Alert variant="destructive" className="max-w-3xl">
          <TriangleAlert />
          <AlertTitle>Failed to load configuration.</AlertTitle>
          <AlertAction>
            <Button size="sm" variant="outline" onClick={reloadAll}>
              Retry
            </Button>
          </AlertAction>
        </Alert>
      </div>
    );
  }

  const chimes = cfg.storage.part2_enabled && cfg.storage.chimes_enabled;

  return (
    <div className="w-full space-y-5 p-5 lg:p-8">
      <PageHeader
        title="Settings"
        description="Changes here are saved in config.yaml."
      />
      <Tabs value={group} onValueChange={openGroup} className="gap-5">
        {/* <main> is the scroller and the phone top bar sits outside it, so the tabs can stick to the very top. */}
        <div className="sticky top-0 z-10 -mx-5 bg-background px-5 py-2 lg:-mx-8 lg:px-8">
          <TabsList className="w-full sm:w-fit">
            {GROUPS.map(([id, label]) => (
              <TabsTrigger key={id} value={id} className="sm:px-6">
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>

        <TabsContent value="network" className={groupCls}>
      {/* ── Access Point ───────────────────────── */}
      <Card id="ap" className={cardCls}>
        <SectionHeader
          title="Access Point"
          description="Configure the Pi's WiFi hotspot and force mode."
        />
        {apStatus && (
          <div className="mb-4 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <StateBadge variant={apStatus.active ? "success" : "secondary"}>
              {apStatus.active ? "Active" : "Inactive"}
            </StateBadge>
            {apStatus.active && apStatus.client_count > 0 && (
              <span>{apStatus.client_count} client{apStatus.client_count !== 1 ? "s" : ""} connected</span>
            )}
          </div>
        )}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label className={fieldLabel} htmlFor="ap-ssid">SSID</Label>
            <Input id="ap-ssid" type="text" className={inputCls} value={apSSID} onChange={(e) => setApSSID(e.target.value)} />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-pass">New passphrase</Label>
            <Input id="ap-pass" type="password" className={inputCls} value={apPass} onChange={(e) => setApPass(e.target.value)} placeholder="Leave blank to keep current" />
          </div>
        </div>

        {apStatus?.passphrase && (
          <div className="mt-3">
            <Label className={fieldLabel}>Current passphrase</Label>
            <div className="mt-1.5 flex items-center gap-2">
              <Input
                type={showApPass ? "text" : "password"}
                value={apStatus.passphrase}
                readOnly
              />
              <Button
                type="button"
                variant="outline"
               
                onClick={() => setShowApPass((v) => !v)}
              >
                {showApPass ? "Hide" : "Show"}
              </Button>
              <Button
                type="button"
                variant="outline"
               
                onClick={() => copyText(apStatus.passphrase, "Passphrase")}
              >
                Copy
              </Button>
            </div>
          </div>
        )}

        <div className="mt-5">
          <Button disabled={saving === "ap-basic"} onClick={saveAP}>
            {saving === "ap-basic" ? "Saving…" : "Save SSID / passphrase"}
          </Button>
        </div>

        <div className="mt-5">
          <Label className={fieldLabel}>Hotspot mode</Label>
          <ToggleGroup
            type="single"
            variant="outline"
            spacing={0}
            value={apStatus?.force_mode ?? ""}
            onValueChange={(v) => {
              if (v === "auto" || v === "on" || v === "off") forceAP(v);
            }}
            aria-label="Hotspot mode"
            className="mt-1.5 flex w-full"
          >
            {([
              { mode: "auto", label: <>Auto<span className="hidden sm:inline">&nbsp;(fallback)</span></>, desc: "On only when WiFi/internet is lost" },
              { mode: "on", label: "Always on", desc: "Hotspot stays up at all times" },
              { mode: "off", label: "Always off", desc: "Never start the hotspot" },
            ] as const).map((o) => (
              <ToggleGroupItem key={o.mode} value={o.mode} title={o.desc} className="flex-1 px-2 text-sm sm:text-[15px]">
                {o.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <p className="mt-2 text-sm text-muted-foreground">
            {apStatus?.force_mode === "on" && "Hotspot is forced on at all times."}
            {apStatus?.force_mode === "off" && "Hotspot is forced off — it will not start even when WiFi drops."}
            {(apStatus?.force_mode === "auto" || !apStatus?.force_mode) &&
              "Hotspot starts automatically when the Pi loses WiFi/internet, and stops when it reconnects."}
          </p>
        </div>

        <Label className="mt-5 flex items-start gap-3 border-t border-border pt-5 font-normal leading-normal">
          <Switch
            className="mt-0.5"
            checked={!!apStatus?.share_internet}
            onCheckedChange={(checked) => toggleShareInternet(checked)}
          />
          <span className="text-sm">
            <span className="font-semibold text-foreground">Share internet to clients</span>
            <span className="mt-0.5 block text-sm text-muted-foreground">
              Route devices that join this hotspot (e.g. the car) out to the Pi&apos;s current
              upstream — Bluetooth tethering or WiFi — via NAT. Off keeps the AP an admin-only portal.
              {apStatus?.share_internet && apStatus?.upstream && (
                <span className="text-success"> Upstream: {apStatus.upstream}.</span>
              )}
              {apStatus?.share_internet && apStatus?.active && !apStatus?.upstream && (
                <span className="text-destructive"> No upstream with internet detected.</span>
              )}
            </span>
          </span>
        </Label>
      </Card>

      {/* ── AP Advanced ────────────────────────── */}
      <Card id="ap-advanced" className={cardCls}>
        <SectionHeader
          title="Access Point — Advanced"
          description="Fine-tune AP health-check timing. SSID and passphrase are in the Access Point card above."
        />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label className={fieldLabel} htmlFor="ap-check-interval">
              Health-check interval (s)
            </Label>
            <Input
              id="ap-check-interval"
              type="number"
              className={inputCls}
              value={apCheckInterval}
              onChange={(e) => setApCheckInterval(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-disconnect-grace">
              Disconnect grace (s)
            </Label>
            <Input
              id="ap-disconnect-grace"
              type="number"
              className={inputCls}
              value={apDisconnectGrace}
              onChange={(e) => setApDisconnectGrace(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-min-rssi">
              Min RSSI (dBm)
            </Label>
            <Input
              id="ap-min-rssi"
              type="number"
              className={inputCls}
              value={apMinRSSI}
              onChange={(e) => setApMinRSSI(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-stable-seconds">
              Stable seconds
            </Label>
            <Input
              id="ap-stable-seconds"
              type="number"
              className={inputCls}
              value={apStableSeconds}
              onChange={(e) => setApStableSeconds(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-ping-target">
              Ping target
            </Label>
            <Input
              id="ap-ping-target"
              type="text"
              className={inputCls}
              value={apPingTarget}
              onChange={(e) => setApPingTarget(e.target.value)}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="ap-retry-seconds">
              STA retry interval (s)
            </Label>
            <Input
              id="ap-retry-seconds"
              type="number"
              className={inputCls}
              value={apRetrySeconds}
              onChange={(e) => setApRetrySeconds(Number(e.target.value))}
            />
          </div>
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "ap"}
            onClick={() =>
              saveSection("ap", {
                offline_ap: {
                  check_interval: apCheckInterval,
                  disconnect_grace: apDisconnectGrace,
                  min_rssi: apMinRSSI,
                  stable_seconds: apStableSeconds,
                  ping_target: apPingTarget,
                  retry_seconds: apRetrySeconds,
                },
              })
            }
          >
            {saving === "ap" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>

      {/* ── WiFi Client ─────────────────────────── */}
      <Card id="wifi" className={cardCls}>
        <SectionHeader
          title="WiFi Client"
          description="Connect the Pi to an existing WiFi network."
        />
        {/* The outcome of the last connect attempt, recorded by the backend —
            the only way to learn it when the request itself never came back. */}
        {wifiStatus?.change_status?.message && (
          <Alert className="mb-4">
            <Info />
            <AlertDescription className="text-pretty text-foreground">{wifiStatus.change_status.message}</AlertDescription>
            <AlertAction>
              <Button type="button" variant="ghost" size="sm" onClick={dismissWifiChange}>
                Dismiss
              </Button>
            </AlertAction>
          </Alert>
        )}
        {wifiNotice && (
          <Alert variant="warning" className="mb-4">
            <TriangleAlert />
            <AlertDescription className="text-pretty text-foreground">{wifiNotice}</AlertDescription>
          </Alert>
        )}
        {wifiStatus?.connection?.connected && (
          <p className="mb-4 text-[15px] text-success">
            Connected to <strong>{wifiStatus.connection.ssid}</strong>
            {wifiStatus.connection.ip ? ` · ${wifiStatus.connection.ip}` : ""}
          </p>
        )}
        <div className="mb-4">
          <Button disabled={scanning} onClick={scanWifi}>
            {scanning ? "Scanning…" : "Scan Networks"}
          </Button>
        </div>
        {wifiNetworks.length > 0 && (
          <div className="mb-4 max-h-56 divide-y divide-border overflow-y-auto rounded-xl ring-1 ring-border">
            {wifiNetworks.map((n) => (
              <Button
                key={n.ssid}
                type="button"
                variant="ghost"
                aria-pressed={wifiSSID === n.ssid}
                onClick={() => setWifiSSID(n.ssid)}
                className={cn(
                  "h-11 w-full justify-between rounded-none px-3.5 font-normal",
                  wifiSSID === n.ssid && "bg-section text-section-foreground hover:bg-section",
                )}
              >
                <span className="truncate font-semibold">{n.ssid}</span>
                <span className="flex shrink-0 items-center gap-3 text-sm text-muted-foreground">
                  <span>{n.security}</span>
                  <span>{n.signal}%</span>
                  {n.in_use && <Badge variant="success">Connected</Badge>}
                </span>
              </Button>
            ))}
          </div>
        )}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label className={fieldLabel} htmlFor="wifi-ssid">SSID</Label>
            <Input id="wifi-ssid" type="text" className={inputCls} value={wifiSSID} onChange={(e) => setWifiSSID(e.target.value)} />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="wifi-pass">Password</Label>
            <Input id="wifi-pass" type="password" className={inputCls} value={wifiPass} onChange={(e) => setWifiPass(e.target.value)} />
          </div>
        </div>
        <div className="mt-5">
          <Button disabled={saving === "wifi"} onClick={connectWifi}>
            {saving === "wifi" ? "Connecting…" : "Connect"}
          </Button>
        </div>

        {savedWifi.length > 0 && (
          <div className="mt-6 border-t border-border pt-4">
            <p className="mb-1 text-base font-bold text-foreground">Saved Networks</p>
            <p className="mb-3 text-sm text-muted-foreground">
              Networks this device has joined. Toggle auto-join or forget them.
            </p>
            <div className="divide-y divide-border rounded-xl ring-1 ring-border">
              {savedWifi.map((n) => (
                <div key={n.uuid} className="flex items-center justify-between gap-3 px-3.5 py-2.5 text-[15px]">
                  <span className="flex min-w-0 items-center gap-2">
                    <span className="truncate font-semibold text-foreground">{n.name}</span>
                    {n.active && (
                      <Badge variant="success">Connected</Badge>
                    )}
                  </span>
                  <span className="flex shrink-0 items-center gap-3 text-sm">
                    <Label className="flex items-center gap-2 font-normal leading-normal text-muted-foreground">
                      <Switch size="sm" checked={n.autoconnect} onCheckedChange={() => toggleWifiAutoConnect(n)} />
                      Auto-join
                    </Label>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => forgetWifi(n.uuid, n.name)}
                      className="hover:bg-destructive/12 hover:text-destructive"
                    >
                      Forget
                    </Button>
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}
      </Card>

      {/* ── Bluetooth Tethering ─────────────────── */}
      <Card id="bluetooth" className={cardCls}>
        <SectionHeader
          title="Bluetooth Tethering"
          description="Pull internet from a paired phone over Bluetooth (PAN), then share it to the car via the AP's 'Share internet' toggle."
        />
        <div className="mb-4 flex flex-wrap items-center gap-2 text-sm">
          <StateBadge variant={btStatus?.powered ? "success" : "secondary"}>
            {btStatus?.powered ? "On" : "Off"}
          </StateBadge>
          <StateBadge variant={btStatus?.tethered ? "success" : "secondary"}>
            {btStatus?.tethered ? "Tethered" : "Not tethered"}
          </StateBadge>
          {btStatus?.tethered && btStatus?.device_name && (
            <span className="text-muted-foreground">via {btStatus.device_name}</span>
          )}
        </div>

        <div className="mb-4 space-y-3">
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={!!btStatus?.powered} onCheckedChange={(checked) => toggleBluetoothPower(checked)} />
            <span className="text-[15px] text-foreground">Bluetooth power</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={!!btStatus?.discoverable} onCheckedChange={(checked) => toggleBluetoothDiscoverable(checked)} disabled={!btStatus?.powered} />
            <span className="text-[15px] text-foreground">Discoverable / pairable</span>
          </Label>
        </div>
        <div className="mb-4 flex flex-wrap gap-2">
          <Button disabled={btScanning || !btStatus?.powered} onClick={scanBluetooth}>
            {btScanning ? "Scanning…" : "Scan"}
          </Button>
          <Button variant="outline" onClick={refreshBluetooth}>
            Refresh
          </Button>
        </div>

        <p className="mb-3 text-sm text-muted-foreground">
          To tether: turn on Discoverable and pair from your phone (or Scan and Pair a nearby
          device), enable the phone&apos;s Bluetooth tethering, then Connect below.
        </p>

        {btDevices.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No devices yet. Make the Pi discoverable and pair from your phone, or Scan for nearby devices.
          </p>
        ) : (
          <div className="divide-y divide-border rounded-xl ring-1 ring-border">
            {btDevices.map((d) => (
              <div key={d.mac} className="flex items-center justify-between gap-3 px-3.5 py-2.5 text-[15px]">
                <span className="flex min-w-0 items-center gap-2">
                  <span className="truncate font-semibold text-foreground">{d.name}</span>
                  <span className="shrink-0 font-mono text-sm text-muted-foreground">{d.mac}</span>
                  {d.connected && (
                    <Badge variant="success">Connected</Badge>
                  )}
                  {!d.connected && d.paired && (
                    <Badge variant="secondary">Paired</Badge>
                  )}
                </span>
                <span className="flex shrink-0 items-center gap-1.5">
                  {!d.paired && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => pairBluetooth(d.mac, d.name)}
                    >
                      Pair
                    </Button>
                  )}
                  {d.paired && (d.connected ? (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => disconnectBluetooth(d.mac, d.name)}
                      className="hover:bg-destructive/12 hover:text-destructive"
                    >
                      Disconnect
                    </Button>
                  ) : (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => connectBluetooth(d.mac, d.name)}
                    >
                      Connect
                    </Button>
                  ))}
                  {d.paired && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => removeBluetooth(d.mac, d.name)}
                      className="hover:bg-destructive/12 hover:text-destructive"
                    >
                      Forget
                    </Button>
                  )}
                </span>
              </div>
            ))}
          </div>
        )}
      </Card>

      {/* ── Samba File Sharing ──────────────────── */}
      <Card id="samba" className={cardCls}>
        <SectionHeader
          title="Samba File Sharing"
          description="Access partitions over the network in edit mode."
          action={
            sambaStatus &&
            (sambaStatus.enabled ? (
              sambaStatus.password_set ? (
                <StateBadge variant="success">Configured</StateBadge>
              ) : (
                <StateBadge variant="warning">No password</StateBadge>
              )
            ) : (
              <StateBadge variant="secondary">Disabled</StateBadge>
            ))
          }
        />
        <Label className="mb-4 flex items-center gap-3 font-normal leading-normal">
          <Switch
            checked={!!sambaStatus?.enabled}
            disabled={!sambaStatus || saving === "samba-toggle"}
            onCheckedChange={(checked) => toggleSambaEnabled(checked)}
          />
          <span className="text-[15px] text-foreground">
            Enable Samba file sharing
            {saving === "samba-toggle" && (
              <span className="ml-2 text-sm text-muted-foreground">applying…</span>
            )}
          </span>
        </Label>
        {sambaStatus && sambaStatus.enabled && sambaStatus.shares.length > 0 && (
          <div className="mb-4 overflow-hidden rounded-xl ring-1 ring-border">
            <Table>
              <TableHeader className="[&_tr]:border-b-0">
                <TableRow className="bg-muted hover:bg-muted">
                  <TableHead className="h-auto px-3.5 py-2.5 font-semibold text-muted-foreground">Share</TableHead>
                  <TableHead className="h-auto px-3.5 py-2.5 font-semibold text-muted-foreground">Path</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody className="divide-y divide-muted">
                {sambaStatus.shares.map((s) => (
                  <TableRow key={s.name} className="border-b-0 hover:bg-transparent">
                    <TableCell className="px-3.5 py-2.5">
                      <span className="font-semibold text-foreground">{s.label}</span>
                      <span className="ml-2 font-mono text-sm text-muted-foreground">\\{s.name}</span>
                    </TableCell>
                    <TableCell className="px-3.5 py-2.5 font-mono text-sm text-muted-foreground">{s.path}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
        <fieldset disabled={!sambaStatus?.enabled} className="contents">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <Label className={fieldLabel} htmlFor="smb-pass">New Password</Label>
              <Input id="smb-pass" type="password" className={inputCls} value={sambaPass} onChange={(e) => setSambaPass(e.target.value)} placeholder="Enter new Samba password" />
            </div>
            <div>
              <Label className={fieldLabel} htmlFor="smb-confirm">Confirm Password</Label>
              <Input id="smb-confirm" type="password" className={inputCls} value={sambaPassConfirm} onChange={(e) => setSambaPassConfirm(e.target.value)} placeholder="Confirm password" />
            </div>
          </div>
          <div className="mt-5 flex flex-wrap gap-2">
            <Button disabled={saving === "samba"} onClick={saveSambaPassword}>
              {saving === "samba" ? "Saving…" : "Set Password"}
            </Button>
            <Button variant="outline" onClick={async () => { try { await api.restartSamba(); showToast("Samba services restarted"); } catch (e) { showToast(e instanceof Error ? e.message : "Failed", false); } }}>
              Restart Services
            </Button>
            <Button variant="outline" onClick={async () => { try { await api.regenerateSambaConfig(); showToast("Samba config regenerated"); } catch (e) { showToast(e instanceof Error ? e.message : "Failed", false); } }}>
              Regenerate Config
            </Button>
          </div>
        </fieldset>
      </Card>
        </TabsContent>

        <TabsContent value="alerts" className={groupCls}>
      {/* ── Telegram Alerts ─────────────────────── */}
      <Card id="telegram" className={cardCls}>
        <SectionHeader
          title="Telegram Alerts"
          description="Send sentry event clips via Telegram bot."
          action={
            telegramStatus && (
              <div className="flex items-center gap-2">
                {/* telegram.enabled is what gates delivery server-side — a stored
                    token alone sends nothing — so the badge reports that flag. */}
                <StateBadge variant={telegramStatus.enabled ? "success" : "secondary"}>
                  {telegramStatus.enabled ? "Alerts on" : "Alerts off"}
                </StateBadge>
                {telegramStatus.bot_configured && (
                  <span className="text-sm font-semibold text-muted-foreground">
                    {telegramStatus.online ? "Online" : "Offline"}
                  </span>
                )}
              </div>
            )
          }
        />
        {!telegramLoaded && (
          <Alert variant="warning" className="mb-4">
            <TriangleAlert />
            <AlertDescription className="text-pretty text-foreground">Couldn&apos;t load current settings.</AlertDescription>
            <AlertAction>
              <Button type="button" size="sm" variant="outline" onClick={loadTelegram}>
                Retry
              </Button>
            </AlertAction>
          </Alert>
        )}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label className={fieldLabel} htmlFor="tg-token">
              Bot Token <span className="normal-case font-normal text-muted-foreground">(leave blank to keep current token)</span>
            </Label>
            <Input id="tg-token" type="password" className={inputCls} value={tgBotToken} onChange={(e) => setTgBotToken(e.target.value)} placeholder="leave blank to keep current token" autoComplete="new-password" />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="tg-chat">Chat ID</Label>
            <Input id="tg-chat" type="text" className={inputCls} value={tgChatID} onChange={(e) => setTgChatID(e.target.value)} placeholder="-1001234567890" />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="tg-offline">Offline Mode</Label>
            <Select value={tgOffline} onValueChange={setTgOffline}>
              <SelectTrigger id="tg-offline" className={selectCls}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="queue">Queue (send when online)</SelectItem>
                <SelectItem value="discard">Discard</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="tg-quality">Video Quality</Label>
            <Select value={tgQuality} onValueChange={setTgQuality}>
              <SelectTrigger id="tg-quality" className={selectCls}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="hd">Original video</SelectItem>
                <SelectItem value="sd">Small video (slower to prepare)</SelectItem>
                <SelectItem value="thumbnail">Picture only</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
        {telegramStatus?.queue_size != null && telegramStatus.queue_size > 0 && (
          <p className="mt-3 text-sm text-muted-foreground">
            {telegramStatus.queue_size} event{telegramStatus.queue_size !== 1 ? "s" : ""} queued
          </p>
        )}
        {telegramStatus?.last_error && (
          <Alert variant="destructive" className="mt-4">
            <TriangleAlert />
            <AlertDescription>The last alert did not arrive. {telegramStatus.last_error}</AlertDescription>
          </Alert>
        )}
        {telegramStatus?.bot_configured && !telegramStatus.enabled && (
          <Alert variant="warning" className="mt-4">
            <TriangleAlert />
            <AlertDescription className="text-pretty text-foreground">
              A token is stored but alerting is off — sentry events are not sent. Save a bot
              token and chat ID together to turn it on.
            </AlertDescription>
          </Alert>
        )}
        <div className="mt-5 flex flex-wrap gap-2">
          <Button disabled={saving === "telegram" || !telegramLoaded} onClick={saveTelegram}>
            {saving === "telegram" ? "Saving…" : "Save"}
          </Button>
          <Button
            variant="secondary"
           
            disabled={!telegramStatus?.bot_configured}
            onClick={testTelegram}
          >
            Send Test
          </Button>
          <Button
            variant="outline"
           
            className="text-destructive hover:bg-destructive/12 hover:text-destructive"
            disabled={saving === "telegram-clear" || !telegramStatus?.bot_configured}
            onClick={clearTelegram}
          >
            {saving === "telegram-clear" ? "Clearing…" : "Clear credentials"}
          </Button>
        </div>
      </Card>

      {/* ── Webhook Notifications ──────────────── */}
      <Card id="webhook" className={cardCls}>
        <SectionHeader
          title="Webhook Notifications"
          description="POST a JSON payload to any URL when a new Sentry event is detected. Optionally sign payloads with an HMAC-SHA256 secret."
        />
        {!webhookLoaded && (
          <Alert variant="warning" className="mb-4">
            <TriangleAlert />
            <AlertDescription className="text-pretty text-foreground">Couldn&apos;t load current settings.</AlertDescription>
            <AlertAction>
              <Button type="button" size="sm" variant="outline" onClick={loadWebhook}>
                Retry
              </Button>
            </AlertAction>
          </Alert>
        )}
        <div className="space-y-4">
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={webhookEnabled} onCheckedChange={setWebhookEnabled} />
            <span className="text-[15px] text-foreground">Enable webhook notifications</span>
          </Label>
          <div>
            <Label className={fieldLabel} htmlFor="webhook-url">
              Webhook URL
            </Label>
            <Input
              id="webhook-url"
              type="url"
              className={inputCls}
              value={webhookURL}
              onChange={(e) => setWebhookURL(e.target.value)}
              placeholder="https://discord.com/api/webhooks/…"
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="webhook-secret">
              Signing secret <span className="normal-case font-normal text-muted-foreground">(optional — leave blank to keep existing)</span>
            </Label>
            <Input
              id="webhook-secret"
              type="password"
              className={inputCls}
              value={webhookSecret}
              onChange={(e) => setWebhookSecret(e.target.value)}
              placeholder="••••••••"
              autoComplete="new-password"
            />
          </div>
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "webhook" || !webhookLoaded}
            onClick={saveWebhook}
          >
            {saving === "webhook" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>
        </TabsContent>

        <TabsContent value="storage" className={groupCls}>
      {/* ── Drives ─────────────────────────────── */}
      <Card id="drives" className={cardCls}>
        <SectionHeader title="Drives" description="The drives your car sees, and how the card is divided between them." />
        <DrivesCard />
      </Card>

      {/* ── Clip Archive ───────────────────────── */}
      <Card id="archive" className={cardCls}>
        <SectionHeader
          title="Clip Archive"
          description="When the Pi joins this WiFi network it copies new Saved and Sentry clips to a mounted folder (e.g. a NAS share), so footage survives the card being overwritten."
        />
        <Label className="mb-4 flex items-center gap-3 font-normal leading-normal">
          <Switch checked={archiveEnabled} onCheckedChange={setArchiveEnabled} />
          <span className="text-[15px] text-foreground">Archive clips automatically</span>
        </Label>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label className={fieldLabel} htmlFor="archive-ssid">
              WiFi network <span className="normal-case font-normal text-muted-foreground">(blank = any)</span>
            </Label>
            <Input
              id="archive-ssid"
              type="text"
              className={inputCls}
              value={archiveSSID}
              onChange={(e) => setArchiveSSID(e.target.value)}
              placeholder="HomeWiFi"
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="archive-path">Target folder</Label>
            <Input
              id="archive-path"
              type="text"
              className={inputCls}
              value={archivePath}
              onChange={(e) => setArchivePath(e.target.value)}
              placeholder="/mnt/nas/teslacam"
            />
          </div>
        </div>
        <Label className="mt-4 flex items-center gap-3 font-normal leading-normal">
          <Switch checked={archiveIncludeRecent} onCheckedChange={setArchiveIncludeRecent} />
          <span className="text-[15px] text-foreground">Also archive RecentClips (dashcam loop — a lot of data)</span>
        </Label>

        {archiveStatus && (
          <p className="mt-4 text-sm text-muted-foreground">
            {archiveStatus.running ? "Syncing now… " : ""}
            Last run: {archiveStatus.last_run ? new Date(archiveStatus.last_run).toLocaleString() : "never"}
            {" · "}
            {archiveStatus.copied_total} file{archiveStatus.copied_total === 1 ? "" : "s"} copied
            {archiveStatus.last_error && (
              <span className="mt-1 block text-destructive">{archiveStatus.last_error}</span>
            )}
          </p>
        )}

        <div className="mt-5 flex flex-wrap justify-end gap-2">
          <Button
            variant="secondary"
           
            disabled={saving === "archive-run" || archiveStatus?.running}
            onClick={runArchive}
          >
            {saving === "archive-run" ? "Starting…" : "Sync now"}
          </Button>
          <Button
           
            disabled={saving === "archive"}
            onClick={() =>
              saveSection("archive", {
                archive: {
                  enabled: archiveEnabled,
                  ssid: archiveSSID,
                  target_path: archivePath,
                  include_recent: archiveIncludeRecent,
                },
              })
            }
          >
            {saving === "archive" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>

      {/* ── Storage (read-only) ─────────────────── */}
      <Card id="storage" className={cardCls}>
        <SectionHeader
          title={<>Storage<ReadOnlyBadge /></>}
          description="Where Argus keeps its files. To change the drives, use Drives."
        />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <span className={fieldLabel}>Install directory</span>
            <div className={roValue}>{cfg.storage.install_dir}</div>
          </div>
          <div>
            <span className={fieldLabel}>Mount directory</span>
            <div className={roValue}>{cfg.storage.mount_dir}</div>
          </div>
          <div>
            <span className={fieldLabel}>System user</span>
            <div className={roValue}>{cfg.storage.target_user}</div>
          </div>
          <div>
            <span className={fieldLabel}>Music filesystem</span>
            <div className={roValue}>{cfg.storage.music_fs}</div>
          </div>
        </div>

        <div className="mt-4 flex flex-wrap gap-2">
          {[
            { label: "TeslaCam", always: true },
            { label: "LightShow", active: cfg.storage.part2_enabled },
            { label: "Chimes", active: cfg.storage.chimes_enabled && cfg.storage.part2_enabled },
            { label: "Wraps", active: cfg.storage.wraps_enabled && cfg.storage.part2_enabled },
            { label: "Music", active: cfg.storage.music_enabled },
          ].map(({ label, active, always }) => (
            <StateBadge key={label} variant={always ?? active ? "success" : "secondary"}>
              {label}
            </StateBadge>
          ))}
        </div>
      </Card>
        </TabsContent>

        <TabsContent value="system" className={groupCls}>
      {/* ── Update ─────────────────────────────── */}
      <Card id="updates" className={cardCls}>
        <SectionHeader
          title="Updates"
          description="New versions of Argus."
        />
        {updateStatus && (
          <p className="mb-4 flex flex-wrap items-center gap-2 text-[15px] text-foreground">
            Current {updateStatus.current}
            {updateStatus.latest ? ` · Latest ${updateStatus.latest}` : ""}
            {updateStatus.update_available ? (
              <StateBadge variant="warning">Update available</StateBadge>
            ) : (
              updateStatus.checked_at && <StateBadge variant="success">Up to date</StateBadge>
            )}
          </p>
        )}
        {updateStatus && <InstallUpdate status={updateStatus} onStatus={setUpdateStatus} />}
        <div className="space-y-4">
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={updateCheckOnStartup} onCheckedChange={setUpdateCheckOnStartup} />
            <span className="text-[15px] text-foreground">Look for new versions</span>
          </Label>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            {updateCheckOnStartup && (
              <div>
                <Label className={fieldLabel} htmlFor="up-interval">How often</Label>
                <Select value={updateInterval} onValueChange={setUpdateInterval}>
                  <SelectTrigger id="up-interval" className={selectCls}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="6">Every 6 hours</SelectItem>
                    <SelectItem value="24">Every day</SelectItem>
                    <SelectItem value="168">Every week</SelectItem>
                    {!["6", "24", "168"].includes(updateInterval) && (
                      <SelectItem value={updateInterval}>Every {updateInterval} hours</SelectItem>
                    )}
                  </SelectContent>
                </Select>
              </div>
            )}
            <div>
              <Label className={fieldLabel} htmlFor="up-channel">Versions</Label>
              <Select value={updateChannel} onValueChange={setUpdateChannel}>
                <SelectTrigger id="up-channel" className={selectCls}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="stable">Finished versions</SelectItem>
                  <SelectItem value="beta">Early versions too</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
          {updateCheckOnStartup && (
            <Label className="flex items-center gap-3 font-normal leading-normal">
              <Switch checked={updateAuto} onCheckedChange={setUpdateAuto} />
              <span className="text-[15px] text-foreground">Install new versions automatically</span>
            </Label>
          )}
          {updateCheckOnStartup && updateAuto && (
            <div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <Label className={fieldLabel} htmlFor="up-from">Only from</Label>
                  <Input id="up-from" type="time" className={inputCls} value={updateFrom} onChange={(e) => setUpdateFrom(e.target.value)} />
                </div>
                <div>
                  <Label className={fieldLabel} htmlFor="up-to">Until</Label>
                  <Input id="up-to" type="time" className={inputCls} value={updateTo} onChange={(e) => setUpdateTo(e.target.value)} />
                </div>
              </div>
              <p className="mt-2 text-sm text-muted-foreground">
                Leave both empty for any time, also if the car turns the Pi off when it is parked.
                {updateStatus?.card_image && " The car stops recording for about a minute while the Pi restarts."}
              </p>
            </div>
          )}
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "update"}
            onClick={() =>
              saveSection("update", {
                update: {
                  auto_update: updateAuto,
                  check_on_startup: updateCheckOnStartup,
                  check_interval_hours: Number(updateInterval),
                  channel: updateChannel,
                  window_start: updateFrom,
                  window_end: updateTo,
                },
              })
            }
          >
            {saving === "update" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>

      {/* ── Startup & Reliability ─────────────── */}
      <Card id="startup" className={cardCls}>
        <SectionHeader
          title="Startup & Reliability"
          description="Controls for unattended boot behavior. Most options apply on next service start/boot."
        />
        <div className="space-y-4">
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={bootPresentOnStart} onCheckedChange={setBootPresentOnStart} />
            <span className="text-[15px] text-foreground">Present USB automatically on startup</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={bootBlockUntilReady} onCheckedChange={setBootBlockUntilReady} />
            <span className="text-[15px] text-foreground">Block startup until boot pipeline completes</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={bootCleanupOnStart} onCheckedChange={setBootCleanupOnStart} />
            <span className="text-[15px] text-foreground">Run boot cleanup on startup</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={bootRandomChimeOnStart} onCheckedChange={setBootRandomChimeOnStart} />
            <span className="text-[15px] text-foreground">Pick a random chime on startup</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={bootFsckEnabled} onCheckedChange={setBootFsckEnabled} />
            <span className="text-[15px] text-foreground">Run boot fsck checks</span>
          </Label>
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={watchdogEnabled} onCheckedChange={setWatchdogEnabled} />
            <span className="text-[15px] text-foreground">Enable hardware watchdog</span>
          </Label>
          <p className="text-sm text-muted-foreground">
            Uses the Debian <code className="rounded-md bg-muted px-1.5 py-0.5 text-[13px]">watchdog</code> daemon (
            <code className="rounded-md bg-muted px-1.5 py-0.5 text-[13px]">/etc/watchdog.conf</code>).
          </p>
          <Label className={fieldLabel} htmlFor="watchdog-timeout-sec">
            Watchdog timeout (seconds)
          </Label>
          <Input
            id="watchdog-timeout-sec"
            type="number"
            min={10}
            className={inputCls}
            value={watchdogTimeoutSec}
            onChange={(e) => setWatchdogTimeoutSec(Number(e.target.value))}
          />
          <Label className="flex items-center gap-3 font-normal leading-normal">
            <Switch checked={reapplySysctlOnStart} onCheckedChange={setReapplySysctlOnStart} />
            <span className="text-[15px] text-foreground">Reapply sysctl profile on startup</span>
          </Label>
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "startup"}
            onClick={() =>
              saveSection("startup", {
                startup: {
                  boot_present_on_start: bootPresentOnStart,
                  boot_block_until_ready: bootBlockUntilReady,
                  boot_cleanup_on_start: bootCleanupOnStart,
                  boot_random_chime_on_start: bootRandomChimeOnStart,
                  boot_fsck_enabled: bootFsckEnabled,
                  watchdog_enabled: watchdogEnabled,
                  watchdog_timeout_sec: watchdogTimeoutSec,
                  reapply_sysctl_on_start: reapplySysctlOnStart,
                },
              })
            }
          >
            {saving === "startup" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>

      {/* ── Display Preferences ────────────────── */}
      <Card id="display" className={cardCls}>
        <SectionHeader
          title="Display Preferences"
          description="UI preferences stored in your browser."
        />
        <div>
          <span className={fieldLabel}>Speed unit</span>
          <ToggleGroup
            type="single"
            variant="outline"
            spacing={0}
            value={speedUnit}
            onValueChange={(v) => v && setSpeedUnit(v as SpeedUnit)}
            aria-label="Speed unit"
            className="mt-1.5"
          >
            {(["mph", "kph"] as SpeedUnit[]).map((u) => (
              <ToggleGroupItem key={u} value={u} className="px-5">
                {u.toUpperCase()}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <p className="mt-2 text-sm text-muted-foreground">
            Applies to the dashcam HUD telemetry overlay.
          </p>
        </div>

        <div className="mt-5">
          <span className={fieldLabel}>Map tiles</span>
          <ToggleGroup
            type="single"
            variant="outline"
            spacing={0}
            value={mapTheme}
            onValueChange={(v) => v && setMapTheme(v as MapTheme)}
            aria-label="Map tiles"
            className="mt-1.5"
          >
            {(["light", "dark"] as MapTheme[]).map((t) => (
              <ToggleGroupItem key={t} value={t} className="px-5 capitalize">
                {t}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <p className="mt-2 text-sm text-muted-foreground">
            Tile style for the in-player GPS map overlay.
          </p>
        </div>
      </Card>

      {/* ── Log Level ──────────────────────────── */}
      <Card id="logging" className={cardCls}>
        <SectionHeader
          title="Logging"
          description="Set the application log verbosity. Changes take effect immediately."
        />
        <div className="max-w-xs">
          <Label className={fieldLabel} htmlFor="log-level">
            Log level
          </Label>
          <Select value={logLevel} onValueChange={setLogLevel}>
            <SelectTrigger id="log-level" className={selectCls}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="trace">Trace</SelectItem>
              <SelectItem value="debug">Debug</SelectItem>
              <SelectItem value="info">Info</SelectItem>
              <SelectItem value="warning">Warning</SelectItem>
              <SelectItem value="error">Error</SelectItem>
              <SelectItem value="fatal">Fatal</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "log_level"}
            onClick={() =>
              saveSection("log_level", { log_level: logLevel })
            }
          >
            {saving === "log_level" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>

      {/* ── Web / Chimes Limits ─────────────────── */}
      {(cfg.storage.part2_enabled || cfg.storage.music_enabled) && (
      <Card id="limits" className={cardCls}>
        <SectionHeader
          title={chimes ? <>Chimes &amp; Upload Limits</> : "Upload Limits"}
          description={chimes ? "Limits for the chimes and files you upload." : "Limits for the files you upload."}
        />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          {chimes && (
            <>
          <div>
            <Label className={fieldLabel} htmlFor="chime-max-size">
              Max chime file size (bytes)
            </Label>
            <Input
              id="chime-max-size"
              type="number"
              min={1}
              className={inputCls}
              value={webMaxChimeSize}
              onChange={(e) => setWebMaxChimeSize(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="chime-max-dur">
              Max chime duration (s)
            </Label>
            <Input
              id="chime-max-dur"
              type="number"
              min={0.1}
              step="0.1"
              className={inputCls}
              value={webMaxChimeDur}
              onChange={(e) => setWebMaxChimeDur(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="chime-min-dur">
              Min chime duration (s)
            </Label>
            <Input
              id="chime-min-dur"
              type="number"
              min={0.1}
              step="0.1"
              className={inputCls}
              value={webMinChimeDur}
              onChange={(e) => setWebMinChimeDur(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="speed-min">
              Playback speed min
            </Label>
            <Input
              id="speed-min"
              type="number"
              min={0.05}
              step="0.05"
              className={inputCls}
              value={webSpeedMin}
              onChange={(e) => setWebSpeedMin(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="speed-max">
              Playback speed max
            </Label>
            <Input
              id="speed-max"
              type="number"
              min={0.05}
              step="0.05"
              className={inputCls}
              value={webSpeedMax}
              onChange={(e) => setWebSpeedMax(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="speed-step">
              Playback speed step
            </Label>
            <Input
              id="speed-step"
              type="number"
              min={0.01}
              step="0.01"
              className={inputCls}
              value={webSpeedStep}
              onChange={(e) => setWebSpeedStep(Number(e.target.value))}
            />
          </div>
            </>
          )}
          <div>
            <Label className={fieldLabel} htmlFor="max-upload">
              Max upload size (MiB)
            </Label>
            <Input
              id="max-upload"
              type="number"
              min={1}
              className={inputCls}
              value={webMaxUpload}
              onChange={(e) => setWebMaxUpload(Number(e.target.value))}
            />
          </div>
          <div>
            <Label className={fieldLabel} htmlFor="max-chunk">
              Upload chunk size (MiB)
            </Label>
            <Input
              id="max-chunk"
              type="number"
              min={1}
              className={inputCls}
              value={webMaxChunk}
              onChange={(e) => setWebMaxChunk(Number(e.target.value))}
            />
          </div>
        </div>
        <div className="mt-5 flex justify-end">
          <Button
           
            disabled={saving === "web"}
            onClick={() =>
              saveSection("web", {
                web: {
                  max_lock_chime_size: webMaxChimeSize,
                  max_lock_chime_duration: webMaxChimeDur,
                  min_lock_chime_duration: webMinChimeDur,
                  speed_range_min: webSpeedMin,
                  speed_range_max: webSpeedMax,
                  speed_step: webSpeedStep,
                  max_upload_size_mb: webMaxUpload,
                  max_upload_chunk_mb: webMaxChunk,
                },
              })
            }
          >
            {saving === "web" ? "Saving…" : "Save"}
          </Button>
        </div>
      </Card>
      )}
        </TabsContent>
      </Tabs>
    </div>
  );
}
