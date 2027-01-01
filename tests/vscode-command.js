/* Loaded only in the disposable extension test host from verify-vscode.py. */
const vscode = require('vscode');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const assert = require('node:assert/strict');

async function runTask(folder) {
  const execution = new vscode.ProcessExecution('dev-workflows', ['doctor', '--check-command', '--environment', 'ide'],
    {cwd: folder.uri.fsPath});
  const task = new vscode.Task({type: 'process'}, folder, 'Command lookup', 'dev-workflows', execution);
  task.presentationOptions = {reveal: vscode.TaskRevealKind.Never, showReuseMessage: false, echo: false};
  let listener, timer;
  try {
    return await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(Error('Process task timed out')), 25000);
      listener = vscode.tasks.onDidEndTaskProcess(event => {
        if (event.execution.task.name === task.name) resolve(event.exitCode);
      });
      vscode.tasks.executeTask(task).then(() => {}, reject);
    });
  } finally {
    clearTimeout(timer);
    listener?.dispose();
  }
}

async function runTerminal(folder) {
  const result = process.env.DW_RESULT + '.terminal';
  const term = vscode.window.createTerminal({
    name: 'Isolated command verification', cwd: folder.uri.fsPath,
    shellPath: '/bin/zsh', shellArgs: ['-il'], env: {DW_TERMINAL_RESULT: result}
  });
  try {
    term.sendText('dev-workflows doctor --check-command --environment ide-terminal --json > "$DW_TERMINAL_RESULT.tmp" && /bin/mv "$DW_TERMINAL_RESULT.tmp" "$DW_TERMINAL_RESULT"');
    const end = Date.now() + 20000;
    while (!fs.existsSync(result)) {
      if (Date.now() > end) throw Error('Integrated terminal timed out');
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    const report = JSON.parse(fs.readFileSync(result, 'utf8'));
    assert.equal(report.version, process.env.DW_VERSION);
    assert.equal(report.home, process.env.HOME);
    assert.equal(report.commandAccess.ide, 'unverified');
    assert.equal(report.commandAccess.childProcess, 'passed');
    return report.commandAccess.ideTerminal;
  } finally {
    term.dispose();
  }
}

exports.run = async function () {
  const folder = vscode.workspace.workspaceFolders[0];
  assert.equal(folder.uri.fsPath, process.env.DW_PROJECT);
  const probe = spawnSync('dev-workflows', ['doctor', '--check-command', '--environment', 'ide', '--json'],
    {cwd: folder.uri.fsPath, encoding: 'utf8', timeout: 15000});
  const result = {ide: vscode.version, child: probe.status};
  if (process.env.DW_MODE === 'negative') {
    assert.equal(probe.error?.code, 'ENOENT');
    result.error = probe.error.code;
  } else {
    assert.equal(probe.status, 0);
    const report = JSON.parse(probe.stdout);
    assert.equal(report.version, process.env.DW_VERSION);
    assert.equal(report.home, process.env.HOME);
    assert.equal(report.commandAccess.childProcess, 'passed');
    assert.equal(report.commandAccess.ide, 'passed');
    assert.equal(report.commandAccess.ideTerminal, 'unverified');
    result.entry = report.commandAccess.path;
    result.terminal = await runTerminal(folder);
    result.task = await runTask(folder);
    assert.equal(result.task, 0);
  }
  fs.writeFileSync(process.env.DW_RESULT, JSON.stringify(result));
};
