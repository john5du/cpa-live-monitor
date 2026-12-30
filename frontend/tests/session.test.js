import test from 'node:test';
import assert from 'node:assert/strict';
import {looksInferredSessionLabel, sessionPeerAccountLabel} from '../src/lib/format.js';
import en from '../src/lib/locales/en.js';
import zhCN from '../src/lib/locales/zh-CN.js';

test('会话内账号显示优先备注/邮箱，缺失时回退索引或供应商', () => {
  const accounts = {acct1: {email: 'demo@example.invalid', note: '主账号'}, acct2: {note: '备用'}};
  assert.equal(sessionPeerAccountLabel({account: 'acct2', provider: 'codex'}, accounts), '备用');
  assert.equal(sessionPeerAccountLabel({account: 'unknown', provider: 'codex'}, accounts), 'unknown');
  assert.equal(sessionPeerAccountLabel({account: '', provider: 'codex'}, accounts), 'codex');
  assert.equal(sessionPeerAccountLabel({}, {}), '');
});

test('父会话推断提示与宿主前缀口径一致', () => {
  for (const id of ['lcp:v1:aa', 'lcp:bb', 'ctx:v1:cc', 'derived:ctx:v1:dd', 'msg:0001', 'LCP:v1:EE']) {
    assert.ok(looksInferredSessionLabel(id), id);
  }
  for (const id of ['claude:uuid', 'codex:uuid', 'pck:key', '', undefined]) {
    assert.ok(!looksInferredSessionLabel(id), String(id));
  }
});

test('会话文案区分请求数量、进行中数量和账号数量', () => {
  assert.equal(zhCN.sessionWindowSummary(3, 1), '3 个请求，1 个进行中');
  assert.equal(zhCN.sessionWindowSummary(2, 0), '2 个请求');
  assert.equal(en.sessionWindowSummary(1, 0), '1 request');
  assert.equal(en.sessionWindowSummary(4, 2), '4 requests, 2 active');
  assert.match(en.sessionMultipleAccounts(2), /2 accounts/);
  assert.match(zhCN.sessionMultipleAccounts(2), /涉及 2 个账号/);
  assert.match(zhCN.sessionTruncatedNote(200, 1205), /1,205.*200/);
  assert.match(en.sessionTruncatedNote(200, 1205), /200.*1,205/);
});
