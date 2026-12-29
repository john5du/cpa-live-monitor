import test from 'node:test';
import assert from 'node:assert/strict';
import {displayLanguage, panelLanguage} from '../src/lib/language.js';
import en from '../src/lib/locales/en.js';
import zhCN from '../src/lib/locales/zh-CN.js';

test('中英文地区、脚本变体与浏览器回退', () => {
  for (const tag of ['zh', 'zh-CN', 'zh-Hant', 'zh-TW', 'zh-HK', 'ZH-hans-SG', '', undefined]) {
    assert.equal(displayLanguage(tag), 'zh-CN');
  }
  for (const tag of ['en', 'en-US', 'en-GB', 'ru', 'ja-JP']) {
    assert.equal(displayLanguage(tag), 'en');
  }
});

test('读取 CPA 语言偏好，忽略损坏和无关的存储值', () => {
  for (const value of ['en', '"en"', '{"language":"en"}', '{"state":{"language":"en"},"version":0}']) {
    assert.equal(panelLanguage(value), 'en');
  }
  assert.equal(panelLanguage('{"state":{"language":"zh-TW"},"language":"en"}'), 'zh-CN');
  assert.equal(panelLanguage('zh-CN'), 'zh-CN');
  assert.equal(panelLanguage('ru'), 'en');
  for (const value of [null, '', 'null', 'false', '[]', 'bad', 'constructor', '{', '{"language":42}', '{"language":"unknown"}']) {
    assert.equal(panelLanguage(value), '');
  }
});

test('中英文消息、请求状态与账号状态的键和类型一致', () => {
  function compare(zh, english) {
    assert.deepEqual(Object.keys(english).sort(), Object.keys(zh).sort());
    for (const [key, value] of Object.entries(zh)) {
      assert.equal(typeof english[key], typeof value, key);
      if (typeof value === 'object') compare(value, english[key]);
      if (typeof value === 'function') assert.equal(english[key].length, value.length, key);
      if (typeof value === 'string') {
        assert.ok(value.trim() && english[key].trim(), key);
        assert.doesNotMatch(english[key], /\p{Script=Han}/u, key);
      }
    }
  }
  compare(zhCN, en);
});

test('动态消息区分单复数并保留原始模型名和费用来源', () => {
  assert.equal(en.recordCount(0), '0 requests');
  assert.equal(en.recordCount(1), '1 request');
  assert.equal(en.recordCount(1234), '1,234 requests');
  assert.match(en.dropped(1), /1 event /);
  assert.match(en.pricesUpdated(2), /2 models/);
  assert.match(en.usageEvent(2, true), /2 .*failed/);
  assert.match(en.costNote({priced_as: 'demo-model', cloud: true}, true), /last attempt.*Models.dev.*demo-model/);
  assert.match(en.costNote({custom: true}, false), /custom rates/);
  assert.match(zhCN.costNote({priced_as: 'demo-model', cloud: true}, false), /demo-model 的 Models.dev 单价/);
  assert.equal(en.modelCopied('原名'), 'Copied model name: 原名');
});
