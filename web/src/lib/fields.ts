import type { Ticket } from "../api/client";
import { t, type TKey } from "./i18n";
import { tagNames } from "./tags";

// Поля, которые показываются на карточке и доступны как быстрые фильтры; остальные видны в панели тикета.
export const CARD_FIELDS = ["class", "stage"] as const;

// Подпись пункта «все значения» в быстром фильтре по полю
export function fieldFilterLabel(name: string): string {
  return name === "class" || name === "stage" ? t(`pages.fields.all_${name}` as TKey) : name;
}

export function ticketKey(ticket: Ticket): string {
  return `${ticket.projectPrefix}-${ticket.number}`;
}

// Case-insensitive substring over key, title, description, tags and fields (name, value, "name=value", "name: value").
export function matchesSearch(ticket: Ticket, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  const fieldTexts = Object.entries(ticket.fields || {}).flatMap(([name, value]) => [
    name,
    value,
    `${name}=${value}`,
    `${name}: ${value}`,
  ]);
  return [ticketKey(ticket), ticket.title, ticket.description || "", ...tagNames(ticket), ...fieldTexts].some((text) =>
    text.toLowerCase().includes(q)
  );
}

// Уникальные значения поля среди тикетов, с учётом чисел («2» раньше «10»).
export function fieldValues(tickets: Ticket[], name: string): string[] {
  const set = new Set<string>();
  tickets.forEach((t) => {
    const v = t.fields?.[name];
    if (v) set.add(v);
  });
  return [...set].sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
}
