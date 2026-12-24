import assert from 'node:assert/strict'
import test from 'node:test'
import { getPendingUninstalls } from '../src/features/devices/utils/pending-uninstalls.ts'

const app = { name: 'Browser', version: '2.0', uninstallString: 'remove.exe' }
function log(status, appVersion, commandName = 'UninstallApp') {
  return {
    commandName,
    status,
    payload: JSON.stringify({ appName: app.name, appVersion, uninstallString: app.uninstallString }),
  }
}

test('reinstalling the same or a newer version never inherits a completed uninstall', () => {
  for (const status of ['Success', 'Failed', 'Canceled']) {
    assert.equal(getPendingUninstalls([log(status, '1.0'), log(status, app.version)])(app), false)
  }
})

test('pending uninstalls match the application, command and targeted version', () => {
  const pending = getPendingUninstalls([log('Pending', app.version), log('Success', app.version)])
  assert.equal(pending(app), true)
  assert.equal(pending({ ...app, version: '3.0' }), false)
  assert.equal(pending({ ...app, name: 'Other' }), false)
  assert.equal(pending({ ...app, uninstallString: 'other.exe' }), false)
})

test('unversioned legacy uninstalls still block duplicate requests while pending', () => {
  assert.equal(getPendingUninstalls([log('Pending', undefined, 'UninstallAppWithSHA256')])(app), true)
  assert.equal(getPendingUninstalls([
    { ...log('Pending'), payload: 'not JSON' },
    { ...log('Pending'), payload: 'null' },
    log('Pending', 2),
    log('Pending', app.version, 'AppInstall'),
  ])(app), false)
})
