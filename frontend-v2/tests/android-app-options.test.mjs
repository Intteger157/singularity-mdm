import assert from 'node:assert/strict'
import test from 'node:test'
import { appActionOptions, appIconOptions } from '../src/features/applications/app-options.ts'
import {
  filterAvailableAppsForAdd,
  filterInstallableConfigApps,
  isInstallOptionAvailable,
  isRemoveOptionAvailable,
} from '../src/features/configurations/utils/configuration-app-utils.ts'

const key = (name) => name.split('.').at(-1)
const options = (app) => appActionOptions(isInstallOptionAvailable(app), isRemoveOptionAvailable(app), key)
const apk = { name: 'Browser', type: 'app', pkg: 'test.browser', version: '2.7', urlArm64: 'browser.apk', action: 1 }

test('Android selects preserve action and visibility values for APKs and system apps', () => {
  assert.deepEqual(options(apk), [
    { value: '1', label: 'actionInstall' },
    { value: '0', label: 'actionNotInstall' },
    { value: '2', label: 'actionRemove' },
  ])
  assert.deepEqual(options({ ...apk, system: true }), [
    { value: '1', label: 'actionAllow' },
    { value: '0', label: 'actionProhibit' },
  ])
  assert.deepEqual(appIconOptions(key), [
    { value: '1', label: 'showIconOption' },
    { value: '0', label: 'hideIconOption' },
  ])
})

test('Android app pickers search packages and versions within the allowed set', () => {
  const available = { ...apk, name: 'Other', action: 0 }
  const apps = [apk, available, { ...available, actionChanged: true }, { ...apk, action: 2 }]
  assert.deepEqual(filterAvailableAppsForAdd(apps, ' TEST.BRO '), [available])
  assert.deepEqual(filterInstallableConfigApps(apps, '2.7'), [apk])
  assert.deepEqual(filterInstallableConfigApps(apps, 'Other'), [])
})
