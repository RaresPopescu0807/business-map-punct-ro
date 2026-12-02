-- ANAF's taxpayer service, asked from the consumer Neon project. The pipeline (the producer)
-- queues CUIs with anaf.request_taxpayers; the ask-anaf Neon Function (consumer/ask-anaf.ts),
-- run on a schedule, asks ANAF about 100 of them per request and keeps every answer whole in
-- anaf.answers. Replaces the Supabase project's pgmq queue and pg_cron + http job, which Neon
-- does not offer.

create schema anaf;

create table anaf.answers (
  id bigint generated always as identity primary key,
  asked_at timestamptz not null default now(),
  cuis bigint[] not null,
  body jsonb not null
);
alter table anaf.answers alter column body set compression lz4;

-- The newest answer about each CUI; taxpayer is null when ANAF does not know it.
create view anaf.taxpayers as
select distinct on (cui) cui, asked_at, taxpayer
from anaf.answers,
  lateral (
    select (found->'date_generale'->>'cui')::bigint, found from jsonb_array_elements(body->'found') found
    union all
    select (not_found #>> '{}')::bigint, null from jsonb_array_elements(body->'notFound') not_found
  ) answer(cui, taxpayer)
order by cui, asked_at desc;

-- Keep only the newest answer about each CUI: an answer is deleted once every CUI it is about
-- has a newer one. An answer whose CUIs were only partly asked again stays until the rest are.
create index answers_cuis on anaf.answers using gin (cuis);

-- "old" is the trigger's own row in PL/pgSQL, so the table alias is "older".
create function anaf.delete_replaced_answers()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  delete from anaf.answers older
  where older.id < new.id and older.cuis && new.cuis
    and older.cuis <@ array(
      select unnest(newer.cuis) from anaf.answers newer where newer.id > older.id and newer.cuis && older.cuis);
  return null;
end;
$$;

create trigger delete_replaced_answers
after insert on anaf.answers
for each row execute function anaf.delete_replaced_answers();

-- The CUIs waiting for an answer. A batch taken by anaf.next_batch is hidden for 5 minutes, so a
-- failed one is asked again then; after five tries a CUI waits for the next request_taxpayers.
create table anaf.queue (
  cui bigint primary key,
  tries smallint not null default 0,
  visible_at timestamptz not null default now()
);

-- One ask-anaf run at a time, since ANAF allows one request a second: a run takes the turn for
-- seconds and gives it back when done; a run that dies loses it when the time is up.
create table anaf.turn (
  id boolean primary key default true check (id),
  busy_until timestamptz not null
);

create function anaf.take_turn(seconds integer)
returns boolean
language sql
set search_path = ''
as $$
  with taken as (
    insert into anaf.turn (busy_until) values (now() + make_interval(secs => seconds))
    on conflict (id) do update set busy_until = excluded.busy_until where turn.busy_until < now()
    returning 1
  )
  select exists (select from taken);
$$;

create function anaf.give_turn()
returns void
language sql
set search_path = ''
as $$
  update anaf.turn set busy_until = now();
$$;

-- Queues the CUIs without an answer since answered_since and not already waiting.
create function anaf.request_taxpayers(requested_cuis bigint[], answered_since timestamptz default '-infinity')
returns bigint
language sql
set search_path = ''
as $$
  with queued as (
    insert into anaf.queue (cui)
    select cui from (
      select unnest(requested_cuis)
      except select unnest(answers.cuis) from anaf.answers where asked_at >= answered_since
    ) wanted(cui)
    order by cui
    on conflict (cui) do update set tries = 0, visible_at = now() where queue.tries >= 5
    returning 1
  )
  select count(*) from queued;
$$;

-- Takes the next 100 CUIs to ask ANAF about, null when none is waiting.
create function anaf.next_batch()
returns bigint[]
language sql
set search_path = ''
as $$
  with batch as (
    update anaf.queue set tries = tries + 1, visible_at = now() + interval '5 minutes'
    where cui in (
      select cui from anaf.queue where tries < 5 and visible_at <= now()
      order by cui limit 100 for update skip locked)
    returning cui
  )
  select array_agg(cui order by cui) from batch;
$$;

-- ANAF's firewall sometimes answers with an HTML page, so only an answer about exactly cuis counts.
create function anaf.answers_about(answer jsonb, cuis bigint[])
returns boolean
language sql
immutable
set search_path = ''
as $$
  select case when jsonb_typeof(answer->'found') = 'array' and jsonb_typeof(answer->'notFound') = 'array' then
    array(select distinct unnest(cuis) order by 1) = array(
      select (found->'date_generale'->>'cui')::bigint from jsonb_array_elements(answer->'found') found
      union
      select (not_found #>> '{}')::bigint from jsonb_array_elements(answer->'notFound') not_found
      order by 1)
  else false end;
$$;

-- Keeps ANAF's answer about cuis and takes them off the queue; false when it is not one.
create function anaf.save_answer(cuis bigint[], answer jsonb)
returns boolean
language plpgsql
set search_path = ''
as $$
begin
  if not anaf.answers_about(answer, cuis) then
    return false;
  end if;
  insert into anaf.answers (cuis, body) values (cuis, answer);
  delete from anaf.queue where cui = any(cuis);
  return true;
end;
$$;
