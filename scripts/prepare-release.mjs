// 从仓库根目录运行。默认只预览，发布工作流在临时检出中用 --write 生成待测试的版本。
import {execFileSync} from 'node:child_process';
import {existsSync, mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import {parseArgs} from 'node:util';

const {positionals, values} = parseArgs({
  allowPositionals: true,
  options: {write: {type: 'boolean'}},
});
const [level] = positionals;
const index = ['major', 'minor', 'patch'].indexOf(level);
if (positionals.length !== 1 || index < 0) {
  throw new Error('用法：node scripts/prepare-release.mjs patch|minor|major [--write]');
}

const read = path => readFileSync(path, 'utf8');
const git = (...args) => execFileSync('git', args, {encoding: 'utf8'}).trimEnd();
const version = read('VERSION');
const current = version.trim();
const pkg = JSON.parse(read('frontend/package.json'));
const lock = JSON.parse(read('frontend/package-lock.json'));
if (!/^(0|[1-9]\d*)(\.(0|[1-9]\d*)){2}$/.test(current) || version !== current + '\n') {
  throw new Error('VERSION 应为单行 X.Y.Z');
}
if ([pkg.version, lock.version, lock.packages[''].version].some(v => v !== current)) {
  throw new Error('前端 package.json、package-lock.json 与 VERSION 版本不一致');
}

const parts = current.split('.').map(BigInt);
parts[index]++;
parts.fill(0n, index + 1);
const next = parts.join('.');
const tag = 'v' + next;
const notesPath = `.github/release-notes/${tag}.md`;
if (git('tag', '--list', tag) || existsSync(notesPath)) {
  throw new Error(`${tag} 的标签或发布说明已存在`);
}

// 只考虑当前提交可达的正式版本，忽略无关标签和预发布标签。
const previous = git('tag', '--merged', 'HEAD', '--sort=-version:refname', '--list', 'v*')
  .split('\n').find(name => /^v\d+\.\d+\.\d+$/.test(name));
const range = previous ? `${previous}..HEAD` : 'HEAD';
const changes = git('log', '--reverse', '--format=%s', range)
  .split('\n')
  .map(subject => subject.trim())
  .filter(subject => subject && !/^chore: (同步版本 v|准备 v\d+\.\d+\.\d+ 版本与发布说明|sync version files\b)/.test(subject))
  .map(subject => '- ' + subject);
const body = changes.join('\n') || '自上一版本以来没有新的变更。';

if (values.write) {
  mkdirSync('.github/release-notes', {recursive: true});
  writeFileSync(notesPath, `# ${tag}\n\n${body}\n`, {flag: 'wx'});
  writeFileSync('VERSION', next + '\n');
  pkg.version = lock.version = lock.packages[''].version = next;
  writeFileSync('frontend/package.json', JSON.stringify(pkg, null, 2) + '\n');
  writeFileSync('frontend/package-lock.json', JSON.stringify(lock, null, 2) + '\n');
}

const heading = previous ? `自 ${previous} 以来的变更` : '首次发布';
console.log(`## ${level} · v${current} → ${tag}\n\n### ${heading}\n\n${body}`);
