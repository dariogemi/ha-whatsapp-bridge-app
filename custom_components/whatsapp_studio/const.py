"""Constants for the WhatsApp Bridge Studio integration."""

DOMAIN = "whatsapp_studio"
DEFAULT_NAME = "WhatsApp Bridge Studio"
DEFAULT_BRIDGE_URL = "http://local-whatsapp-bridge:8765"

CONF_BRIDGE_URL = "bridge_url"
CONF_API_KEY = "api_key"
CONF_TARGETS = "targets"
CONF_MAP_POLL_ACTIONS = "map_poll_actions"

TARGET_TYPE_NUMBER = "number"
TARGET_TYPE_GROUP = "group"
TARGET_TYPE_GROUP_ID = "group_id"

EVENT_MESSAGE_RECEIVED = "whatsapp_studio_message_received"
EVENT_POLL_VOTE_RECEIVED = "whatsapp_studio_poll_vote_received"
EVENT_REACTION_RECEIVED = "whatsapp_studio_reaction_received"
EVENT_GROUPS_RECEIVED = "whatsapp_studio_groups_received"

ISSUE_AUTH_FAILED = "auth_failed"
ISSUE_SESSION_UNLINKED = "session_unlinked"
ISSUE_BRIDGE_UNREACHABLE = "bridge_unreachable"

PLATFORMS: list[str] = ["binary_sensor", "sensor", "button", "notify"]
