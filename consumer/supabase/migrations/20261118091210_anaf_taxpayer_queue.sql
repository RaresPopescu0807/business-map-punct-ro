-- ANAF's taxpayer service, asked from the consumer project. The pipeline (the producer) queues
-- CUIs with anaf.request_taxpayers; a cron job (the consumer) asks ANAF about 100 of them per
-- request and keeps every answer whole in anaf.answers.

create extension if not exists pgmq;
create extension if not exists pg_cron;
create extension if not exists http with schema extensions;

select pgmq.create('anaf_taxpayers');

create schema anaf;

create table anaf.answers (
  id bigint generated always as identity primary key,
  asked_at timestamptz not null default now(),
  cuis bigint[] not null,
  body jsonb not null
);
alter table anaf.answers alter column body set compression lz4;
alter table anaf.answers enable row level security;

-- The newest answer about each CUI; taxpayer is null when ANAF does not know it.
create view anaf.taxpayers with (security_invoker) as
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

-- Queues the CUIs without an answer since answered_since and not already queued.
create function anaf.request_taxpayers(requested_cuis bigint[], answered_since timestamptz default '-infinity')
returns bigint
language sql
set search_path = ''
as $$
  select count(*) from pgmq.send_batch('anaf_taxpayers', array(
    select jsonb_build_object('cui', cui) from (
      select unnest(requested_cuis)
      except select unnest(answers.cuis) from anaf.answers where asked_at >= answered_since
      except select (message->>'cui')::bigint from pgmq.q_anaf_taxpayers
    ) wanted(cui)
    order by cui
  ));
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

-- Runs for 50 seconds a minute, one request at a time and 1.1 s apart: ANAF allows one a second.
-- A failed batch is retried when its messages are visible again, after 5 minutes, and archived
-- (pgmq.a_anaf_taxpayers) after five tries; the next request_taxpayers queues it again.
-- No SET clause: a procedure with one cannot commit, so every name in it is schema-qualified.
create procedure anaf.ask_anaf()
language plpgsql
as $$
declare
  stop_at timestamptz := clock_timestamp() + interval '50 seconds';
  request_started timestamptz;
  message_ids bigint[];
  given_up_ids bigint[];
  cuis bigint[];
  response extensions.http_response;
  answer jsonb;
  is_answer boolean;
begin
  perform extensions.http_set_curlopt('CURLOPT_TIMEOUT', '30');
  while clock_timestamp() < stop_at loop
    select array_agg(msg_id), array_agg((message->>'cui')::bigint), array_agg(msg_id) filter (where read_ct >= 5)
      into message_ids, cuis, given_up_ids
      from pgmq.read('anaf_taxpayers', 300, 100);
    exit when message_ids is null;

    request_started := clock_timestamp();
    response := null;
    is_answer := false;
    begin
      response := extensions.http((
        'POST', 'https://webservicesp.anaf.ro/api/PlatitorTvaRest/v9/tva',
        array[extensions.http_header('User-Agent', 'taxpayer-status-client/1.0')],
        'application/json',
        (select jsonb_agg(jsonb_build_object('cui', cui, 'data', (now() at time zone 'Europe/Bucharest')::date))
           from unnest(cuis) cui)::text
      )::extensions.http_request);
      answer := response.content::jsonb;
      -- ANAF answers 404 when it knows none of the CUIs.
      is_answer := response.status in (200, 404) and anaf.answers_about(answer, cuis);
    exception when others then
      raise warning 'ANAF: %', sqlerrm;
    end;

    if not is_answer then
      raise warning 'ANAF answered HTTP %: %', response.status, left(response.content, 200);
      if given_up_ids is not null then
        perform pgmq.archive('anaf_taxpayers', given_up_ids);
      end if;
      commit;
      exit;
    end if;

    insert into anaf.answers (cuis, body) values (cuis, answer);
    perform pgmq.delete('anaf_taxpayers', message_ids);
    commit;
    perform pg_sleep(extract(epoch from request_started + interval '1.1 seconds' - clock_timestamp()));
  end loop;
end;
$$;

select cron.schedule('ask-anaf', '* * * * *', 'call anaf.ask_anaf()');
