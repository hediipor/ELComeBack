import { t } from './strings.ts';

export type Card = {
  name: string;
  stamps: number;
  visits: number;
  lastVisit: string | null;
  threshold: number;
  token?: string; // these two only in the client list
  phoneEnd?: string;
};

// Barbers type أحمد and احمد interchangeably.
const fold = (s: string) => s.toLowerCase().replace(/[أإآ]/g, 'ا').trim();

export const search = (list: Card[], query: string) => list.filter((c) => fold(c.name).includes(fold(query)));

export function lastVisitText(lastVisit: string | null, now = new Date()): string {
  if (!lastVisit) return t.neverCame;
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((midnight(now) - midnight(new Date(lastVisit))) / 86_400_000);
  if (days <= 0) return t.today;
  return days === 1 ? t.yesterday : t.daysAgo(days);
}
