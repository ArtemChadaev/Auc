-- amount на что изменился баланс
-- balance_after баланс после изменения
-- Получается для проверки сортируем id desc должно быть amount = balance_after (т.к. по умолчанию в самом начале 0 amount)
-- И после считать что balance_after = amount следующему
create table ledger_entries (
    id bigint generated always as identity primary key,
    user_id uuid not null references users(id),
    amount bigint not null constraint amount_not_zero check (amount <> 0),
    balance_after bigint not null constraint balance_after_non_negative check (balance_after >= 0),
    type text not null constraint type_is check (type in ('top_up', 'payout_of_winnings', 'transfer_to_seller')),
    lot_id bigint default null references lots(id),
    created_at timestamptz not null default now()
);

-- История перемещения товара (от пользователя к пользователю)
create table item_history (
    id bigint generated always as identity primary key,
    item_id bigint not null references items(id),
    old_user_id uuid not null references users(id),
    new_user_id uuid not null references users(id),
    created_at timestamptz not null default now(),
    -- если при выигрыше аукциона, то lot_id вписан
    lot_id bigint references lots(id) default null,
    -- если нет lot_id, description обязателен
    description text default null,
    constraint chk_different_user check (old_user_id <> new_user_id),
    constraint chk_description check (lot_id is not null or nullif(trim(description), '') is not null)
);
