-- id и является ключом в s3
create table s3 (
    id uuid primary key default uuidv4(),
    hash text not null unique
);

-- s3_id - ключ от s3 хранилища
create table items (
    id bigint generated always as identity primary key,
    creator_id uuid not null references users(id),
    owner_id uuid not null references users(id),
    s3_id uuid not null references s3(id),
    created_at timestamptz not null default now()
);
