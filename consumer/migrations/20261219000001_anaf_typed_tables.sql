-- ANAF's answers as typed rows: one row per company in anaf.taxpayers, one per VAT period in
-- anaf.vat_periods, only the newest answer about each company. The companies are split over
-- three consumer projects (shards) by cui % 3; every shard gets this same migration.
-- Columns are ANAF's field names in snake_case; an empty string is stored as null. The old
-- answers are not converted: every company is queued again.

drop view anaf.taxpayers;
drop table anaf.answers;
drop function anaf.delete_replaced_answers();
truncate anaf.queue;

-- A company ANAF does not know has found false and every ANAF field null.
create table anaf.taxpayers (
  cui bigint primary key,
  asked_at timestamptz not null default now(),
  found boolean not null,
  -- date_generale
  data date,
  data_inregistrare date,
  data_inreg_reg_ro_e_factura date,
  status_ro_e_factura boolean,
  -- inregistrare_scop_Tva (the periods are in anaf.vat_periods)
  scp_tva boolean,
  -- inregistrare_RTVAI
  status_tva_incasare boolean,
  data_inceput_tva_inc date,
  data_sfarsit_tva_inc date,
  data_actualizare_tva_inc date,
  data_publicare_tva_inc date,
  -- stare_inactiv
  status_inactivi boolean,
  data_inactivare date,
  data_reactivare date,
  data_publicare date,
  data_radiere date,
  -- inregistrare_SplitTVA
  status_split_tva boolean,
  data_inceput_split_tva date,
  data_anulare_split_tva date,
  -- date_generale
  denumire text,
  adresa text,
  telefon text,
  fax text,
  cod_postal text,
  act text,
  stare_inregistrare text,
  organ_fiscal_competent text,
  forma_de_proprietate text,
  forma_organizare text,
  forma_juridica text,
  nr_reg_com text,
  cod_caen text,
  iban text,
  tip_act_tva_inc text, -- inregistrare_RTVAI
  -- adresa_sediu_social
  sdenumire_judet text,
  scod_judet text,
  scod_judet_auto text,
  sdenumire_localitate text,
  scod_localitate text,
  sdenumire_strada text,
  snumar_strada text,
  sdetalii_adresa text,
  scod_postal text,
  stara text,
  -- adresa_domiciliu_fiscal
  ddenumire_judet text,
  dcod_judet text,
  dcod_judet_auto text,
  ddenumire_localitate text,
  dcod_localitate text,
  ddenumire_strada text,
  dnumar_strada text,
  ddetalii_adresa text,
  dcod_postal text,
  dtara text
);

-- inregistrare_scop_Tva.perioade_TVA, in ANAF's order.
create table anaf.vat_periods (
  cui bigint not null references anaf.taxpayers on delete cascade,
  position smallint not null,
  data_inceput_scp_tva date,
  data_sfarsit_scp_tva date, -- null while it lasts
  data_anul_imp_scp_tva date,
  mesaj_scp_tva text,
  primary key (cui, position)
);

-- ANAF sometimes sends a field as another JSON type, or null: these read what they can, and
-- null otherwise, instead of failing the whole answer.
create function anaf.text_of(value jsonb)
returns text
language sql
immutable
set search_path = ''
as $$
  select case when jsonb_typeof(value) in ('string', 'number', 'boolean') then nullif(value #>> '{}', '') end;
$$;

create function anaf.date_of(value jsonb)
returns date
language sql
immutable
set search_path = ''
as $$
  select case when value #>> '{}' ~ '^\d{4}-\d{2}-\d{2}$' and pg_input_is_valid(value #>> '{}', 'date')
    then (value #>> '{}')::date end;
$$;

create function anaf.flag_of(value jsonb)
returns boolean
language sql
immutable
set search_path = ''
as $$
  select case when jsonb_typeof(value) in ('string', 'number', 'boolean') then lower(value #>> '{}') in ('true', '1') end;
$$;

-- The companies ANAF knows in an answer, once each.
create function anaf.found_taxpayers(answer jsonb)
returns table (cui bigint, taxpayer jsonb)
language sql
immutable
set search_path = ''
as $$
  select distinct on (1) (found->'date_generale'->>'cui')::bigint, found
  from jsonb_array_elements(answer->'found') found
  order by 1;
$$;

-- Keeps ANAF's answer about cuis in place of the older one and takes them off the queue;
-- false when it is not one.
create or replace function anaf.save_answer(cuis bigint[], answer jsonb)
returns boolean
language plpgsql
set search_path = ''
as $$
begin
  if not anaf.answers_about(answer, cuis) then
    return false;
  end if;
  delete from anaf.taxpayers where cui = any(cuis);

  insert into anaf.taxpayers (
    cui, found, data, data_inregistrare, data_inreg_reg_ro_e_factura, status_ro_e_factura, scp_tva,
    status_tva_incasare, data_inceput_tva_inc, data_sfarsit_tva_inc, data_actualizare_tva_inc, data_publicare_tva_inc,
    status_inactivi, data_inactivare, data_reactivare, data_publicare, data_radiere,
    status_split_tva, data_inceput_split_tva, data_anulare_split_tva,
    denumire, adresa, telefon, fax, cod_postal, act, stare_inregistrare, organ_fiscal_competent,
    forma_de_proprietate, forma_organizare, forma_juridica, nr_reg_com, cod_caen, iban, tip_act_tva_inc,
    sdenumire_judet, scod_judet, scod_judet_auto, sdenumire_localitate, scod_localitate,
    sdenumire_strada, snumar_strada, sdetalii_adresa, scod_postal, stara,
    ddenumire_judet, dcod_judet, dcod_judet_auto, ddenumire_localitate, dcod_localitate,
    ddenumire_strada, dnumar_strada, ddetalii_adresa, dcod_postal, dtara)
  select cui, true, anaf.date_of(g->'data'), anaf.date_of(g->'data_inregistrare'),
    anaf.date_of(g->'data_inreg_Reg_RO_e_Factura'), anaf.flag_of(g->'statusRO_e_Factura'),
    anaf.flag_of(taxpayer->'inregistrare_scop_Tva'->'scpTVA'),
    anaf.flag_of(r->'statusTvaIncasare'), anaf.date_of(r->'dataInceputTvaInc'), anaf.date_of(r->'dataSfarsitTvaInc'),
    anaf.date_of(r->'dataActualizareTvaInc'), anaf.date_of(r->'dataPublicareTvaInc'),
    anaf.flag_of(i->'statusInactivi'), anaf.date_of(i->'dataInactivare'), anaf.date_of(i->'dataReactivare'),
    anaf.date_of(i->'dataPublicare'), anaf.date_of(i->'dataRadiere'),
    anaf.flag_of(p->'statusSplitTVA'), anaf.date_of(p->'dataInceputSplitTVA'), anaf.date_of(p->'dataAnulareSplitTVA'),
    anaf.text_of(g->'denumire'), anaf.text_of(g->'adresa'), anaf.text_of(g->'telefon'), anaf.text_of(g->'fax'),
    anaf.text_of(g->'codPostal'), anaf.text_of(g->'act'), anaf.text_of(g->'stare_inregistrare'),
    anaf.text_of(g->'organFiscalCompetent'), anaf.text_of(g->'forma_de_proprietate'), anaf.text_of(g->'forma_organizare'),
    anaf.text_of(g->'forma_juridica'), anaf.text_of(g->'nrRegCom'), anaf.text_of(g->'cod_CAEN'), anaf.text_of(g->'iban'),
    anaf.text_of(r->'tipActTvaInc'),
    anaf.text_of(s->'sdenumire_Judet'), anaf.text_of(s->'scod_Judet'), anaf.text_of(s->'scod_JudetAuto'),
    anaf.text_of(s->'sdenumire_Localitate'), anaf.text_of(s->'scod_Localitate'), anaf.text_of(s->'sdenumire_Strada'),
    anaf.text_of(s->'snumar_Strada'), anaf.text_of(s->'sdetalii_Adresa'), anaf.text_of(s->'scod_Postal'), anaf.text_of(s->'stara'),
    anaf.text_of(d->'ddenumire_Judet'), anaf.text_of(d->'dcod_Judet'), anaf.text_of(d->'dcod_JudetAuto'),
    anaf.text_of(d->'ddenumire_Localitate'), anaf.text_of(d->'dcod_Localitate'), anaf.text_of(d->'ddenumire_Strada'),
    anaf.text_of(d->'dnumar_Strada'), anaf.text_of(d->'ddetalii_Adresa'), anaf.text_of(d->'dcod_Postal'), anaf.text_of(d->'dtara')
  from anaf.found_taxpayers(answer),
    lateral (select taxpayer->'date_generale' g, taxpayer->'inregistrare_RTVAI' r, taxpayer->'stare_inactiv' i,
      taxpayer->'inregistrare_SplitTVA' p, taxpayer->'adresa_sediu_social' s, taxpayer->'adresa_domiciliu_fiscal' d) sections;

  insert into anaf.vat_periods (cui, position, data_inceput_scp_tva, data_sfarsit_scp_tva, data_anul_imp_scp_tva, mesaj_scp_tva)
  select cui, period.position, anaf.date_of(period.value->'data_inceput_ScpTVA'), anaf.date_of(period.value->'data_sfarsit_ScpTVA'),
    anaf.date_of(period.value->'data_anul_imp_ScpTVA'), anaf.text_of(period.value->'mesaj_ScpTVA')
  from anaf.found_taxpayers(answer),
    jsonb_array_elements(case when jsonb_typeof(taxpayer->'inregistrare_scop_Tva'->'perioade_TVA') = 'array'
      then taxpayer->'inregistrare_scop_Tva'->'perioade_TVA' else '[]' end) with ordinality period(value, position);

  insert into anaf.taxpayers (cui, found)
  select (not_found #>> '{}')::bigint, false from jsonb_array_elements(answer->'notFound') not_found
  on conflict (cui) do nothing;

  delete from anaf.queue where cui = any(cuis);
  return true;
end;
$$;

-- Queues the CUIs without an answer since answered_since and not already waiting.
create or replace function anaf.request_taxpayers(requested_cuis bigint[], answered_since timestamptz default '-infinity')
returns bigint
language sql
set search_path = ''
as $$
  with queued as (
    insert into anaf.queue (cui)
    select cui from (
      select unnest(requested_cuis)
      except select cui from anaf.taxpayers where asked_at >= answered_since
    ) wanted(cui)
    order by cui
    on conflict (cui) do update set tries = 0, visible_at = now() where queue.tries >= 5
    returning 1
  )
  select count(*) from queued;
$$;
