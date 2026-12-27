import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import test from 'node:test';
import {fileURLToPath} from 'node:url';

const script = fileURLToPath(new URL('./prepare-release.mjs', import.meta.url));

function repository(t) {
  const cwd = mkdtempSync(join(tmpdir(), 'release-'));
  t.after(() => rmSync(cwd, {recursive: true, force: true}));
  const env = {PATH: process.env.PATH, GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1'};
  const options = {cwd, encoding: 'utf8', env};
  const git = (...args) => execFileSync('git',
    ['-c', 'user.name=Test', '-c', 'user.email=test@example.invalid', ...args], options).trim();
  const write = (path, data) => writeFileSync(join(cwd, path), data);
  const read = path => readFileSync(join(cwd, path), 'utf8');
  const run = (...args) => spawnSync(process.execPath, [script, ...args], options);

  git('init', '-q');
  mkdirSync(join(cwd, 'frontend'));
  write('VERSION', '1.2.9\n');
  write('frontend/package.json', JSON.stringify({version: '1.2.9'}));
  write('frontend/package-lock.json', JSON.stringify({version: '1.2.9', packages: {'': {version: '1.2.9'}}}));
  git('add', '.');
  git('commit', '-qm', 'feat: 初始功能');
  return {cwd, git, run, read, write};
}

for (const [level, expected] of [['patch', '1.2.10'], ['minor', '1.3.0'], ['major', '2.0.0']]) {
  test(`${level} 同步版本并按提交顺序生成说明`, t => {
    const {git, run, read} = repository(t);
    git('tag', '-a', 'v1.2.9', '-m', 'v1.2.9');
    git('commit', '--allow-empty', '-qm', 'feat: 新功能');
    git('tag', 'v2.0.0-rc1');
    git('commit', '--allow-empty', '-qm', 'chore: 同步版本 v1.2.9');
    git('commit', '--allow-empty', '-qm', 'fix: 修复问题', '-m', '正文不应出现在发布说明');
    const result = run(level, '--write');
    assert.equal(result.status, 0, result.stderr);
    assert.equal(read('VERSION'), expected + '\n');
    assert.equal(JSON.parse(read('frontend/package.json')).version, expected);
    const lock = JSON.parse(read('frontend/package-lock.json'));
    assert.equal(lock.version, expected);
    assert.equal(lock.packages[''].version, expected);
    assert.equal(read(`.github/release-notes/v${expected}.md`), `# v${expected}\n\n- feat: 新功能\n- fix: 修复问题\n`);
  });
}

test('预览未打标签的仓库和无变更版本时不改文件', t => {
  const {git, run} = repository(t);
  assert.match(run('minor').stdout, /- feat: 初始功能/);
  git('tag', 'v1.2.9');
  assert.match(run('patch').stdout, /没有新的变更/);
  assert.equal(git('status', '--porcelain'), '');
});

test('拒绝非法级别、重复标签、既有说明和版本不一致', t => {
  const {cwd, git, run, write, read} = repository(t);
  assert.notEqual(run('invalid', '--write').status, 0);
  git('tag', 'v1.2.10');
  assert.match(run('patch', '--write').stderr, /已存在/);
  mkdirSync(join(cwd, '.github/release-notes'), {recursive: true});
  write('.github/release-notes/v1.3.0.md', '保留');
  assert.match(run('minor', '--write').stderr, /已存在/);
  assert.equal(read('.github/release-notes/v1.3.0.md'), '保留');
  write('frontend/package.json', '{"version":"1.2.8"}');
  assert.match(run('major', '--write').stderr, /版本不一致/);
  assert.equal(read('VERSION'), '1.2.9\n');
  assert.equal(existsSync(join(cwd, '.github/release-notes/v2.0.0.md')), false);
});
