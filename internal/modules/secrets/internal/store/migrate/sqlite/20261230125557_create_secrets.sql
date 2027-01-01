-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE secrets (
    id TEXT NOT NULL CONSTRAINT secrets_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1,
    name TEXT NOT NULL CONSTRAINT secrets_name_check CHECK (length(name) <= 63 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    type TEXT NOT NULL CONSTRAINT secrets_type_check CHECK (type IN (
        'ssh-key', 'github-app', 'github-token')),
    state TEXT NOT NULL CONSTRAINT secrets_state_check CHECK (state IN ('ready', 'unchecked', 'needs-rotation', 'missing', 'deleted')),
    state_reason TEXT,
    version INTEGER NOT NULL CONSTRAINT secrets_version_check CHECK (version >= 1),
    expires_at TEXT,
    expiry TEXT NOT NULL CONSTRAINT secrets_expiry_check CHECK (expiry IN ('exact', 'estimated', 'unknown', 'none')),
    rotated_at TEXT,
    CONSTRAINT secrets_expiry_expires_at_check CHECK ((expires_at IS NOT NULL) = (expiry IN ('exact', 'estimated')))
);

CREATE UNIQUE INDEX secrets_name_key ON secrets (name) WHERE state <> 'deleted';
