-- +goose Up
CREATE TABLE user_lead_states (
    user_id uuid NOT NULL,
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    name_key text GENERATED ALWAYS AS (lower(name)) STORED,
    "position" integer NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    CONSTRAINT user_lead_states_name_check CHECK (length(name) BETWEEN 1 AND 80 AND name = btrim(name)),
    CONSTRAINT user_lead_states_position_check CHECK (("position" >= 0)),
    CONSTRAINT user_lead_states_pkey PRIMARY KEY (user_id, id),
    CONSTRAINT user_lead_states_user_id_name_key_key UNIQUE (user_id, name_key),
    CONSTRAINT user_lead_states_user_id_fkey FOREIGN KEY (user_id) REFERENCES app_users(id) ON DELETE CASCADE
);

CREATE TABLE user_crm_settings (
    user_id uuid NOT NULL,
    default_state_id uuid NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    CONSTRAINT user_crm_settings_pkey PRIMARY KEY (user_id),
    CONSTRAINT user_crm_settings_user_id_default_state_id_fkey FOREIGN KEY (user_id, default_state_id) REFERENCES
        user_lead_states(user_id, id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT user_crm_settings_user_id_fkey FOREIGN KEY (user_id) REFERENCES app_users(id) ON DELETE CASCADE
);

CREATE TABLE user_parcels (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    state_id uuid NOT NULL,
    favorite boolean DEFAULT true NOT NULL,
    excluded boolean DEFAULT false NOT NULL,
    exclusion_reason text DEFAULT ''::text NOT NULL,
    favorited_at timestamp with time zone DEFAULT now() NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    CONSTRAINT user_parcels_check CHECK (((excluded AND ((length(btrim(exclusion_reason)) >= 1) AND
        (length(btrim(exclusion_reason)) <= 500))) OR ((NOT excluded) AND (exclusion_reason = ''::text)))),
    CONSTRAINT user_parcels_pkey PRIMARY KEY (user_id, parcel_id),
    CONSTRAINT user_parcels_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE RESTRICT,
    CONSTRAINT user_parcels_user_id_fkey FOREIGN KEY (user_id) REFERENCES app_users(id) ON DELETE CASCADE,
    CONSTRAINT user_parcels_user_id_state_id_fkey FOREIGN KEY (user_id, state_id) REFERENCES
        user_lead_states(user_id, id) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE user_parcel_exclusion_changes (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    excluded boolean NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_parcel_exclusion_changes_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_exclusion_changes_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_state_changes (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    old_state_name text NOT NULL,
    new_state_name text NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_parcel_state_changes_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_state_changes_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_notes (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    CONSTRAINT user_parcel_notes_body_check CHECK (((length(btrim(body)) > 0) AND (octet_length(body) <= 4000))),
    CONSTRAINT user_parcel_notes_revision_check CHECK ((revision > 0)),
    CONSTRAINT user_parcel_notes_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_notes_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE RESTRICT,
    CONSTRAINT user_parcel_notes_user_id_fkey FOREIGN KEY (user_id) REFERENCES app_users(id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_tasks (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    id uuid NOT NULL,
    message text NOT NULL,
    due_at timestamp with time zone NOT NULL,
    timezone text NOT NULL,
    status text NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    schedule_version bigint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_parcel_tasks_message_check CHECK (((length(btrim(message)) > 0) AND (octet_length(message) <= 640))),
    CONSTRAINT user_parcel_tasks_revision_check CHECK ((revision > 0)),
    CONSTRAINT user_parcel_tasks_schedule_version_check CHECK ((schedule_version > 0)),
    CONSTRAINT user_parcel_tasks_status_check CHECK ((status = ANY (ARRAY['open'::text, 'completed'::text, 'canceled'::text]))),
    CONSTRAINT user_parcel_tasks_timezone_check CHECK (((length(timezone) >= 1) AND (length(timezone) <= 100))),
    CONSTRAINT user_parcel_tasks_pkey PRIMARY KEY (user_id, id),
    CONSTRAINT user_parcel_tasks_user_id_parcel_id_id_key UNIQUE (user_id, parcel_id, id),
    CONSTRAINT user_parcel_tasks_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_task_reminders (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    task_id uuid NOT NULL,
    version bigint NOT NULL,
    due_at timestamp with time zone NOT NULL,
    state text NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_task_reminders_state_check CHECK ((state = ANY (ARRAY['queued'::text, 'stubbed'::text,
        'canceled'::text, 'missed'::text]))),
    CONSTRAINT user_task_reminders_version_check CHECK ((version > 0)),
    CONSTRAINT user_task_reminders_pkey PRIMARY KEY (user_id, task_id, version),
    CONSTRAINT user_task_reminders_user_id_parcel_id_task_id_fkey FOREIGN KEY (user_id, parcel_id, task_id)
        REFERENCES user_parcel_tasks(user_id, parcel_id, id) ON DELETE CASCADE
);

CREATE INDEX user_parcel_notes_page_idx ON user_parcel_notes USING btree (user_id, parcel_id, created_at DESC, id DESC);

CREATE INDEX user_parcel_tasks_parcel_idx ON user_parcel_tasks USING btree (user_id, parcel_id, due_at, id);

CREATE INDEX user_parcel_tasks_queue_idx ON user_parcel_tasks USING btree (user_id, status, due_at, id);

CREATE INDEX user_parcels_board_idx ON user_parcels USING btree (user_id, state_id, favorited_at, parcel_id) WHERE favorite;

CREATE INDEX user_task_reminders_due_idx ON user_task_reminders USING btree (due_at, task_id) WHERE (state = 'queued'::text);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
