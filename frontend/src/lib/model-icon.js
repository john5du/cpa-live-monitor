// 模型图标只从本地内联 symbol 中选择；返回值始终是白名单 ID，不把原始模型名拼进 href。
export const fallbackModelIcon = 'generic';

export const modelIconIds = [
  'alibaba',
  'anthropic',
  'cohere',
  'deepseek',
  'generic',
  'github-copilot',
  'google',
  'meta',
  'minimax',
  'mistral',
  'moonshotai',
  'openai',
  'openrouter',
  'siliconflow',
  'stepfun',
  'xai',
  'zhipuai',
];

// 与计价目录的原厂前缀口径一致，并补充常见系列名；仅做确定性前缀匹配，不推断实际后端。
const modelPrefixes = [
  ['openai', ['gpt', 'chatgpt', 'codex']],
  ['anthropic', ['claude']],
  ['google', ['gemini', 'gemma']],
  ['deepseek', ['deepseek']],
  ['xai', ['grok']],
  ['moonshotai', ['kimi', 'moonshot']],
  ['alibaba', ['qwen', 'qwq', 'qvq']],
  ['zhipuai', ['glm', 'chatglm']],
  ['mistral', ['mistral', 'mixtral', 'ministral', 'magistral', 'pixtral', 'codestral', 'devstral']],
  ['meta', ['llama', 'codellama']],
  ['minimax', ['minimax']],
  ['stepfun', ['step-', 'stepfun']],
  ['cohere', ['command']],
];

// 兼容 openai/gpt-5、publishers/google/... 这类带目录前缀的模型 ID。
const namespaceIcons = {
  openai: 'openai',
  anthropic: 'anthropic',
  google: 'google',
  deepseek: 'deepseek',
  xai: 'xai',
  'x-ai': 'xai',
  moonshotai: 'moonshotai',
  moonshot: 'moonshotai',
  alibaba: 'alibaba',
  qwen: 'alibaba',
  zhipuai: 'zhipuai',
  mistral: 'mistral',
  mistralai: 'mistral',
  'meta-llama': 'meta',
  minimax: 'minimax',
  cohere: 'cohere',
};

// provider 是 CPA 渠道或账号来源，仅在模型名无法识别时按精确键兜底（例如 codex 对应 OpenAI），
// 不做子串匹配，避免把 openai-compatibility 等通用渠道误判为 OpenAI。
const providerIcons = {
  codex: 'openai',
  openai: 'openai',
  claude: 'anthropic',
  anthropic: 'anthropic',
  gemini: 'google',
  geminicli: 'google',
  google: 'google',
  aistudio: 'google',
  googleaistudio: 'google',
  vertex: 'google',
  vertexai: 'google',
  googlevertex: 'google',
  deepseek: 'deepseek',
  xai: 'xai',
  grok: 'xai',
  kimi: 'moonshotai',
  moonshot: 'moonshotai',
  moonshotai: 'moonshotai',
  qwen: 'alibaba',
  alibaba: 'alibaba',
  zhipu: 'zhipuai',
  zhipuai: 'zhipuai',
  zai: 'zhipuai',
  glm: 'zhipuai',
  mistral: 'mistral',
  meta: 'meta',
  minimax: 'minimax',
  stepfun: 'stepfun',
  cohere: 'cohere',
  openrouter: 'openrouter',
  siliconflow: 'siliconflow',
  copilot: 'github-copilot',
  githubcopilot: 'github-copilot',
};

function matchModelSegment(segment) {
  for (const [id, prefixes] of modelPrefixes) {
    if (prefixes.some(prefix => segment.startsWith(prefix))) return id;
  }
  if (/^o[134](?:$|[-:_.])/.test(segment)) return 'openai';
  return Object.hasOwn(namespaceIcons, segment) ? namespaceIcons[segment] : undefined;
}

export function modelIconId(model, provider) {
  if (typeof model === 'string') {
    const segments = model.trim().toLowerCase().split('/').map(s => s.trim()).filter(Boolean);
    for (let i = segments.length - 1; i >= 0; i--) {
      const hit = matchModelSegment(segments[i]);
      if (hit) return hit;
    }
  }
  if (typeof provider === 'string') {
    const key = provider.trim().toLowerCase().replace(/^plugin:/, '').replace(/[^a-z0-9]+/g, '');
    if (Object.hasOwn(providerIcons, key)) return providerIcons[key];
  }
  return fallbackModelIcon;
}
