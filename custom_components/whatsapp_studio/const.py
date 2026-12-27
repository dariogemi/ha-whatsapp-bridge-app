"""Constants for the WhatsApp Bridge Studio integration."""

DOMAIN = "whatsapp_studio"
DEFAULT_NAME = "WhatsApp Bridge Studio"
DEFAULT_BRIDGE_URL = "http://53921abc-whatsapp-bridge:8765"
BRIDGE_URL_CANDIDATES: tuple[str, ...] = (
    "http://53921abc-whatsapp-bridge:8765",
    "http://local-whatsapp-bridge:8765",
    "http://127.0.0.1:8765",
)

CONF_BRIDGE_URL = "bridge_url"
CONF_API_KEY = "api_key"
CONF_ACCOUNT_ID = "account_id"
DEFAULT_ACCOUNT_ID = "default"
CONF_TARGETS = "targets"
CONF_MAP_POLL_ACTIONS = "map_poll_actions"

CONF_ASSIST_ENABLED = "assist_enabled"
CONF_ASSIST_ALLOWED_NUMBERS = "assist_allowed_numbers"
CONF_ASSIST_PREFIX = "assist_prefix"
CONF_ASSIST_AGENT_ID = "assist_agent_id"
CONF_ASSIST_STT_ENTITY = "assist_stt_entity"
CONF_ASSIST_TTS_ENTITY = "assist_tts_entity"
CONF_ASSIST_REPLY_VOICE = "assist_reply_voice"

CONF_AI_COMMAND_CHAT = "ai_command_chat"
CONF_AI_EXCLUDE_ARCHIVED = "ai_exclude_archived"
CONF_AI_EXCLUDE_MUTED = "ai_exclude_muted"
CONF_AI_EXCLUDED_CHATS = "ai_excluded_chats"
CONF_AI_ALLOWED_LISTS = "ai_allowed_lists"

CONF_ADMIN_NUMBERS = "admin_numbers"
CONF_ADMIN_ALERTS_ENABLED = "admin_alerts_enabled"
CONF_ADMIN_COMMANDS_ENABLED = "admin_commands_enabled"

ASSIST_REPLY_NEVER = "never"
ASSIST_REPLY_ON_VOICE = "on_voice"
ASSIST_REPLY_ALWAYS = "always"

TARGET_TYPE_NUMBER = "number"
TARGET_TYPE_GROUP = "group"
TARGET_TYPE_GROUP_ID = "group_id"

EVENT_MESSAGE_RECEIVED = "whatsapp_studio_message_received"
EVENT_MESSAGE_SENT = "whatsapp_studio_message_sent"
EVENT_POLL_VOTE_RECEIVED = "whatsapp_studio_poll_vote_received"
EVENT_REACTION_RECEIVED = "whatsapp_studio_reaction_received"
EVENT_GROUPS_RECEIVED = "whatsapp_studio_groups_received"
EVENT_CHATS_SYNCED = "whatsapp_studio_chats_synced"
EVENT_GROUP_JOIN = "whatsapp_studio_group_join"
EVENT_GROUP_LEAVE = "whatsapp_studio_group_leave"

CARD_VERSION = "2.12.0"
FRONTEND_STATIC_URL = "/whatsapp_studio_static"

ISSUE_AUTH_FAILED = "auth_failed"
ISSUE_SESSION_UNLINKED = "session_unlinked"
ISSUE_BRIDGE_UNREACHABLE = "bridge_unreachable"

PLATFORMS: list[str] = ["binary_sensor", "sensor", "button", "switch", "notify"]
