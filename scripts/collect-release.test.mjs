import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import test from 'node:test';
import {fileURLToPath} from 'node:url';

const script = fileURLToPath(new URL('./collect-release.sh', import.meta.url));

test('发布前核对双架构 ZIP 并汇总校验文件', t => {
  const cwd = mkdtempSync(join(tmpdir(), 'collect-release-'));
  t.after(() => rmSync(cwd, {recursive: true, force: true}));
  const notes = '# v1.2.3\n\n- feat: 测试\n';
  mkdirSync(join(cwd, '.github/release-notes'), {recursive: true});
  writeFileSync(join(cwd, '.github/release-notes/v1.2.3.md'), notes);
  writeFileSync(join(cwd, 'VERSION'), '1.2.3\n');
  const out = join(cwd, 'release');
  const collect = () => spawnSync('bash', [script, 'artifacts', out], {cwd, encoding: 'utf8'});

  // 只构造校验用的元数据，动态库由各自的原生宿主集成测试验证。
  function artifact(arch, target = arch) {
    const dir = join(cwd, 'artifacts', 'live-monitor-linux-' + arch);
    const file = `live-monitor_1.2.3_linux_${arch}.zip`;
    mkdirSync(dir, {recursive: true});
    writeFileSync(join(dir, 'build-info.txt'), `live-monitor 1.2.3 linux/${target}\ngo1.27\n`);
    writeFileSync(join(dir, 'RELEASE.md'), notes);
    execFileSync('zip', ['-qj', join(dir, file), 'VERSION', join(dir, 'RELEASE.md'), join(dir, 'build-info.txt')], {cwd});
    const digest = execFileSync('shasum', ['-a', '256', file], {cwd: dir, encoding: 'utf8'});
    writeFileSync(join(dir, 'checksums.txt'), digest);
    writeFileSync(join(dir, file + '.sha256'), digest);
    return {dir, file, digest};
  }

  const amd = artifact('amd64');
  assert.notEqual(collect().status, 0, '缺少 arm64 时不能发布');
  artifact('arm64', 'amd64');
  assert.match(collect().stderr, /架构或版本不符/);
  const arm = artifact('arm64');
  const checksum = join(arm.dir, arm.file + '.sha256');
  writeFileSync(checksum, amd.digest);
  assert.notEqual(collect().status, 0, '单包校验文件不匹配时不能发布');
  assert.equal(existsSync(out), false);

  writeFileSync(checksum, arm.digest);
  const result = collect();
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(readdirSync(out).sort(), [
    'checksums.txt', amd.file, amd.file + '.sha256', arm.file, arm.file + '.sha256',
  ]);
  assert.equal(readFileSync(join(out, 'checksums.txt'), 'utf8'), amd.digest + arm.digest);
});
