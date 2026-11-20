import { UAT_KINDS, type PlaceFilter, type PlaceResult } from './types';

const COMMUNE = 3; // UAT_KINDS

// A name compared without case, diacritics or punctuation, as the database's name_key.
export function nameKey(name: string): string {
  return name
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ' ')
    .trim();
}

// A UAT's namesake settlement is the UAT itself: picking it, or a city, filters the whole UAT.
export function placeFilterOf(place: PlaceResult): PlaceFilter {
  const namesake = nameKey(place.settlement) === nameKey(place.uat);
  return { uat: place.uat, uatKind: place.uat_kind, settlement: place.settlement, wholeUat: !place.settlement || namesake };
}

// Whether the filter can switch between the settlement and its whole UAT: a city is its
// own settlement, while a commune's namesake village is only one of its villages.
export function canNarrow(place: PlaceFilter): boolean {
  return place.settlement !== '' && (place.uatKind === COMMUNE || nameKey(place.settlement) !== nameKey(place.uat));
}

// "Com. Florești"
export function uatLabel(uat: string, uatKind: number): string {
  return UAT_KINDS[uatKind] ? `${UAT_KINDS[uatKind]} ${uat}` : uat;
}
