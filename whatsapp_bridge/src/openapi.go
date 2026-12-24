package main

import (
	"net/http"
)

func buildOpenAPISpec() map[string]interface{} {
	acctParam := map[string]interface{}{
		"name":        "account_id",
		"in":          "query",
		"required":    false,
		"description": "Target WhatsApp account ID (defaults to 'default'). Also accepted via header X-Account-ID or JSON field account_id.",
		"schema":      map[string]string{"type": "string", "default": "default"},
	}
	okResp := map[string]interface{}{
		"description": "Successful JSON response",
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{"type": "object"},
			},
		},
	}

	op := func(summary, tag string, hasBody bool) map[string]interface{} {
		m := map[string]interface{}{
			"summary":    summary,
			"tags":       []string{tag},
			"parameters": []interface{}{acctParam},
			"responses":  map[string]interface{}{"200": okResp, "401": map[string]string{"description": "Unauthorized"}},
		}
		if hasBody {
			m["requestBody"] = map[string]interface{}{
				"required": true,
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{"type": "object"},
					},
				},
			}
		}
		return m
	}

	return map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]interface{}{
			"title":       "WhatsApp Bridge Studio API",
			"version":     bridgeVersion,
			"description": "Multi-account bidirectional WhatsApp HTTP & WebSocket API built in Go (whatsmeow) for Home Assistant.",
		},
		"servers": []interface{}{
			map[string]string{"url": "/", "description": "Active Bridge Instance"},
		},
		"components": map[string]interface{}{
			"securitySchemes": map[string]interface{}{
				"ApiKeyAuth": map[string]interface{}{
					"type": "apiKey",
					"in":   "header",
					"name": "X-API-Key",
				},
				"BearerAuth": map[string]interface{}{
					"type":   "http",
					"scheme": "bearer",
				},
			},
		},
		"security": []interface{}{
			map[string]interface{}{"ApiKeyAuth": []string{}},
			map[string]interface{}{"BearerAuth": []string{}},
		},
		"paths": map[string]interface{}{
			"/health": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":    "Lightweight health probe",
					"tags":       []string{"System"},
					"security":   []interface{}{},
					"parameters": []interface{}{acctParam},
					"responses":  map[string]interface{}{"200": okResp},
				},
			},
			"/api/accounts": map[string]interface{}{
				"get":  map[string]interface{}{"summary": "List all configured WhatsApp accounts", "tags": []string{"Accounts"}, "responses": map[string]interface{}{"200": okResp}},
				"post": map[string]interface{}{"summary": "Create a new WhatsApp account profile", "tags": []string{"Accounts"}, "requestBody": map[string]interface{}{"required": true, "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{"type": "object", "required": []string{"id"}, "properties": map[string]interface{}{"id": map[string]string{"type": "string"}, "label": map[string]string{"type": "string"}}}}}}, "responses": map[string]interface{}{"201": okResp}},
			},
			"/api/accounts/{id}": map[string]interface{}{
				"delete": map[string]interface{}{
					"summary":    "Delete a secondary WhatsApp account",
					"tags":       []string{"Accounts"},
					"parameters": []interface{}{map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}},
					"responses":  map[string]interface{}{"200": okResp, "400": map[string]string{"description": "Cannot delete default"}},
				},
			},
			"/api/status":        map[string]interface{}{"get": op("Runtime connection status and counters", "Session", false)},
			"/api/qr.png":        map[string]interface{}{"get": op("QR pairing PNG image (204 if connected)", "Session", false)},
			"/api/pair-phone":    map[string]interface{}{"post": op("Generate 8-digit phone pairing code", "Session", true)},
			"/api/reconnect":     map[string]interface{}{"post": op("Reconnect WhatsApp WebSocket", "Session", false)},
			"/api/logout":        map[string]interface{}{"post": op("Unlink session and generate fresh QR", "Session", false)},
			"/api/groups":        map[string]interface{}{"get": op("List joined groups and subscribed channels", "Groups", false)},
			"/api/group/subject": map[string]interface{}{"post": op("Update group subject (admin)", "Groups", true)},
			"/api/group/picture": map[string]interface{}{"post": op("Update group picture from URL, allowlisted path, or media_base64", "Groups", true)},
			"/api/ha-send":       map[string]interface{}{"post": op("Send text, media URL/base64, mentions, reply, expiration, or view_once", "Messaging", true)},
			"/api/send":          map[string]interface{}{"post": op("Send text, expiration, or allowlisted local container media_path/media_base64", "Messaging", true)},
			"/api/chats":         map[string]interface{}{"get": op("List WhatsApp chats, contacts, custom lists, pinned & archived state", "Chats", false)},
			"/api/chats/sync":    map[string]interface{}{"post": op("Synchronize contacts, WhatsApp lists, pinned & archived chats", "Chats", true)},
			"/api/chats/bulk":    map[string]interface{}{"post": op("Bulk archive, unarchive, mark read/unread, or delete chats", "Chats", true)},
			"/api/chats/{jid}/messages": map[string]interface{}{"get": op("Get paginated message history for a chat JID", "Chats", false)},
			"/api/chats/{jid}/read":     map[string]interface{}{"post": op("Reset unread counter for a chat JID", "Chats", false)},
			"/api/chats/{jid}/archive":  map[string]interface{}{"post": op("Archive or unarchive a chat JID", "Chats", true)},
			"/api/chats/{jid}/pin":      map[string]interface{}{"post": op("Pin or unpin a chat JID", "Chats", true)},
			"/api/chats/{jid}/ai-exclude": map[string]interface{}{"post": op("Exclude or include a chat JID from AI Inbox & Assist scope", "Chats", true)},
			"/api/messages/recent":      map[string]interface{}{"get": op("Query recent messages across chats with AI Inbox scope filters", "Chats", false)},
			"/api/chats/{jid}/avatar":   map[string]interface{}{"get": op("Fetch cached WhatsApp profile picture or group avatar", "Chats", false)},
			"/api/media/{message_id}":   map[string]interface{}{"get": op("Stream stored inbound media attachment by message ID", "Chats", false)},
			"/api/poll":          map[string]interface{}{"post": op("Send interactive WhatsApp poll with optional HA action_ids", "Messaging", true)},
			"/api/event":         map[string]interface{}{"post": op("Send WhatsApp calendar event", "Messaging", true)},
			"/api/location":      map[string]interface{}{"post": op("Send GPS location pin", "Messaging", true)},
			"/api/contact":       map[string]interface{}{"post": op("Share contact vCard", "Messaging", true)},
			"/api/react":         map[string]interface{}{"post": op("Send or remove emoji reaction", "Messaging", true)},
			"/api/edit":          map[string]interface{}{"post": op("Edit a sent message", "Messaging", true)},
			"/api/revoke":        map[string]interface{}{"post": op("Revoke/delete a sent message", "Messaging", true)},
			"/api/mark-read":     map[string]interface{}{"post": op("Mark incoming message IDs as read", "Messaging", true)},
			"/api/presence":      map[string]interface{}{"post": op("Update chat or account presence (composing, recording, paused, available, unavailable)", "Messaging", true)},
			"/api/broadcast":     map[string]interface{}{"post": op("Queue multi-target broadcast with anti-ban jitter, optional expiration, and media_base64", "Messaging", true)},
			"/api/jobs":          map[string]interface{}{"get": op("List recent broadcast jobs", "Messaging", false)},
			"/api/events":        map[string]interface{}{"get": op("List recent inbound events from bridge_meta.db", "System", false)},
			"/api/logs":          map[string]interface{}{"get": op("Read internal ring buffer logs", "System", false)},
			"/api/config": map[string]interface{}{
				"get":  op("Inspect active configuration", "System", false),
				"post": op("Update configuration (Desktop mode)", "System", true),
			},
			"/api/ws": map[string]interface{}{
				"get": op("Authenticated real-time WebSocket stream and JSON RPC", "Events", false),
			},
		},
	}
}

func (r *AccountRegistry) handleOpenAPI(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	def := r.DefaultManager()
	if !def.checkAPIKey(req, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	writeJSON(w, http.StatusOK, buildOpenAPISpec())
}
