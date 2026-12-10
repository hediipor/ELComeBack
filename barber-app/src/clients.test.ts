import assert from 'node:assert/strict';
import { test } from 'node:test';
import { lastVisitText, search } from './clients.ts';
import { t } from './strings.ts';

test('search ignores hamza and case, keeps server order', () => {
  const list = ['أحمد', 'Sami', 'احمد علي'].map((name) => ({ name, stamps: 0, visits: 0, lastVisit: null, threshold: 6 }));
  assert.deepEqual(search(list, 'احمد').map((c) => c.name), ['أحمد', 'احمد علي']);
  assert.deepEqual(search(list, ' sam ').map((c) => c.name), ['Sami']);
  assert.equal(search(list, '').length, 3);
});

test('last visit counts calendar days', () => {
  const now = new Date(2026, 0, 10, 9, 0);
  const at = (day: number, hour = 12) => new Date(2026, 0, day, hour).toISOString();
  assert.equal(lastVisitText(null, now), t.neverCame);
  assert.equal(lastVisitText(at(10, 8), now), t.today);
  assert.equal(lastVisitText(at(9, 23), now), t.yesterday);
  assert.equal(lastVisitText(at(5), now), t.daysAgo(5));
});
