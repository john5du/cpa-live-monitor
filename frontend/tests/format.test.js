import test from 'node:test';
import assert from 'node:assert/strict';
import {accountName, duration, hitTone, lookup, money, number, offsetLabel, percent, speed, time, tokenSpeed} from '../src/lib/format.js';

test('格式化缺失值', () => {
  assert.equal(time(null), '—');
  assert.equal(number(undefined), '—');
  assert.equal(money(null), '—');
  assert.equal(percent(null), '—');
  assert.equal(duration(null), '—');
});

test('数字、金额与百分比', () => {
  assert.equal(number(0), '0');
  assert.equal(number(1234), '1,234');
  assert.equal(money(0), '$0.0000');
  assert.equal(money(0.00945), '$0.00945');
  assert.equal(money(0.0000005), '<$0.000001');
  assert.equal(percent(0.9), '90.0%');
  assert.equal(percent(0.0001), '<0.1%');
  assert.equal(percent(0.9999), '>99.9%');
});

test('耗时与偏移', () => {
  assert.equal(duration(999), '999 ms');
  assert.equal(duration(1000), '1.00 s');
  assert.equal(duration(61234), '1 分 1 秒');
  assert.equal(duration(59999, 'en'), '60.00 s');
  assert.equal(duration(60000, 'en'), '1 min 0 s');
  assert.equal(duration(121234, 'en'), '2 min 1 s');
  assert.equal(duration(null, 'en'), '—');
  assert.equal(time(new Date(2026, 0, 2, 0, 1, 2)), '00:01:02');
  assert.equal(offsetLabel(-1), '');
  assert.equal(offsetLabel(250), '+250 ms');
  assert.equal(offsetLabel(1250), '+1.25 s');
});

test('生成速度', () => {
  assert.equal(tokenSpeed(200, 5000, 1000), 50);
  assert.equal(tokenSpeed(200, 5000, 0), null);
  assert.equal(tokenSpeed(200, 5000, null), null);
  assert.equal(tokenSpeed(200, 5000, 5000), null);
  assert.equal(tokenSpeed(200, 5000, 6000), null);
  assert.equal(tokenSpeed(0, 5000, 1000), null);
  assert.equal(tokenSpeed(null, 5000, 1000), null);
  assert.equal(tokenSpeed(200, null, 1000), null);
  assert.equal(speed(null), '—');
  assert.equal(speed(0.01), '<0.1 tok/s');
  assert.equal(speed(50), '50 tok/s');
  assert.equal(speed(66.666), '66.7 tok/s');
});

test('账号与映射查询', () => {
  assert.equal(accountName({note: '备用'}), '备用');
  assert.equal(accountName({label: '标签'}), '标签');
  assert.equal(accountName({email: 'a', note: 'b'}), 'a');
  assert.equal(accountName(null), undefined);
  assert.equal(hitTone(0.9), 'high');
  assert.equal(hitTone(0.6), 'mid');
  assert.equal(hitTone(0.2), 'low');
  const map = {a: 1};
  assert.equal(lookup(map, 'a'), 1);
  assert.equal(lookup(map, 'missing'), undefined);
  assert.equal(lookup(map, '__proto__'), undefined);
});
