# Home Assistant Automation Examples (`whatsapp_studio` v2.1.0)

Ready-to-paste examples using the native **`whatsapp_studio`** HACS integration (zero `rest_command` YAML needed).

> All phone numbers below (`15550199999`, `15550198888`) are fictional placeholders.

---

## 1. Multi-Recipient Alert with Disappearing Timer (`expiration`)

Send a camera alert to multiple family members at once (automatically queued with anti-ban jitter) and auto-delete it from WhatsApp after 24 hours (`86400` seconds):

```yaml
alias: "Security: Front Door Disappearing Alert"
trigger:
  - platform: state
    entity_id: binary_sensor.front_door_person
    to: "on"
action:
  - action: camera.snapshot
    target:
      entity_id: camera.front_door
    data:
      filename: "/config/www/snapshots/front_door.jpg"
  - action: whatsapp_studio.send_message
    data:
      recipient:
        - "15550199999"
        - "15550198888"
      message: "Person detected at the front door."
      media_url: "http://homeassistant.local:8123/local/snapshots/front_door.jpg"
      filename: "front_door.jpg"
      expiration: 86400
```

---

## 2. Interactive Poll with Actionable Response

```yaml
alias: "Night: Arm Alarm Poll"
trigger:
  - platform: time
    at: "23:00:00"
condition:
  - condition: state
    entity_id: alarm_control_panel.home
    state: "disarmed"
action:
  - action: whatsapp_studio.send_poll
    data:
      recipient: "15550199999"
      question: "House alarm is disarmed. What should we do?"
      options:
        - "Arm Night Mode"
        - "Leave Disarmed"
      action_ids:
        - "ARM_NIGHT"
        - "IGNORE_ALARM"
```

Pair with a native **Device Trigger** (`poll_vote_received`, `action_id: ARM_NIGHT`) or `mobile_app_notification_action` event to arm the alarm automatically when voted.

---

## 3. Discover Group IDs Visually

Run this in **Developer Tools → Actions** (or from a dashboard button) to receive a clean Markdown table of matching groups and IDs in Home Assistant's **Notifications** bell:

```yaml
action: whatsapp_studio.get_groups
data:
  refresh: true
  name_filter: "Family"
  create_notification: true
```

---

## 4. Pause or Enable HA Assist Automatically

Use the native `switch` entity (`switch.whatsapp_bridge_studio_home_assistant_assist_bridge`) to enable Assist only while away or during daytime:

```yaml
alias: "Assist: Enable WhatsApp AI when Away"
trigger:
  - platform: state
    entity_id: person.home_owner
    to: "not_home"
action:
  - action: switch.turn_on
    target:
      entity_id: switch.whatsapp_bridge_studio_home_assistant_assist_bridge
```

---

## 5. Admin Remote Diagnostics via WhatsApp

1. Open **Settings → Devices & services → WhatsApp Bridge Studio → Configure → Admin Alerts & Diagnostic Commands**.
2. Add your admin phone number (`15550199999`) and enable proactive alerts + `!wa-*` commands.
3. Send any of these from your authorized WhatsApp phone:
   - `!wa-status` — connection state, uptime, Assist status, sent/received/failed counters.
   - `!wa-diagnose` — live `/health` + WebSocket + JID check.
   - `!wa-logs` — last 15 gateway log lines.
   - `!wa-reconnect` — restarts the WhatsApp WebSocket session.
   - `!wa-help` — command reference.
