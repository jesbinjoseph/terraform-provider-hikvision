package provider

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/beevik/etree"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

// docSpecs lists the typed resources. Each is a thin mapping from attribute
// names to ISAPI element paths, verified against a DS-7608NI-K1 on firmware
// V4.72.107 (build 220914). Anything not modelled here can be managed with
// hikvision_isapi_setting.
func docSpecs() []docSpec {
	return []docSpec{
		{
			typeName: "time",
			desc:     "System time settings (/ISAPI/System/time).",
			url:      fixed("/ISAPI/System/time"),
			fields: []field{
				{name: "time_mode", path: "timeMode", desc: "NTP, manual, or platform (synced by Hik-Connect when hikvision_hik_connect.time_sync is on)."},
				{name: "time_zone", path: "timeZone", desc: "POSIX-style zone with the sign inverted, as the device expects: India is \"CST-5:30:00\"."},
			},
		},
		{
			typeName: "ntp_server",
			desc:     "The NTP server (/ISAPI/System/time/ntpServers/1). Only used while hikvision_time.time_mode is NTP.",
			url:      fixed("/ISAPI/System/time/ntpServers/1"),
			fields: []field{
				{name: "addressing_format", path: "addressingFormatType", enum: []string{"hostname", "ipaddress"}, desc: "Whether host_name or ip_address is used."},
				{name: "host_name", path: "hostName", desc: "NTP server host name."},
				{name: "ip_address", path: "ipAddress", desc: "NTP server IPv4 address."},
				{name: "port", path: "portNo", kind: kInt, desc: "NTP port."},
				{name: "sync_interval_minutes", path: "synchronizeInterval", kind: kInt, desc: "Sync interval in minutes."},
			},
		},
		{
			typeName: "network_interface",
			desc:     "IPv4 settings of the NVR's LAN port (/ISAPI/System/Network/interfaces/1/ipAddress). Changing the address moves the device: update the provider endpoint in the same change.",
			url:      fixed("/ISAPI/System/Network/interfaces/1/ipAddress"),
			fields: []field{
				{name: "addressing_type", path: "addressingType", enum: []string{"static", "dynamic"}, desc: "static or dynamic (DHCP)."},
				{name: "ip_address", path: "ipAddress", desc: "IPv4 address."},
				{name: "subnet_mask", path: "subnetMask", desc: "IPv4 netmask."},
				{name: "gateway", path: "DefaultGateway/ipAddress", desc: "Default gateway."},
				{name: "primary_dns", path: "PrimaryDNS/ipAddress", desc: "Primary DNS server."},
				{name: "secondary_dns", path: "SecondaryDNS/ipAddress", desc: "Secondary DNS server."},
			},
		},
		{
			typeName: "hik_connect",
			desc:     "Hik-Connect / EZVIZ platform access (/ISAPI/System/Network/EZVIZ).",
			url:      fixed("/ISAPI/System/Network/EZVIZ"),
			fields: []field{
				{name: "enabled", path: "enabled", kind: kBool, desc: "Register with the Hik-Connect cloud."},
				{name: "server", path: "serverAddress/hostName", desc: "Platform server, e.g. litedev.ind.hik-connect.com."},
				{name: "verification_code", path: "verificationCode", sensitive: true, desc: "Device verification code (also the stream encryption key)."},
				{name: "stream_encryption", path: "streamEncrypteEnabled", kind: kBool, desc: "Encrypt streams sent through the platform."},
				{name: "time_sync", path: "enabledTiming", kind: kBool, desc: "Take the system time from the platform (sets hikvision_time.time_mode to platform)."},
				{name: "registered", path: "registerStatus", kind: kBool, readOnly: true, desc: "Whether the device is currently registered."},
			},
		},
		{
			typeName: "ip_camera",
			desc:     "An IP camera added to an NVR channel (/ISAPI/ContentMgmt/InputProxy/channels/<channel>). Missing cameras (e.g. after a factory reset) are re-added on apply.",
			keyName:  "channel",
			keyDesc:  "NVR channel number (D1 = 1).",
			keyKind:  kInt,
			url:      func(k string) string { return "/ISAPI/ContentMgmt/InputProxy/channels/" + k },
			coll: &collSpec{
				listURL:  "/ISAPI/ContentMgmt/InputProxy/channels",
				itemTag:  "InputProxyChannel",
				template: cameraTemplate,
			},
			fields: []field{
				{name: "name", path: "name", desc: "Channel name shown in live view and the app."},
				{name: "ip_address", path: "sourceInputPortDescriptor/ipAddress", desc: "Camera IP address."},
				{name: "port", path: "sourceInputPortDescriptor/managePortNo", kind: kInt, desc: "Camera management (SDK) port, normally 8000."},
				{name: "protocol", path: "sourceInputPortDescriptor/proxyProtocol", desc: "HIKVISION or ONVIF."},
				{name: "username", path: "sourceInputPortDescriptor/userName", desc: "Camera login user."},
				{name: "password", path: "sourceInputPortDescriptor/password", writeOnly: true, sensitive: true, desc: "Camera login password. Write-only: the NVR never returns it, so drift is not detected."},
				{name: "stream_type", path: "sourceInputPortDescriptor/streamType", desc: "auto, tcp, udp or multicast."},
				{name: "model", path: "sourceInputPortDescriptor/model", readOnly: true, desc: "Camera model reported by the NVR."},
				{name: "serial_number", path: "sourceInputPortDescriptor/serialNumber", readOnly: true, desc: "Camera serial number."},
				{name: "firmware_version", path: "sourceInputPortDescriptor/firmwareVersion", readOnly: true, desc: "Camera firmware."},
			},
		},
		{
			typeName: "record_schedule",
			desc:     "Recording schedule of one channel (/ISAPI/ContentMgmt/record/tracks/<channel>01). Assumes the default layout of one all-day block per weekday; mode applies to all of them.",
			keyName:  "channel",
			keyDesc:  "NVR channel number.",
			keyKind:  kInt,
			url:      func(k string) string { return fmt.Sprintf("/ISAPI/ContentMgmt/record/tracks/%s01", k) },
			fields: []field{
				{name: "enabled", path: "CustomExtensionList/CustomExtension/enableSchedule", kind: kBool, desc: "Whether the schedule is active."},
				{name: "mode", path: "TrackSchedule/ScheduleBlockList/ScheduleBlock/ScheduleAction/Actions/ActionRecordingMode", all: true,
					desc: "Recording mode for every block: CMR (continuous), MOTION, ALARM, ... A value with | means the blocks differ."},
				{name: "record", path: "TrackSchedule/ScheduleBlockList/ScheduleBlock/ScheduleAction/Actions/Record", kind: kBool, all: true, desc: "Record in every block."},
				{name: "pre_record_seconds", path: "CustomExtensionList/CustomExtension/PreRecordTimeSeconds", kind: kInt, desc: "Pre-record time."},
				{name: "post_record_seconds", path: "CustomExtensionList/CustomExtension/PostRecordTimeSeconds", kind: kInt, desc: "Post-record time (30, 60, 120, 300, 600)."},
				{name: "save_audio", path: "CustomExtensionList/CustomExtension/SaveAudio", kind: kBool, desc: "Record audio."},
			},
		},
		{
			typeName: "event_trigger",
			desc:     "Linkage actions of an event (/ISAPI/Event/triggers/<trigger_id>), e.g. what motion on a channel does.",
			keyName:  "trigger_id",
			keyDesc:  "Trigger ID: VMD-<n> (motion), tamper-<n>, videoloss-<n>, diskfull, diskerror, nicbroken, ipconflict, illaccess, recordingfailure.",
			keyKind:  kString,
			url:      func(k string) string { return "/ISAPI/Event/triggers/" + k },
			fields: []field{
				{name: "notification_methods", kind: kStringSet, get: getMethods, set: setMethods,
					desc: "Actions other than recording: beep, center (notify surveillance centre / app), email, monitorAlarm, IO, ..."},
				{name: "record_channels", kind: kIntList, get: getRecordChannels, set: setRecordChannels,
					desc: "Channels that start recording when the event fires."},
			},
		},
		{
			typeName: "stream",
			desc:     "Encoding of one camera stream, proxied by the NVR to the camera (/ISAPI/Streaming/channels/<stream_id>). Settings live on the camera, so they survive an NVR reset.",
			keyName:  "stream_id",
			keyDesc:  "Channel number * 100 + stream: 101 = channel 1 main stream, 102 = channel 1 sub-stream.",
			keyKind:  kInt,
			url:      func(k string) string { return "/ISAPI/Streaming/channels/" + k },
			fields: []field{
				{name: "enabled", path: "enabled", kind: kBool, desc: "Stream enabled."},
				{name: "codec", path: "Video/videoCodecType", desc: "H.264 or H.265."},
				{name: "width", path: "Video/videoResolutionWidth", kind: kInt, desc: "Resolution width."},
				{name: "height", path: "Video/videoResolutionHeight", kind: kInt, desc: "Resolution height."},
				{name: "bitrate_control", path: "Video/videoQualityControlType", enum: []string{"VBR", "CBR"}, desc: "VBR or CBR."},
				{name: "max_bitrate_kbps", path: "Video/vbrUpperCap", kind: kInt, desc: "Upper bitrate limit (VBR), kbps."},
				{name: "constant_bitrate_kbps", path: "Video/constantBitRate", kind: kInt, desc: "Bitrate (CBR), kbps."},
				{name: "max_frame_rate", path: "Video/maxFrameRate", kind: kInt, desc: "Frame rate x100: 2500 = 25 fps."},
				{name: "gop_length", path: "Video/GovLength", kind: kInt, desc: "I-frame interval in frames."},
				{name: "smart_codec", path: "Video/SmartCodec/enabled", kind: kBool, desc: "H.265+/H.264+."},
			},
		},
	}
}

func fixed(p string) func(string) string { return func(string) string { return p } }

func cameraTemplate(key string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<InputProxyChannel version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema">
<id>` + key + `</id>
<name></name>
<sourceInputPortDescriptor>
<proxyProtocol>HIKVISION</proxyProtocol>
<addressingFormatType>ipaddress</addressingFormatType>
<ipAddress></ipAddress>
<managePortNo>8000</managePortNo>
<srcInputPort>1</srcInputPort>
<userName>admin</userName>
<password></password>
<streamType>auto</streamType>
</sourceInputPortDescriptor>
</InputProxyChannel>`
}

// Event trigger linkage: EventTriggerNotificationList holds one
// EventTriggerNotification per action; recording entries carry the channel:
//
//	<EventTriggerNotification><id>beep</id><notificationMethod>beep</notificationMethod></EventTriggerNotification>
//	<EventTriggerNotification><id>record-1</id><notificationMethod>record</notificationMethod><dynVideoInputID>1</dynVideoInputID></EventTriggerNotification>

const notifPath = "EventTriggerNotificationList/EventTriggerNotification"

func getMethods(root *etree.Element) (any, bool, error) {
	out := []string{}
	for _, n := range isapi.Find(root, notifPath) {
		if m, _ := isapi.Text(n, "notificationMethod"); m != "" && m != "record" && !containsStr(out, m) {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out, true, nil
}

func getRecordChannels(root *etree.Element) (any, bool, error) {
	out := []int64{}
	for _, n := range isapi.Find(root, notifPath) {
		if m, _ := isapi.Text(n, "notificationMethod"); m != "record" {
			continue
		}
		s, ok := isapi.Text(n, "dynVideoInputID")
		if !ok {
			s, _ = isapi.Text(n, "videoInputID")
		}
		ch, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, false, fmt.Errorf("record linkage with channel %q", s)
		}
		out = append(out, ch)
	}
	return out, true, nil
}

// replaceNotifications removes the entries for which drop returns true and
// appends the given new entries.
func replaceNotifications(root *etree.Element, drop func(method string) bool, add func(list *etree.Element)) {
	list := isapi.Ensure(root, "EventTriggerNotificationList")
	for _, n := range list.SelectElements("EventTriggerNotification") {
		if m, _ := isapi.Text(n, "notificationMethod"); drop(m) {
			list.RemoveChild(n)
		}
	}
	add(list)
}

func setMethods(root *etree.Element, v any) error {
	methods := append([]string(nil), v.([]string)...)
	sort.Strings(methods)
	for _, m := range methods {
		if m == "record" {
			return fmt.Errorf(`"record" is configured with record_channels, not notification_methods`)
		}
	}
	replaceNotifications(root, func(m string) bool { return m != "record" }, func(list *etree.Element) {
		for _, m := range methods {
			n := list.CreateElement("EventTriggerNotification")
			n.CreateElement("id").SetText(m)
			n.CreateElement("notificationMethod").SetText(m)
		}
	})
	return nil
}

func setRecordChannels(root *etree.Element, v any) error {
	chans := v.([]int64)
	replaceNotifications(root, func(m string) bool { return m == "record" }, func(list *etree.Element) {
		for _, ch := range chans {
			s := strconv.FormatInt(ch, 10)
			n := list.CreateElement("EventTriggerNotification")
			n.CreateElement("id").SetText("record-" + s)
			n.CreateElement("notificationMethod").SetText("record")
			n.CreateElement("dynVideoInputID").SetText(s)
		}
	})
	return nil
}

func containsStr(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
