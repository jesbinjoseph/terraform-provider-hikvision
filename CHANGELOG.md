# Changelog

All notable changes to this project are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/). Until 1.0.0, minor versions may contain breaking changes; they are called out below.

## 0.1.0 (Unreleased)

First public release.

FEATURES:

* **New Resource:** `hikvision_activation` - activates a factory-state device with the provider password (ISAPI challenge handshake) and verifies the login.
* **New Resource:** `hikvision_ip_camera` - IP cameras on NVR channels; created in channel order on firmware that only creates into the lowest free slot.
* **New Resource:** `hikvision_stream` - main/sub stream encoding (codec, resolution, bitrate, frame rate, smart codec).
* **New Resource:** `hikvision_record_schedule` - per-channel recording schedule.
* **New Resource:** `hikvision_event_trigger` - event linkage (record channels, notification methods).
* **New Resource:** `hikvision_time`, `hikvision_ntp_server` - time zone, time source and NTP.
* **New Resource:** `hikvision_network_interface` - IPv4 settings of the LAN port.
* **New Resource:** `hikvision_hik_connect` - Hik-Connect / EZVIZ platform access.
* **New Resource:** `hikvision_isapi_setting` - generic read-modify-write of any ISAPI document.
* **New Data Source:** `hikvision_device_info` - model, serial and firmware.

BUG FIXES:

* Per-channel resources (`hikvision_stream`, `hikvision_record_schedule`, channel `hikvision_event_trigger`s) whose channel is gone, e.g. after "restore defaults", now plan a create instead of failing the refresh with ISAPI status 4 (`notSupport` / `invalidOperation`).

NOTES:

* Verified end to end, including a factory-reset recovery, on a DS-7608NI-K1 (firmware V4.72.107 build 220914). See [docs/guides/supported-devices.md](docs/guides/supported-devices.md).
