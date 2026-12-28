-- лот аукциона с пользователем и товаром, проверка что user_owner владеет item
-- Типа будет 1 лот и история торгов его
create table lots (
    id bigint generated always as identity primary key,
    seller_id uuid not null references users(id),
    item_id bigint not null references items(id),
    -- pending, пока не проверится, нельзя выкладывать. reject - отклонено, approved - утверждено проверкой. cancelled - пользователь отменил аукцион
    status text not null default 'draft' constraint status_is check (status in ('draft', 'pending_review', 'approved', 'active', 'rejected', 'finished', 'cancelled')),
    winner_id uuid references users(id) default null,
    start_amount bigint not null check (start_amount > 0),
    min_step bigint not null check (min_step > 0),
    finish_amount bigint default null,
    title text not null,
    description jsonb not null default '{}'::jsonb,
    created_at timestamptz not null default now(),
    started_at timestamptz default null,
    ends_at timestamptz default null,
    finished_at timestamptz default null,
    constraint lots_start_covers_finish_amount check (finish_amount >= start_amount),
    constraint lots_active_has_started_at check (status <> 'active' or started_at is not null),
    constraint lots_active_has_ends_at check (status <> 'active' or ends_at is not null),
    constraint lots_ends_after_started check (started_at is null or ends_at is null or ends_at > started_at),
    constraint lots_finished_has_finished_at check (status <> 'finished' or finished_at is not null),
    constraint lots_winner_with_amount check ((winner_id is null) = (finish_amount is null)),
    constraint lots_winner_only_when_finished check (status = 'finished' or (winner_id is null and finish_amount is null)),
    constraint lots_winner_not_seller check (winner_id <> seller_id)
);

create unique index ux_lot_item_active on lots (item_id) WHERE status in ('pending_review', 'approved', 'active');
create index idx_lots_status_created_at on lots (status, created_at);
create index idx_lots_seller_status on lots (seller_id, status);

-- select coalesce(max(bids.amount), lot.start_amount) с условиями конечно же
create table bids (
    id bigint generated always as identity primary key,
    lot_id bigint not null references lots(id),
    user_id uuid not null references users(id),
    amount bigint not null constraint amount_greater_zero check (amount > 0),
    created_at timestamptz not null default now()
);
