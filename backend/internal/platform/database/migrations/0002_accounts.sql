CREATE TABLE instance (
    only_row boolean PRIMARY KEY DEFAULT true,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    setup_closed_at timestamptz,
    sealed_key_check bytea,
    CONSTRAINT instance_only_row CHECK (only_row)
);
INSERT INTO instance DEFAULT VALUES;
CREATE TRIGGER instance_stays BEFORE UPDATE ON instance FOR EACH ROW
    WHEN (OLD.id IS DISTINCT FROM NEW.id
        OR OLD.setup_closed_at IS NOT NULL AND OLD.setup_closed_at IS DISTINCT FROM NEW.setup_closed_at
        OR OLD.sealed_key_check IS NOT NULL AND OLD.sealed_key_check IS DISTINCT FROM NEW.sealed_key_check)
    EXECUTE FUNCTION keep_history();

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL,
    name text NOT NULL,
    password_hash text,
    password_changed_at timestamptz,
    instance_admin boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_email_normalized CHECK (email = lower(btrim(email)) AND length(email) BETWEEN 3 AND 254),
    CONSTRAINT users_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT users_password_changed CHECK ((password_hash IS NULL) = (password_changed_at IS NULL))
);

CREATE TABLE identity_providers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    issuer text NOT NULL,
    client_id text NOT NULL,
    sealed_client_secret bytea NOT NULL,
    enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT identity_providers_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT identity_providers_issuer_key UNIQUE (issuer)
);

CREATE TABLE user_identities (
    provider_id uuid NOT NULL REFERENCES identity_providers (id) ON DELETE CASCADE,
    subject text NOT NULL,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    CONSTRAINT user_identities_pkey PRIMARY KEY (provider_id, subject),
    CONSTRAINT user_identities_one_per_provider UNIQUE (user_id, provider_id)
);

CREATE TABLE passkeys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    host text NOT NULL,
    credential_id bytea NOT NULL,
    public_key bytea NOT NULL,
    flags smallint NOT NULL,
    sign_count bigint NOT NULL,
    transports text[] NOT NULL,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    CONSTRAINT passkeys_credential_id_key UNIQUE (credential_id),
    CONSTRAINT passkeys_name_length CHECK (char_length(name) BETWEEN 1 AND 100)
);
CREATE INDEX passkeys_user_idx ON passkeys (user_id);

CREATE TABLE authenticator_apps (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    id uuid NOT NULL,
    sealed_secret bytea NOT NULL,
    last_step bigint NOT NULL,
    failures integer NOT NULL DEFAULT 0,
    blocked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    CONSTRAINT authenticator_apps_id_key UNIQUE (id)
);

CREATE TABLE recovery_codes (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at timestamptz,
    PRIMARY KEY (user_id, code_hash),
    CONSTRAINT recovery_codes_hash_length CHECK (octet_length(code_hash) = 32)
);

CREATE TABLE sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash bytea NOT NULL,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider_id uuid REFERENCES identity_providers (id) ON DELETE CASCADE,
    ip inet,
    created_at timestamptz NOT NULL DEFAULT now(),
    authenticated_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT sessions_token_hash_key UNIQUE (token_hash),
    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32)
);
CREATE INDEX sessions_user_idx ON sessions (user_id, created_at DESC);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

CREATE TABLE sign_in_attempts (
    token_hash bytea PRIMARY KEY,
    stage text NOT NULL,
    method text,
    provider_id uuid REFERENCES identity_providers (id) ON DELETE CASCADE,
    session_id uuid REFERENCES sessions (id) ON DELETE CASCADE,
    connecting boolean NOT NULL DEFAULT false,
    user_id uuid REFERENCES users (id) ON DELETE CASCADE,
    invitation_hash bytea,
    reason text,
    subject text,
    email text,
    name text,
    ceremony jsonb,
    authenticated_at timestamptz,
    request_id text NOT NULL,
    ip inet,
    start_guess jsonb,
    expires_at timestamptz NOT NULL,
    CONSTRAINT sign_in_attempts_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sign_in_attempts_stage CHECK (stage IN ('provider', 'returned', 'register', 'connected', 'refused', 'second_step', 'passkey')),
    CONSTRAINT sign_in_attempts_method CHECK (method IN ('password', 'provider')),
    CONSTRAINT sign_in_attempts_reason CHECK ((stage = 'refused') = (reason IS NOT NULL)),
    CONSTRAINT sign_in_attempts_identity CHECK (stage <> 'register' OR num_nonnulls(subject, email, name, invitation_hash) = 4),
    CONSTRAINT sign_in_attempts_connecting CHECK (NOT connecting OR session_id IS NOT NULL),
    CONSTRAINT sign_in_attempts_provider CHECK (provider_id IS NOT NULL OR stage IN ('second_step', 'passkey')),
    CONSTRAINT sign_in_attempts_second_step CHECK (stage <> 'second_step' OR num_nonnulls(user_id, method) = 2)
);
CREATE INDEX sign_in_attempts_expires_idx ON sign_in_attempts (expires_at);
CREATE INDEX sign_in_attempts_user_idx ON sign_in_attempts (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE sign_in_method_setups (
    session_id uuid NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    method text NOT NULL,
    sealed_secret bytea,
    ceremony jsonb,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (session_id, method),
    CONSTRAINT sign_in_method_setups_method CHECK (
        (method = 'authenticator_app' AND sealed_secret IS NOT NULL AND ceremony IS NULL)
        OR (method = 'passkey' AND ceremony IS NOT NULL AND sealed_secret IS NULL))
);
CREATE INDEX sign_in_method_setups_expires_idx ON sign_in_method_setups (expires_at);

CREATE TABLE sign_in_guesses (
    key_hash bytea PRIMARY KEY,
    guesses integer NOT NULL,
    ends_at timestamptz NOT NULL,
    CONSTRAINT sign_in_guesses_key_hash_length CHECK (octet_length(key_hash) = 32)
);
CREATE INDEX sign_in_guesses_ends_idx ON sign_in_guesses (ends_at);

CREATE FUNCTION uses_two_step(account uuid) RETURNS boolean LANGUAGE sql STABLE
    RETURN EXISTS (SELECT 1 FROM authenticator_apps a WHERE a.user_id = account)
        OR EXISTS (SELECT 1 FROM passkeys k WHERE k.user_id = account);

CREATE FUNCTION can_sign_in_without(account uuid, provider uuid, passkey_host text) RETURNS boolean LANGUAGE sql STABLE
    RETURN EXISTS (SELECT 1 FROM users u WHERE u.id = account AND u.password_hash IS NOT NULL)
        OR EXISTS (SELECT 1 FROM passkeys k WHERE k.user_id = account AND k.host = passkey_host)
        OR EXISTS (
            SELECT 1 FROM user_identities i JOIN identity_providers p ON p.id = i.provider_id
            WHERE i.user_id = account AND p.enabled AND p.id IS DISTINCT FROM provider
        );

CREATE TABLE organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug text NOT NULL,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organizations_slug_key UNIQUE (slug),
    CONSTRAINT organizations_slug_format CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,46}[a-z0-9]$'),
    CONSTRAINT organizations_name_length CHECK (char_length(name) BETWEEN 1 AND 100)
);

CREATE TABLE roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid REFERENCES organizations (id) ON DELETE CASCADE,
    key text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    permissions text[] NOT NULL,
    position integer NOT NULL DEFAULT 100,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_key_format CHECK (key ~ '^[a-z][a-z0-9-]{1,46}$'),
    CONSTRAINT roles_custom_key CHECK ((organization_id IS NOT NULL) = (key LIKE 'custom-%')),
    CONSTRAINT roles_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT roles_description_length CHECK (char_length(description) <= 500),
    CONSTRAINT roles_key_once UNIQUE NULLS NOT DISTINCT (organization_id, key)
);
CREATE UNIQUE INDEX roles_custom_name_key ON roles (organization_id, lower(name)) WHERE organization_id IS NOT NULL;
CREATE TRIGGER roles_stay BEFORE UPDATE ON roles FOR EACH ROW
    WHEN ((OLD.id, OLD.organization_id, OLD.key) IS DISTINCT FROM (NEW.id, NEW.organization_id, NEW.key))
    EXECUTE FUNCTION keep_history();

CREATE FUNCTION role_of_same_organization() RETURNS trigger LANGUAGE plpgsql SET search_path = public, pg_temp AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM roles r WHERE r.id = NEW.role_id AND coalesce(r.organization_id = NEW.organization_id, true)) THEN
        RAISE EXCEPTION 'the role of % belongs to another organization', TG_TABLE_NAME USING ERRCODE = 'foreign_key_violation';
    END IF;
    RETURN NEW;
END $$;

CREATE TABLE memberships (
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id uuid NOT NULL REFERENCES roles (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id)
);
CREATE INDEX memberships_user_idx ON memberships (user_id);
CREATE INDEX memberships_role_idx ON memberships (role_id);
CREATE TRIGGER memberships_role BEFORE INSERT OR UPDATE ON memberships FOR EACH ROW EXECUTE FUNCTION role_of_same_organization();

CREATE TABLE invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    email text NOT NULL,
    role_id uuid NOT NULL REFERENCES roles (id),
    token_hash bytea NOT NULL,
    invited_by uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT invitations_token_hash_key UNIQUE (token_hash),
    CONSTRAINT invitations_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT invitations_org_email_key UNIQUE (organization_id, email),
    CONSTRAINT invitations_email_normalized CHECK (email = lower(btrim(email)))
);
CREATE INDEX invitations_role_idx ON invitations (role_id);
CREATE TRIGGER invitations_role BEFORE INSERT OR UPDATE ON invitations FOR EACH ROW EXECUTE FUNCTION role_of_same_organization();

CREATE TABLE projects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    slug text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_slug_format CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,46}[a-z0-9]$'),
    CONSTRAINT projects_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT projects_description_length CHECK (char_length(description) <= 500),
    CONSTRAINT projects_slug_key UNIQUE (organization_id, slug),
    UNIQUE (id, organization_id)
);
CREATE INDEX projects_org_created_idx ON projects (organization_id, created_at, id);

CREATE TABLE teams (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT teams_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT teams_description_length CHECK (char_length(description) <= 500),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX teams_name_key ON teams (organization_id, lower(name));

CREATE TABLE team_members (
    team_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id),
    FOREIGN KEY (team_id, organization_id) REFERENCES teams (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id) REFERENCES memberships (organization_id, user_id) ON DELETE CASCADE
);
CREATE INDEX team_members_member_idx ON team_members (organization_id, user_id);

CREATE TABLE service_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    role_id uuid NOT NULL REFERENCES roles (id),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    disabled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT service_accounts_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT service_accounts_description_length CHECK (char_length(description) <= 500),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX service_accounts_name_key ON service_accounts (organization_id, lower(name));
CREATE INDEX service_accounts_role_idx ON service_accounts (role_id);
CREATE TRIGGER service_accounts_role BEFORE INSERT OR UPDATE ON service_accounts FOR EACH ROW EXECUTE FUNCTION role_of_same_organization();

CREATE TABLE project_access (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    role_id uuid NOT NULL REFERENCES roles (id),
    team_id uuid,
    user_id uuid,
    service_account_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT project_access_one_holder CHECK (num_nonnulls(team_id, user_id, service_account_id) = 1),
    CONSTRAINT project_access_once UNIQUE NULLS NOT DISTINCT (project_id, team_id, user_id, service_account_id),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (team_id, organization_id) REFERENCES teams (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id) REFERENCES memberships (organization_id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (service_account_id, organization_id) REFERENCES service_accounts (id, organization_id) ON DELETE CASCADE
);
CREATE INDEX project_access_team_idx ON project_access (team_id) WHERE team_id IS NOT NULL;
CREATE INDEX project_access_member_idx ON project_access (organization_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX project_access_service_account_idx ON project_access (service_account_id) WHERE service_account_id IS NOT NULL;
CREATE INDEX project_access_role_idx ON project_access (role_id);
CREATE TRIGGER project_access_role BEFORE INSERT OR UPDATE ON project_access FOR EACH ROW EXECUTE FUNCTION role_of_same_organization();

CREATE VIEW project_permissions AS
    SELECT h.organization_id, h.project_id, h.actor_id, r.permissions
    FROM (
        SELECT organization_id, project_id, user_id AS actor_id, role_id FROM project_access WHERE user_id IS NOT NULL
        UNION ALL
        SELECT organization_id, project_id, service_account_id, role_id FROM project_access WHERE service_account_id IS NOT NULL
        UNION ALL
        SELECT a.organization_id, a.project_id, t.user_id, a.role_id FROM project_access a JOIN team_members t ON t.team_id = a.team_id
    ) h JOIN roles r ON r.id = h.role_id AND (r.organization_id IS NULL OR r.organization_id = h.organization_id);

CREATE TABLE api_keys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    project_id uuid,
    user_id uuid REFERENCES users (id) ON DELETE CASCADE,
    service_account_id uuid,
    name text NOT NULL,
    prefix text NOT NULL,
    secret_hash bytea NOT NULL,
    scopes text[] NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT api_keys_prefix_key UNIQUE (prefix),
    CONSTRAINT api_keys_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT api_keys_secret_hash_length CHECK (octet_length(secret_hash) = 32),
    CONSTRAINT api_keys_scopes_present CHECK (cardinality(scopes) > 0),
    CONSTRAINT api_keys_one_owner CHECK (num_nonnulls(user_id, service_account_id) = 1),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (service_account_id, organization_id) REFERENCES service_accounts (id, organization_id) ON DELETE CASCADE
);
CREATE INDEX api_keys_org_created_idx ON api_keys (organization_id, created_at DESC, id DESC);
CREATE INDEX api_keys_user_idx ON api_keys (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX api_keys_service_account_idx ON api_keys (service_account_id) WHERE service_account_id IS NOT NULL;

CREATE TABLE audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid,
    project_id uuid,
    action text NOT NULL,
    result text NOT NULL,
    reason text,
    actor_type text NOT NULL,
    actor_id uuid,
    actor_name text NOT NULL,
    session_id uuid,
    api_key_id uuid,
    target_type text NOT NULL,
    target_id uuid,
    target_name text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}',
    ip inet,
    request_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT audit_events_result CHECK (result IN ('done', 'refused')),
    CONSTRAINT audit_events_reason CHECK ((result = 'refused') = (reason IS NOT NULL)),
    CONSTRAINT audit_events_actor_type CHECK (actor_type IN ('user', 'service_account', 'unknown')),
    CONSTRAINT audit_events_actor CHECK ((actor_type = 'unknown') = (actor_id IS NULL))
);
CREATE INDEX audit_events_org_created_idx ON audit_events (organization_id, created_at DESC, id DESC);
CREATE INDEX audit_events_created_idx ON audit_events (created_at DESC, id DESC);
CREATE TRIGGER audit_events_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();
