import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {fallbackModelIcon, modelIconId, modelIconIds} from '../src/lib/model-icon.js';

test('常见模型按模型名前缀匹配厂商图标', () => {
  const cases = [
    ['gpt-5.4', 'openai'],
    ['gpt-5.3-codex', 'openai'],
    ['gpt-oss-120b', 'openai'],
    ['chatgpt-4o-latest', 'openai'],
    ['codex-mini-latest', 'openai'],
    ['o1', 'openai'],
    ['o3-mini', 'openai'],
    ['o4-mini:thinking', 'openai'],
    ['claude-sonnet-4-6', 'anthropic'],
    ['gemini-3-pro-preview', 'google'],
    ['gemma-3-27b-it', 'google'],
    ['deepseek-v4.1-flash', 'deepseek'],
    ['grok-4-fast', 'xai'],
    ['kimi-k2.5', 'moonshotai'],
    ['moonshot-v1-128k', 'moonshotai'],
    ['qwen3-max', 'alibaba'],
    ['qwq-32b', 'alibaba'],
    ['glm-4.7', 'zhipuai'],
    ['chatglm3-6b', 'zhipuai'],
    ['mistral-large-latest', 'mistral'],
    ['mixtral-8x7b', 'mistral'],
    ['codestral-latest', 'mistral'],
    ['llama-3.3-70b-instruct', 'meta'],
    ['codellama-34b', 'meta'],
    ['minimax-m2.5', 'minimax'],
    ['step-3', 'stepfun'],
    ['command-r-plus', 'cohere'],
    ['GPT-5.2', 'openai'],
    ['CLAUDE-OPUS-4-6', 'anthropic'],
  ];
  for (const [model, expected] of cases) {
    assert.equal(modelIconId(model, ''), expected, model);
  }
});

test('带目录前缀的模型优先取末段模型名，末段不识别再看命名空间', () => {
  assert.equal(modelIconId('openai/gpt-5.2', ''), 'openai');
  assert.equal(modelIconId('anthropic/claude-sonnet-4-5', ''), 'anthropic');
  assert.equal(modelIconId('openrouter/deepseek/deepseek-chat', 'openrouter'), 'deepseek');
  assert.equal(modelIconId('meta-llama/Llama-3.3-70B', ''), 'meta');
  assert.equal(modelIconId('publishers/google/models/gemini-2.5-pro', ''), 'google');
  assert.equal(modelIconId('openai/custom-alias', ''), 'openai');
  assert.equal(modelIconId('x-ai/custom-alias', ''), 'xai');
  assert.equal(modelIconId('my-namespace/custom-alias', ''), fallbackModelIcon);
  // 不以 gpt 开头的复合前缀不误判，openai-compatibility 模型名本身也不直接算 OpenAI 原厂。
  assert.equal(modelIconId('my-gpt-proxy/custom', ''), fallbackModelIcon);
});

test('模型名优先于渠道名，模型名识别不了才用渠道精确兜底', () => {
  assert.equal(modelIconId('claude-sonnet-4-6', 'codex'), 'anthropic');
  assert.equal(modelIconId('gpt-5.4', 'antigravity'), 'openai');
  assert.equal(modelIconId('qwen3-max', 'openrouter'), 'alibaba');
  assert.equal(modelIconId('my-alias', 'codex'), 'openai');
  assert.equal(modelIconId('my-alias', 'plugin:claude'), 'anthropic');
  assert.equal(modelIconId('my-alias', 'gemini-cli'), 'google');
  assert.equal(modelIconId('my-alias', 'AI-Studio'), 'google');
  assert.equal(modelIconId('my-alias', 'Kimi'), 'moonshotai');
  assert.equal(modelIconId('my-alias', 'zai'), 'zhipuai');
  assert.equal(modelIconId('my-alias', 'GitHub-Copilot'), 'github-copilot');
  assert.equal(modelIconId('my-alias', 'openrouter'), 'openrouter');
  assert.equal(modelIconId('my-alias', 'siliconflow'), 'siliconflow');
  assert.equal(modelIconId('my-alias', 'openai-compatibility'), fallbackModelIcon);
  assert.equal(modelIconId('my-alias', 'antigravity'), fallbackModelIcon);
  assert.equal(modelIconId('my-alias', 'workbuddy'), fallbackModelIcon);
  assert.equal(modelIconId('o12-preview', ''), fallbackModelIcon);
  assert.equal(modelIconId('o1x', ''), fallbackModelIcon);
});

test('异常与原型键输入始终回退到白名单图标 ID', () => {
  for (const bad of ['', '   ', 'constructor', 'toString', '__proto__', 'javascript:alert(1)', null, undefined, 123]) {
    assert.equal(modelIconId(bad, 'constructor'), fallbackModelIcon);
  }
  assert.equal(modelIconId('', 'toString'), fallbackModelIcon);
  assert.equal(modelIconId('', '__proto__'), fallbackModelIcon);
  for (const [m, p] of [['gpt-5', ''], ['demo', 'codex'], ['unknown', 'unknown']]) {
    assert.ok(modelIconIds.includes(modelIconId(m, p)));
  }
});

test('内联雪碧图与映射白名单一致，且与现有 symbol ID 不冲突', () => {
  const sprite = readFileSync(new URL('../src/components/ModelIconSprite.svelte', import.meta.url), 'utf8');
  const app = readFileSync(new URL('../src/App.svelte', import.meta.url), 'utf8');
  const ids = [...sprite.matchAll(/<symbol id="model-icon-([^"]+)"/g)].map(m => m[1]);
  assert.deepEqual([...ids].sort(), [...modelIconIds].sort());
  assert.equal(new Set(ids).size, ids.length);

  const otherIds = [...app.matchAll(/<symbol id="([^"]+)"/g)].map(m => m[1]).filter(id => ids.includes(id) || id.startsWith('model-icon-'));
  assert.deepEqual(otherIds, []);

  assert.ok(!/<use\b|href=|<script\b/.test(sprite));
  assert.ok(!sprite.includes('clip-path') && !sprite.includes('url('));
});
