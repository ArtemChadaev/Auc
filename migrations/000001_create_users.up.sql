create table users (
    id uuid primary key default uuidv7(),
    name text not null,
    email text not null constraint users_email_lower check (email = lower(email)),
    password_hash text not null,
    deleted_at timestamptz default null,
    balance bigint not null default 0,
    hold bigint not null default 0 constraint users_hold_non_negative check (hold >= 0),
    created_at timestamptz not null default now(),
    role text not null default 'user' check (role in ('user', 'admin')),
    constraint users_balance_greater_hold check (balance >= hold)
);

create unique index users_email on users (email) where deleted_at is null;

create table user_sessions (
    id bigint generated always as identity primary key,
    user_id uuid not null references users(id),
    refresh_token_hash bytea not null unique constraint user_sessions_64 check (octet_length(refresh_token_hash) = 32),
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    revoked_at timestamptz default null
);

create index user_sessions_allow on user_sessions (user_id) WHERE revoked_at is null;
